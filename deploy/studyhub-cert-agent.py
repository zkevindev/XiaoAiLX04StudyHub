#!/usr/bin/env python3
"""Publish certificate timer state and enqueue the existing renewal unit."""

from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import hmac
import json
import os
import subprocess
import sys
import time

RENEW = "studyhub-ip-renew.service"
MANUAL = "studyhub-cert-request.service"
ROUTE = "/_studyhub/certificate-agent"
BUSY_STATES = {"active", "activating", "reloading", "deactivating"}


def properties(unit, *fields):
    result = subprocess.run(
        ["/usr/bin/systemctl", "--timestamp=unix", "show", unit, "-p", ",".join(fields)],
        check=True, capture_output=True, text=True, timeout=2,
    )
    return dict(line.split("=", 1) for line in result.stdout.splitlines() if "=" in line)


def timestamp(value):
    if not value or not value.startswith("@"):
        return ""
    return datetime.fromtimestamp(float(value[1:]), timezone.utc).isoformat()


def next_check():
    result = subprocess.run(
        ["/usr/bin/busctl", "get-property", "org.freedesktop.systemd1",
         "/org/freedesktop/systemd1/unit/studyhub_2dip_2drenew_2etimer",
         "org.freedesktop.systemd1.Timer", "NextElapseUSecRealtime"],
        check=True, capture_output=True, text=True, timeout=2,
    )
    value_type, value = result.stdout.split()
    if value_type != "t":
        raise ValueError("Unexpected systemd timer property type")
    micros = int(value)
    return datetime.fromtimestamp(micros / 1_000_000, timezone.utc).isoformat() if 0 < micros < 2**63 else ""


def renewal_status():
    service = properties(RENEW, "ActiveState", "ExecMainStartTimestamp", "Result")
    manual = properties(MANUAL, "ActiveState")
    return {
        "available": True,
        "active": REQUEST.exists() or service["ActiveState"] in BUSY_STATES or manual["ActiveState"] in BUSY_STATES,
        "next_check": next_check(),
        "last_check": timestamp(service["ExecMainStartTimestamp"]),
        "result": service["Result"],
    }


class AgentHandler(BaseHTTPRequestHandler):
    def setup(self):
        self.request.settimeout(5)
        super().setup()

    def log_message(self, *_):
        pass

    def reply(self, status, body):
        payload = json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def authorized(self):
        if self.path != ROUTE:
            self.reply(404, {})
            return False
        value = self.headers.get("Authorization", "").encode("utf-8")
        if not hmac.compare_digest(value, AUTHORIZATION):
            self.reply(401, {})
            return False
        return True

    def do_GET(self):
        if not self.authorized():
            return
        try:
            status = renewal_status()
        except (OSError, KeyError, ValueError, subprocess.SubprocessError) as error:
            print(f"Unable to read renewal state: {error}", file=sys.stderr, flush=True)
            self.reply(503, {})
            return
        self.reply(200, status)

    def do_POST(self):
        global last_request
        if not self.authorized():
            return
        if self.headers.get("Content-Length", "0") != "0" or self.headers.get("Transfer-Encoding"):
            self.reply(400, {})
            return
        try:
            if renewal_status()["active"]:
                self.reply(409, {})
                return
            if time.monotonic() - last_request < 60:
                self.reply(429, {})
                return
            try:
                REQUEST.touch(mode=0o600, exist_ok=False)
            except FileExistsError:
                self.reply(409, {})
                return
            last_request = time.monotonic()
        except (OSError, KeyError, ValueError, subprocess.SubprocessError) as error:
            print(f"Unable to queue renewal: {error}", file=sys.stderr, flush=True)
            self.reply(503, {})
            return
        self.reply(202, {"accepted": True})


if __name__ == "__main__":
    key = (Path(os.environ["CREDENTIALS_DIRECTORY"]) / "renew.key").read_bytes().strip()
    if len(key) != 64 or any(c not in b"0123456789abcdef" for c in key):
        raise SystemExit("Expected a dedicated 256-bit renewal key")
    AUTHORIZATION = b"Bearer " + key
    REQUEST = Path(os.environ["STATE_DIRECTORY"]) / "request"
    last_request = float("-inf")
    HTTPServer(("127.0.0.1", 18766), AgentHandler).serve_forever()
