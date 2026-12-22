# /// script
# requires-python = ">=3.11"
# dependencies = ["pillow>=10.0"]
# ///
"""Automated screenshot collector and runner for WoW Tools Forever and its companion addons.

Usage:
    uv run scripts/screenshots.py app                  # capture desktop app with anonymous fixture
    uv run scripts/screenshots.py gph                  # collect & crop /gph capture screenshots
    uv run scripts/screenshots.py wtf                  # collect & crop /wtf capture screenshots
    uv run scripts/screenshots.py all                  # run app + any addons with a fresh manifest

Options:
    --wow-dir PATH     Override WoW Forever directory (default: $WOW_FOREVER_DIR or standard path)
    --account NAME     Specific WTF/Account/<NAME> folder (default: newest captureManifest)
    --out DIR          Override destination screenshots directory (only with a single target)
    --padding PX       Extra pixels around cropped addon windows (default: 24)
    --no-crop          Save full-screen screenshots without cropping to the addon frame
    --lang CODE        Desktop app capture language: en or de (default: en)
    --size WxH         Desktop app window size, e.g. 980x640 for the minimum (default: the app's own)
    --pages A,B        Capture only these pages of the desktop app, e.g. combatlog (a quick look)
    --all-pages        Copy every PNG emitted by --capture for the desktop app (default: curated set)
    --build            Rebuild the Windows desktop .exe before capturing
    --dry-run          Print what would be matched/copied without writing files
"""

from __future__ import annotations

import argparse
import datetime as dt
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Any

from PIL import Image

REPO_ROOT = Path(__file__).resolve().parent.parent
WORK_ROOT = REPO_ROOT.parent

DEFAULT_APP_PAGES = [
    "home.png",
    "character.png",
    "upgrades.png",
    "upgrades-bis.png",
    "rotations.png",
    "writs.png",
    "recipes.png",
    "consumables.png",
    "pricehistory.png",
    "goldperhour.png",
    "goldperhour-wealth.png",
]

ADDON_SPECS = {
    "gph": {
        "name": "GoldPerHour",
        "sv_file": "GoldPerHour.lua",
        "root_var": "GoldPerHourDB",
        "default_out": WORK_ROOT / "GoldPerHour" / "docs" / "screenshots",
    },
    "wtf": {
        "name": "WoWToolsForever",
        "sv_file": "WoWToolsForever.lua",
        "root_var": "WoWToolsForever_Account",
        "default_out": WORK_ROOT / "WoWToolsForever" / "docs" / "screenshots",
    },
}

SCREENSHOT_RE = re.compile(
    r"^WoWScrnShot_(\d{2})(\d{2})(\d{2})_(\d{2})(\d{2})(\d{2})\.(png|jpe?g|tga)$",
    re.IGNORECASE,
)


# ---------------------------------------------------------------------------
# Minimal Lua SavedVariables parser (zero external dependencies)
# ---------------------------------------------------------------------------

class LuaParseError(ValueError):
    pass


