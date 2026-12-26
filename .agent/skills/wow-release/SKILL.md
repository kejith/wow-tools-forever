---
name: wow-release
description: Standardized, privacy-safe release workflow for wow-tools-forever and companion WoW Forever addons (WoWToolsForever, GoldPerHour, Scoopify, Ravenpost), including what has to be replaced by hand on their CurseForge pages. Use when the user asks to commit, bump version, publish, or release.
---

# WoW Ecosystem Release Workflow

Follow this exact sequence whenever releasing `wow-tools-forever` or a companion addon (`WoWToolsForever`, `GoldPerHour`, `Scoopify`, `Ravenpost`). GoldPerHour and Ravenpost collect work on `beta`: follow the "Releases" section of their README or CLAUDE.md for the branch.

## 1. Pre-Flight Verification
- In `wow-tools-forever`: run `just check` (includes `go vet`, `go test -race`, renderer syntax + i18n parity, MCP tests, and `privacy_check.py --all`).
- In a companion addon repo: run `just check` and `python3 ../wow/scripts/privacy_check.py --repo . --all`.
- If `wow:wow_toc_validate` and `wow:wow_lua_lint` are available, validate changed `.toc`/`.lua` files.

## 2. CurseForge Page (addons only)
The page has no API: the user replaces pictures and text by hand and relies on being told. So with **every** addon release:
- Run `just store`. It repaints `docs/store/*.jpg` from the addon's own interface code and names the renewed files. Look at each renewed picture. If it stops at an unknown method or a missing texture, extend `scripts/store/` or the export in `build/gameart` (see `docs/curseforge.md`), do not skip the picture.
- Adapt `docs/curseforge-description.md` when a function was added, changed or removed. A new window or function worth showing gets its own picture in `scripts/store_images.py`.
- Pictures and text go into the release commit: the description loads its pictures from `main`.
- `scripts/store/` is the same in Scoopify and WoWToolsForever except `scene.py`: apply changes to both.

## 3. Version Bump
- `wow-tools-forever`: update `app/VERSION` (SemVer: patch for fixes, minor for features).
- Companion addon: update `## Version:` in `<Addon>.toc`.
- Do **not** manually create git tags or GitHub releases — GitHub Actions creates `v<version>` and publishes installers/zips (and CurseForge updates via `BigWigsMods/packager`) automatically on push to `main`.

## 4. Commit & Push
- Verify `git diff --cached` contains only English versioned text (German only in translation catalogs) and zero private paths, account IDs, or personal character names.
- Commit with a concise English message summarizing the release.
- Push to `main` (never force-push).

## 5. Non-Blocking CI Check
- Do **not** poll `gh run list` in a loop and never use `sleep`.
- Check once (`gh run list --limit 3`) to confirm the workflow started and report the run URL to the user. Only inspect logs (`gh run view <id> --log-failed`) if a run fails.

## 6. Report the CurseForge Page (addons only)
Run `just store-status` and end the release with these three points, also when nothing changed:
1. What changed, in two or three sentences.
2. Which pictures of `docs/store` to replace on CurseForge, by file name, or that all stay. Always give the local folder to upload from, as the path the Windows file dialog takes (`wslpath -w docs/store`), not only a GitHub link.
3. Whether the description changed; if so, the whole text of `docs/curseforge-description.md` in a code block, ready to paste.
