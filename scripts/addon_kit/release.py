#!/usr/bin/env python3
"""Releases an addon from its main branch: checks, version, notes, commit and, only with --publish, the push.

    just release minor                   checks everything, raises the version and commits; nothing leaves this machine
    just release 1.8.0 -m "New sounds"   a given version; the commit is called "Release v1.8.0: New sounds"
    just release minor --dry-run         runs the checks and shows the change without making it
    just release minor --publish         also pushes, waits for the release run and says what to do on CurseForge
    just release --publish               pushes the release that was committed before

A push to main with a new version publishes it: CI tags it and uploads it to GitHub and CurseForge. The notes come from
CHANGELOG.md: from the section of the new version, or from "Unreleased", which then becomes that section.
"""
import argparse
import datetime
import difflib
import json
import os
import pathlib
import re
import subprocess
import sys
import time

from runner import run_all

SCRIPTS = pathlib.Path(__file__).resolve().parents[1]
UP_TO_DATE = "all pictures are up to date"  # what store/gallery.py says when no picture would change
NOREPLY = re.compile(r".+@users\.noreply\.github\.com|noreply@github\.com")
VERSION = re.compile(r"^(## Version:[ \t]*)(\S+)", re.M)
SECTION = re.compile(r"^## +\[?v?([^\]\s]+)\]?[^\n]*\n(.*?)(?=^## |\Z)", re.M | re.S)
START, WAIT = 3 * 60, 30 * 60  # seconds until CI must have started and be done; it gives up itself after 20 minutes
PAUSE = float(os.environ.get("RELEASE_POLL_SECONDS", 10))

# An identity from the environment would win over the one of the repository.
ENV = {k: v for k, v in os.environ.items() if not re.match(r"GIT_(AUTHOR|COMMITTER)_", k)}


class Refused(Exception):
    pass


def git(*args, ok_to_fail=False):
    result = subprocess.run(["git", *args], capture_output=True, text=True, encoding="utf-8", env=ENV)
    if result.returncode and not ok_to_fail:
        raise Refused(f"git {' '.join(args)}: {result.stderr.strip() or result.stdout.strip()}")
    return None if result.returncode else result.stdout.rstrip()


def read(path):
    with open(path, encoding="utf-8", newline="") as f:  # line ends stay as they are
        return f.read()


def write(path, text):
    with open(path, "w", encoding="utf-8", newline="") as f:
        f.write(text)


def version_in(text):
    match = VERSION.search(text)
    if not match:
        raise Refused("the .toc has no ## Version:")
    return match.group(2)


def key(version):
    if not re.fullmatch(r"\d+\.\d+\.\d+", version):
        raise Refused(f"{version} is not a version of the form 1.2.3")
    return tuple(int(part) for part in version.split("."))


def raised(version, how):
    major, minor, patch = key(version)
    if how == "patch":
        return f"{major}.{minor}.{patch + 1}"
    if how == "minor":
        return f"{major}.{minor + 1}.0"
    if key(how) <= key(version):
        raise Refused(f"{how} is not above the current version {version}")
    return how


def sections(changelog):
    """The notes by version, "unreleased" among them. Headings and link targets alone are no notes."""
    found = {}
    for match in SECTION.finditer(changelog):
        lines = [line.strip() for line in match.group(2).splitlines()]
        filled = any(line and not re.match(r"#|\[[^\]]+\]:\s|<!--", line) for line in lines)
        found[match.group(1).lower()] = match.group(2).strip() if filled else ""
    return found


def with_notes(changelog, version, today):
    """The changelog with a filled section for the version, and the notes in it."""
    notes = sections(changelog)
    if notes.get(version):
        if notes.get("unreleased"):
            raise Refused(f'CHANGELOG.md has notes for {version} and under "Unreleased": put them into one section')
        return changelog, notes[version]
    if not notes.get("unreleased"):
        raise Refused(f'CHANGELOG.md has no notes for {version}: write them under "## [Unreleased]"')
    if version in notes:
        raise Refused(f'CHANGELOG.md has an empty section for {version}: remove it, "Unreleased" becomes that section')
    end = "\r\n" if "\r\n" in changelog else "\n"
    heading = f"## [Unreleased]{end}{end}## [{version}] - {today}{end}"
    return re.sub(r"^## +\[?unreleased\]?[^\n]*\n", lambda _: heading, changelog, count=1, flags=re.M | re.I), notes["unreleased"]


