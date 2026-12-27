# WoW Tools Forever

Workspace for World of Warcraft: Forever tools: the Wails desktop app (`app/`), the Go combat engine & calculation CLI (`sim/`), and the character MCP server (`server/`). The community AH sync server the app talks to (`ah.sane.run`, client in `app/marketsync.go`) is not part of this repository; see `CLAUDE.local.md`.

## Core Rules

- **Language:** Answer the user in **German**. Everything versioned (code, comments, commit messages, documentation, app/script texts) must be in **English** (German exists only in translation catalogs).
- **Public repository privacy:** This repository (`kejith/wow-tools-forever`) and its companion addon repos (`kejith/WoWToolsForever`, `kejith/GoldPerHour`) are **public**. Never commit account numbers, usernames, hostnames, private filesystem paths, or personal character names. Machine-specific details belong in `CLAUDE.local.md` (gitignored).
- **Releases:** Releases are automated via GitHub Actions. Bump `app/VERSION` (or `## Version:` in an addon `.toc`), commit, and push to `main`. Do not create tags or releases manually unless a workflow failed.
- **CurseForge pages:** The companion addons keep the pictures (`docs/store`) and the text (`docs/curseforge-description.md`) of their project page in their repository. With every addon release renew them (`just store`); after the release a scheduled task brings the page up to date in the user's Chrome (skills `wow-release` and `curseforge-page`).

## Repository Layout

| Directory | Contents | Reference Doc |
| --- | --- | --- |
| `sim/` | Go module (`wowtools`): combat engine (`engine/`, `catalog/`, `classes/*`, `run/`), DB2 loader (`db2/`), SavedVariables parser (`internal/sv`), i18n (`internal/i18n`), all analytical tools (`tools/*`), bridge (`bridge/`), CLI (`cli/`, `cmd/wowtools`, `cmd/wowdev`). | [docs/combat-engine.md](docs/combat-engine.md), [docs/tools-and-data.md](docs/tools-and-data.md) |
| `app/` | Go + Wails Windows desktop app (`app/*.go`, `app/installer/installer.nsi`) and plain-JS ES module UI (`app/renderer/`). Embeds `sim/bridge` directly into the single `.exe`. | [docs/desktop-app.md](docs/desktop-app.md) |
| `server/` | Python (`uv`) MCP server (`wow_mcp.py`) serving exported `WoWToolsForever.lua` character snapshots. | [docs/tools-and-data.md](docs/tools-and-data.md) |
| `scripts/` | Build/utility scripts (`build_bis_catalog.py`, `screenshots.py`, `symbols.py`, `privacy_check.py`, `addon_kit/`), test fixtures (`scripts/fixtures/`), and local DB2 cache (`scripts/cache/`, gitignored). | [docs/tools-and-data.md](docs/tools-and-data.md) |
| `docker/dev/` | Development container (`docker-compose.yml`, encrypted auth bundle, never committed). | [docs/dev-container.md](docs/dev-container.md) |
| `docs/` | Modular architecture documentation, shared agent playbook ([docs/agent-knowledge.md](docs/agent-knowledge.md)), and archived migration notes (`docs/archive/go-migration.md`). | [docs/agent-knowledge.md](docs/agent-knowledge.md) |

## Game Paths & Environment

- Default WoW Forever path: `C:\Program Files (x86)\World of Warcraft\_forever_` on Windows, `/mnt/c/Program Files (x86)/World of Warcraft/_forever_` on Linux/WSL (`WOW_FOREVER_DIR` overrides everywhere).
- Account SavedVariables: `_forever_\WTF\Account\<Account>\SavedVariables` (`Auctionator.lua`, `GoldPerHour.lua`, `WoWToolsForever.lua`).
- Character SavedVariables: `_forever_\WTF\Account\<Account>\<Realm>\<Char>\SavedVariables\WoWToolsForever.lua`.
- Client locale: `SET textLocale` in `_forever_\WTF\Config.wtf` (`deDE` -> German, all others -> English).