class _LuaParser:
    def __init__(self, text: str) -> None:
        self.text = text
        self.n = len(text)
        self.i = 0

    def skip_ws(self) -> None:
        text, n = self.text, self.n
        while self.i < n:
            ch = text[self.i]
            if ch in " \t\r\n":
                self.i += 1
            elif ch == "-" and self.i + 1 < n and text[self.i + 1] == "-":
                nl = text.find("\n", self.i + 2)
                self.i = n if nl == -1 else nl + 1
            else:
                break

    def parse_assignments(self) -> dict[str, Any]:
        out: dict[str, Any] = {}
        while True:
            self.skip_ws()
            if self.i >= self.n:
                break
            ident = self.parse_ident()
            self.skip_ws()
            if self.i >= self.n or self.text[self.i] != "=":
                raise LuaParseError(f"Expected '=' after {ident!r} at {self.i}")
            self.i += 1
            out[ident] = self.parse_value()
            self.skip_ws()
            if self.i < self.n and self.text[self.i] == ";":
                self.i += 1
        return out

    def parse_ident(self) -> str:
        start = self.i
        while self.i < self.n and (self.text[self.i].isalnum() or self.text[self.i] == "_"):
            self.i += 1
        if self.i == start:
            raise LuaParseError(f"Expected identifier at {self.i}")
        return self.text[start : self.i]

    def parse_value(self) -> Any:
        self.skip_ws()
        if self.i >= self.n:
            raise LuaParseError("Unexpected EOF")
        ch = self.text[self.i]
        if ch == "{":
            return self.parse_table()
        if ch in ('"', "'"):
            return self.parse_string()
        if ch in "-0123456789.":
            return self.parse_number()
        ident = self.parse_ident()
        if ident == "true":
            return True
        if ident == "false":
            return False
        if ident == "nil":
            return None
        raise LuaParseError(f"Unexpected token {ident!r} at {self.i}")

    def parse_string(self) -> str:
        quote = self.text[self.i]
        self.i += 1
        chars: list[str] = []
        while self.i < self.n:
            ch = self.text[self.i]
            self.i += 1
            if ch == quote:
                return "".join(chars)
            if ch == "\\" and self.i < self.n:
                esc = self.text[self.i]
                self.i += 1
                if esc == "n":
                    chars.append("\n")
                elif esc == "r":
                    chars.append("\r")
                elif esc == "t":
                    chars.append("\t")
                elif esc in ('"', "'", "\\"):
                    chars.append(esc)
                elif esc.isdigit():
                    digits = esc
                    for _ in range(2):
                        if self.i < self.n and self.text[self.i].isdigit():
                            digits += self.text[self.i]
                            self.i += 1
                        else:
                            break
                    chars.append(chr(int(digits)))
                else:
                    chars.append(esc)
            else:
                chars.append(ch)
        raise LuaParseError("Unterminated string")

    def parse_number(self) -> int | float:
        m = re.match(r"-?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?", self.text[self.i :])
        if not m:
            raise LuaParseError(f"Invalid number at {self.i}")
        raw = m.group(0)
        self.i += len(raw)
        if "." in raw or "e" in raw or "E" in raw:
            return float(raw)
        return int(raw)

    def parse_table(self) -> Any:
        self.i += 1  # consume '{'
        entries: dict[Any, Any] = {}
        next_idx = 1
        while True:
            self.skip_ws()
            if self.i >= self.n:
                raise LuaParseError("Unterminated table")
            if self.text[self.i] == "}":
                self.i += 1
                break
            if self.text[self.i] == "[":
                self.i += 1
                key = self.parse_value()
                self.skip_ws()
                if self.i >= self.n or self.text[self.i] != "]":
                    raise LuaParseError(f"Expected ']' at {self.i}")
                self.i += 1
                self.skip_ws()
                if self.i >= self.n or self.text[self.i] != "=":
                    raise LuaParseError(f"Expected '=' at {self.i}")
                self.i += 1
                val = self.parse_value()
                entries[key] = val
            else:
                saved = self.i
                if self.text[self.i].isalpha() or self.text[self.i] == "_":
                    ident = self.parse_ident()
                    self.skip_ws()
                    if self.i < self.n and self.text[self.i] == "=":
                        self.i += 1
                        entries[ident] = self.parse_value()
                    else:
                        self.i = saved
                        entries[next_idx] = self.parse_value()
                        next_idx += 1
                else:
                    entries[next_idx] = self.parse_value()
                    next_idx += 1
            self.skip_ws()
            if self.i < self.n and self.text[self.i] in ",;":
                self.i += 1
        if entries and all(isinstance(k, int) for k in entries):
            keys = sorted(entries)
            if keys == list(range(1, len(keys) + 1)):
                return [entries[k] for k in keys]
        return entries


def parse_saved_variables(text: str) -> dict[str, Any]:
    return _LuaParser(text).parse_assignments()


def load_manifest(sv_path: Path, root_var: str) -> dict[str, Any] | None:
    if not sv_path.is_file():
        return None
    data = parse_saved_variables(sv_path.read_text(encoding="utf-8-sig"))
    root = data.get(root_var)
    if not isinstance(root, dict):
        return None
    manifest = root.get("captureManifest")
    return manifest if isinstance(manifest, dict) else None


