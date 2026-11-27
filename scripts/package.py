#!/usr/bin/env python3
"""Create AirBridge-v2.0.0.zip using only Python's standard library."""
from pathlib import Path
import zipfile

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT.parent / "AirBridge-v2.0.0.zip"
EXCLUDED = {".git", "node_modules", "dist", "data", "AirBridge-v2.0.0.zip"}

with zipfile.ZipFile(OUT, "w", zipfile.ZIP_DEFLATED) as archive:
    for path in ROOT.rglob("*"):
        if not path.is_file() or any(part in EXCLUDED for part in path.parts):
            continue
        archive.write(path, Path(ROOT.name) / path.relative_to(ROOT))
print(f"created {OUT}")
