#!/usr/bin/env python3
"""Experimental single-item Jellyfin proxy; see README for limitations."""
import argparse
import http.client
import ipaddress
import logging
import os
import select
import shutil
import socket
import subprocess
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

HOP = {'connection', 'keep-alive', 'proxy-authenticate', 'proxy-authorization',
       'te', 'trailer', 'transfer-encoding', 'upgrade'}
BLOCK = 65536
LOG = logging.getLogger('downloadarr.cold')


def free_header(size):
    if not 16 <= size < 2**64:
        raise ValueError('free box size must fit uint64 and be at least 16')
    return b'\x00\x00\x00\x01free' + size.to_bytes(8, 'big')


def ffmpeg_factory(source, vaapi):
    binary = shutil.which('ffmpeg')
    if not binary:
        raise FileNotFoundError('ffmpeg unavailable')
    cmd = [binary, '-nostdin', '-hide_banner', '-loglevel', 'error']
    if vaapi:
        cmd += ['-xerror', '-vaapi_device', vaapi, '-hwaccel', 'vaapi', '-hwaccel_device', vaapi, '-hwaccel_output_format', 'vaapi']
    cmd += ['-protocol_whitelist', 'file,pipe', '-i', source, '-map', '0:v:0', '-map', '0:a:0?', '-sn', '-dn']
    if vaapi:
        cmd += ['-vf', 'format=vaapi', '-c:v', 'h264_vaapi', '-low_power', '1', '-b:v', '1600k']
    else:
        cmd += ['-c:v', 'libx264', '-preset', 'veryfast', '-b:v', '1600k']
    cmd += ['-c:a', 'aac', '-b:a', '128k', '-movflags', 'empty_moov+default_base_moof+frag_keyframe', '-f', 'mp4', 'pipe:1']
    return subprocess.Popen(cmd, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)