def check_identities(commits):
    """Author and committer of every commit that would become public."""
    for line in (git("log", "--format=%h%x09%ae%x09%ce", commits) or "").splitlines():
        commit, *mails = line.split("\t")
        for mail in mails:
            if not NOREPLY.fullmatch(mail):
                raise Refused(f"commit {commit} carries another address than the noreply one of GitHub: rewrite it before it is pushed")


def check_own_identity():
    for role in ("AUTHOR", "COMMITTER"):
        mail = re.search(r"<(.*?)>", git("var", f"GIT_{role}_IDENT")).group(1)
        if not NOREPLY.fullmatch(mail):
            raise Refused("this repository does not commit with the noreply address of GitHub: set user.email")


class Release:
    def __init__(self, args):
        self.args = args
        os.chdir(git("rev-parse", "--show-toplevel"))
        tocs = sorted(pathlib.Path().glob("*.toc"))
        if len(tocs) != 1:
            raise Refused(f"expected one .toc in the repository root, found {len(tocs)}")
        self.toc, self.changelog = tocs[0], pathlib.Path("CHANGELOG.md")

    def look(self):
        """Refuses everything that must not be released from; changes nothing, not even the refs of origin."""
        if pathlib.Path("scripts/release_train.py").is_file():
            raise Refused("this addon is released through its stack on the branch beta: see `just stack`")
        branch = git("symbolic-ref", "--short", "-q", "HEAD", ok_to_fail=True)
        if branch != "main":
            raise Refused(f"releases leave from main, this is {branch or 'no branch'}")
        if dirty := git("status", "--porcelain"):
            raise Refused(f"there are changes that are not committed:\n{dirty}")
        if not self.changelog.is_file():
            raise Refused("CHANGELOG.md is missing")
        refs = dict(reversed(line.split("\t")) for line in git("ls-remote", "origin").splitlines())
        self.remote, self.tags = refs.get("refs/heads/main"), refs
        if not self.remote:
            raise Refused("origin has no main")
        if git("merge-base", "--is-ancestor", self.remote, "HEAD", ok_to_fail=True) is None:
            raise Refused("main is behind GitHub: git pull --rebase")
        check_own_identity()
        check_identities(f"{self.remote}..HEAD")
        self.current = version_in(read(self.toc))
        self.pending = not self.tagged(self.current) and version_in(git("show", f"{self.remote}:{self.toc}")) != self.current

    def tagged(self, version):
        return f"refs/tags/v{version}" in self.tags

    def plan(self):
        """The new version, the notes and the new texts of the files; no texts if the release is committed already."""
        how = self.args.version
        if how is None or (self.pending and how == self.current):
            if not self.pending:
                raise Refused(f"{self.current} is on GitHub already: say patch, minor or a version")
            notes = sections(read(self.changelog)).get(self.current)
            if not notes:
                raise Refused(f"CHANGELOG.md has no notes for {self.current}")
            return self.current, notes, {}
        if self.pending:
            raise Refused(f"{self.current} is committed but not published yet: `just release --publish` pushes it")
        version = raised(self.current, how)
        if self.tagged(version):
            raise Refused(f"{version} is already tagged on GitHub")
        changelog, notes = with_notes(read(self.changelog), version, datetime.date.today().isoformat())
        toc = VERSION.sub(lambda m: m.group(1) + version, read(self.toc), count=1)
        return version, notes, {self.toc: toc, self.changelog: changelog}

    def check(self):
        here = pathlib.Path.cwd()
        privacy = [sys.executable, SCRIPTS / "privacy_check.py", "--repo", here, "--all"]
        jobs = [("just check", ["just", "check"], here, None), ("privacy", privacy, here, None)]
        if pathlib.Path("scripts/store_images.py").is_file():
            pictures = ["uv", "run", "scripts/store_images.py", "--check"]
            jobs.append(("pictures", pictures, here, lambda output: output.splitlines()[-1:] == [UP_TO_DATE]))
        print("checks:")
        if failed := run_all(jobs):
            hint = "\nPictures: run `just store`, look at each renewed one and commit them." if "pictures" in failed else ""
            raise Refused(f"failed: {', '.join(failed)}{hint}")

    def commit(self, version, files):
        subject = f"Release v{version}"
        message = f"{subject}: {self.args.message}" if self.args.message else subject
        git("commit", "-m", message, "--", *map(str, files))
        check_identities(f"{self.remote}..HEAD")
        print(git("log", "-1", "--format=committed %h  %s%n  author    %an <%ae>%n  committer %cn <%ce>"))

    def run(self):
        self.look()
        version, notes, files = self.plan()
        print(f"{self.toc.stem}: {version if not files else f'{self.current} -> {version}'}")
        before = {path: read(path) for path in files}
        try:
            if not self.args.dry_run:
                for path, text in files.items():
                    write(path, text)
            self.check()
            for path, text in files.items():
                old, new = before[path].splitlines(), text.splitlines()
                print("\n" + "\n".join(difflib.unified_diff(old, new, f"a/{path}", f"b/{path}", lineterm="")))
            print(f"\nnotes of {version}:\n{notes}\n")
            if self.args.dry_run:
                print("dry run: nothing was changed. The checks ran with the old version.")
                return
            if files:
                self.commit(version, files)
        except BaseException:
            # Before the commit nothing may stay behind; after it the files are the committed ones.
            if files and not self.args.dry_run and version_in(git("show", f"HEAD:{self.toc}")) != version:
                git("reset", "-q", "--", *map(str, files))
                for path, text in before.items():
                    write(path, text)
            raise
        print("goes to GitHub:\n" + git("log", "--reverse", "--format=  %h %s", f"{self.remote}..HEAD"))
        if self.args.publish:
            self.publish(version)
        else:
            print("\nNot published. This publishes it:\n  git push origin main\nor, with the wait and the CurseForge report:\n  just release --publish")

    def publish(self, version):
        commit = git("rev-parse", "HEAD")
        git("push", "origin", f"{commit}:refs/heads/main")
        print(f"pushed, waiting for the release of v{version}", flush=True)
        # CI tags the version, starts the release run and fails with it: its result is the result of the release.
        started, run, trouble = time.monotonic(), None, ""
        ask = ["gh", "run", "list", "--workflow", "ci.yml", "--commit", commit, "--event", "push", "--limit", "1"]
        while True:
            asked = subprocess.run([*ask, "--json", "status,conclusion,url"], capture_output=True, text=True, env=ENV)
            if asked.returncode:  # a lost connection does not end the wait
                trouble = asked.stderr.strip()
            else:
                run, trouble = next(iter(json.loads(asked.stdout or "[]")), run), ""
            if run and run["status"] == "completed":
                break
            waited = time.monotonic() - started
            if waited > (WAIT if run else START):
                state = trouble or (f"still running: {run['url']}" if run else "CI did not start")
                raise Refused(f"v{version} is pushed, but there is no result after {waited / 60:.0f} minutes: {state}")
            time.sleep(PAUSE)
        if run["conclusion"] != "success":
            raise Refused(f"v{version} is pushed but its release ended with '{run['conclusion']}': {run['url']}")
        git("fetch", "-q", "--tags", "origin", "main")
        if git("rev-parse", "-q", "--verify", f"refs/tags/v{version}", ok_to_fail=True) is None:
            raise Refused(f"CI succeeded but there is no tag v{version}: {run['url']}")
        print(f"released v{version}: {run['url']}\n\nCurseForge page:", flush=True)
        status = subprocess.run(["just", "store-status"], env=ENV).returncode
        if status:
            raise Refused(f"v{version} is released, but `just store-status` failed")


def main():
    parser = argparse.ArgumentParser(prog="just release", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("version", nargs="?", help="patch, minor or a version such as 1.8.0")
    parser.add_argument("-m", "--message", help="what the release is about, for the title of the commit")
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--dry-run", action="store_true", help="change nothing")
    group.add_argument("--publish", action="store_true", help="push and wait for the release")
    args = parser.parse_args()
    try:
        Release(args).run()
    except Refused as reason:
        sys.exit(f"\nstopped: {reason}")


if __name__ == "__main__":
    main()
