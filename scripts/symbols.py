#!/usr/bin/env python3
"""Compact symbol outliner for Go, Lua, JavaScript, and Python files.

Use before reading large source files so agents jump straight to the needed
line range instead of loading 1,000+ lines into context.
"""
from __future__ import annotations

import argparse
import pathlib
import re
import sys

PATTERNS: dict[str, list[tuple[str, re.Pattern[str]]]] = {
    ".go": [
        ("type", re.compile(r"^type\s+([A-Za-z0-9_]+)\s+(struct|interface|\S+)")),
        ("func", re.compile(r"^func\s+(\([^)]+\)\s+)?([A-Za-z0-9_]+\([^)]*\)(?:\s+[^{]+)?)")),
    ],
    ".lua": [
        ("func", re.compile(r"^\s*(local\s+)?function\s+([A-Za-z0-9_.:]+\s*\([^)]*\))")),
        ("assign-fn", re.compile(r"^\s*(?:local\s+)?([A-Za-z0-9_.]+\s*=\s*function\s*\([^)]*\))")),
    ],
    ".js": [
        ("func", re.compile(r"^\s*(?:export\s+)?(?:async\s+)?function\s+([A-Za-z0-9_$]+\s*\([^)]*\))")),
        ("class", re.compile(r"^\s*(?:export\s+)?class\s+([A-Za-z0-9_$]+)")),
        ("const-fn", re.compile(r"^\s*(?:export\s+)?const\s+([A-Za-z0-9_$]+)\s*=\s*(?:async\s*)?\([^)]*\)\s*=>")),
    ],
    ".py": [
        ("class", re.compile(r"^class\s+([A-Za-z0-9_]+(?:\([^)]*\))?)")),
        ("def", re.compile(r"^\s{0,4}(?:async\s+)?def\s+([A-Za-z0-9_]+\([^)]*\))")),
    ],
}

SKIP_DIRS = {".git", "node_modules", "__pycache__", "cache", "captures", "dist", "build"}


def outline_file(path: pathlib.Path, filter_rx: re.Pattern[str] | None) -> list[str]:
    rules = PATTERNS.get(path.suffix.lower())
    if not rules:
        return []
    out: list[str] = []
    lines = path.read_text(encoding="utf-8", errors="ignore").splitlines()
    for lineno, line in enumerate(lines, 1):
        for kind, rx in rules:
            m = rx.match(line)
            if not m:
                continue
            sig = " ".join(part.strip() for part in m.groups() if part).strip()
            if filter_rx and not filter_rx.search(sig):
                break
            out.append(f"{path}:{lineno}: {kind} {sig}")
            break
    return out


def iter_files(target: pathlib.Path) -> list[pathlib.Path]:
    if target.is_file():
        return [target]
    files: list[pathlib.Path] = []
    for p in sorted(target.rglob("*")):
        if any(part in SKIP_DIRS for part in p.parts):
            continue
        if p.is_file() and p.suffix.lower() in PATTERNS:
            files.append(p)
    return files


def main() -> int:
    ap = argparse.ArgumentParser(description="Print compact symbol outline (file:line: signature).")
    ap.add_argument("paths", nargs="+", help="File(s) or directory(ies) to outline")
    ap.add_argument("-g", "--grep", default="", help="Optional regex filter on symbol signature")
    args = ap.parse_args()

    filter_rx = re.compile(args.grep, re.I) if args.grep else None
    total = 0
    for raw in args.paths:
        target = pathlib.Path(raw)
        if not target.exists():
            print(f"not found: {raw}", file=sys.stderr)
            return 2
        for fp in iter_files(target):
            for entry in outline_file(fp, filter_rx):
                print(entry)
                total += 1
    if total == 0:
        print("(no matching symbols)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