# ---------------------------------------------------------------------------
# Screenshot discovery, matching, and pixel-accurate cropping
# ---------------------------------------------------------------------------

def default_wow_dir() -> Path:
    env = os.environ.get("WOW_FOREVER_DIR")
    if env:
        return Path(env)
    if sys.platform == "win32":
        return Path(r"C:\Program Files (x86)\World of Warcraft\_forever_")
    return Path("/mnt/c/Program Files (x86)/World of Warcraft/_forever_")


def find_addon_manifest(
    wow_dir: Path, sv_file: str, root_var: str, account: str | None = None
) -> tuple[Path, dict[str, Any]] | None:
    account_root = wow_dir / "WTF" / "Account"
    if not account_root.is_dir():
        return None
    candidates: list[tuple[int, Path, dict[str, Any]]] = []
    dirs = [account_root / account] if account else [p for p in account_root.iterdir() if p.is_dir()]
    for acc_dir in dirs:
        if acc_dir.name == "SavedVariables":
            continue
        sv_path = acc_dir / "SavedVariables" / sv_file
        manifest = load_manifest(sv_path, root_var)
        if manifest:
            started = int(manifest.get("startedEpoch") or 0)
            candidates.append((started, sv_path, manifest))
    if not candidates:
        return None
    candidates.sort(key=lambda item: item[0], reverse=True)
    _, sv_path, manifest = candidates[0]
    return sv_path, manifest


def parse_screenshot_timestamp(filename: str) -> tuple[dt.datetime, int] | None:
    m = SCREENSHOT_RE.match(filename)
    if not m:
        return None
    month, day, year, hour, minute, second, ext = m.groups()
    stamp = dt.datetime(2000 + int(year), int(month), int(day), int(hour), int(minute), int(second))
    ext_rank = 0 if ext.lower() == "png" else 1
    return stamp, ext_rank


def parse_wall_time(value: Any) -> dt.datetime | None:
    if not isinstance(value, str) or not value:
        return None
    try:
        return dt.datetime.strptime(value, "%Y-%m-%d %H:%M:%S")
    except ValueError:
        return None


def match_shots_to_files(
    shots: list[dict[str, Any]], screenshot_dir: Path
) -> list[tuple[dict[str, Any], Path | None]]:
    files: list[tuple[dt.datetime, int, Path]] = []
    if screenshot_dir.is_dir():
        for entry in screenshot_dir.iterdir():
            if not entry.is_file():
                continue
            parsed = parse_screenshot_timestamp(entry.name)
            if parsed:
                stamp, ext_rank = parsed
                files.append((stamp, ext_rank, entry))
    files.sort(key=lambda item: (item[0], item[1], item[2].name))

    used: set[Path] = set()
    matched: list[tuple[dict[str, Any], Path | None]] = []
    for shot in shots:
        if shot.get("ok") is False:
            matched.append((shot, None))
            continue
        before = parse_wall_time(shot.get("before"))
        after = parse_wall_time(shot.get("after")) or before
        if before is None or after is None:
            matched.append((shot, None))
            continue
        window_start = before - dt.timedelta(seconds=2)
        window_end = after + dt.timedelta(seconds=3)
        best: tuple[float, int, Path] | None = None
        for stamp, ext_rank, path in files:
            if path in used:
                continue
            if window_start <= stamp <= window_end:
                if before <= stamp <= after:
                    dist = 0.0
                else:
                    dist = min(abs((stamp - before).total_seconds()), abs((stamp - after).total_seconds()))
                cand = (dist, ext_rank, path)
                if best is None or cand < best:
                    best = cand
        if best is not None:
            used.add(best[2])
            matched.append((shot, best[2]))
        else:
            matched.append((shot, None))
    return matched


