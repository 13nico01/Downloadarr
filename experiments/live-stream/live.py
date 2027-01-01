#!/usr/bin/env python3
"""Loopback-only experimental synthetic live fMP4, NOT a production server."""
import argparse
import http.server
import struct
import subprocess

CHUNK = 65536


def boxes(data):
    """Strictly walk top-level boxes, rejecting incomplete or open-ended boxes."""
    result = []
    offset = 0
    while offset < len(data):
        if len(data) - offset < 8:
            raise ValueError('truncated box header')
        size, kind = struct.unpack_from('>I4s', data, offset)
        header = 8
        if size == 1:
            if len(data) - offset < 16:
                raise ValueError('truncated extended header')
            size = struct.unpack_from('>Q', data, offset + 8)[0]
            header = 16
        if size < header or size > len(data) - offset:
            raise ValueError('invalid box size')
        result.append((kind, size))
        offset += size
    return result


def make_server(reservation):
    if not 16 <= reservation <= (1 << 63) - 1:
        raise ValueError('reservation outside supported range')

    class Handler(http.server.BaseHTTPRequestHandler):
        protocol_version = 'HTTP/1.1'

        def log_message(self, fmt, *args):
            pass

        def do_GET(self):
            # Range deliberately ignored: independently encoded generations need
            # not be byte-identical, so resuming them would corrupt the file.
            if self.path != '/':
                self.send_error(404)
                return
            process = subprocess.Popen([
                'ffmpeg', '-v', 'error', '-nostdin', '-re', '-f', 'lavfi',
                '-i', 'testsrc2=size=128x72:rate=10:duration=2',
                '-an', '-c:v', 'libx264', '-preset', 'ultrafast',
                '-g', '5', '-threads', '1', '-pix_fmt', 'yuv420p',
                '-movflags', 'empty_moov+default_base_moof+frag_keyframe',
                '-f', 'mp4', 'pipe:1'], stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL)
            count = 0
            try:
                self.send_response(200)
                self.send_header('Content-Type', 'video/mp4')
                self.send_header('Content-Length', str(reservation))
                self.send_header('Connection', 'close')
                self.end_headers()
                self.close_connection = True
                while True:
                    data = process.stdout.read1(CHUNK)
                    if not data:
                        break
                    # Always reserve a minimum valid free header; never send a
                    # full-length body on overflow or failed encoding.
                    if count + len(data) > reservation - 16:
                        return
                    self.wfile.write(data)
                    count += len(data)
                if process.wait() != 0:
                    return
                remaining = reservation - count
                if remaining <= 0xffffffff:
                    header = struct.pack('>I4s', remaining, b'free')
                else:
                    header = struct.pack('>I4sQ', 1, b'free', remaining)
                self.wfile.write(header)
                remaining -= len(header)
                zero = bytes(CHUNK)
                while remaining:
                    n = min(remaining, CHUNK)
                    self.wfile.write(zero[:n])
                    remaining -= n
            except (BrokenPipeError, ConnectionResetError):
                pass
            finally:
                if process.poll() is None:
                    process.kill()
                process.wait()
                process.stdout.close()

    return http.server.ThreadingHTTPServer(('127.0.0.1', 0), Handler)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--reservation', type=int, default=262144)
    args = parser.parse_args()
    server = make_server(args.reservation)
    print('Experimental loopback only: http://%s:%d/' % server.server_address, flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