class Server(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True

    def handle_error(self, request, client_address):
        pass  # Avoid leaking request data through framework tracebacks.

    def __init__(self, address, upstream, path, source, reservation, factory=ffmpeg_factory, vaapi=None):
        u = urlsplit(upstream)
        if u.scheme not in ('http', 'https') or not u.hostname or u.username or u.password or u.path not in ('', '/') or u.query or u.fragment:
            raise ValueError('upstream must be an http(s) origin without credentials or path')
        if not path.startswith('/Videos/') or not path.endswith('/stream') or '?' in path or '#' in path or path.count('/') != 3:
            raise ValueError('path must be /Videos/<id>/stream')
        if not os.path.isfile(source):
            raise ValueError('source must be an existing regular file')
        if not 16 <= reservation < 2**64:
            raise ValueError('reservation must be at least 16 and fit uint64')
        self.upstream, self.path, self.source = u, path, os.path.realpath(source)
        self.reservation, self.factory, self.vaapi = reservation, factory, vaapi
        self.lock = threading.Lock()
        super().__init__(address, Handler)

    def connection(self):
        cls = http.client.HTTPSConnection if self.upstream.scheme == 'https' else http.client.HTTPConnection
        return cls(self.upstream.hostname, self.upstream.port, timeout=15)


class Handler(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *args):
        pass  # Never log credentials, cookies, or query strings.

    def error(self, code):
        self.send_response(code)
        self.send_header('Content-Length', '0')
        self.send_header('Connection', 'close')
        self.end_headers()
        self.close_connection = True

    def upstream_request(self):
        if self.headers.get('Transfer-Encoding'):
            raise ValueError('chunked requests unsupported')
        length = int(self.headers.get('Content-Length', '0'))
        if length < 0 or length > 16 * 1024 * 1024:
            raise ValueError('invalid request length')
        body = self.rfile.read(length) if length else None
        tokens = {x.strip().lower() for x in self.headers.get('Connection', '').split(',')}
        headers = {k: v for k, v in self.headers.items() if k.lower() not in HOP | tokens | {'host', 'content-length'}}
        if length:
            headers['Content-Length'] = str(length)
        conn = self.server.connection()
        try:
            conn.request(self.command, self.path, body=body, headers=headers)
            return conn, conn.getresponse()
        except Exception:
            conn.close()
            raise

    def proxy(self):
        try:
            conn, res = self.upstream_request()
        except (OSError, ValueError, http.client.HTTPException):
            self.error(502)
            return
        try:
            self.send_response_only(res.status, res.reason)
            tokens = {x.strip().lower() for x in (res.getheader('Connection') or '').split(',')}
            for k, v in res.getheaders():
                if k.lower() not in HOP | tokens:
                    self.send_header(k, v)
            self.send_header('Connection', 'close')
            self.end_headers()
            if self.command != 'HEAD':
                while data := res.read(BLOCK):
                    self.wfile.write(data)
        except (OSError, http.client.HTTPException):
            pass
        finally:
            conn.close()
            self.close_connection = True

    def download(self):
        if not self.server.lock.acquire(blocking=False):
            self.error(503)
            return
        proc = None
        try:
            try:
                conn, res = self.upstream_request()
            except (OSError, ValueError, http.client.HTTPException):
                self.error(502)
                return
            status = res.status
            conn.close()  # Authorize exact request; never forward its media body.
            if status not in (200, 206):
                self.error(status if 400 <= status <= 599 else 502)
                return
            try:
                proc = self.server.factory(self.server.source, self.server.vaapi)
                LOG.info('transcode_started')
            except (OSError, ValueError):
                self.error(502)
                return
            self.send_response(200)
            self.send_header('Content-Type', 'video/mp4')
            self.send_header('Content-Length', str(self.server.reservation))
            self.send_header('Connection', 'close')
            self.end_headers()
            remaining = self.server.reservation
            while True:
                ready, _, _ = select.select([proc.stdout], [], [], 0.25)
                if not ready:
                    try:
                        if self.connection.recv(1, socket.MSG_PEEK | socket.MSG_DONTWAIT) == b'':
                            return
                    except BlockingIOError:
                        pass
                    continue
                data = os.read(proc.stdout.fileno(), BLOCK)
                if not data:
                    break
                # Always reserve space for a valid free box; on overflow close short.
                if len(data) > remaining - 16:
                    return
                self.wfile.write(data)
                remaining -= len(data)
            if proc.wait() != 0:
                return
            self.wfile.write(free_header(remaining))
            remaining -= 16
            zero = b'\0' * BLOCK
            while remaining:
                n = min(remaining, BLOCK)
                self.wfile.write(zero[:n])
                remaining -= n
            LOG.info('transcode_completed')
        except (BrokenPipeError, ConnectionResetError, OSError):
            pass
        finally:
            if proc is not None:
                if proc.poll() is None:
                    proc.kill()
                proc.wait()
                if proc.stdout:
                    proc.stdout.close()
            self.close_connection = True
            self.server.lock.release()

    def dispatch(self):
        if self.command == 'GET' and urlsplit(self.path).path == self.server.path and self.headers.get('User-Agent', '').startswith('Infuse-Download/'):
            self.download()
        else:
            self.proxy()

    do_GET = do_HEAD = do_POST = do_PUT = do_DELETE = do_PATCH = do_OPTIONS = dispatch


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--source', required=True)
    p.add_argument('--upstream', required=True)
    p.add_argument('--path', required=True)
    p.add_argument('--reservation', required=True, type=int, help='fixed byte length including free-box padding')
    p.add_argument('--host', default='127.0.0.1')
    p.add_argument('--port', type=int, default=8097)
    p.add_argument('--vaapi', metavar='DEVICE')
    p.add_argument('--allow-non-loopback', action='store_true')
    a = p.parse_args()
    logging.basicConfig(level=logging.INFO, format='%(asctime)s %(message)s')
    try:
        addr = ipaddress.ip_address(a.host)
        if not addr.is_loopback and not a.allow_non_loopback:
            p.error('non-loopback binding requires --allow-non-loopback')
    except ValueError:
        p.error('--host must be a numeric IP address')
    if not shutil.which('ffmpeg'):
        p.error('ffmpeg not found')
    try:
        server = Server((a.host, a.port), a.upstream, a.path, a.source, a.reservation, vaapi=a.vaapi)
    except (ValueError, OSError) as exc:
        p.error(str(exc))
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == '__main__':
    main()