def compute_crop_box(
    box: dict[str, Any] | None, img_w: int, img_h: int, padding: int
) -> tuple[int, int, int, int] | None:
    if not isinstance(box, dict):
        return None
    try:
        x0 = float(box["x0"])
        x1 = float(box["x1"])
        y0 = float(box["y0"])
        y1 = float(box["y1"])
    except (KeyError, TypeError, ValueError):
        return None
    if x1 <= x0 or y1 <= y0:
        return None
    # WoW normalized coordinates originate at bottom-left; Pillow originates at top-left.
    left = max(0, round(x0 * img_w) - padding)
    right = min(img_w, round(x1 * img_w) + padding)
    top = max(0, round((1.0 - y1) * img_h) - padding)
    bottom = min(img_h, round((1.0 - y0) * img_h) + padding)
    if right <= left or bottom <= top:
        return None
    return (left, top, right, bottom)


def collect_addon(
    key: str,
    wow_dir: Path,
    account: str | None,
    out_dir: Path,
    padding: int,
    no_crop: bool,
    dry_run: bool,
) -> int:
    spec = ADDON_SPECS[key]
    found = find_addon_manifest(wow_dir, spec["sv_file"], spec["root_var"], account=account)
    if not found:
        print(f"[{spec['name']}] No captureManifest found in {wow_dir / 'WTF' / 'Account'}")
        print(f"  Run /{'gph' if key == 'gph' else 'wtf'} capture in-game, then /reload.")
        return 1

    sv_path, manifest = found
    shots = manifest.get("shots")
    if not isinstance(shots, list) or not shots:
        print(f"[{spec['name']}] Manifest in {sv_path.name} has no recorded shots.")
        return 1

    screenshot_dir = wow_dir / "Screenshots"
    pairs = match_shots_to_files(shots, screenshot_dir)
    print(
        f"[{spec['name']}] Manifest from {manifest.get('started', '?')} "
        f"(v{manifest.get('version', '?')}, {manifest.get('locale', '?')}, {len(shots)} shots)"
    )

    if not dry_run:
        out_dir.mkdir(parents=True, exist_ok=True)

    saved = 0
    missing = 0
    for shot, src in pairs:
        name = str(shot.get("name") or "shot")
        if src is None:
            status = "failed in-game" if shot.get("ok") is False else "matching file not found"
            print(f"  MISS {name}: {status} (window {shot.get('before')} .. {shot.get('after')})")
            missing += 1
            continue
        dst = out_dir / f"{name}.png"
        with Image.open(src) as img:
            crop = None if no_crop else compute_crop_box(shot.get("box"), img.width, img.height, padding)
            result = img.crop(crop) if crop else img.copy()
            w, h = result.size
            if not dry_run:
                result.save(dst, format="PNG", optimize=True)
        size_kb = (dst.stat().st_size / 1024.0) if (not dry_run and dst.exists()) else 0.0
        action = "WOULD SAVE" if dry_run else "SAVED"
        crop_note = f"crop={crop}" if crop else "full"
        print(f"  {action} {src.name} -> {dst.name} ({w}x{h}, {crop_note}, {size_kb:.0f} KB)")
        saved += 1

    print(f"[{spec['name']}] Done: {saved} saved to {out_dir}" + (f", {missing} missing" if missing else ""))
    return 0 if saved > 0 and missing == 0 else 1


# ---------------------------------------------------------------------------
# Desktop App capture (anonymous scripts/fixtures/forever)
# ---------------------------------------------------------------------------

def to_windows_path(path: Path) -> str:
    if sys.platform == "win32":
        return str(path.resolve())
    res = subprocess.run(["wslpath", "-w", str(path.resolve())], check=True, capture_output=True, text=True)
    return res.stdout.strip()


def windows_temp_dir() -> Path:
    if sys.platform == "win32":
        return Path(tempfile.gettempdir())
    cmd_exe = shutil.which("cmd.exe") or "/mnt/c/Windows/System32/cmd.exe"
    if Path(cmd_exe).is_file():
        res = subprocess.run(
            [cmd_exe, "/c", "echo %TEMP%"],
            cwd="/mnt/c",
            check=True,
            capture_output=True,
            text=True,
            errors="replace",
        )
        win_tmp = res.stdout.strip()
        if win_tmp and not win_tmp.startswith("%"):
            wsl_tmp = subprocess.run(["wslpath", "-u", win_tmp], check=True, capture_output=True, text=True)
            candidate = Path(wsl_tmp.stdout.strip())
            if candidate.is_dir():
                return candidate
    return Path(tempfile.gettempdir())


