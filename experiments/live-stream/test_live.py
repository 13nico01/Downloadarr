import http.client
import subprocess
import tempfile
import threading
import time
import unittest
from pathlib import Path
from unittest import mock

import live


class LiveTest(unittest.TestCase):
    def test_overflow_is_incomplete_not_falsely_successful(self):
        server = live.make_server(64)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            conn = http.client.HTTPConnection(*server.server_address, timeout=10)
            conn.request('GET', '/')
            response = conn.getresponse()
            self.assertEqual(response.status, 200)
            with self.assertRaises(http.client.IncompleteRead):
                response.read()
        finally:
            server.shutdown()
            server.server_close()
            thread.join()

    def test_range_is_ignored_and_returns_complete_200(self):
        server = live.make_server(262144)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            conn = http.client.HTTPConnection(*server.server_address, timeout=10)
            conn.request('GET', '/', headers={'Range': 'bytes=100-199'})
            response = conn.getresponse()
            self.assertEqual(response.status, 200)
            self.assertIsNone(response.getheader('Content-Range'))
            self.assertEqual(len(response.read()), 262144)
        finally:
            server.shutdown()
            server.server_close()
            thread.join()

    def test_malformed_mp4_box_is_rejected(self):
        with self.assertRaises(ValueError):
            live.boxes(bytes.fromhex('0000002066726565'))

    def test_disconnect_reaps_ffmpeg(self):
        processes = []
        original = subprocess.Popen
        def spawn(*args, **kwargs):
            process = original(*args, **kwargs)
            processes.append(process)
            return process
        server = live.make_server(262144)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            with mock.patch.object(live.subprocess, 'Popen', side_effect=spawn):
                conn = http.client.HTTPConnection(*server.server_address, timeout=10)
                conn.request('GET', '/')
                response = conn.getresponse()
                response.read(32)
                response.close()
                conn.close()
                self.assertEqual(len(processes), 1)
                processes[0].wait(timeout=6)
                self.assertIsNotNone(processes[0].poll())
        finally:
            server.shutdown()
            server.server_close()
            thread.join()

    def test_bad_reservation_rejected(self):
        with self.assertRaises(ValueError):
            live.make_server(15)

    def test_complete_live_download_decodes(self):
        server = live.make_server(262144)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            conn = http.client.HTTPConnection(*server.server_address, timeout=20)
            conn.request('GET', '/')
            response = conn.getresponse()
            self.assertEqual(response.status, 200)
            self.assertEqual(int(response.getheader('Content-Length')), 262144)
            started = time.monotonic()
            first = response.read(32)
            first_at = time.monotonic() - started
            body = first + response.read()
            total_at = time.monotonic() - started
            self.assertGreater(total_at - first_at, 0.5, (first_at, total_at))
            self.assertEqual(len(body), 262144)
            boxes = live.boxes(body)
            self.assertEqual(boxes[-1][0], b'free')
            self.assertIn(b'moof', [b[0] for b in boxes])
            with tempfile.TemporaryDirectory() as d:
                path = Path(d) / 'out.mp4'
                path.write_bytes(body)
                p = subprocess.run(['ffmpeg', '-v', 'error', '-xerror', '-i', str(path), '-f', 'null', '-'], capture_output=True)
                self.assertEqual(p.returncode, 0, p.stderr.decode())
        finally:
            server.shutdown()
            server.server_close()
            thread.join()

if __name__ == '__main__':
    unittest.main()
