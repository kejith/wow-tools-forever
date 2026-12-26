#!/usr/bin/env python3
"""Runs release.py against throwaway repositories with a bare remote on this disk; just, uv and gh are stand-ins.

    python3 scripts/addon_kit/test_release.py
"""
import datetime
import os
import pathlib
import subprocess
import sys
import tempfile

SCRIPT = pathlib.Path(__file__).resolve().parent / "release.py"
MAIL = "1+test@users.noreply.github.com"
TODAY = datetime.date.today().isoformat()
NOTES = "# Changelog\n\n## [Unreleased]\n\n- Something new.\n\n## [1.0.0] - 2026-01-01\n\n- First.\n"
EMPTY = NOTES.replace("- Something new.\n\n", "")

# Each stand-in writes its call into a log; a file next to it makes it fail.
JUST = """#!/bin/sh
echo "just $*" >> "$STUBS/log"
[ "$1" = store-status ] && echo "since v1.0.0: nothing"
if [ -f "$STUBS/fail-$1" ]; then echo "a test broke"; exit 1; fi
exit 0
"""
UV = """#!/bin/sh
echo "uv $*" >> "$STUBS/log"
if [ -f "$STUBS/old-pictures" ]; then echo "would change: banner.jpg"; else echo "all pictures are up to date"; fi
"""
# Three answers: not there yet, running, done. With the last one the tag appears on the remote, as CI does it.
GH = """#!/bin/sh
echo "gh $*" >> "$STUBS/log"
case $(grep -c '^gh' "$STUBS/log") in
  1) echo '[]' ;;
  2) echo '[{"status": "in_progress", "conclusion": "", "url": "run-url"}]' ;;
  *) if [ -f "$STUBS/fail-ci" ]; then echo '[{"status": "completed", "conclusion": "failure", "url": "run-url"}]'; exit 0; fi
     version=$(git -C "$ORIGIN" show main:Addon.toc | sed -n 's/^## Version: //p' | tr -d '\\r')
     git -C "$ORIGIN" tag "v$version" main
     echo '[{"status": "completed", "conclusion": "success", "url": "run-url"}]' ;;
esac
"""


class Repo:
    """A clone with a bare origin: main at the released version 1.0.0, with notes for the next one."""

    def __init__(self, root):
        self.root, self.path = root, root / "clone"
        self.stubs, self.origin = root / "stubs", root / "origin.git"
        self.stubs.mkdir()
        for name, text in (("just", JUST), ("uv", UV), ("gh", GH)):
            (self.stubs / name).write_text(text)
            (self.stubs / name).chmod(0o755)
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        self.env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull, STUBS=str(self.stubs), ORIGIN=str(self.origin))
        self.env.update(PATH=f"{self.stubs}{os.pathsep}{os.environ['PATH']}", RELEASE_POLL_SECONDS="0")
        subprocess.run(["git", "init", "-q", "--bare", "-b", "main", self.origin], check=True, env=self.env)
        subprocess.run(["git", "init", "-q", "-b", "main", self.path], check=True, env=self.env)
        self.git("config", "user.name", "test")
        self.git("config", "user.email", MAIL)
        self.git("remote", "add", "origin", str(self.origin))
        self.put("Addon.toc", "## Title: Addon\r\n## Version: 1.0.0\r\n\r\nAddon.lua\r\n")
        self.put("scripts/store_images.py", "")
        self.commit("CHANGELOG.md", NOTES)
        self.git("tag", "v1.0.0")
        self.git("push", "-q", "--tags", "origin", "main")

    def git(self, *args, where=None):
        done = subprocess.run(["git", *args], cwd=where or self.path, env=self.env, check=True, capture_output=True, text=True)
        return done.stdout.strip()

    def put(self, name, text):
        path = self.path / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(text.encode())

    def commit(self, name, text, *args):
        self.put(name, text)
        self.git("add", "-A")
        self.git("commit", "-q", "-m", f"Change {name}", *args)

    def state(self):
        return self.git("rev-parse", "HEAD"), self.git("status", "--porcelain"), self.published()

    def published(self):
        return self.git("rev-parse", "main", where=self.origin)

    def log(self):
        log = self.stubs / "log"
        return log.read_text() if log.is_file() else ""

    def release(self, *args, **env):
        done = subprocess.run([sys.executable, SCRIPT, *args], cwd=self.path, env=self.env | env, capture_output=True, text=True)
        return done.returncode, done.stdout + done.stderr

    def refuses(self, text, *args, **env):
        """It fails with this text and leaves no trace, here or on the remote."""
        before = self.state()
        code, said = self.release(*args, **env)
        assert code and text in said, (text, said)
        assert "Traceback" not in said, said
        assert self.state() == before, said


def test_stops_before_the_push(repo):
    released = repo.published()
    code, said = repo.release("minor", "-m", "Louder")
    assert code == 0, said
    assert "git push origin main" in said and "- Something new." in said and "+## Version: 1.1.0" in said, said
    assert repo.published() == released, "it pushed"
    assert repo.git("log", "-1", "--format=%s|%ae|%ce") == f"Release v1.1.0: Louder|{MAIL}|{MAIL}"
    assert repo.git("status", "--porcelain") == ""
    assert (repo.path / "Addon.toc").read_bytes() == b"## Title: Addon\r\n## Version: 1.1.0\r\n\r\nAddon.lua\r\n"
    text = (repo.path / "CHANGELOG.md").read_text()
    assert f"## [Unreleased]\n\n## [1.1.0] - {TODAY}\n\n- Something new.\n\n## [1.0.0]" in text, text
    assert "just check" in repo.log() and "store_images.py --check" in repo.log(), repo.log()
    assert "gh" not in repo.log(), repo.log()


