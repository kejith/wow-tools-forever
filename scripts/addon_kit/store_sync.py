#!/usr/bin/env python3
"""Says what the CurseForge pages of the addons lack after a release. An agent with a browser does the rest.

    python3 store_sync.py status                      what differs, as JSON; changes nothing but `git fetch`
    python3 store_sync.py status --wait 1500          first waits until running releases are done
    python3 store_sync.py status --out DIR            also writes the pictures to upload to DIR/<addon>/
    python3 store_sync.py done Scoopify COMMIT        the page now shows what this commit has
    python3 store_sync.py hook --task NAME            Stop hook: a session that released something starts that task

CurseForge has no interface for the description and the gallery. So a state file remembers which commit each page shows
(~/.local/state/addon-store/state.json, ADDON_STORE_STATE names another one). Only addons with a first `done` are looked
after. What counts is `main` on GitHub: the description loads its pictures from there. The skill `curseforge-page`
describes the work in the browser.
"""
import argparse
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import time

DESCRIPTION, STORE = "docs/curseforge-description.md", "docs/store"
PUSHED_WITHIN = 3 * 3600  # seconds; the hook leaves older pushes to the scheduled run
PAUSE = float(os.environ.get("RELEASE_POLL_SECONDS", 15))
STATE = pathlib.Path(os.environ.get("ADDON_STORE_STATE") or pathlib.Path.home() / ".local/state/addon-store/state.json")


class Problem(Exception):
    pass


def run(*command, binary=False):
    done = subprocess.run(command, capture_output=True, timeout=60)
    if done.returncode:
        raise Problem(f"{' '.join(command[:4])}: {done.stderr.decode(errors='replace').strip()[:300]}")
    return done.stdout if binary else done.stdout.decode()


def git(repo, *args, binary=False):
    return run("git", "-C", str(repo), *args, binary=binary)


def work():
    """The folder with the checkouts: next to the one that owns this file, also from a worktree."""
    if os.environ.get("ADDON_WORK"):
        return pathlib.Path(os.environ["ADDON_WORK"])
    here = pathlib.Path(__file__).resolve().parent
    return pathlib.Path(git(here, "rev-parse", "--path-format=absolute", "--git-common-dir").strip()).parents[1]


def load():
    try:
        return json.loads(STATE.read_text(encoding="utf-8"))
    except FileNotFoundError:
        return {}


def save(state):
    STATE.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile("w", dir=STATE.parent, delete=False, encoding="utf-8") as f:
        json.dump(state, f, indent=2, sort_keys=True)
    os.replace(f.name, STATE)


def page(repo, ref):
    """What the page should show at a commit: version, description and pictures, the last two as names of git blobs."""
    commit = git(repo, "rev-parse", "--verify", f"{ref}^{{commit}}").strip()
    blobs = {}
    for line in git(repo, "ls-tree", "-r", commit).splitlines():
        meta, name = line.split("\t", 1)
        blobs[name] = meta.split()[2]
    tocs = [name for name in blobs if re.fullmatch(r"[^/]+\.toc", name)]
    if len(tocs) != 1 or DESCRIPTION not in blobs:
        raise Problem(f"{repo.name} needs one .toc and {DESCRIPTION}")
    toc = git(repo, "show", f"{commit}:{tocs[0]}")
    version = re.search(r"^## Version:\s*(\S+)", toc, re.M)
    project = re.search(r"^## X-Curse-Project-ID:\s*(\d+)", toc, re.M)
    if not version or not project:
        raise Problem(f"{tocs[0]} has no version or no X-Curse-Project-ID")
    pictures = {name.rsplit("/", 1)[1]: blob for name, blob in blobs.items() if re.fullmatch(rf"{STORE}/[^/]+\.(jpg|png)", name)}
    return {"commit": commit, "version": version[1], "project": int(project[1]), "description": blobs[DESCRIPTION], "pictures": pictures}


def compare(old, new):
    """What to do on the page. The gallery holds the numbered pictures and whatever was in it before (such as a banner).

    New pictures land at the end of the gallery. So from the first change on every picture is uploaded again: that keeps
    the order without moving anything by hand."""
    shown = old["pictures"]
    names = sorted(name for name in new["pictures"] if name[0].isdigit() or name in shown)
    first = next((i for i, name in enumerate(names) if shown.get(name) != new["pictures"][name]), len(names))
    upload = names[first:]
    gone = [name for name in shown if name not in names]
    return {"description": old["description"] != new["description"], "upload": upload, "delete": sorted([n for n in upload if n in shown] + gone)}


def slug(repo):
    return re.sub(r"\.git$", "", re.split(r"github\.com[:/]", git(repo, "remote", "get-url", "origin").strip())[-1])


