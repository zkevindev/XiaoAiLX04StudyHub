#!/usr/bin/env python3
"""
Lightweight OpenAI-compatible ASR sidecar powered by Sherpa-ONNX SenseVoice-Small (int8).
Zero external web framework dependencies (stdlib ThreadingHTTPServer + sherpa_onnx).
Listens on 127.0.0.1:8766 and serves POST /v1/audio/transcriptions and GET /healthz.
"""
import io
import json
import os
import re
import struct
import threading
import time
import wave
from email.parser import BytesParser
from email.policy import default as email_policy
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import sherpa_onnx

MODEL_DIR = os.environ.get(
    "ASR_MODEL_DIR",
    "/opt/lx04-asr/models/sherpa-onnx-sense-voice-zh-en-ja-ko-yue-2024-07-17",
)
LISTEN_HOST = os.environ.get("ASR_HOST", "127.0.0.1")
LISTEN_PORT = int(os.environ.get("ASR_PORT", "8766"))
NUM_THREADS = int(os.environ.get("ASR_THREADS", "2"))

RECOGNIZER = None
DECODE_LOCK = threading.Lock()
TAG_RE = re.compile(r"<\|[^|]+\|>")


def load_recognizer():
    model_path = os.path.join(MODEL_DIR, "model.int8.onnx")
    if not os.path.exists(model_path):
        model_path = os.path.join(MODEL_DIR, "model.onnx")
    tokens_path = os.path.join(MODEL_DIR, "tokens.txt")
    t0 = time.time()
    rec = sherpa_onnx.OfflineRecognizer.from_sense_voice(
        model=model_path,
        tokens=tokens_path,
        num_threads=NUM_THREADS,
        use_itn=True,
        language="auto",
        debug=False,
    )
    print(f"[lx04-asr] SenseVoice loaded in {time.time() - t0:.2f}s ({model_path})", flush=True)
    return rec


def wav_bytes_to_float16k(raw: bytes):
    with wave.open(io.BytesIO(raw), "rb") as wf:
        ch = wf.getnchannels()
        sw = wf.getsampwidth()
        sr = wf.getframerate()
        nframes = wf.getnframes()
        pcm = wf.readframes(nframes)

    if sw != 2:
        raise ValueError(f"Unsupported sample width: {sw} (expected 16-bit PCM)")

    count = len(pcm) // 2
    ints = struct.unpack(f"<{count}h", pcm)
    if ch > 1:
        samples = [
            sum(ints[i : i + ch]) / (ch * 32768.0)
            for i in range(0, len(ints), ch)
        ]
    else:
        samples = [x / 32768.0 for x in ints]

    if sr != 16000 and len(samples) > 1:
        ratio = sr / 16000.0
        out_len = int(len(samples) / ratio)
        resampled = []
        last = len(samples) - 1
        for i in range(out_len):
            pos = i * ratio
            idx = int(pos)
            frac = pos - idx
            if idx >= last:
                resampled.append(samples[last])
            else:
                resampled.append(samples[idx] * (1.0 - frac) + samples[idx + 1] * frac)
        samples = resampled
        sr = 16000

    return sr, samples


def extract_multipart_file(content_type: str, body: bytes) -> bytes:
    header = f"Content-Type: {content_type}\r\nMIME-Version: 1.0\r\n\r\n".encode("utf-8")
    msg = BytesParser(policy=email_policy).parsebytes(header + body)
    if not msg.is_multipart():
        return body
    for part in msg.iter_parts():
        cd = part.get("Content-Disposition", "")
        if 'name="file"' in cd or part.get_filename():
            payload = part.get_payload(decode=True)
            if payload:
                return payload
    raise ValueError("Missing multipart 'file' field")


class ASRHandler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        print(f"[lx04-asr] {self.address_string()} {fmt % args}", flush=True)

    def _send_json(self, code: int, obj: dict):
        data = json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path.startswith("/healthz"):
            self._send_json(200, {"ok": True, "engine": "sherpa-onnx-sense-voice-int8"})
            return
        self._send_json(404, {"error": "not found"})

    def do_POST(self):
        if not self.path.rstrip("/").endswith("/audio/transcriptions"):
            self._send_json(404, {"error": "not found"})
            return
        try:
            length = int(self.headers.get("Content-Length", "0"))
            if length <= 0 or length > 20 * 1024 * 1024:
                self._send_json(400, {"error": "invalid audio size"})
                return
            body = self.rfile.read(length)
            ctype = self.headers.get("Content-Type", "")
            audio_bytes = extract_multipart_file(ctype, body) if "multipart/" in ctype else body
            sr, samples = wav_bytes_to_float16k(audio_bytes)
            if not samples:
                self._send_json(200, {"text": ""})
                return

            t0 = time.time()
            with DECODE_LOCK:
                stream = RECOGNIZER.create_stream()
                stream.accept_waveform(sr, samples)
                RECOGNIZER.decode_stream(stream)
                text = TAG_RE.sub("", stream.result.text).strip()
            dt = (time.time() - t0) * 1000.0
            print(f"[lx04-asr] decoded {len(samples)/sr:.2f}s audio in {dt:.0f}ms -> {text!r}", flush=True)
            self._send_json(200, {"text": text})
        except Exception as e:
            print(f"[lx04-asr] error: {e}", flush=True)
            self._send_json(500, {"error": str(e)})


if __name__ == "__main__":
    RECOGNIZER = load_recognizer()
    srv = ThreadingHTTPServer((LISTEN_HOST, LISTEN_PORT), ASRHandler)
    print(f"[lx04-asr] listening on http://{LISTEN_HOST}:{LISTEN_PORT}/v1/audio/transcriptions", flush=True)
    srv.serve_forever()
