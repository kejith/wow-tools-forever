#!/usr/bin/env python3
"""Round trip of the development container's auth bundle with made-up logins: python3 docker/dev/test_env.py

Needs Docker with Compose and a built image (`docker compose build dev`). Everything happens in a temporary
folder; the bundle of the user is not read.
"""

from __future__ import annotations

import os
import pathlib
import pty
import secrets
import select
import sys
import tempfile
import time

ROOT = pathlib.Path(__file__).resolve().parents[2]
TOKEN = "dummy-" + secrets.token_hex(8)
PASSWORD = "throwaway-" + secrets.token_hex(8)

# The files of the dummy logins, as the CLIs would leave them in $HOME.
SEED = f"""
set -e
mkdir -p ~/.config/gh ~/.claude ~/.codex ~/.gemini/tmp ~/.local/share/opencode ~/.config/opencode
echo 'DUMMY_API_KEY={TOKEN}' > ~/secrets.env
for f in .claude/.credentials.json .claude.json .codex/auth.json .local/share/opencode/auth.json \\
         .config/opencode/opencode.json .gemini/settings.json; do echo '{{"token":"{TOKEN}"}}' > ~/$f; done
echo cache > ~/.gemini/tmp/cache
echo '[user]' > ~/.gitconfig
pack-auth
"""

CHECK = f"""
set -e
test "$DUMMY_API_KEY" = {TOKEN}
test "$(stat -f -c %T "$HOME")" = tmpfs
test "$(stat -c %a ~/.claude/.credentials.json)" = 600
for f in .claude/.credentials.json .claude.json .codex/auth.json .local/share/opencode/auth.json \\
         .config/opencode/opencode.json .gemini/settings.json secrets.env; do grep -q {TOKEN} ~/$f; done
test ! -e ~/.gemini/tmp/cache
grep -q cli_auth_credentials_store ~/.codex/config.toml
echo CHECK-OK
"""


def run(script: str, auth_dir: str, answers: list[str]) -> tuple[int, str]:
    """Runs a bash script in a new container on a terminal and types the answers at the password prompts."""
    cmd = ["docker", "compose", "--project-directory", str(ROOT), "run", "--rm", "-e", "DEV_SKIP_CLONE=1",
           "dev", "bash", "-c", script]
    pid, fd = pty.fork()
    if pid == 0:
        os.environ["DEV_AUTH_DIR"] = auth_dir
        os.execvp(cmd[0], cmd)
    out, seen, deadline = "", 0, time.time() + 300
    while time.time() < deadline:
        ready, _, _ = select.select([fd], [], [], 1)
        if not ready:
            continue
        try:
            chunk = os.read(fd, 4096)
        except OSError:
            break
        if not chunk:
            break
        out += chunk.decode("utf-8", errors="replace")
        prompts = out.count("Enter passphrase") + out.count("Confirm passphrase")
        while seen < prompts and answers:
            time.sleep(0.5)
            os.write(fd, (answers.pop(0) + "\r").encode())
            seen += 1
    status = os.waitpid(pid, 0)[1]
    return os.waitstatus_to_exitcode(status), out


def main() -> int:
    failures = []

    def expect(name: str, ok: bool, out: str) -> None:
        print(("ok   " if ok else "FAIL ") + name)
        if not ok:
            failures.append(name)
            print(out[-3000:])

    with tempfile.TemporaryDirectory(prefix="wow-dev-auth-") as auth_dir:
        bundle = pathlib.Path(auth_dir, "auth-bundle.tar.age")
        code, out = run(SEED, auth_dir, [PASSWORD, PASSWORD])
        expect("pack-auth writes a bundle", code == 0 and bundle.is_file(), out)
        if not bundle.is_file():
            return 1
        data = bundle.read_bytes()
        expect("the bundle is encrypted", data.startswith(b"age-encryption.org/") and TOKEN.encode() not in data, "")
        code, out = run(CHECK, auth_dir, [PASSWORD])
        expect("one password unlocks all logins into the RAM disk", code == 0 and "CHECK-OK" in out, out)
        code, out = run("echo SHOULD-NOT-RUN", auth_dir, ["wrong"] * 3)
        expect("a wrong password starts nothing", code != 0 and "SHOULD-NOT-RUN\r\n" not in out, out)
        code, out = run("sed -i s/$/-rotated/ ~/secrets.env && pack-auth", auth_dir, [PASSWORD, PASSWORD, PASSWORD])
        expect("pack-auth updates the bundle", code == 0 and bundle.read_bytes() != data, out)
        code, out = run(f'test "$DUMMY_API_KEY" = {TOKEN}-rotated && echo ROTATED-OK', auth_dir, [PASSWORD])
        expect("the next start has the update", code == 0 and "ROTATED-OK" in out, out)
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
