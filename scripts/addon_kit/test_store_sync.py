#!/usr/bin/env python3
"""Runs store_sync.py against throwaway repositories with a bare remote on this disk; gh is a stand-in.

    python3 scripts/addon_kit/test_store_sync.py
"""
import json
import os
import pathlib
import subprocess
import sys
import tempfile

SCRIPT = pathlib.Path(__file__).resolve().parent / "store_sync.py"

# Answers from files: release (the run of release.yml), before (runs of the commit). "running" turns into success when asked again.
GH = """#!/bin/sh
echo "$*" >> "$STUBS/log"
kind=before; case "$*" in *release.yml*) kind=release ;; esac
answer=$(cat "$STUBS/$kind" 2>/dev/null)
case "$answer" in
  running) echo success > "$STUBS/$kind"; echo '[{"status": "in_progress", "conclusion": "", "url": "u", "workflowName": "w"}]' ;;
  "") echo '[]' ;;
  *) echo "[{\\"status\\": \\"completed\\", \\"conclusion\\": \\"$answer\\", \\"url\\": \\"u\\", \\"workflowName\\": \\"w\\"}]" ;;
esac
"""


class World:
    def __init__(self, root):
        self.root, self.repo, self.stubs = root, root / "work/Addon", root / "stubs"
        self.stubs.mkdir()
        (self.stubs / "gh").write_text(GH)
        (self.stubs / "gh").chmod(0o755)
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        self.env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull, STUBS=str(self.stubs), RELEASE_POLL_SECONDS="0")
        self.env.update(PATH=f"{self.stubs}{os.pathsep}{os.environ['PATH']}", ADDON_WORK=str(root / "work"), ADDON_STORE_STATE=str(root / "state/state.json"))
        subprocess.run(["git", "init", "-q", "--bare", "-b", "main", root / "origin.git"], check=True, env=self.env)
        subprocess.run(["git", "init", "-q", "-b", "main", self.repo], check=True, env=self.env)
        for key, value in (("user.name", "test"), ("user.email", "1+test@users.noreply.github.com")):
            self.git("config", key, value)
        self.git("remote", "add", "origin", str(root / "origin.git"))
        self.push("1.0.0", {"docs/curseforge-description.md": "one", **{f"docs/store/{n}.jpg": n for n in ("1-a", "2-b", "3-c", "banner")}})
        self.call("done", "Addon", "origin/main")

    def git(self, *args):
        return subprocess.run(["git", "-C", self.repo, *args], env=self.env, check=True, capture_output=True, text=True).stdout.strip()

    def push(self, version, files=(), remove=()):
        files = dict(files)
        files["Addon.toc"] = f"## Title: Addon\r\n## Version: {version}\r\n## X-Curse-Project-ID: 42\r\n"
        for name, text in files.items():
            (self.repo / name).parent.mkdir(parents=True, exist_ok=True)
            (self.repo / name).write_text(text)
        for name in remove:
            (self.repo / name).unlink()
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", version)
        self.git("push", "-q", "origin", "main")

    def call(self, *args, stdin="{}"):
        result = subprocess.run([sys.executable, SCRIPT, *args], env=self.env, input=stdin, capture_output=True, text=True)
        assert result.returncode == 0, result.stderr
        return result.stdout

    def status(self, *args):
        (entry,) = json.loads(self.call("status", *args))
        return entry

    def answer(self, kind, text):
        (self.stubs / kind).write_text(text)


def test_nothing_to_do(w):
    assert w.status() == {"addon": "Addon", "todo": False, "version": "1.0.0"}
    assert not (w.stubs / "log").exists(), "asked GitHub for nothing"


def test_only_the_changed_text(w):
    w.push("1.1.0", {"docs/curseforge-description.md": "two"})
    w.answer("release", "success")
    entry = w.status()
    assert entry["todo"] and entry["release"] == "released" and entry["shown"] == "1.0.0", entry
    assert entry["work"] == {"description": True, "upload": [], "delete": []}, entry
    assert entry["edit"].endswith("/projects/42") and entry["commit"] in entry["text"], entry


