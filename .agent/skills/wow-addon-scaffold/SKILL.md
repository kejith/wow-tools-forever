---
name: wow-addon-scaffold
description: Scaffold a new WoW Forever addon repository using the shared addon dev-kit (GoldPerHour/WTF dark theme, Locales.lua parity, Lupa test harness, .pkgmeta, and CurseForge GitHub Actions release pipeline).
---

# New WoW Forever Addon Scaffold

Use the shared dev-kit in `scripts/addon_kit/` instead of hand-writing boilerplate from scratch:

## 1. Generate Addon Skeleton
```bash
python3 scripts/addon_kit/scaffold.py \
  --name MyAddon \
  --title "My Addon" \
  --slash /myaddon \
  --out ../MyAddon \
  [--cf-id <CurseForgeProjectID>]
```
This creates:
- `<Name>.toc` (`Interface: 16001`, English + `Notes-deDE`)
- `Locales.lua` (gettext-style `enUS` + `deDE` catalog)
- `UI.lua` (canonical WoW Tools Forever / GoldPerHour dark gold-accent window style, resizable & compact)
- `<Name>.lua` (SavedVariables, slash commands, event dispatcher)
- `tests/test_addon.py` (reuses `wow_harness.py` Lupa harness + automatic locale parity check)
- `.pkgmeta`, `.gitignore`, `.github/workflows/release.yml` (BigWigsMods/packager)

## 2. Verify Immediately
```bash
cd ../MyAddon && uv run tests/test_addon.py
python3 ../wow/scripts/privacy_check.py --repo ../MyAddon --all
```
- Also run `wow:wow_toc_validate` and `wow:wow_lua_lint` (requires `WOW_ADDON_PATH` pointing to your local addon checkout root).
- Add `GEMINI.md` to `.git/info/exclude` (never commit local paths) and install the shared pre-commit hook via `just install-hooks`.
