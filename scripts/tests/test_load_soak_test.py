import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from scripts.run_load_soak_test import get_json, percentile


class LoadSoakHelpersTest(unittest.TestCase):
    def test_percentile_uses_nearest_rank(self):
        self.assertEqual(percentile([5, 1, 3, 2, 4], 0.50), 3)
        self.assertEqual(percentile([5, 1, 3, 2, 4], 0.95), 5)

    def test_percentile_empty_input(self):
        self.assertIsNone(percentile([], 0.95))

    def test_percentile_single_sample(self):
        self.assertEqual(percentile([12.5], 0.99), 12.5)

    def test_get_json_returns_status_latency_and_payload(self):
        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                body = json.dumps({"status": "ok"}).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *_args):
                pass

        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            status, latency, payload = get_json(
                f"http://127.0.0.1:{server.server_port}/healthz", "test-token", 2
            )
        finally:
            server.shutdown()
            thread.join()
            server.server_close()
        self.assertEqual(status, 200)
        self.assertGreaterEqual(latency, 0)
        self.assertEqual(payload, {"status": "ok"})

    def test_default_api_polling_leaves_rate_limit_headroom(self):
        from unittest.mock import patch
        from scripts.run_load_soak_test import parse_args

        with patch.dict("os.environ", {"OPERATOR_API_KEY": "test-key"}), patch(
            "sys.argv", ["run_load_soak_test.py"]
        ):
            args = parse_args()
        self.assertEqual(args.concurrency, 4)
        self.assertEqual(args.request_interval_seconds, 3.0)


if __name__ == "__main__":
    unittest.main()
