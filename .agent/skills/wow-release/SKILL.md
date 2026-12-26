---
name: wow-release
description: Standardized, privacy-safe release workflow for wow-tools-forever and companion WoW Forever addons (WoWToolsForever, GoldPerHour, Scoopify, Ravenpost), including the pictures and texts of their CurseForge pages. Use when the user asks to commit, bump version, publish, or release.
---

# WoW Ecosystem Release Workflow

Never create tags or GitHub releases by hand: on a push to `main` with a new version GitHub Actions tags it and publishes to GitHub and CurseForge. Before every push read the diff: English only (German only in translation catalogs), no private paths, account IDs or character names.

## Scoopify and WoWToolsForever

1. Validate changed `.toc`/`.lua` files with `wow:wow_toc_validate` and `wow:wow_lua_lint` if available.
2. Renew the CurseForge page (below), write the notes for players under `## [Unreleased]` in `CHANGELOG.md`, commit both.
3. `just release patch|minor|X.Y.Z -m "<title>"` runs all checks, raises the version, commits and stops before the push; `--dry-run` changes nothing. Read the diff and the notes it prints.
4. Only when the user wants it published: `just release --publish` pushes, waits for the release run (minutes: run it in the background, do not poll) and prints the `store-status` report.
5. The CurseForge page follows by itself (below).

The addons load the command and the picture tool from `scripts/addon_kit` of the checkout `../wow`: keep it on a current `main`.

## GoldPerHour and Ravenpost

They collect work on `beta`, the command refuses there. Follow "Releases" in the README of GoldPerHour (`just stack`) or the `CLAUDE.md` of Ravenpost. CurseForge page and report are the same.

## Desktop App

Run `just check`, raise `app/VERSION` (SemVer), commit, push to `main` (never force). Check once with `gh run list --limit 3` that the workflow started and report its URL; do not poll or `sleep`. Read logs (`gh run view <id> --log-failed`) only if it fails.

## CurseForge Page (addons only)

The page has no API, so the scheduled task `curseforge-pflege` of the desktop app changes it in the user's Chrome after each release (skill `curseforge-page`). It uploads what is on `main`, so with **every** addon release:

- Run `just store` and look at each picture it renewed. If it stops at an unknown method or a missing texture, extend the simulated client or the export in `build/gameart` (see `docs/curseforge.md`), do not skip the picture.
- Adapt `docs/curseforge-description.md` when a function was added, changed or removed. A new window or function worth showing gets its own picture in `scripts/store_images.py`.
- Pictures and text reach `main` with the release: the description loads its pictures from there.
- Scoopify and WoWToolsForever share the simulated client in `scripts/addon_kit/store/` here: after a change to it run `just store` in both.

After the push a Stop hook asks the session to start the task; it also runs daily after the GoldPerHour train. End the release with one sentence on what will change on the page (`just store-status`). Only if the task cannot run (Ravenpost is not looked after yet), give the user the pictures by file name, their folder as `wslpath -w docs/store`, and a changed description as a whole in a code block.
