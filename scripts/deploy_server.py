#!/usr/bin/env python3
"""
Deploy the Go linux/amd64 backend and static parent console to the server in deploy-server.json.
- Creates /opt/lx04-studyhub/{studyhub,web,data,studyhub.env}
- Creates a random DEVICE_TOKEN on first deploy and uses the one-time parent setup code
- Installs and enables systemd unit: lx04-studyhub.service
- Optional --migrate-db copies local server/data/studyhub.db when remote DB does not exist yet
"""
import argparse
import json
import os
import re
import secrets
import subprocess
import tarfile
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CFG_PATH = ROOT / "deploy-server.json"
BINARY_PATH = ROOT / "dist" / "studyhub-linux-amd64"
WEB_DIR = ROOT / "server" / "web"
LOCAL_DB_PATH = ROOT / "server" / "data" / "studyhub.db"
REMOTE_DIR = "/opt/lx04-studyhub"
SSH_OPTIONS = ["-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=15"]


def load_server_cfg():
    try:
        target = json.loads(CFG_PATH.read_text(encoding="utf-8"))["ssh_target"]
    except (OSError, ValueError, KeyError, TypeError) as error:
        raise SystemExit("Copy deploy-server.json.example to deploy-server.json and set ssh_target.") from error
    if not isinstance(target, str) or not re.fullmatch(r"[a-zA-Z0-9_][a-zA-Z0-9_.@-]*", target):
        raise SystemExit("ssh_target must be an SSH config alias or user@host.")
    return target


def ssh_run(target, command, timeout=60):
    return subprocess.run(
        ["ssh", *SSH_OPTIONS, target, "sh -s"], input=command, check=True,
        stdout=subprocess.PIPE, text=True, timeout=timeout,
    ).stdout.strip()


def scp_put(target, local_path, remote_path, timeout=120):
    subprocess.run(
        ["scp", *SSH_OPTIONS, str(local_path), f"{target}:{remote_path}"],
        check=True, timeout=timeout,
    )


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--migrate-db", action="store_true", help="Copy local studyhub.db if remote DB is missing")
    ap.add_argument("--skip-build", action="store_true", help="Skip go build")
    ap.add_argument("--port", type=int, default=8765, help="Listen port (default 8765)")
    args = ap.parse_args()
    if not 1 <= args.port <= 65535:
        ap.error("--port must be between 1 and 65535")
    target = load_server_cfg()

    if not args.skip_build:
        print("[1/5] Cross-compiling studyhub (linux/amd64)...")
        env = os.environ.copy()
        env.update({"CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": "amd64"})
        subprocess.run(
            ["go", "build", "-trimpath", "-ldflags=-s -w", "-o", str(BINARY_PATH), "./cmd/studyhub"],
            cwd=str(ROOT / "server"),
            env=env,
            check=True,
        )

    print(f"[2/5] Preparing remote directory {REMOTE_DIR} on {target}...")
    ssh_run(target, f"mkdir -p {REMOTE_DIR}/data/music {REMOTE_DIR}/data/tts_cache")

    print(f"[3/5] Uploading studyhub binary ({BINARY_PATH.stat().st_size // 1024} KB)...")
    scp_put(target, BINARY_PATH, f"{REMOTE_DIR}/studyhub.new")
    with tempfile.TemporaryDirectory() as temp:
        archive = Path(temp) / "web.tar.gz"
        with tarfile.open(archive, "w:gz") as bundle:
            bundle.add(WEB_DIR, arcname="web")
        scp_put(target, archive, f"{REMOTE_DIR}/web.tar.gz")

    if args.migrate_db and LOCAL_DB_PATH.exists():
        has_db = ssh_run(target, f"test -f {REMOTE_DIR}/data/studyhub.db && echo YES || echo NO")
        if "NO" in has_db:
            print("      Migrating local studyhub.db to remote server...")
            scp_put(target, LOCAL_DB_PATH, f"{REMOTE_DIR}/data/studyhub.db")
        else:
            print("      Remote studyhub.db already exists; skipping migration.")

    print("[4/5] Configuring studyhub.env & systemd service...")
    device_token = secrets.token_hex(32)

    setup_script = f"""
set -e
tar -xzf {REMOTE_DIR}/web.tar.gz -C {REMOTE_DIR}
rm {REMOTE_DIR}/web.tar.gz
chmod +x {REMOTE_DIR}/studyhub.new
mv -f {REMOTE_DIR}/studyhub.new {REMOTE_DIR}/studyhub

if [ ! -f {REMOTE_DIR}/studyhub.env ]; then
umask 077
cat > {REMOTE_DIR}/studyhub.env <<'ENVEOF'
TZ=Asia/Shanghai
LISTEN_ADDR=127.0.0.1:{args.port}
DATA_DIR={REMOTE_DIR}/data
MUSIC_DIR={REMOTE_DIR}/data/music
DEVICE_TOKEN={device_token}
ENVEOF
chmod 600 {REMOTE_DIR}/studyhub.env
fi

cat > /etc/systemd/system/lx04-studyhub.service <<'UNITEOF'
[Unit]
Description=LX04 StudyHub Backend Server
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory={REMOTE_DIR}
EnvironmentFile={REMOTE_DIR}/studyhub.env
ExecStart={REMOTE_DIR}/studyhub
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNITEOF

systemctl daemon-reload
systemctl enable lx04-studyhub.service
systemctl restart lx04-studyhub.service
sleep 1.5
systemctl is-active lx04-studyhub.service
curl -fsS http://127.0.0.1:{args.port}/healthz
curl -fsS -o /dev/null http://127.0.0.1:{args.port}/admin/
"""
    out = ssh_run(target, setup_script)
    print("[5/5] Service and HTTP health check passed.")
    print(f"Read the device token securely on the server in {REMOTE_DIR}/studyhub.env.")
    print(f"For a new instance, read the one-time parent setup code in {REMOTE_DIR}/data/admin-setup-code.")
    print(out)


if __name__ == "__main__":
    main()
