#!/usr/bin/env python3
"""Package the AirBridge repository into airbridge.zip."""
import zipfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
OUT = HERE / "airbridge.zip"

FILES = [
    "index.html",
    "styles.css",
    "app.js",
    "README.md",
    "LICENSE",
    ".gitignore",
    "package.json",
    "assets/airbridge-mark.svg",
    "assets/dashboard-preview.svg",
    "assets/network-flow.svg",
    "assets/network-demo.svg",
]

with zipfile.ZipFile(OUT, "w", zipfile.ZIP_DEFLATED) as zf:
    for name in FILES:
        path = HERE / name
        if not path.is_file():
            raise SystemExit(f"missing file: {name}")
        zf.write(path, arcname=f"airbridge/{name}")

print(f"created {OUT} with {len(FILES)} files")
