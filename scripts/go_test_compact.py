#!/usr/bin/env python3
"""Compact wrapper around `go test -json` that minimizes token output.

Prints a one-line summary on success, or only failing test names and up to
20 lines of failure output per failing test on error.
"""
from __future__ import annotations

import collections
import json
import subprocess
import sys


def main() -> int:
    cmd = ["go", "test", "-json", *sys.argv[1:]]
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    assert proc.stdout is not None and proc.stderr is not None

    test_out: dict[tuple[str, str], list[str]] = collections.defaultdict(list)
    failed_tests: list[tuple[str, str]] = []
    failed_pkgs: list[str] = []
    passed_pkgs = 0
    raw_errors: list[str] = []

    for line in proc.stdout:
        line = line.strip()
        if not line:
            continue
        try:
            ev = json.loads(line)
        except json.JSONDecodeError:
            raw_errors.append(line)
            continue
        action = ev.get("Action", "")
        pkg = ev.get("Package", "")
        test = ev.get("Test", "")
        out = ev.get("Output", "")
        if action == "output" and out:
            if test:
                test_out[(pkg, test)].append(out.rstrip("\n"))
            elif "FAIL" in out or "error" in out.lower() or "build failed" in out.lower():
                raw_errors.append(out.rstrip("\n"))
        elif action == "fail":
            if test:
                failed_tests.append((pkg, test))
            else:
                failed_pkgs.append(pkg)
        elif action == "pass" and not test:
            passed_pkgs += 1

    stderr_text = proc.stderr.read().strip()
    rc = proc.wait()

    if rc == 0:
        print(f"go test OK ({passed_pkgs} package(s) passed)")
        return 0

    print(f"go test FAILED (passed={passed_pkgs}, failed_pkgs={len(failed_pkgs)}, failed_tests={len(failed_tests)})", file=sys.stderr)
    for pkg, test in failed_tests[:15]:
        print(f"\n--- FAIL {pkg} :: {test}", file=sys.stderr)
        lines = test_out[(pkg, test)]
        for l in lines[:20]:
            print("  " + l, file=sys.stderr)
        if len(lines) > 20:
            print(f"  ... ({len(lines) - 20} more lines truncated)", file=sys.stderr)
    if not failed_tests:
        for l in raw_errors[:30]:
            print("  " + l, file=sys.stderr)
    if stderr_text:
        for l in stderr_text.splitlines()[:25]:
            print("  " + l, file=sys.stderr)
    return rc


if __name__ == "__main__":
    raise SystemExit(main())
