#!/usr/bin/env python3
"""Build and sign a StudyHub server and admin console release."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parent.parent
SERVER = ROOT / "server"
DOMAIN = b"studyhub-server-release-v1\x00"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("version")
    parser.add_argument("--key", type=Path, required=True, help="Ed25519 private PEM signing key")
    parser.add_argument("--output-dir", type=Path, default=ROOT / "dist")
    parser.add_argument("--arch", default="amd64", choices=["amd64", "arm64"])
    args = parser.parse_args()
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]{0,63}", args.version) or args.version == "image":
        parser.error("invalid release version")
    if not args.key.is_file():
        parser.error("private signing key does not exist")

    args.output_dir.mkdir(parents=True, exist_ok=True)
    archive = args.output_dir / f"studyhub-{args.version}-{args.arch}.tar.gz"
    signature = archive.with_suffix(archive.suffix + ".sig")
    if archive.exists() or signature.exists():
        parser.error("output exists; choose a new release version")

    with tempfile.TemporaryDirectory(prefix="studyhub-release-", dir=args.output_dir) as folder:
        temporary = Path(folder)
        binary = temporary / "studyhub"
        environment = {**os.environ, "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": args.arch}
        subprocess.run(["go", "build", "-trimpath", "-ldflags=-s -w", "-o", str(binary.resolve()), "./cmd/studyhub"], cwd=SERVER, env=environment, check=True)
        manifest = json.dumps({"version": args.version, "target": f"linux/{args.arch}"}).encode()
        bundle = temporary / "bundle.tar.gz"
        with tarfile.open(bundle, "w:gz") as release:
            header = tarfile.TarInfo("manifest.json")
            header.size = len(manifest)
            release.addfile(header, io.BytesIO(manifest))
            release.add(binary, arcname="studyhub", recursive=False)
            for source in sorted((SERVER / "web").rglob("*")):
                if source.is_symlink():
                    raise ValueError(f"symbolic links cannot be released: {source}")
                if source.is_file() and not any(part.startswith(".") for part in source.relative_to(SERVER).parts):
                    release.add(source, arcname=source.relative_to(SERVER).as_posix(), recursive=False)
        if bundle.stat().st_size > 64 << 20:
            raise ValueError("release package exceeds 64 MiB")
        with bundle.open("rb") as stream:
            message = DOMAIN + hashlib.file_digest(stream, "sha256").digest()
        digest = temporary / "message"
        digest.write_bytes(message)
        signed = subprocess.check_output(["openssl", "pkeyutl", "-sign", "-rawin", "-inkey", str(args.key), "-in", str(digest)])
        if len(signed) != 64:
            raise ValueError("the signing key must be Ed25519")
        signed_file = temporary / "bundle.sig"
        signed_file.write_bytes(signed)
        os.link(bundle, archive)
        try:
            os.link(signed_file, signature)
        except OSError:
            archive.unlink()
            raise
    print(archive)
    print(signature)


if __name__ == "__main__":
    main()
