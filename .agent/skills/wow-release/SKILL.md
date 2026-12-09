---
name: wow-release
description: Standardized, privacy-safe release workflow for wow-tools-forever and companion WoW Forever addons (WoWToolsForever, GoldPerHour, Scoopify). Use when the user asks to commit, bump version, publish, or release.
---

# WoW Ecosystem Release Workflow

Follow this exact sequence whenever releasing `wow-tools-forever` or a companion addon (`WoWToolsForever`, `GoldPerHour`, `Scoopify`).

## 1. Pre-Flight Verification
- In `wow-tools-forever`: run `just check` (includes `go vet`, `go test -race`, renderer syntax + i18n parity, MCP tests, and `privacy_check.py --all`).
- In a companion addon repo: run `uv run tests/test_addon.py` and `python3 ../wow/scripts/privacy_check.py --repo . --all`.
- If `wow:wow_toc_validate` and `wow:wow_lua_lint` are available, validate changed `.toc`/`.lua` files.

## 2. Version Bump
- `wow-tools-forever`: update `app/VERSION` (SemVer: patch for fixes, minor for features).
- Companion addon: update `## Version:` in `<Addon>.toc`.
- Do **not** manually create git tags or GitHub releases — GitHub Actions creates `v<version>` and publishes installers/zips (and CurseForge updates via `BigWigsMods/packager`) automatically on push to `main`.

## 3. Commit & Push
- Verify `git diff --cached` contains only English versioned text (German only in translation catalogs) and zero private paths, account IDs, or personal character names.
- Commit with a concise English message summarizing the release.
- Push to `main` (never force-push).

## 4. Non-Blocking CI Check
- Do **not** poll `gh run list` in a loop and never use `sleep`.
- Check once (`gh run list --limit 3`) to confirm the workflow started and report the run URL to the user. Only inspect logs (`gh run view <id> --log-failed`) if a run fails.
