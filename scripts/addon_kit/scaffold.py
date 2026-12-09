#!/usr/bin/env python3
"""Scaffold a new WoW Forever addon repository with shared theme, i18n, tests, and CI."""
from __future__ import annotations

import argparse
import pathlib
import shutil

KIT_DIR = pathlib.Path(__file__).resolve().parent


def write(path: pathlib.Path, content: str):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def scaffold(name: str, title: str, slash: str, out_dir: pathlib.Path, cf_id: str | None = None):
    slash_clean = slash if slash.startswith("/") else "/" + slash
    slash_key = name.upper()
    db_var = f"{name}DB"

    cf_line = f"## X-Curse-Project-ID: {cf_id}\n" if cf_id else ""
    write(
        out_dir / f"{name}.toc",
        f"""## Interface: 16001
## Title: {title}
## Notes: {title} for World of Warcraft: Forever.
## Notes-deDE: {title} für World of Warcraft: Forever.
## Author: kejith
## Version: 0.1.0
## SavedVariables: {db_var}
{cf_line}
Locales.lua
Theme.lua
{name}.lua
""",
    )

    shutil.copyfile(KIT_DIR / "ui_theme.lua", out_dir / "Theme.lua")

    write(
        out_dir / "Locales.lua",
        f"""local _, ns = ...

local deDE = {{
    ["{title}"] = "{title}",
    ["Ready. Use {slash_clean} to toggle."] = "Bereit. Nutze {slash_clean} zum Umschalten.",
}}

local active = (GetLocale() == "deDE") and deDE or {{}}
ns.L = setmetatable(active, {{
    __index = function(_, key)
        return key
    end,
}})
""",
    )

    write(
        out_dir / f"{name}.lua",
        f"""local ADDON_NAME, ns = ...
local L = ns.L

local frame = CreateFrame("Frame", "{name}MainFrame", UIParent, "BackdropTemplate")
frame:SetSize(340, 220)
frame:SetPoint("CENTER")
frame:Hide()
ns.Theme.ApplyWindow(frame, L["{title}"], 260, 160)

local body = frame:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
body:SetPoint("TOPLEFT", 12, -36)
body:SetText(L["Ready. Use {slash_clean} to toggle."])
frame.body = body

local events = CreateFrame("Frame")
events:RegisterEvent("ADDON_LOADED")
events:SetScript("OnEvent", function(_, event, arg1)
    if event == "ADDON_LOADED" and arg1 == ADDON_NAME then
        {db_var} = {db_var} or {{}}
        ns.db = {db_var}
    end
end)

function ns.Toggle()
    if frame:IsShown() then
        frame:Hide()
    else
        frame:Show()
    end
end

SLASH_{slash_key}1 = "{slash_clean}"
SlashCmdList["{slash_key}"] = function()
    ns.Toggle()
end

ns.frame = frame
""",
    )

    write(
        out_dir / ".gitignore",
        """__pycache__/
*.pyc
*.zip
.release/
""",
    )

    write(
        out_dir / ".pkgmeta",
        f"""package-as: {name}

ignore:
  - README.md
  - GEMINI.md
  - tests
  - docs
  - .github
""",
    )

    write(
        out_dir / ".github" / "workflows" / "release.yml",
        f"""name: Release

on:
  push:
    branches: [main]

permissions:
  contents: write

jobs:
  test-and-package:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: astral-sh/setup-uv@v5
      - run: uv run tests/test_addon.py
      - name: Extract version
        id: ver
        run: |
          v=$(grep -m1 '^## Version:' {name}.toc | sed 's/^## Version:[[:space:]]*//')
          echo "version=$v" >> "$GITHUB_OUTPUT"
          echo "tag=v$v" >> "$GITHUB_OUTPUT"
      - name: Tag if new version
        id: tag
        run: |
          if git rev-parse "v${{{{ steps.ver.outputs.version }}}}" >/dev/null 2>&1; then
            echo "created=false" >> "$GITHUB_OUTPUT"
          else
            git tag "v${{{{ steps.ver.outputs.version }}}}"
            git push origin "v${{{{ steps.ver.outputs.version }}}}"
            echo "created=true" >> "$GITHUB_OUTPUT"
          fi
      - name: Package & publish
        if: steps.tag.outputs.created == 'true'
        uses: BigWigsMods/packager@v2
        env:
          CF_API_KEY: ${{{{ secrets.CF_API_KEY }}}}
          GITHUB_OAUTH: ${{{{ secrets.GITHUB_TOKEN }}}}
""",
    )

    write(
        out_dir / "tests" / "test_addon.py",
        f"""#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["lupa"]
# ///
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
KIT = ROOT.parent / "wow" / "scripts" / "addon_kit"
if KIT.is_dir():
    sys.path.insert(0, str(KIT))
from wow_harness import WoWHarness, check_locale_parity


def test_load_and_toggle():
    h = WoWHarness(locale="deDE")
    ns = h.load_toc(ROOT, "{name}")
    h.fire_event("ADDON_LOADED", "{name}")
    assert ns.frame.IsShown() is False
    h.run_slash("{slash_key}")
    assert ns.frame.IsShown() is True
    h.run_slash("{slash_key}")
    assert ns.frame.IsShown() is False


def test_locales_parity():
    missing, unused = check_locale_parity(ROOT)
    assert not missing, f"missing German keys: {{missing}}"
    assert not unused, f"unused German keys: {{unused}}"


if __name__ == "__main__":
    test_load_and_toggle()
    test_locales_parity()
    print("All {name} addon tests passed.")
""",
    )


def main() -> int:
    ap = argparse.ArgumentParser(description="Scaffold a WoW Forever addon repository.")
    ap.add_argument("--name", required=True, help="Addon folder / TOC name (e.g. MyAddon)")
    ap.add_argument("--title", default="", help="Display title (defaults to --name)")
    ap.add_argument("--slash", required=True, help="Primary slash command (e.g. /myaddon)")
    ap.add_argument("--out", required=True, help="Target directory")
    ap.add_argument("--cf-id", default=None, help="Optional CurseForge project ID")
    args = ap.parse_args()

    out = pathlib.Path(args.out).resolve()
    scaffold(args.name, args.title or args.name, args.slash, out, args.cf_id)
    print(f"Scaffolded WoW Forever addon {args.name} at {out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
