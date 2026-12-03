"""Unit tests for the local NSFW classifier HTTP sidecar."""

from __future__ import annotations

import io
import json
import threading
import unittest
from urllib import error, request

from PIL import Image

from server import SidecarServer, make_handler, parse_listen_addr


def _jpeg_bytes(color: tuple[int, int, int] = (20, 120, 220)) -> bytes:
    buf = io.BytesIO()
    Image.new("RGB", (32, 32), color=color).save(buf, format="JPEG")
    return buf.getvalue()


class ParseListenAddrTests(unittest.TestCase):
    def test_parses_url_and_host_port(self) -> None:
        self.assertEqual(parse_listen_addr("http://127.0.0.1:9000"), ("127.0.0.1", 9000))
        self.assertEqual(parse_listen_addr("http://127.0.0.1:8081/classify"), ("127.0.0.1", 8081))
        self.assertEqual(parse_listen_addr("0.0.0.0:9100"), ("0.0.0.0", 9100))
        self.assertEqual(parse_listen_addr("9000"), ("127.0.0.1", 9000))


class ClassifierHandlerTests(unittest.TestCase):
    def setUp(self) -> None:
        self.last_size: tuple[int, int] | None = None

        def fake_scorer(img: Image.Image) -> float:
            self.last_size = img.size
            return 0.123456

        self.srv = SidecarServer(("127.0.0.1", 0), make_handler(fake_scorer, "fake/model"))
        self.port = self.srv.server_address[1]
        self.thread = threading.Thread(target=self.srv.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self) -> None:
        self.srv.shutdown()
        self.srv.server_close()
        self.thread.join(timeout=2)

    def test_health_endpoint(self) -> None:
        with request.urlopen(f"http://127.0.0.1:{self.port}/health") as resp:
            self.assertEqual(resp.status, 200)
            body = json.loads(resp.read())
            self.assertEqual(body["status"], "ok")

    def test_post_root_and_classify_return_score(self) -> None:
        img = _jpeg_bytes()
        for path in ("/", "/classify"):
            req = request.Request(
                f"http://127.0.0.1:{self.port}{path}",
                data=img,
                headers={"Content-Type": "application/octet-stream"},
                method="POST",
            )
            with request.urlopen(req) as resp:
                self.assertEqual(resp.status, 200)
                body = json.loads(resp.read())
                self.assertAlmostEqual(body["score"], 0.123456, places=6)
        self.assertEqual(self.last_size, (32, 32))

    def test_invalid_image_returns_400(self) -> None:
        req = request.Request(
            f"http://127.0.0.1:{self.port}/",
            data=b"not-an-image",
            headers={"Content-Type": "application/octet-stream"},
            method="POST",
        )
        with self.assertRaises(error.HTTPError) as ctx:
            request.urlopen(req)
        self.assertEqual(ctx.exception.code, 400)


if __name__ == "__main__":
    unittest.main()
