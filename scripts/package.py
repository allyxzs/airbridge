#!/usr/bin/env python3
"""Create AirBridge-v10.0.0.zip (project files at archive root, hidden files
included) using only the Python standard library."""
from pathlib import Path
import zipfile

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT.parent / "AirBridge-v10.0.0.zip"
EXCLUDED_DIRS = {".git", "node_modules", "dist", "data", "test-results", "playwright-report", "__pycache__"}
EXCLUDED_FILES = {".env", ".DS_Store", "coverage.txt", "node.key"}

def keep(path: Path) -> bool:
    if path.is_dir():
        return False
    if path.name in EXCLUDED_FILES or path.suffix in {".db", ".db-shm", ".db-wal"}:
        return False
    if path.name.startswith(".env.") and path.name != ".env.example":
        return False
    return not any(part in EXCLUDED_DIRS for part in path.parts)

with zipfile.ZipFile(OUT, "w", zipfile.ZIP_DEFLATED) as archive:
    for path in sorted(ROOT.rglob("*")):
        if keep(path):
            archive.write(path, path.relative_to(ROOT))
print(f"created {OUT}")