def release(name, commit, version):
    """running, released or failed, and the address of the run that says so."""
    fields = ["--json", "status,conclusion,url,workflowName"]
    runs = json.loads(run("gh", "run", "list", "-R", name, "--workflow", "release.yml", "--branch", f"v{version}", "--limit", "1", *fields) or "[]")
    if runs:
        last = runs[0]
        if last["status"] != "completed":
            return "running", last["url"]
        return ("released" if last["conclusion"] == "success" else "failed"), last["url"]
    # No release run yet: the tests before it may still run, or have stopped it.
    before = json.loads(run("gh", "run", "list", "-R", name, "--commit", commit, "--limit", "10", *fields) or "[]")
    broken = [r for r in before if r["status"] == "completed" and r["conclusion"] not in ("success", "skipped", "neutral")]
    return ("failed", broken[0]["url"]) if broken else ("running", before[0]["url"] if before else "")


def pending(old, new):
    plan = compare(old, new)
    return old["version"] != new["version"] or plan["description"] or plan["upload"] or plan["delete"]


def status(args):
    root, state, out = work(), load(), []
    end = time.monotonic() + args.wait
    for addon, old in sorted(state.items()):
        repo = root / addon
        entry = {"addon": addon}
        out.append(entry)
        try:
            git(repo, "fetch", "-q", "origin", "main")
            new = page(repo, "origin/main")
            if not pending(old, new):
                entry.update(todo=False, version=new["version"])
                continue
            name = slug(repo)
            result, url = release(name, new["commit"], new["version"])
            while result == "running" and time.monotonic() < end:
                time.sleep(PAUSE)
                result, url = release(name, new["commit"], new["version"])
            entry.update(todo=True, version=new["version"], shown=old["version"], release=result, run=url, commit=new["commit"])
            entry["edit"] = f"https://authors.curseforge.com/#/projects/{new['project']}"
            entry["work"] = compare(old, new)
            entry["text"] = f"https://raw.githubusercontent.com/{name}/{new['commit']}/{DESCRIPTION}"
            if args.out and result == "released":
                folder = pathlib.Path(args.out) / addon
                folder.mkdir(parents=True, exist_ok=True)
                for picture in entry["work"]["upload"]:
                    (folder / picture).write_bytes(git(repo, "show", f"{new['commit']}:{STORE}/{picture}", binary=True))
        except (Problem, subprocess.TimeoutExpired, OSError) as problem:
            entry["problem"] = str(problem)
    print(json.dumps(out, indent=2))


def done(args):
    state = load()
    new = page(work() / args.addon, args.commit)
    before = state.get(args.addon, {}).get("pictures", {})
    new["pictures"] = {n: blob for n, blob in new["pictures"].items() if n[0].isdigit() or n in before or n in args.also}
    new.pop("project")
    state[args.addon] = new
    save(state)
    print(f"{args.addon}: the page shows {new['version']} ({new['commit'][:7]}), {len(new['pictures'])} pictures")


def hook(args):
    """Speaks up once for each pushed commit, and only where the push came from this machine: a commit that was fetched,
    such as one of the release train, belongs to the scheduled run. Never disturbs a session with a problem of its own."""
    try:
        if json.load(sys.stdin).get("stop_hook_active"):
            return
        root, state, found = work(), load(), []
        for addon, old in sorted(state.items()):
            last = git(root / addon, "log", "-g", "-1", "--date=unix", "--format=%gd %gs", "refs/remotes/origin/main", "--")
            at = re.match(r"\S+@\{(\d+)\} update by push", last)
            if not at or time.time() - int(at[1]) > PUSHED_WITHIN:
                continue
            new = page(root / addon, "refs/remotes/origin/main")
            if old.get("told") != new["commit"] and pending(old, new):
                old["told"] = new["commit"]
                found.append(f"{addon} {new['version']}")
        if not found:
            return
        save(state)
        print(json.dumps({"decision": "block", "reason": (
            f"{' and '.join(found)} went to main and changes the CurseForge page. Start the scheduled task \"{args.task}\" now with "
            "mcp__scheduled-tasks__run_scheduled_task (load it with ToolSearch): it waits for the release and updates the page in "
            "Chrome. Do not wait for it and do not do its work here. Without that tool, or if it refuses, the daily run does it. "
            "Then finish your answer to the user and mention this in one sentence.")}))
    except Exception as problem:  # noqa: BLE001 - a hook must not stop anybody's work
        print(f"store_sync hook: {problem}", file=sys.stderr)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(required=True)
    sub = commands.add_parser("status")
    sub.add_argument("--wait", type=float, default=0, metavar="SECONDS")
    sub.add_argument("--out", metavar="DIR")
    sub.set_defaults(call=status)
    sub = commands.add_parser("done")
    sub.add_argument("addon")
    sub.add_argument("commit")
    sub.add_argument("--also", nargs="*", default=[], metavar="PICTURE", help="pictures without a number that are in the gallery")
    sub.set_defaults(call=done)
    sub = commands.add_parser("hook")
    sub.add_argument("--task", required=True)
    sub.set_defaults(call=hook)
    args = parser.parse_args()
    try:
        args.call(args)
    except Problem as problem:
        sys.exit(f"stopped: {problem}")


if __name__ == "__main__":
    main()