## Localization (Gettext Style)

English text is the key in source code; German translations live in dedicated catalogs and are verified by automated tests:

| Component | Helper | German Catalog | Test |
| --- | --- | --- | --- |
| `sim/` | `i18n.T(...)`, `i18n.Mark(...)` | `sim/internal/i18n/locale_de.json` | `cd sim && go test ./internal/i18n` |
| `app/` (Go) | `t(...)` | `app/locale_de.go` | `cd app && go test ./...` |
| `app/renderer/` | `t(...)`, `mark(...)`, `data-i18n*` | `app/renderer/locales/de.js` | `cd app && node --test renderer.test.js` |

Every localization test fails on missing German entries, unused entries, placeholder mismatches, or German umlauts outside catalogs.

## MCP Servers

| Server | Purpose |
| --- | --- |
| `wow-forever` | Character data from `WoWToolsForever.lua` (`list_characters`, `get_character`, `get_equipment`, `get_inventory`, `find_item`, `get_quests`, `check_completed_quests`, `get_reputation`, `get_skills`, `get_talents`). Always note `snapshot_age`. |
| `everloot` | Forever game knowledge (items, NPCs, quests, vendors, maps, AH market values, talents, guilds). Start with `answer_sources`. |
| `wow` | Addon development reference (`WOW_DEFAULT_FLAVOR=forever`): Lua API, Blizzard UI, CVars, icons/atlas, Lua lint, TOC/XML validation. |

## Developer Tooling & Verification Commands

Prefer the task runner (`justfile`) and the `wowdev` diagnostic CLI over manual shell chains or ad-hoc Python one-liners. See [docs/agent-knowledge.md](docs/agent-knowledge.md) for WoW Forever DB2/theorycraft rules and token-saving workflows.

```bash
# Fast iteration check (<5s: skips TestGolden & -race)
just check-fast

# Full verification (sim: -race -short, then all tests; app with -race, renderer checks, MCP server, privacy scan)
just check

# Full verification across this repo + companion addons & sync server
just check-all

# Cross-compile Windows executable from source & print/run launch command
just build-win

# Diagnostic CLI (DB2, SavedVariables, combat engine explain/audit/diff, i18n)
just dev db2 spell "Shadow Bolt"
just dev db2 talent "Shadow Mastery"
just dev sim explain --char <Char> --item <ID> [--vs <ID>]
just dev sim audit --char <Char>
just dev i18n check

# Symbol outline (Go/Lua/JS) before reading large files
python3 scripts/symbols.py sim/engine/play.go
```

Manual equivalents if `just` is unavailable:

```bash
cd sim && go vet ./... && go test -short ./...           # fast (skips TestGolden, about 6 s)
cd sim && go vet ./... && go test -race -short -count=1 ./... && go test -count=1 ./...   # full (TestGolden without -race)
cd app && go vet ./... && go test -race -count=1 ./...
cd app && find renderer -name '*.js' -print0 | xargs -0 -n1 node --check && node --test renderer.test.js
cd app && ./build.sh --source
uv run server/test_wow_mcp.py
```

## CI & Releases

- `.github/workflows/ci.yml` runs `.github/workflows/build.yml` on every push to `main` and every pull request. On `main`, if `app/VERSION` has no matching `v<version>` tag yet, CI creates the tag and triggers `release.yml`.
- `.github/workflows/build.yml` tests `app/`, `sim/`, `app/renderer/` (`node --check` + `renderer.test.js`), and `server/test_wow_mcp.py` on Ubuntu (with `-race`) and Windows, builds the NSIS Windows installer (`app/build.sh --installer`), runs a silent install/capture smoke test, and uploads artifacts.
- Companion addons (`kejith/WoWToolsForever`, `kejith/GoldPerHour`) are packaged via `BigWigsMods/packager` and released from their own repositories.