def test_publish_waits_and_reports(repo):
    code, said = repo.release("patch", "--publish")
    assert code == 0, said
    assert repo.published() == repo.git("rev-parse", "HEAD") == repo.git("rev-parse", "v1.0.1")
    assert "released v1.0.1: run-url" in said and "since v1.0.0: nothing" in said, said


def test_publish_of_a_committed_release(repo):
    assert repo.release("minor")[0] == 0
    repo.refuses("1.1.0 is committed but not published yet", "minor")
    repo.refuses("1.1.0 is committed but not published yet", "minor", "--publish")
    code, said = repo.release("--publish")
    assert code == 0, said
    assert repo.published() == repo.git("rev-parse", "HEAD")
    assert repo.git("rev-list", "--count", "v1.0.0..main") == "1", "it committed twice"
    repo.refuses("1.1.0 is on GitHub already", "--publish")


def test_failed_release_run(repo):
    (repo.stubs / "fail-ci").touch()
    code, said = repo.release("patch", "--publish")
    assert code and "ended with 'failure': run-url" in said, said
    assert "store-status" not in repo.log()


def test_dry_run_changes_nothing(repo):
    before = repo.state(), repo.git("for-each-ref")
    code, said = repo.release("1.4.2", "--dry-run")
    assert code == 0, said
    assert "+## Version: 1.4.2" in said and "- Something new." in said, said
    assert (repo.state(), repo.git("for-each-ref")) == before
    assert "just check" in repo.log(), "the checks did not run"
    repo.refuses("not allowed with", "patch", "--dry-run", "--publish")


def test_refuses_the_wrong_place(repo):
    repo.put("new.lua", "x")
    repo.refuses("not committed", "patch")
    (repo.path / "new.lua").unlink()
    repo.git("switch", "-q", "-c", "beta")
    repo.refuses("this is beta", "patch")
    repo.git("switch", "-q", "--detach")
    repo.refuses("this is no branch", "patch")
    repo.git("switch", "-q", "main")
    assert repo.log() == "", "checks ran although nothing could be released"


def test_refuses_main_behind_github(repo):
    other = repo.root / "other"
    repo.git("clone", "-q", str(repo.origin), str(other), where=repo.root)
    (other / "a.lua").write_text("x")
    repo.git("add", "-A", where=other)
    repo.git("-c", "user.name=test", "-c", f"user.email={MAIL}", "commit", "-q", "-m", "Elsewhere", where=other)
    repo.git("push", "-q", "origin", "main", where=other)
    repo.refuses("behind GitHub", "patch")
    repo.commit("b.lua", "x")  # diverged
    repo.refuses("behind GitHub", "patch")


def test_refuses_the_stack(repo):
    repo.commit("scripts/release_train.py", "")
    repo.refuses("just stack", "patch")


def test_refuses_versions(repo):
    repo.refuses("not above", "1.0.0", "--dry-run")
    repo.refuses("not above", "0.9.0")
    repo.refuses("not a version", "1.1")
    repo.refuses("say patch, minor or a version")
    repo.git("tag", "v1.1.0", "main", where=repo.origin)
    repo.refuses("already tagged", "minor")


def test_refuses_missing_notes(repo):
    repo.commit("CHANGELOG.md", EMPTY)
    repo.refuses("no notes for 1.1.0", "minor")
    repo.commit("CHANGELOG.md", EMPTY.replace("## [1.0.0]", "### Added\n\n## [1.0.0]"))
    repo.refuses("no notes for 1.1.0", "minor")
    repo.commit("CHANGELOG.md", NOTES.replace("## [1.0.0]", "## [1.1.0]\n\n- More.\n\n## [1.0.0]"))
    repo.refuses("into one section", "minor")


def test_takes_a_section_that_is_already_there(repo):
    text = EMPTY.replace("## [1.0.0]", "## [1.1.0] - 2026-02-02\n\n- Prepared.\n\n## [1.0.0]")
    repo.commit("CHANGELOG.md", text)
    code, said = repo.release("minor")
    assert code == 0 and "- Prepared." in said, said
    assert (repo.path / "CHANGELOG.md").read_text() == text


def test_failed_checks_leave_no_trace(repo):
    (repo.stubs / "fail-check").touch()
    repo.refuses("a test broke", "patch")
    (repo.stubs / "fail-check").unlink()
    (repo.stubs / "old-pictures").touch()
    repo.refuses("run `just store`", "patch")
    (repo.stubs / "old-pictures").unlink()
    repo.commit("a.lua", "-- " + "/home/" + "somebody/x\n")
    repo.refuses("Privacy check FAILED", "patch")


def test_identity(repo):
    # The address of another tool in the environment does not get into the commit.
    code, said = repo.release("patch", GIT_AUTHOR_EMAIL="me@example.com", GIT_COMMITTER_EMAIL="me@example.com")
    assert code == 0, said
    assert repo.git("log", "-1", "--format=%ae|%ce") == f"{MAIL}|{MAIL}"
    repo.git("reset", "-q", "--hard", "HEAD^")
    repo.git("config", "user.email", "me@example.com")
    repo.refuses("noreply", "patch")
    repo.commit("a.lua", "x")
    repo.git("config", "user.email", MAIL)
    repo.refuses("carries another address", "patch")


if __name__ == "__main__":
    for name, test in list(globals().items()):
        if name.startswith("test_"):
            with tempfile.TemporaryDirectory() as tmp:
                test(Repo(pathlib.Path(tmp)))
            print("ok", name)
    print("all ok")
