#!/usr/bin/env python3
"""Runs `just check` and the privacy check in every addon checked out next to this repository, side by side.

    python3 scripts/addon_kit/check_addons.py [ADDON ...]
"""
import pathlib
import subprocess
import sys

from runner import run_all

SCRIPTS = pathlib.Path(__file__).resolve().parents[1]
ADDONS = ("WoWToolsForever", "GoldPerHour", "Scoopify", "Ravenpost", "SetMarks")


def neighbours():
    """The folder with the checkouts: a worktree of this repository lies deeper than its main checkout."""
    ask = ["git", "-C", str(SCRIPTS), "rev-parse", "--path-format=absolute", "--git-common-dir"]
    return pathlib.Path(subprocess.run(ask, capture_output=True, text=True, check=True).stdout.strip()).parents[1]


def main():
    base, jobs = neighbours(), []
    for name in sys.argv[1:] or ADDONS:
        repo = base / name
        if not (repo / "justfile").is_file():
            print(f"  not checked out: {name}")
            continue
        jobs.append((name, ["just", "check"], repo, None))
        jobs.append((f"{name} privacy", [sys.executable, SCRIPTS / "privacy_check.py", "--repo", repo, "--all"], repo, None))
    if failed := run_all(jobs):
        sys.exit(f"\nfailed: {', '.join(failed)}")


if __name__ == "__main__":
    main()
