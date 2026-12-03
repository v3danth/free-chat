#!/usr/bin/env python3
"""Local HTTP NSFW image classification sidecar for Drift.

Listens on HOST:PORT (default 127.0.0.1:9000) and accepts raw image bytes via
POST / or POST /classify, returning JSON {"score": <float in 0.0..1.0>}.
"""

from __future__ import annotations

import io
import json
import logging
import os
import signal
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any, Callable
from urllib.parse import urlparse

from PIL import Image, UnidentifiedImageError

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s classifier %(levelname)s %(message)s",
)
log = logging.getLogger("classifier")

DEFAULT_MODEL_ID = "Falconsai/nsfw_image_detection"
DEFAULT_ADDR = "127.0.0.1:9000"
MAX_BODY_BYTES = 20 * 1024 * 1024  # 20 MiB safety cap


def parse_listen_addr(raw: str) -> tuple[str, int]:
    """Parse HOST:PORT or http://HOST:PORT[/path] into (host, port)."""
    value = (raw or DEFAULT_ADDR).strip()
    if "://" in value:
        parsed = urlparse(value)
        host = parsed.hostname or "127.0.0.1"
        port = parsed.port or (443 if parsed.scheme == "https" else 80)
        return host, port
    if ":" in value:
        host, _, port_str = value.rpartition(":")
        return host or "127.0.0.1", int(port_str)
    return "127.0.0.1", int(value)


def load_scorer(model_id: str = DEFAULT_MODEL_ID) -> Callable[[Image.Image], float]:
    """Load the Hugging Face image classification model and return a scorer."""
    import torch
    from transformers import AutoImageProcessor, AutoModelForImageClassification

    device = "mps" if torch.backends.mps.is_available() else "cpu"
    log.info("loading model=%s device=%s", model_id, device)

    processor = AutoImageProcessor.from_pretrained(model_id)
    model = AutoModelForImageClassification.from_pretrained(model_id)
    model.to(device)
    model.eval()

    nsfw_index = _find_nsfw_index(model.config.id2label)
    infer_lock = threading.Lock()

    def score_image(img: Image.Image) -> float:
        inputs = processor(images=img, return_tensors="pt")
        inputs = {k: v.to(device) for k, v in inputs.items()}
        with infer_lock, torch.inference_mode():
            logits = model(**inputs).logits
            probs = torch.softmax(logits, dim=-1)[0]
            score = float(probs[nsfw_index].item())
        return max(0.0, min(1.0, score))

    # Warm up so the first real upload does not hit the server's 5s timeout.
    warmup = Image.new("RGB", (64, 64), color=(128, 128, 128))
    _ = score_image(warmup)
    log.info("model ready (nsfw_label_index=%d)", nsfw_index)
    return score_image


def _find_nsfw_index(id2label: dict[Any, str]) -> int:
    for idx, label in id2label.items():
        if str(label).strip().lower() == "nsfw":
            return int(idx)
    raise RuntimeError(f"model labels do not include 'nsfw': {id2label}")


def make_handler(
    scorer: Callable[[Image.Image], float],
    model_id: str,
) -> type[BaseHTTPRequestHandler]:
    """Build an HTTP request handler bound to scorer."""

    class ClassifierHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, format: str, *args: Any) -> None:
            log.info("%s - " + format, self.address_string(), *args)

        def do_GET(self) -> None:
            path = urlparse(self.path).path
            if path in ("/", "/health", "/healthz"):
                self._send_json(200, {"status": "ok", "model": model_id})
                return
            self._send_json(404, {"error": "not found"})

        def do_POST(self) -> None:
            path = urlparse(self.path).path
            if path not in ("/", "/classify"):
                self._send_json(404, {"error": "not found"})
                return

            length_hdr = self.headers.get("Content-Length")
            if length_hdr is None:
                self._send_json(411, {"error": "content-length required"})
                return
            try:
                length = int(length_hdr)
            except ValueError:
                self._send_json(400, {"error": "invalid content-length"})
                return
            if length <= 0 or length > MAX_BODY_BYTES:
                self._send_json(413 if length > MAX_BODY_BYTES else 400, {"error": "invalid body size"})
                return

            raw = self.rfile.read(length)
            if len(raw) != length:
                self._send_json(400, {"error": "incomplete request body"})
                return

            try:
                with Image.open(io.BytesIO(raw)) as im:
                    rgb = im.convert("RGB")
            except (UnidentifiedImageError, OSError, ValueError) as exc:
                self._send_json(400, {"error": f"invalid image: {exc}"})
                return

            try:
                score = scorer(rgb)
            except Exception as exc:  # noqa: BLE001
                log.exception("inference failed: %s", exc)
                self._send_json(500, {"error": "classification failed"})
                return

            self._send_json(200, {"score": round(score, 6)})

        def _send_json(self, status: int, payload: dict[str, Any]) -> None:
            body = json.dumps(payload).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    return ClassifierHandler


class SidecarServer(ThreadingHTTPServer):
    allow_reuse_address = True
    daemon_threads = True


def main() -> int:
    addr = os.environ.get("CLASSIFIER_LISTEN") or os.environ.get("CLASSIFIER_ADDR") or DEFAULT_ADDR
    model_id = os.environ.get("NSFW_MODEL_ID") or DEFAULT_MODEL_ID
    host, port = parse_listen_addr(addr)

    scorer = load_scorer(model_id)
    server = SidecarServer((host, port), make_handler(scorer, model_id))

    def _shutdown(signum: int, _frame: Any) -> None:
        log.info("received signal %d, shutting down", signum)
        threading.Thread(target=server.shutdown, daemon=True).start()

    signal.signal(signal.SIGINT, _shutdown)
    signal.signal(signal.SIGTERM, _shutdown)

    log.info("listening on http://%s:%d", host, port)
    try:
        server.serve_forever()
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
