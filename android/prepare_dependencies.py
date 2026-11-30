#!/usr/bin/env python3
"""Verify and stage the Android runtime and wake-word assets."""
import hashlib
import os
import shutil
import subprocess
import sys
import tarfile
import tempfile
import zipfile
from pathlib import Path

ANDROID = Path(__file__).resolve().parent
SHERPA_RELEASES = "https://github.com/k2-fsa/sherpa-onnx/releases/download"
MODEL = "sherpa-onnx-kws-zipformer-wenetspeech-3.3M-2024-01-01"
ARTIFACTS = (
    (
        "sherpa-onnx-2.0.3.aar",
        f"{SHERPA_RELEASES}/v2.0.3/sherpa-onnx-2.0.3.aar",
        "4c766e2e74c9d33d595338c21fe3b305c73ba45d47e96a235675c33142a2ec50",
    ),
    (
        "kotlin-stdlib-2.0.21.jar",
        "https://repo.maven.apache.org/maven2/org/jetbrains/kotlin/kotlin-stdlib/2.0.21/kotlin-stdlib-2.0.21.jar",
        "f31cc53f105a7e48c093683bbd5437561d1233920513774b470805641bedbc09",
    ),
    (
        f"{MODEL}.tar.bz2",
        f"{SHERPA_RELEASES}/kws-models/{MODEL}.tar.bz2",
        "b2f7c89690dc8ce4c6ed6afeab7cd800c36ad1421fb6b6302b4a4b194cf7f35f",
    ),
)


def has_digest(path, expected):
    if not path.is_file():
        return False
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest() == expected


def get_artifact(cache, name, url, digest):
    path = cache / name
    if has_digest(path, digest):
        return path
    if path.exists():
        raise ValueError(f"SHA-256 mismatch for {path}. Remove it or supply a clean cache.")
    with tempfile.TemporaryDirectory(prefix="download-", dir=cache) as folder:
        download = Path(folder) / name
        print(f"Downloading {name}", flush=True)
        subprocess.run([
            "curl", "--fail", "--show-error", "--silent", "--location", "--retry", "2",
            "--connect-timeout", "15", "--max-time", "240", "--output", str(download), url,
        ], check=True)
        if not has_digest(download, digest):
            raise ValueError(f"SHA-256 mismatch for {name} from {url}")
        download.replace(path)
    return path


def main():
    build = Path(sys.argv[1])
    cache = Path(os.environ.get("STUDYHUB_ANDROID_CACHE", ANDROID / "third_party" / "downloads"))
    cache.mkdir(parents=True, exist_ok=True)
    aar, kotlin, model = (get_artifact(cache, *artifact) for artifact in ARTIFACTS)
    runtime = build / "runtime"
    native = build / "stage" / "lib" / "armeabi-v7a"
    kws = build / "assets" / "kws"
    for folder in (runtime, native, kws):
        folder.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(kotlin, runtime / "kotlin-stdlib.jar")
    with zipfile.ZipFile(aar) as archive:
        for info in archive.infolist():
            if info.filename == "classes.jar":
                output = runtime / "sherpa-onnx.jar"
            elif info.filename.startswith("jni/armeabi-v7a/") and info.filename.endswith(".so"):
                output = native / Path(info.filename).name
            else:
                continue
            with archive.open(info) as source, output.open("wb") as target:
                shutil.copyfileobj(source, target)

    members = {"tokens.txt": "tokens.txt"}
    for component in ("encoder", "decoder", "joiner"):
        members[f"{component}-epoch-99-avg-1-chunk-16-left-64.int8.onnx"] = f"{component}.int8.onnx"
    with tarfile.open(model, "r:bz2") as archive:
        for source_name, destination_name in members.items():
            with archive.extractfile(f"{MODEL}/{source_name}") as source, (kws / destination_name).open("wb") as target:
                shutil.copyfileobj(source, target)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError, KeyError) as error:
        sys.exit(f"Android dependencies: {error}")