def capture_desktop_app(
    out_dir: Path, lang: str, all_pages: bool, rebuild: bool, dry_run: bool, size: str = "", pages: str = ""
) -> int:
    exe = REPO_ROOT / "app" / "build" / "bin" / "WoW Tools Forever.exe"
    fixture = REPO_ROOT / "scripts" / "fixtures" / "forever"
    if not fixture.is_dir():
        print(f"[Desktop App] Fixture directory missing: {fixture}", file=sys.stderr)
        return 1

    if rebuild or not exe.is_file():
        print("[Desktop App] Building Windows executable via app/build.sh --source ...")
        if not dry_run:
            subprocess.run(["bash", "./build.sh", "--source"], cwd=REPO_ROOT / "app", check=True)

    # Place isolated APPDATA on native Windows temp storage so WebView2 starts cleanly and never reads
    # the user's real %APPDATA%\wowmcp-app\settings.json (which would override WOW_FOREVER_DIR).
    win_base_tmp = windows_temp_dir()
    with tempfile.TemporaryDirectory(prefix="wtf-app-capture-", dir=win_base_tmp, ignore_cleanup_errors=True) as tmp:
        tmp_path = Path(tmp)
        shots_tmp = tmp_path / "shots"
        appdata_tmp = tmp_path / "appdata"
        fixture_tmp = tmp_path / "fixture"
        shots_tmp.mkdir()
        appdata_tmp.mkdir()
        shutil.copytree(fixture, fixture_tmp)
        # The test folder's combat log is a stub for the parser tests. The screenshots get a longer one
        # (three invented fights) so that the Combat log page and its Fight coach have something to show.
        # It lives apart from the test folder: golden tests read every file there.
        coach_extra = REPO_ROOT / "scripts" / "fixtures" / "forever-coach"
        if coach_extra.is_dir():
            shutil.copytree(coach_extra, fixture_tmp, dirs_exist_ok=True)
            for log in (coach_extra / "Logs").glob("WoWCombatLog*.txt"):
                os.utime(fixture_tmp / "Logs" / log.name)  # the newest log is the one the page reads

        # Ensure GoldPerHour appears installed (so no local Target path leaks into screenshots) and has
        # up-to-date rich wealth/session fixture data when the companion fixture exists.
        gph_sv = REPO_ROOT / "scripts" / "fixtures" / "goldperhour" / "WTF" / "Account" / "TEST" / "SavedVariables" / "GoldPerHour.lua"
        dst_gph_sv = fixture_tmp / "WTF" / "Account" / "FIXTURE" / "SavedVariables" / "GoldPerHour.lua"
        if gph_sv.is_file() and dst_gph_sv.parent.is_dir():
            shutil.copy2(gph_sv, dst_gph_sv)
        gph_toc_src = WORK_ROOT / "GoldPerHour" / "GoldPerHour.toc"
        gph_toc_dst = fixture_tmp / "Interface" / "AddOns" / "GoldPerHour" / "GoldPerHour.toc"
        if not gph_toc_dst.is_file():
            gph_toc_dst.parent.mkdir(parents=True, exist_ok=True)
            if gph_toc_src.is_file():
                shutil.copy2(gph_toc_src, gph_toc_dst)
            else:
                gph_toc_dst.write_text("## Interface: 16001\n## Title: GoldPerHour\n## Version: 0.5.1\n", encoding="utf-8")

        win_out = to_windows_path(shots_tmp)
        win_appdata = to_windows_path(appdata_tmp)
        win_fixture = to_windows_path(fixture_tmp)

        env = os.environ.copy()
        env["WOW_FOREVER_DIR"] = win_fixture
        env["APPDATA"] = win_appdata
        extra_vars = "WOW_FOREVER_DIR:APPDATA"
        # A checkout without its own DB2 cache (a git worktree) points at another one.
        cache = os.environ.get("WOW_TOOLS_CACHE")
        if cache:
            env["WOW_TOOLS_CACHE"] = to_windows_path(Path(cache))
            extra_vars += ":WOW_TOOLS_CACHE"
        if sys.platform != "win32":
            existing_wslenv = env.get("WSLENV", "")
            extra = extra_vars
            env["WSLENV"] = f"{existing_wslenv}:{extra}" if existing_wslenv else extra

        cmd = [str(exe), f"--capture={win_out}", f"--lang={lang}"]
        if size:
            cmd.append(f"--size={size}")
        if pages:
            cmd.append(f"--pages={pages}")
        print(f"[Desktop App] Running capture (--lang={lang}, anonymous fixture)...")
        if dry_run:
            print("  DRY RUN:", " ".join(cmd))
            print(f"  WOW_FOREVER_DIR={win_fixture}")
            return 0
        subprocess.run(cmd, env=env, check=True)

        out_dir.mkdir(parents=True, exist_ok=True)
        # The report says which pages failed and why a screenshot is missing; it stays out of the curated folder.
        report = shots_tmp / "report.json"
        if report.is_file():
            if all_pages:
                shutil.copy2(report, out_dir / report.name)
            for error in json.loads(report.read_text(encoding="utf-8")).get("screenshotErrors", [])[:3]:
                print(f"  ERROR {error}", file=sys.stderr)
        captured = sorted(p for p in shots_tmp.iterdir() if p.suffix.lower() == ".png")
        wanted = [p.name for p in captured] if all_pages else DEFAULT_APP_PAGES
        copied = 0
        for name in wanted:
            src = shots_tmp / name
            if not src.is_file():
                print(f"  SKIP {name} (not emitted in this run)")
                continue
            dst = out_dir / name
            shutil.copy2(src, dst)
            with Image.open(dst) as img:
                w, h = img.size
            size_kb = dst.stat().st_size / 1024.0
            print(f"  SAVED {dst.name} ({w}x{h}, {size_kb:.0f} KB)")
            copied += 1
        print(f"[Desktop App] Done: {copied} screenshots saved to {out_dir}")
        return 0 if copied > 0 else 1


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Capture and collect screenshots for WoW Tools Forever & addons.")
    parser.add_argument("target", choices=["app", "gph", "wtf", "all"], help="Which project to capture/collect")
    parser.add_argument("--wow-dir", type=Path, default=None, help="WoW Forever directory")
    parser.add_argument("--account", default=None, help="Specific WTF/Account/<NAME> folder")
    parser.add_argument("--out", type=Path, default=None, help="Override output directory (single target only)")
    parser.add_argument("--padding", type=int, default=24, help="Crop padding around addon frames in pixels")
    parser.add_argument("--no-crop", action="store_true", help="Keep full-screen addon screenshots")
    parser.add_argument("--size", default="", help="Desktop app window size WxH (default: the app's own)")
    parser.add_argument("--pages", default="", help="Desktop app: capture only these pages (comma separated)")
    parser.add_argument("--lang", choices=["en", "de"], default="en", help="Desktop app capture language")
    parser.add_argument("--all-pages", action="store_true", help="Copy every page captured by the desktop app")
    parser.add_argument("--build", action="store_true", help="Rebuild desktop app .exe before capturing")
    parser.add_argument("--dry-run", action="store_true", help="Show planned actions without writing files")
    args = parser.parse_args(argv)

    wow_dir = args.wow_dir or default_wow_dir()
    targets = ["app", "gph", "wtf"] if args.target == "all" else [args.target]
    if args.out and len(targets) > 1:
        parser.error("--out can only be used with a single target (app, gph, or wtf)")

    rc = 0
    for target in targets:
        if target == "app":
            out_dir = args.out or (REPO_ROOT / "docs" / "screenshots")
            rc |= capture_desktop_app(out_dir, args.lang, args.all_pages, args.build, args.dry_run, args.size, args.pages)
        else:
            out_dir = args.out or ADDON_SPECS[target]["default_out"]
            res = collect_addon(target, wow_dir, args.account, out_dir, args.padding, args.no_crop, args.dry_run)
            if args.target != "all":
                rc |= res
    return rc


if __name__ == "__main__":
    sys.exit(main())
