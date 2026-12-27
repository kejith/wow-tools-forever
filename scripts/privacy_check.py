#!/usr/bin/env python3
"""Public-repo privacy scanner for git staged changes or tracked files.

Detects accidentally committed WoW account IDs, OS user home paths, Discord
webhooks, and any extra local private tokens parsed from a gitignored
CLAUDE.local.md file (if present).
"""
from __future__ import annotations

import argparse
import pathlib
import re
import subprocess
import sys

GENERIC_PATTERNS: list[tuple[str, re.Pattern[str]]] = [
    ("WoW account ID", re.compile(r"\b\d{6,}#\d+\b")),
    ("Windows user path", re.compile(r"(?:[A-Za-z]:\\|/mnt/[a-z]/)Users[\\/](?!<|YourName|example|runneradmin|Default|Public)[A-Za-z0-9._-]+", re.I)),
    ("Linux home path", re.compile(r"/home/(?!<|user|runner|example)[a-z_][a-z0-9_-]{1,31}/")),
    ("WSL UNC path", re.compile(r"\\\\wsl\.localhost\\[^\s\"'`]+", re.I)),
    ("Discord webhook URL", re.compile(r"https://(?:canary\.|ptb\.)?discord(?:app)?\.com/api/webhooks/\d+/[A-Za-z0-9_-]+")),
    ("Private key header", re.compile(r"-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----")),
]

# Files that legitimately contain the regex definitions themselves.
SELF_SKIP = {"scripts/privacy_check.py"}


def load_local_tokens(repo_root: pathlib.Path) -> list[tuple[str, re.Pattern[str]]]:
    """Extract extra private literals from gitignored CLAUDE.local.md if present."""
    candidates = [repo_root / "CLAUDE.local.md", repo_root.parent / "wow" / "CLAUDE.local.md"]
    patterns: list[tuple[str, re.Pattern[str]]] = []
    seen: set[str] = set()
    for p in candidates:
        if not p.is_file():
            continue
        text = p.read_text(encoding="utf-8", errors="ignore")
        # Extract backticked Windows username (e.g. C:\Users\<name>) or account ID
        for m in re.finditer(r"Account[\\/](\d{5,}#\d+)", text):
            tok = m.group(1)
            if tok not in seen:
                seen.add(tok)
                patterns.append(("Local account ID", re.compile(re.escape(tok))))
        for m in re.finditer(r"C:\\Users\\([A-Za-z0-9._-]+)", text):
            tok = m.group(1)
            if tok not in seen and len(tok) >= 3:
                seen.add(tok)
                patterns.append(("Local Windows username", re.compile(r"\b" + re.escape(tok) + r"\b")))
    return patterns


def git_lines(repo_root: pathlib.Path, args: list[str]) -> list[str]:
    res = subprocess.run(
        ["git", "-C", str(repo_root), *args],
        capture_output=True,
        text=True,
        check=False,
    )
    if res.returncode != 0:
        return []
    return [line for line in res.stdout.splitlines() if line]


def scan_text(rel_path: str, content: str, patterns: list[tuple[str, re.Pattern[str]]]) -> list[str]:
    if rel_path in SELF_SKIP:
        return []
    findings: list[str] = []
    for lineno, line in enumerate(content.splitlines(), 1):
        for label, rx in patterns:
            if rx.search(line):
                findings.append(f"{rel_path}:{lineno}: [{label}]")
    return findings


def main() -> int:
    ap = argparse.ArgumentParser(description="Scan repository for private paths, account IDs, or secrets.")
    ap.add_argument("--repo", default=".", help="Repository root (default: current directory)")
    ap.add_argument("--staged", action="store_true", help="Scan only git staged additions")
    ap.add_argument("--all", action="store_true", help="Scan all git-tracked files")
    args = ap.parse_args()

    repo_root = pathlib.Path(args.repo).resolve()
    patterns = GENERIC_PATTERNS + load_local_tokens(repo_root)
    findings: list[str] = []
    listed = (["diff", "--cached", "--name-only", "--diff-filter=ACMR"] if args.staged
              else ["ls-files", "--cached", "--others", "--exclude-standard"])
    # An encrypted bundle of logins can be attacked offline once it is public, so none belongs in the repository.
    findings += [f"{rel}: [Encrypted bundle]" for rel in git_lines(repo_root, listed) if rel.endswith(".age")]

    if args.staged:
        files = git_lines(repo_root, listed)
        for rel in files:
            if rel in SELF_SKIP:
                continue
            blob = subprocess.run(
                ["git", "-C", str(repo_root), "show", f":{rel}"],
                capture_output=True,
                check=False,
            )
            if blob.returncode != 0 or b"\x00" in blob.stdout[:4096]:
                continue
            findings.extend(scan_text(rel, blob.stdout.decode("utf-8", errors="ignore"), patterns))
    else:
        files = git_lines(repo_root, listed)
        for rel in files:
            if rel in SELF_SKIP:
                continue
            fp = repo_root / rel
            if not fp.is_file():
                continue
            raw = fp.read_bytes()
            if b"\x00" in raw[:4096]:
                continue
            findings.extend(scan_text(rel, raw.decode("utf-8", errors="ignore"), patterns))

    if findings:
        print(f"Privacy check FAILED in {repo_root.name} ({len(findings)} match(es)):", file=sys.stderr)
        for item in findings[:40]:
            print(f"  {item}", file=sys.stderr)
        if len(findings) > 40:
            print(f"  ... and {len(findings) - 40} more", file=sys.stderr)
        return 1

    scope = "staged files" if args.staged else "tracked files"
    print(f"Privacy check OK ({repo_root.name}, {scope})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
