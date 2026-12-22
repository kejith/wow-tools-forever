# Desktop App (`app/`)

The desktop app is a single Windows executable built with Go and [Wails](https://wails.io) (WebView2), embedding the plain-JS ES module UI (`app/renderer/`) and the full `sim/` bridge directly into the binary.

## Architecture

- **Single binary (`app/main.go`, `app/bridge.go`):** When invoked as `"WoW Tools Forever.exe" bridge <cmd>`, the binary executes `sim/bridge` in-process and exits. The GUI invokes itself via `runBridge` with a concurrency semaphore (`maxConcurrentBridges = 4`) and context cancellation on shutdown.
- **File watcher (`app/watcher.go`):** Watches `WTF\Account` for WoW SavedVariables writes (`/reload` or logout) with quiet-window debouncing, tracks `Auctionator.lua` changes across multi-file saves, pushes live reload events to the frontend, triggers in-game `AppData.lua` regeneration, and schedules community market sync uploads.
- **Addon management (`app/addon.go`, `app/releases.go`):** Installs and updates `kejith/WoWToolsForever` and `kejith/GoldPerHour` from GitHub releases (or local checkouts via `addonSources` / `WOWTOOLSFOREVER_ADDON_DIR` / `GOLDPERHOUR_ADDON_DIR`). Requests are written atomically to `AppRequest.lua` and executed by the addon on `/reload`.
- **Self-updater (`app/update.go`, `app/installer/installer.nsi`):** Checks GitHub `releases/latest` on startup and every 6 hours, downloads the NSIS installer verified against `SHA256SUMS.txt` (and GitHub asset digest when present), and applies silent per-user updates on quit or restart.
- **Community market sync (`app/marketsync.go`):** Background sync with `https://ah.sane.run`, on by default (opt-out: the switch on the Setup page or `"marketSyncEnabled": false` in `settings.json`; capture mode never syncs) (manifest fetch, snapshot/day gzip download, local day pruning, and debounced Auctionator scan uploads).
- **Item filters (`app/filters.go`):** Persists excluded item IDs and categories (e.g. `pvp`) in `settings.json` and passes them to `upgrades`, `altgear`, `bis`, and `ingame` bridge calls.
- **Game folder (`app/wowdir.go`):** finds `_forever_` from a running client and the usual install folders on every drive, adopts it when the saved folder is no game folder, and offers a folder picker (`ChooseWowDir`).
- **Addon auto-update (`app/addonauto.go`):** installed addons follow their releases at the start and every 3 hours while the game is closed (opt-out `autoUpdateAddons`); a first install and local checkouts are never touched.
- **Atomic writes (`writeFileAtomic` in `app/app.go`):** Settings, caches, metadata, verified downloads, and addon Lua payloads are written via temp file + rename to avoid half-written files on crash.

## Renderer (`app/renderer/`)

Zero-dependency ES modules using native DOM APIs and CSS custom properties:

- **`core.js`:** Shared state, view persistence (`localStorage`), monotonic render-cancellation tokens (`nextRenderToken` / `isCurrentRender`), formatting (`money`, `moneyText`, `signed`, `signedMoney`, `versionLt`), tooltip registry (`tipAttr`, `resetTips`), and automatic icon hydration (`MutationObserver`).
- **`i18n.js` & `locales/de.js`:** Gettext-style translations (`t`, `mark`, `data-i18n*`).
- **`wails.js`:** Thin wrapper around `window.go.main.App.*` bindings.
- **`pages/`:**
  - `home.js`, `connection.js` (the Setup page), `character.js`, `writs.js`, `recipes.js`, `enchants.js`, `consumables.js`, `talents.js` (the "Talents" tab of the Character page: bridge command `talents`, value of every talent point and the best re-spec), `prep.js` (the "Prep" tab of the Character page: bridge command `prep`, the readiness checklist with its shopping list; Home shows the percent and the open checks), `rotations.js` with its tab "Spell values" from `damage.js` and `healing.js`, `combatlog.js` (the Combat log page; below the fight summary a "Fight coach" card loads asynchronously through bridge command `combatcoach` and is cached per character: ranked findings with a red/yellow/green dot, a scope select for one fight or the whole log, and detail tables for pauses, casts against the plan, debuff uptime, channels, mana and, if the events allow, healing or damage taken), `pricehistory.js`.
  - `goldperhour.js` + `pages/gph/{overview.js,shared.js,tabs.js,rates.js,settings.js}`: no tab bar but an overview of four boxes; `state.gph.view` names the detail page that is open.
  - `fight.js`: the fight every combat page is rated for (`state.fight`), the bar above the results (`fightBar`, `bindFightBar`) and its options for the bridge (`fightOptions`). `consumables`, `prep` and `enchants` only know its length and the enemy level (`basic: true`).
  - `shopping.js`: the shopping lists of the character (recommendation or the user's own), the shared loaders of their data (`loadUpgrades`, `loadConsumables`) and the "+ List" button. `cart.js` draws them as the list at the right edge of Home, Character, Upgrades and Consumables; below 1240 px it lies over the page.
  - `upgrades.js` + `pages/upgrades/{shared.js,ah.js,alt.js,bis.js}`.

Pages lay themselves out by the width of `#content` (`@container`), not of the window, because the shopping list takes part of it.

## Build, Capture & Verification

```bash
# Cross-compile Windows exe from Linux/WSL (no cgo required)
cd app && ./build.sh --source

# Go tests & vet (including i18n AST parity and race detector)
cd app && go vet ./... && go test -race -count=1 ./...

# Renderer syntax check + i18n/binding/helper tests (Node, zero npm packages)
cd app && find renderer -name '*.js' -print0 | xargs -0 -n1 node --check && node --test renderer.test.js
```

For headless visual regression checks on Windows, launch the built `.exe` with `--capture=<dir> --wow=<fixture> --lang=en` to render pages to PNG screenshots.
`--pages=combatlog,home` limits a capture run to those pages. `scripts/screenshots.py app` copies `scripts/fixtures/forever` and lays `scripts/fixtures/forever-coach` (a longer, invented combat log of three fights for the Combat log page and its Fight coach) over it; the golden tests read only the first folder.
