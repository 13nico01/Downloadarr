"""HTTP integration tests for the disposable Infuse experiment proxy."""
import http.client
import importlib.util
import pathlib
import tempfile
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

spec = importlib.util.spec_from_file_location('infuse_proxy', pathlib.Path(__file__).with_name('proxy.py'))
proxy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(proxy)


class Upstream(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header('Content-Length', '8')
        self.end_headers()
        self.wfile.write(b'original')

    def log_message(self, *args):
        pass


class ProxyIntegrationTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.file = pathlib.Path(self.temp.name) / 'sample.mp4'
        self.file.write_bytes(b'0123456789')
        self.upstream = ThreadingHTTPServer(('127.0.0.1', 0), Upstream)
        self.server = ThreadingHTTPServer(('127.0.0.1', 0), proxy.Handler)
        self.server.upstream = urlsplit(f'http://127.0.0.1:{self.upstream.server_port}')
        self.server.timeout = 2
        self.server.replace_path = '/video'
        self.server.test_file = str(self.file)
        self.server.delay = 0
        self.threads = [threading.Thread(target=s.serve_forever, daemon=True) for s in (self.upstream, self.server)]
        for thread in self.threads:
            thread.start()

    def tearDown(self):
        for server in (self.server, self.upstream):
            server.shutdown()
            server.server_close()
        for thread in self.threads:
            thread.join()
        self.temp.cleanup()

    def request(self, path, headers=None):
        connection = http.client.HTTPConnection('127.0.0.1', self.server.server_port, timeout=3)
        self.addCleanup(connection.close)
        connection.request('GET', path, headers=headers or {})
        response = connection.getresponse()
        return response.status, dict(response.getheaders()), response.read()

    def test_close_delimited_response_has_no_length_or_transfer_encoding(self):
        self.server.close_delimited = True
        status, headers, body = self.request('/video', {'Range': 'bytes=0-'})
        self.assertEqual(status, 200)
        self.assertNotIn('Content-Length', headers)
        self.assertNotIn('Transfer-Encoding', headers)
        self.assertEqual(headers.get('Connection'), 'close')
        self.assertEqual(body, b'0123456789')

    def test_explicit_ignore_range_returns_full_known_length_response(self):
        self.server.ignore_range = True
        status, headers, body = self.request('/video', {'Range': 'bytes=0-'})
        self.assertEqual(status, 200)
        self.assertEqual(headers.get('Content-Length'), '10')
        self.assertNotIn('Content-Range', headers)
        self.assertEqual(body, b'0123456789')

    def test_paced_known_length_preserves_range_response(self):
        self.file.write_bytes(b'a' * 131072)
        self.server.paced_interval = 0.3
        start = time.monotonic()
        status, headers, body = self.request('/video', {'Range': 'bytes=0-'})
        self.assertGreaterEqual(time.monotonic() - start, 0.25)
        self.assertEqual(status, 206)
        self.assertEqual(headers.get('Content-Range'), 'bytes 0-131071/131072')
        self.assertEqual(headers.get('Content-Length'), '131072')
        self.assertEqual(body, b'a' * 131072)

    def test_streaming_mode_returns_chunked_file_without_known_length(self):
        self.server.stream_interval = 0.001
        status, headers, body = self.request('/video', {'Range': 'bytes=0-'})
        self.assertEqual(status, 200)
        self.assertEqual(headers.get('Transfer-Encoding'), 'chunked')
        self.assertNotIn('Content-Length', headers)
        self.assertEqual(body, b'0123456789')

    def test_multiple_range_is_ignored_when_not_supported(self):
        status, headers, body = self.request('/video', {'Range': 'bytes=0-1,4-5'})
        self.assertEqual(status, 200)
        self.assertEqual(headers.get('Content-Length'), '10')
        self.assertEqual(body, b'0123456789')


if __name__ == '__main__':
    unittest.main()
