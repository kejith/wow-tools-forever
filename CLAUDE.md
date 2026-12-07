# WoW Tools Forever

Workspace for World of Warcraft: Forever tools: the Wails desktop app (`app/`), the Go combat engine & calculation CLI (`sim/`), the community AH sync server (`syncserver/`), and the character MCP server (`server/`).

## Core Rules

- **Language:** Answer the user in **German**. Everything versioned (code, comments, commit messages, documentation, app/script texts) must be in **English** (German exists only in translation catalogs).
- **Public repository privacy:** This repository (`kejith/wow-tools-forever`) and its companion addon repos (`kejith/WoWToolsForever`, `kejith/GoldPerHour`) are **public**. Never commit account numbers, usernames, hostnames, private filesystem paths, or personal character names. Machine-specific details belong in `CLAUDE.local.md` (gitignored).
- **Releases:** Releases are automated via GitHub Actions. Bump `app/VERSION` (or `## Version:` in an addon `.toc`), commit, and push to `main`. Do not create tags or releases manually unless a workflow failed.

## Repository Layout

| Directory | Contents | Reference Doc |
| --- | --- | --- |
| `sim/` | Go module (`wowtools`): combat engine (`engine/`, `catalog/`, `classes/*`, `run/`), DB2 loader (`db2/`), SavedVariables parser (`internal/sv`), i18n (`internal/i18n`), all analytical tools (`tools/*`), bridge (`bridge/`), CLI (`cli/`). | [docs/combat-engine.md](docs/combat-engine.md), [docs/tools-and-data.md](docs/tools-and-data.md) |
| `app/` | Go + Wails Windows desktop app (`app/*.go`, `app/installer/installer.nsi`) and plain-JS ES module UI (`app/renderer/`). Embeds `sim/bridge` directly into the single `.exe`. | [docs/desktop-app.md](docs/desktop-app.md) |
| `syncserver/` | Standalone Go + PostgreSQL service for community AH price history sync (on by default in the app, opt-out) (`ah.sane.run`). | [docs/syncserver.md](docs/syncserver.md) |
| `server/` | Python (`uv`) MCP server (`wow_mcp.py`) serving exported `WoWToolsForever.lua` character snapshots. | [docs/tools-and-data.md](docs/tools-and-data.md) |
| `scripts/` | Build/utility scripts (e.g. `build_bis_catalog.py`), test fixtures (`scripts/fixtures/`), and local DB2 cache (`scripts/cache/`, gitignored). | [docs/tools-and-data.md](docs/tools-and-data.md) |
| `docs/` | Modular architecture documentation and archived migration notes (`docs/archive/go-migration.md`). | — |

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

## Verification Commands

Run the relevant checks before finishing changes:

```bash
# Combat engine, tools, bridge golden tests, i18n
cd sim && go vet ./... && go test -race -count=1 ./...

# Desktop app Go backend & i18n
cd app && go vet ./... && go test -race -count=1 ./...

# Desktop app renderer syntax, i18n parity, Wails bindings & helpers
cd app && find renderer -name '*.js' -print0 | xargs -0 -n1 node --check && node --test renderer.test.js

# Windows executable cross-compile (from Linux/WSL or Git Bash)
cd app && ./build.sh --source

# Community AH sync server
cd syncserver && go vet ./... && go test -race -count=1 ./... && go build -o /tmp/ahsync ./cmd/ahsync && rm -f /tmp/ahsync

# MCP server
uv run server/test_wow_mcp.py
```

## CI & Releases

- `.github/workflows/ci.yml` runs `.github/workflows/build.yml` on every push to `main` and every pull request. On `main`, if `app/VERSION` has no matching `v<version>` tag yet, CI creates the tag and triggers `release.yml`.
- `.github/workflows/build.yml` tests `app/`, `sim/`, `syncserver/`, `app/renderer/` (`node --check` + `renderer.test.js`), and `server/test_wow_mcp.py` on Ubuntu (with `-race`) and Windows, builds the NSIS Windows installer (`app/build.sh --installer`), runs a silent install/capture smoke test, and uploads artifacts.
- Companion addons (`kejith/WoWToolsForever`, `kejith/GoldPerHour`) are packaged via `BigWigsMods/packager` and released from their own repositories.
