import http.client
import os
import shutil
import subprocess
import tempfile
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest.mock import patch
import proxy

PATH = '/Videos/item/stream'
UA = {'User-Agent': 'Infuse-Download/8.5.13', 'Authorization': 'secret'}

class Upstream(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'
    calls = []
    def log_message(self, *args): pass
    def do_GET(self):
        self.calls.append((self.path, self.headers.get('Authorization'), self.headers.get('Range')))
        status = 200 if self.headers.get('Authorization') == 'secret' else 401
        if status == 200 and self.headers.get('Range'): status = 206
        if 'redirect' in self.path: status = 302
        data = b'upstream response'
        self.send_response(status)
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        try: self.wfile.write(data)
        except OSError: pass

class QuietServer(ThreadingHTTPServer):
    def handle_error(self, request, client_address): pass

class Integration(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.source = os.path.join(self.tmp.name, 'input')
        open(self.source, 'wb').close()
        Upstream.calls = []
        self.up = QuietServer(('127.0.0.1', 0), Upstream)
        threading.Thread(target=self.up.serve_forever, daemon=True).start()
        self.count = 0
        self.procs = []
        self.mode = 'video'
        def factory(source, vaapi):
            self.count += 1
            if self.mode == 'missing': raise FileNotFoundError()
            if self.mode == 'fail':
                cmd = ['python3', '-c', 'import sys; sys.stdout.buffer.write(b"bad"); sys.exit(1)']
            elif self.mode == 'overflow':
                cmd = ['python3', '-c', 'import sys; sys.stdout.buffer.write(b"x"*200000)']
            else:
                cmd = ['ffmpeg', '-nostdin', '-hide_banner', '-loglevel', 'error', '-re', '-f', 'lavfi', '-i', 'testsrc2=size=128x96:rate=10', '-t', '2', '-c:v', 'libx264', '-threads', '1', '-g', '5', '-movflags', 'empty_moov+default_base_moof+frag_keyframe', '-f', 'mp4', 'pipe:1']
            p = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
            self.procs.append(p)
            return p
        self.server = proxy.Server(('127.0.0.1', 0), 'http://127.0.0.1:%d' % self.up.server_port, PATH, self.source, 131072, factory)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
    def tearDown(self):
        self.server.shutdown(); self.server.server_close()
        self.up.shutdown(); self.up.server_close()
        self.tmp.cleanup()
    def request(self, path=PATH, headers=UA):
        c = http.client.HTTPConnection('127.0.0.1', self.server.server_port, timeout=8)
        c.request('GET', path, headers=headers)
        return c, c.getresponse()
    def test_completed_download_emits_sanitized_lifecycle_events(self):
        with self.assertLogs('downloadarr.cold', level='INFO') as logs:
            c, r = self.request(headers={**UA, 'Range': 'bytes=0-'})
            self.assertEqual(len(r.read()), self.server.reservation)
            c.close()
            for _ in range(100):
                if any('transcode_completed' in line for line in logs.output):
                    break
                time.sleep(.01)
        text = '\n'.join(logs.output)
        self.assertIn('transcode_started', text)
        self.assertIn('transcode_completed', text)
        self.assertNotIn('secret', text)
        self.assertNotIn(PATH, text)

    def test_streams_before_complete_and_decodes_exact_padded_file(self):
        c, r = self.request(headers={**UA, 'Range': 'bytes=0-'})
        self.assertEqual(r.status, 200)
        self.assertEqual(r.getheader('Content-Length'), '131072')
        first = r.read(32)
        self.assertIsNone(self.procs[0].poll(), 'first bytes must arrive while encoder runs')
        data = first + r.read()
        self.assertEqual(len(data), 131072)
        self.assertEqual(self.count, 1)
        self.assertEqual(Upstream.calls[0], (PATH, 'secret', 'bytes=0-'))
        offset = 0; boxes = []
        while offset < len(data):
            size = int.from_bytes(data[offset:offset+4], 'big'); typ = data[offset+4:offset+8]
            if size == 1: size = int.from_bytes(data[offset+8:offset+16], 'big')
            self.assertGreaterEqual(size, 8); boxes.append(typ); offset += size
        self.assertEqual(offset, len(data)); self.assertEqual(boxes[-1], b'free')
        output = os.path.join(self.tmp.name, 'output.mp4')
        with open(output, 'wb') as f: f.write(data)
        result = subprocess.run(['ffmpeg', '-v', 'error', '-i', output, '-f', 'null', '-'], capture_output=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        c.close()
    def test_unauthorized_and_redirect_never_start_encoder(self):
        for path, headers, expected in [(PATH, {}, 401), (PATH, {'User-Agent': UA['User-Agent']}, 401), (PATH+'?redirect=1', UA, 502)]:
            c, r = self.request(path, headers); self.assertEqual(r.status, expected); r.read(); c.close()
        self.assertEqual(self.count, 0)
    def test_non_download_and_other_item_pass_through(self):
        for path, headers in [(PATH, {'Authorization':'secret'}), ('/Videos/other/stream', UA)]:
            c, r = self.request(path, headers); self.assertEqual(r.status, 200); self.assertEqual(r.read(), b'upstream response'); c.close()
        self.assertEqual(self.count, 0)
    def test_nonzero_and_overflow_produce_short_response(self):
        for mode in ('fail', 'overflow'):
            self.mode = mode
            c, r = self.request(); self.assertEqual(r.status, 200)
            with self.assertRaises(http.client.IncompleteRead): r.read()
            c.close()
    def test_missing_binary_returns_error_without_partial_body(self):
        self.mode = 'missing'; c, r = self.request()
        self.assertEqual(r.status, 502); self.assertEqual(r.read(), b''); c.close()
    def test_busy_rejects_second_without_starting_encoder(self):
        c, r = self.request(); r.read(32)
        d, q = self.request(); self.assertEqual(q.status, 503); q.read(); d.close()
        r.read(); c.close(); self.assertEqual(self.count, 1)
    def test_disconnect_kills_encoder(self):
        c, r = self.request(); r.read(32)
        r.fp.raw._sock.shutdown(2); c.close(); r.close()
        deadline = time.monotonic() + 5
        while self.procs[0].poll() is None and time.monotonic() < deadline: time.sleep(.05)
        self.assertIsNotNone(self.procs[0].poll())
    def test_default_factory_encodes_selected_source(self):
        source = os.path.join(self.tmp.name, 'fixture.mp4')
        subprocess.run(['ffmpeg', '-v', 'error', '-f', 'lavfi', '-i', 'testsrc2=size=128x96:rate=10', '-t', '1', '-c:v', 'libx264', '-threads', '1', source], check=True)
        self.server.source = source
        self.server.factory = proxy.ffmpeg_factory
        c, r = self.request(); self.assertEqual(r.status, 200)
        data = r.read(); self.assertEqual(len(data), self.server.reservation); c.close()
        output = os.path.join(self.tmp.name, 'actual.mp4')
        with open(output, 'wb') as f: f.write(data)
        result = subprocess.run(['ffmpeg', '-v', 'error', '-i', output, '-f', 'null', '-'], capture_output=True)
        self.assertEqual(result.returncode, 0, result.stderr)
    def test_cli_refuses_non_loopback_without_optin(self):
        result = subprocess.run(['python3', 'proxy.py', '--host', '0.0.0.0', '--source', self.source, '--upstream', 'http://127.0.0.1:1', '--path', PATH, '--reservation', '1024'], capture_output=True, timeout=5)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b'non-loopback binding requires', result.stderr)
    def test_vaapi_factory_requests_gpu_decode_and_encode(self):
        captured = {}
        def fake_popen(args, **kwargs):
            captured['args'] = args
            return object()
        with patch.object(proxy.shutil, 'which', return_value='/usr/bin/ffmpeg'), patch.object(proxy.subprocess, 'Popen', side_effect=fake_popen):
            proxy.ffmpeg_factory(self.source, '/dev/dri/renderD128')
        args = captured['args']
        self.assertIn('-hwaccel', args)
        self.assertEqual(args[args.index('-hwaccel') + 1], 'vaapi')
        self.assertLess(args.index('-hwaccel'), args.index('-i'))
        self.assertEqual(args[args.index('-hwaccel_output_format') + 1], 'vaapi')
        self.assertEqual(args[args.index('-vf') + 1], 'format=vaapi')
        self.assertIn('h264_vaapi', args)

    def test_factory_command_is_read_only_and_missing_ffmpeg(self):
        with patch.object(proxy.shutil, 'which', return_value=None):
            with self.assertRaises(FileNotFoundError): proxy.ffmpeg_factory(self.source, None)
    def test_invalid_configuration(self):
        for u, path, source, size in [('http://user:pass@localhost', PATH, self.source, 100), ('http://localhost', '/Videos/a/stream/extra', self.source, 100), ('http://localhost', PATH, '/nonexistent', 100), ('http://localhost', PATH, self.source, 15)]:
            with self.assertRaises(ValueError): proxy.Server(('127.0.0.1', 0), u, path, source, size)

class PaddingTests(unittest.TestCase):
    def test_padding_is_valid_extended_free_box(self):
        data = proxy.free_header(65536)
        self.assertEqual(data[:8], b'\x00\x00\x00\x01free')
        self.assertEqual(int.from_bytes(data[8:], 'big'), 65536)

if __name__ == '__main__': unittest.main()
