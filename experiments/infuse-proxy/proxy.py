#!/usr/bin/env python3
"""Disposable Jellyfin reverse proxy for the first Infuse device experiment."""
import argparse
import http.client
import json
import mimetypes
import os
import re
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

HOP = {'connection', 'keep-alive', 'proxy-authenticate', 'proxy-authorization',
       'te', 'trailer', 'transfer-encoding', 'upgrade'}
# Query strings, authorization, cookies and client addresses are deliberately omitted.
SAFE_HEADERS = {'content-type', 'content-length', 'content-range', 'accept-ranges',
                'range', 'user-agent', 'x-emby-client', 'x-emby-device-name'}


def selected(headers):
    return {k.lower(): v for k, v in headers.items() if k.lower() in SAFE_HEADERS}


def log(**entry):
    print(json.dumps(entry, ensure_ascii=False), flush=True)


class Handler(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, fmt, *args):
        pass

    def do_GET(self): self.forward()
    def do_HEAD(self): self.forward()
    def do_POST(self): self.forward()
    def do_PUT(self): self.forward()
    def do_DELETE(self): self.forward()
    def do_OPTIONS(self): self.forward()
    def do_PATCH(self): self.forward()

    def forward(self):
        start = time.monotonic()
        path = urlsplit(self.path).path
        headers = {k: v for k, v in self.headers.items() if k.lower() not in HOP and k.lower() != 'host'}
        # Do not silently misrepresent streamed request bodies.
        if self.headers.get('Transfer-Encoding'):
            self.send_error(501, 'Chunked request bodies are not supported')
            return
        length = int(self.headers.get('Content-Length', '0'))
        body = self.rfile.read(length) if length else None
        upstream = self.server.upstream
        cls = http.client.HTTPSConnection if upstream.scheme == 'https' else http.client.HTTPConnection
        conn = cls(upstream.hostname, upstream.port, timeout=self.server.timeout)
        target = upstream.path.rstrip('/') + self.path
        try:
            conn.request(self.command, target, body=body, headers=headers)
            response = conn.getresponse()
            replace = (self.server.test_file and self.command in ('GET', 'HEAD')
                       and path == self.server.replace_path and response.status in (200, 206))
            if replace:
                conn.close()
                self.serve_file(start, path)
                return
            self.send_response(response.status, response.reason)
            for k, v in response.getheaders():
                if k.lower() not in HOP and k.lower() not in ('server', 'date'):
                    self.send_header(k, v)
            # http.client decodes chunked responses; close if length is unknown.
            if response.getheader('Content-Length') is None:
                self.send_header('Connection', 'close')
                self.close_connection = True
            self.end_headers()
            if self.command != 'HEAD':
                while chunk := response.read(65536):
                    self.wfile.write(chunk)
            log(method=self.command, path=path, request=selected(self.headers), status=response.status,
                response=selected(response.headers), seconds=round(time.monotonic()-start, 3), replaced=False)
        except (OSError, http.client.HTTPException) as exc:
            log(method=self.command, path=path, error=type(exc).__name__)
            self.close_connection = True
        finally:
            conn.close()

    def serve_file(self, start, path):
        if getattr(self.server, 'close_delimited', False) and self.command == 'GET':
            self.send_response(200)
            self.send_header('Content-Type', mimetypes.guess_type(self.server.test_file)[0] or 'application/octet-stream')
            self.send_header('Connection', 'close')
            self.end_headers()
            self.close_connection = True
            with open(self.server.test_file, 'rb') as f:
                while chunk := f.read(65536):
                    self.wfile.write(chunk)
            self.wfile.flush()
            log(method=self.command, path=path, request=selected(self.headers), status=200,
                seconds=round(time.monotonic()-start, 3), replaced=True, close_delimited=True)
            return
        if getattr(self.server, 'stream_interval', 0) and self.command == 'GET':
            self.send_response(200)
            self.send_header('Content-Type', mimetypes.guess_type(self.server.test_file)[0] or 'application/octet-stream')
            self.send_header('Transfer-Encoding', 'chunked')
            self.end_headers()
            with open(self.server.test_file, 'rb') as f:
                while chunk := f.read(65536):
                    self.wfile.write(f'{len(chunk):X}\r\n'.encode() + chunk + b'\r\n')
                    self.wfile.flush()
                    time.sleep(self.server.stream_interval)
            self.wfile.write(b'0\r\n\r\n')
            self.wfile.flush()
            log(method=self.command, path=path, request=selected(self.headers), status=200,
                seconds=round(time.monotonic()-start, 3), replaced=True, streaming=True)
            return
        size = os.path.getsize(self.server.test_file)
        first, last, status = 0, size - 1, 200
        value = self.headers.get('Range')
        if value and ',' not in value and not getattr(self.server, 'ignore_range', False):
            match = re.fullmatch(r'bytes=(\d*)-(\d*)', value.strip())
            if not match or not any(match.groups()):
                self.send_error(416)
                return
            a, b = match.groups()
            if not a:
                first = max(0, size - int(b))
            else:
                first = int(a)
                last = min(int(b), last) if b else last
            if first > last:
                self.send_response(416)
                self.send_header('Content-Range', f'bytes */{size}')
                self.send_header('Content-Length', '0')
                self.end_headers()
                return
            status = 206
        if self.server.delay:
            time.sleep(self.server.delay)
        self.send_response(status)
        self.send_header('Content-Type', mimetypes.guess_type(self.server.test_file)[0] or 'application/octet-stream')
        self.send_header('Accept-Ranges', 'bytes')
        self.send_header('Content-Length', str(last-first+1))
        if status == 206:
            self.send_header('Content-Range', f'bytes {first}-{last}/{size}')
        self.end_headers()
        if self.command != 'HEAD':
            with open(self.server.test_file, 'rb') as f:
                f.seek(first)
                remaining = last-first+1
                while remaining:
                    chunk = f.read(min(65536, remaining))
                    if not chunk: break
                    self.wfile.write(chunk)
                    remaining -= len(chunk)
                    if remaining and getattr(self.server, 'paced_interval', 0):
                        self.wfile.flush()
                        time.sleep(self.server.paced_interval)
        log(method=self.command, path=path, request=selected(self.headers), status=status,
            seconds=round(time.monotonic()-start, 3), replaced=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--upstream', required=True, help='Jellyfin base URL, e.g. http://127.0.0.1:8096')
    parser.add_argument('--listen', default='127.0.0.1')
    parser.add_argument('--port', type=int, default=8097)
    parser.add_argument('--replace-path', help='Exact URL path of the identified file request; no query string')
    parser.add_argument('--test-file', help='Prepared local media file to return for that path')
    parser.add_argument('--delay', type=float, default=0, help='Seconds to wait before serving the test file')
    parser.add_argument('--stream-interval', type=float, default=0, help='Stream test file as unknown-length chunks, waiting this many seconds between 64 KiB chunks')
    parser.add_argument('--paced-interval', type=float, default=0, help='Pace known-length file transfers between 64 KiB chunks')
    parser.add_argument('--ignore-range', action='store_true', help='Ignore Range requests and return full known-length file with status 200')
    parser.add_argument('--close-delimited', action='store_true', help='Send file without length or chunking; end response by closing connection')
    parser.add_argument('--timeout', type=float, default=60)
    args = parser.parse_args()
    upstream = urlsplit(args.upstream)
    if upstream.scheme not in ('http', 'https') or not upstream.hostname or upstream.query or upstream.fragment or upstream.username:
        parser.error('upstream must be an HTTP(S) base URL without credentials, query, or fragment')
    if bool(args.replace_path) != bool(args.test_file):
        parser.error('--replace-path and --test-file must be supplied together')
    if args.delay < 0 or args.stream_interval < 0 or args.paced_interval < 0 or args.timeout <= 0:
        parser.error('intervals and delay must be nonnegative and timeout positive')
    if args.test_file and (not os.path.isfile(args.test_file) or os.path.getsize(args.test_file) == 0):
        parser.error('test file must be a nonempty regular file')
    server = ThreadingHTTPServer((args.listen, args.port), Handler)
    server.upstream, server.timeout = upstream, args.timeout
    server.replace_path, server.test_file, server.delay = args.replace_path, args.test_file, args.delay
    server.stream_interval = args.stream_interval
    server.paced_interval = args.paced_interval
    server.ignore_range = args.ignore_range
    server.close_delimited = args.close_delimited
    print(f'Listening on {args.listen}:{args.port}; upstream {upstream.scheme}://{upstream.netloc}', file=sys.stderr)
    server.serve_forever()


if __name__ == '__main__':
    main()
