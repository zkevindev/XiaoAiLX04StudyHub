#!/usr/bin/env python3
"""Build and publish an Android APK through the StudyHub atomic OTA release API."""
import argparse
import hashlib
import json
import os
import re
import shlex
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
MANIFEST = ROOT / "android" / "app" / "src" / "main" / "AndroidManifest.xml"
APK = ROOT / "dist" / "lx04-study-launcher.apk"

sys.path.insert(0, str(ROOT / "scripts"))
import deploy_server as ds


def read_manifest_version():
    txt = MANIFEST.read_text(encoding="utf-8")
    mc = re.search(r'android:versionCode="(\d+)"', txt)
    mn = re.search(r'android:versionName="([^"]+)"', txt)
    return (int(mc.group(1)) if mc else 1), (mn.group(1) if mn else "1.0.0")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--skip-build", action="store_true")
    ap.add_argument("--notes", default="无线 OTA 更新")
    ap.add_argument("--channel", choices=["stable", "test"], default="stable")
    args = ap.parse_args()

    if not args.skip_build:
        if not os.environ.get("STUDYHUB_APK_KEYSTORE"):
            ap.error("configure a release keystore, or use --skip-build with an already signed APK")
        subprocess.run([str(ROOT / "android" / "build.sh")], check=True)

    ver_code, ver_name = read_manifest_version()
    sha = hashlib.sha256(APK.read_bytes()).hexdigest()
    size = APK.stat().st_size
    target = ds.load_server_cfg()
    upload_path = f"/opt/lx04-studyhub/data/ota/publish-{ver_code}.upload"
    cookie_path = f"/opt/lx04-studyhub/data/ota/.publish-cookie-{ver_code}"
    print(f"[1/3] Uploading {APK.name} v{ver_name} (code={ver_code}, {size/1024/1024:.1f} MB) to {target}...")
    ds.ssh_run(target, "mkdir -p /opt/lx04-studyhub/data/ota")
    ds.scp_put(target, APK, upload_path)

    print(f"[2/3] Publishing through the atomic {args.channel} release API...")
    login = 'python3 -c \'import json,os;print(json.dumps({"password":os.environ.get("ADMIN_PASSWORD", "")}))\''
    cmd = f"""
set -e
umask 077
trap 'rm -f {upload_path} {cookie_path}' EXIT
set -a
. /opt/lx04-studyhub/studyhub.env
set +a
if [ -z "$ADMIN_PASSWORD" ]; then
  echo 'Set ADMIN_PASSWORD in the private server environment for scripted OTA, or publish in the parent console.' >&2
  exit 1
fi
port="${{LISTEN_ADDR##*:}}"
{login} | curl -fsS -c {cookie_path} -H 'Content-Type: application/json' --data-binary @- "http://127.0.0.1:$port/api/v1/admin/auth/login"
curl -fsS -b {cookie_path} \
  -F {shlex.quote('file=@' + upload_path + ';type=application/vnd.android.package-archive')} \
  -F {shlex.quote('version_code=' + str(ver_code))} \
  -F {shlex.quote('version_name=' + ver_name)} \
  -F {shlex.quote('notes=' + args.notes)} \
  -F {shlex.quote('channel=' + args.channel)} \
  "http://127.0.0.1:$port/api/v1/admin/ota/upload"
curl -fsS "http://127.0.0.1:$port/healthz"
"""
    ds.ssh_run(target, cmd, timeout=180)

    print("[3/3] Verifying archived APK, metadata and channel pointer...")
    verify_cmd = f"""python3 -c 'import hashlib,json,os; p=\"/opt/lx04-studyhub/data/ota/releases/{ver_code}.apk\"; m=json.load(open(\"/opt/lx04-studyhub/data/ota/releases/{ver_code}.json\")); c=json.load(open(\"/opt/lx04-studyhub/data/ota/channels.json\")); print(json.dumps({{\"sha\":hashlib.sha256(open(p,\"rb\").read()).hexdigest(),\"size\":os.path.getsize(p),\"meta_sha\":m[\"sha256\"],\"meta_size\":m[\"size_bytes\"],\"code\":m[\"version_code\"],\"name\":m[\"version_name\"],\"channel_code\":c[\"{args.channel}\"]}}))'"""
    remote = json.loads(ds.ssh_run(target, verify_cmd, timeout=120))
    expected = {"sha": sha, "size": size, "meta_sha": sha, "meta_size": size, "code": ver_code, "name": ver_name, "channel_code": ver_code}
    if remote != expected:
        raise RuntimeError(f"Remote OTA verification failed: {remote!r} != {expected!r}")
    print(f"OTA v{ver_name} (build {ver_code}) published to {args.channel}; SHA256={sha[:16]}...")


if __name__ == "__main__":
    main()