def test_pictures_keep_their_order(w):
    w.push("1.1.0", {"docs/store/2-b.jpg": "new"})
    w.answer("release", "success")
    assert w.status()["work"] == {"description": False, "upload": ["2-b.jpg", "3-c.jpg"], "delete": ["2-b.jpg", "3-c.jpg"]}


def test_added_and_removed_pictures(w):
    w.push("1.1.0", {"docs/store/4-d.jpg": "d"}, remove=["docs/store/1-a.jpg"])
    w.answer("release", "success")
    assert w.status()["work"] == {"description": False, "upload": ["4-d.jpg"], "delete": ["1-a.jpg"]}


def test_the_banner_only_where_it_was_uploaded(w):
    w.push("1.1.0", {"docs/store/banner.jpg": "new"})
    w.answer("release", "success")
    assert w.status()["work"]["upload"] == []
    w.call("done", "Addon", "origin/main~1", "--also", "banner.jpg")
    assert w.status()["work"] == {"description": False, "upload": ["banner.jpg"], "delete": ["banner.jpg"]}


def test_waits_for_the_release_and_writes_the_pictures(w):
    w.push("1.1.0", {"docs/store/3-c.jpg": "new"})
    w.answer("release", "running")
    out = w.root / "out"
    assert w.status("--out", str(out))["release"] == "running" and not out.exists()
    w.answer("release", "running")
    assert w.status("--wait", "20", "--out", str(out))["release"] == "released"
    assert (out / "Addon/3-c.jpg").read_text() == "new" and len(list((out / "Addon").iterdir())) == 1


def test_a_broken_release(w):
    w.push("1.1.0")
    w.answer("release", "failure")
    assert w.status()["release"] == "failed"
    w.answer("release", "")
    w.answer("before", "failure")
    assert w.status()["release"] == "failed", "the tests before the release failed"
    w.answer("before", "success")
    assert w.status()["release"] == "running", "the release run has not started yet"


def test_done_ends_it(w):
    w.push("1.1.0", {"docs/curseforge-description.md": "two"})
    w.call("done", "Addon", w.git("rev-parse", "HEAD"))
    assert w.status() == {"addon": "Addon", "todo": False, "version": "1.1.0"}


def test_a_problem_is_reported_not_raised(w):
    w.push("1.1.0", remove=["docs/curseforge-description.md"])
    assert "docs/curseforge-description.md" in w.status()["problem"]


def test_hook_speaks_once_after_a_push(w):
    ask = lambda text="{}": w.call("hook", "--task", "page-task", stdin=text)
    assert ask() == "", "nothing new"
    w.push("1.1.0")
    assert ask('{"stop_hook_active": true}') == ""
    answer = json.loads(ask())
    assert answer["decision"] == "block" and "Addon 1.1.0" in answer["reason"] and "page-task" in answer["reason"]
    assert ask() == "", "once for each commit"
    assert w.status()["todo"], "telling is not doing"


def test_hook_ignores_what_changes_nothing_on_the_page(w):
    w.push("1.0.0", {"Addon.lua": "x"})
    assert w.call("hook", "--task", "t") == ""


def test_hook_leaves_fetched_commits_to_the_scheduled_run(w):
    other = w.root / "other"
    subprocess.run(["git", "clone", "-q", w.root / "origin.git", other], check=True, env=w.env)
    (other / "Addon.toc").write_text("## Version: 1.1.0\n## X-Curse-Project-ID: 42\n")
    for args in (["-c", "user.name=t", "-c", "user.email=t@users.noreply.github.com", "commit", "-qam", "train"], ["push", "-q"]):
        subprocess.run(["git", "-C", other, *args], check=True, env=w.env)
    w.git("fetch", "-q", "origin")
    assert w.call("hook", "--task", "t") == ""
    assert w.status()["todo"]


def test_hook_survives_a_missing_checkout(w):
    w.repo.rename(w.root / "elsewhere")
    assert w.call("hook", "--task", "t") == ""


if __name__ == "__main__":
    for name, test in list(globals().items()):
        if name.startswith("test_"):
            with tempfile.TemporaryDirectory() as folder:
                test(World(pathlib.Path(folder)))
            print("ok", name)
    print("all ok")
