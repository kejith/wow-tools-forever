# WoW Tools Forever

[![CI](https://github.com/kejith/wow-tools-forever/actions/workflows/ci.yml/badge.svg)](https://github.com/kejith/wow-tools-forever/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/kejith/wow-tools-forever)](https://github.com/kejith/wow-tools-forever/releases/latest)

Tools for World of Warcraft: Forever: a desktop app, an MCP server and a command line tool that evaluate character data, auction house scans and professions.

The data comes out of the game through two addons, each in its own repository:

| Addon | Repository | What it does |
| --- | --- | --- |
| WoWToolsForever | [kejith/WoWToolsForever](https://github.com/kejith/WoWToolsForever) | exports character, equipment, bags, bank, quests, reputation, professions, talents and auction house items into its SavedVariables; shows the app's lists in the game |
| GoldPerHour | [kejith/GoldPerHour](https://github.com/kejith/GoldPerHour) | gold per hour sessions, wealth history, always-on loot/zones, dungeon runs, auction house sales and cashflow tracking |

The game writes SavedVariables to disk only on `/reload` or logout. The app, the command line tool and the MCP server read them from there.

App, command line tool and addons work with an English and a German game client and use the client's language. Names that come from the game (items, zones, professions) are always in the language of the client.

## Desktop app

### Install

Download `WoW-Tools-Forever-Setup-<version>.exe` from the [latest release](https://github.com/kejith/wow-tools-forever/releases/latest) and run it. It installs for your Windows user only, without administrator rights, into `%LOCALAPPDATA%\Programs\WoW Tools Forever`. The installer is not code signed, so Windows SmartScreen asks once ("More info", then "Run anyway").

From version 2.0.0 on the installed app updates itself: it asks GitHub for a newer release when it starts and every six hours, downloads the installer in the background, compares it with the release's `SHA256SUMS.txt` and installs it when you close the app (or right away with "Restart and update" on the "Setup" page, where the switch "download and install updates automatically" also turns this off). Version 1.12.0 and older are updated by running the new installer once; they were built with Electron and installed into another folder, so uninstall the old "WoW Forever Tools" once under Windows Settings > Apps (settings and downloaded data stay).

The app brings everything it needs; nothing else is installed. Its window is Microsoft Edge WebView2, which is part of Windows 10 and 11. It fetches game tables and item icons from wago.tools when a page first needs them. It finds the game by itself (a running client, the usual install folders on every drive); if it cannot, the "Setup" page has a folder picker.

### Pages

- **Home:** what to do next with the selected character, by occasion: how ready it is for the next dungeon or raid evening and which checks are open, what costs nothing (gear in the bags or on other characters, spell ranks at the trainer), what brings the most for its gold (gear and enchants), and the best consumables for the next fight. Below it all characters of the account.
- **Setup:** Is WoW Forever running? Are WoWToolsForever and GoldPerHour installed and current (install and update with one click)? How old are the auction house scan, the item export and the character snapshots? Which lists did the app send into the game, and has the game loaded them? Requests to the addon (item export, read all items again, character snapshot), community price history sync (`ah.sane.run`, on by default, can be turned off), and automatic app updates.
- **Character:** the character window as in the game: stats, equipment with points, enchants, talents.
- **Raid prep (tab "Prep" of the Character page, percent and open checks on Home):** a readiness checklist for the next dungeon or raid evening: empty gear slots, missing enchants and their cost, weapon oil, flask and food, the consumables the evening needs against bags and bank (one click puts what is missing on the shopping list), durability, free bag slots, unspent talent points, unlearned trainer ranks and professions, summed up as a weighted Prep percent (`sim/tools/prep`).
- **Rotations:** situation-based rotation guides from the combat engine (quick, standard, maximum/free-mana, boss, endurance, multi-target packs, and healer demand ladders) with step rules and cast timelines (`sim/tools/rotations`). The tab "Spell values" has every heal and damage spell and rank with its numbers per second and per mana, and what a point of each stat adds (`sim/tools/healing`, `sim/tools/damage`).
- **Upgrades (AH upgrades & BiS list):** what to buy within your budget, or everything better than your gear, from the auction house and owned gear; next to the list the chosen item is compared with the worn one, stat by stat. Plus a filterable Best-in-Slot list across quests, dungeons, raids, professions, vendors, reputation, PvP, and world drops (`sim/tools/upgrades`). Gear your other characters hold or wear that you could be sent is rated the same way and ranked first, since it is free ("Gear for your alts"; soulbound pieces are listed apart).
- **Enchants:** combat-engine-backed enchant recommendations per equipped slot, comparing cost per DPS/HPS gain (`sim/tools/enchants`).
- **Consumables:** what flasks, elixirs, buff food, weapon oils, scrolls, potions and runes add to your DPS or HPS in a fight, which of them exclude each other, and the best set of those you can get now; on a second tab everything by value: the strongest potions, food, drinks, bandages and buffs for the level (`sim/tools/consumables`). The pages "Upgrades" and "Rotations" can rate with the set ("with consumables").
- **Writs:** the cheapest crafting writ per tier, net of the coin pouch, and the trade crates by silver per Merchant's Favor (`sim/tools/writs`).
- **Professions:** profit per craft of the recipes you know, and missing recipes that pay more, with the source and price of the recipe (`sim/tools/recipes`).
- **Price history:** historical auction house prices per item from local Auctionator scans and optional community price sync (`sim/tools/pricehistory`, `sim/tools/marketsync`). Filter by the auction house's categories (class, subclass from the game's `ItemSubClass` table, slot) and compare up to eight items in one chart, in prices or as the change since each one's first day.
- **Combat log:** compares your real fights from `WoWCombatLog*.txt` against the combat engine (`sim/tools/combatlog`). The Fight coach ranks what cost you most (idle gaps, DoT uptime, early refreshes, cut channels, casts below the rotation plan, running out of mana) with a DPS estimate and a concrete action per line.
- **Gold per hour:** one overview of the session, the sources of the gold, the last sessions and the wealth of the account, with a detail page behind each: live sessions, account & character wealth history, always-on loot/farm zones, dungeon runs, top drops, auction house sales, cashflow balance, and addon settings (`sim/tools/goldperhour`).

The app watches `WTF\Account` and reloads as soon as the game writes SavedVariables.

### Addons

Both addons are also on CurseForge ([WoW Tools Forever](https://www.curseforge.com/wow/addons/wow-tools-forever), [GoldPerHour Forever](https://www.curseforge.com/wow/addons/goldperhour-forever)) and can be installed with the CurseForge app or with WowUp (the CurseForge edition, or "Install from URL" with the GitHub address). Use one way per addon, so two updaters do not overwrite each other.

On the "Setup" page, "Install addon" downloads the newest GitHub release of the addon, keeps it in the app's data folder and copies it to `_forever_\Interface\AddOns`. "Check for updates" asks GitHub right away, otherwise the app asks every 15 minutes at most. Without a network it installs the release it downloaded last.

By hand: unpack the zip of the latest release ([WoWToolsForever](https://github.com/kejith/WoWToolsForever/releases/latest), [GoldPerHour](https://github.com/kejith/GoldPerHour/releases/latest)) into `_forever_\Interface\AddOns`. Log in once and open the bank once.

How app and addon talk: addons cannot write files or use the network. The app puts a request into `Interface\AddOns\WoWToolsForever\AppRequest.lua` (or `…\GoldPerHour\AppRequest.lua`). The game loads the file on the next `/reload`, the addon runs the request once and reports the result through its SavedVariables. An addon update also needs only a `/reload`, even with new files or new SavedVariables.

### Lists in the game

**One fight for all pages:** Home, Upgrades, Rotations and Consumables rate for the same fight. The bar above the results picks a typical one (quick kill, normal, boss, long, several enemies); "Adjust" opens length, enemy level, buffs, movement and the rest.

**One shopping list:** the list at the right edge holds the upgrades and consumables of the character, with the sum against its gold. It starts as what the app recommends; "+ List" in a row adds an item, "Send to the game" hands all of it to the addon.

What the pages find is also available in the game, through the WoW Tools Forever addon (1.7 or newer):

- **A window** (`/wtf`, minimap icon, or it opens with the auction house) with the tabs Shopping (AH upgrades and consumables), Crafting (writs, trade crates, professions) and Prices (price history). A click on a row searches the auction house for the item; a shift-click puts its link into the chat or the search box.
- **Auctionator shopping lists** "WoW Tools Forever: …", one per list, with the rows the app suggests buying.
- **Tooltip lines** on the items of the lists, for example the gain of an upgrade or the profit of a recipe.
- **A chat line at vendors** that sell a recipe worth buying.

The app writes the lists for every character into `Interface\AddOns\WoWToolsForever\AppData.lua` whenever the game has saved (`sim/tools/ingame`); the game loads the file on the next `/reload`. After a new auction house scan that takes two: the first `/reload` saves the scan for the app, the second loads the new lists. The "Setup" page shows what was sent and whether the game has loaded it, and has "Send now" and the switch for sending automatically.

### Language

The language follows the game client (`SET textLocale` in `WTF\Config.wtf`): German for a German client, English for every other one. If the game is not found, the language of Windows decides. The select box at the bottom left overrides it (Automatic, English, Deutsch).

### Settings

`%APPDATA%\wowmcp-app\settings.json` (create it if you need it):

| Key | Meaning |
| --- | --- |
| `wowDir` | the `_forever_` folder (the "Setup" page sets it; the app also finds it by itself). The environment variable `WOW_FOREVER_DIR` does the same. |
| `language` | `auto` (default), `en` or `de` |
| `sendToGame` | `false`: do not write the lists for the game by itself (the switch on the "Setup" page) |
| `autoUpdateAddons` | `false`: do not update installed addons by itself while the game is closed (the switch on the "Setup" page) |
| `addonSources` | install an addon from a local checkout instead of the release: `{ "goldperhour": "<folder>", "wowtoolsforever": "<folder>" }`. The environment variables `GOLDPERHOUR_ADDON_DIR` and `WOWTOOLSFOREVER_ADDON_DIR` do the same. |

## Command line

Everything the app computes is Go code in `sim/`; the app has it built in, and the command line tool `wowtools`
prints the same as reports. Build it from a checkout with [Go](https://go.dev/dl/): `cd sim`, then
`go build -o wowtools ./cmd/wowtools` (`wowtools.exe` on Windows).

| Command | Purpose |
| --- | --- |
| `wowtools writs --char <name>` | best writ per tier and the trade crates (`--top 3`, `--owned-at-ah-price`) |
| `wowtools upgrades --char <name>` | equipment upgrades from the auction house and your own gear (`--max-price <gold>`, `--profile leveling\|dungeon`, `--sort gain\|price`, `--preview 4`, `--top 3`, `--engine on\|off`) |
| `wowtools enchants --char <name>` | best enchants per equipped slot from the combat engine |
| `wowtools recipes --char <name>` | profit per recipe (`--profession Alchemy`, `--top 15`) |
| `wowtools consumables --char <name>` | the strongest potions, food, bandages and buffs for the level, and the best set of consumables for a fight (`--top 5`, `--all-buffs`, `--fight-seconds 60`) |
| `wowtools rotations --char <name>` | what to cast in which fight, from the combat engine (`--fight-seconds 60`, `--consumables`) |
| `wowtools damage --char <name>` | the rotation for the most damage and the one for a long fight, every damage spell with its DPS, and stat weights (`--all-ranks`, `--fight-seconds 60`) |
| `wowtools healing --char <name>` | every heal and shield rank with its healing per second and per mana, and stat weights |
| `wowtools combatlog --char <name>` | what the character really did in the newest combat log, next to the combat model (`--fight N`) |
| `wowtools pricehistory` | price history of the items in Auctionator's database (`--item 2447`) |
| `wowtools ingame` | what the WoW Tools Forever addon shows in the game, per character; `--write` puts it into the addon folder |
| `wowtools goldperhour` | GoldPerHour sessions, as JSON |
| `wowtools bridge status` | what the app sees, as JSON (`wowtools bridge --list` names the commands) |

Every command takes `--wow <folder>` (default: `WOW_FOREVER_DIR`, else `C:\Program Files (x86)\World of
Warcraft\_forever_`). The reports print a table, or JSON with `--json`, and take `--lang auto|en|de` (default:
the language of the game client; `WOW_TOOLS_LANG` sets it for all commands; `ingame` always writes the client's
language into the game). `wowtools --help` lists every command.

Before running them: scan the auction house with Auctionator, open every profession window once, then `/reload`. Prices are the lowest buyout of the last scan, not live offers.

## MCP server

`server/wow_mcp.py` serves the character data to Claude and other MCP clients. It needs uv; `mcp` and `lupa` are installed by `uv run`.

**Claude Code:**

```
claude mcp add --scope user wow-forever -- uv run C:\path\to\wow-tools-forever\server\wow_mcp.py
```

**Claude Desktop** (`%APPDATA%\Claude\claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "wow-forever": {
      "command": "uv",
      "args": ["run", "C:\\path\\to\\wow-tools-forever\\server\\wow_mcp.py"]
    }
  }
}
```

If WoW Forever is installed somewhere else, set `WOW_FOREVER_DIR` to the `_forever_` folder (in Claude Desktop with `"env": {"WOW_FOREVER_DIR": "..."}`).

| Tool | Content |
| --- | --- |
| `list_characters` | all exported characters |
| `get_character` | level, XP, gold, zone and coordinates, guild, PvP rank, combat stats |
| `get_equipment` | equipment with item level, stats, enchant ID, durability |
| `get_inventory` | bags and bank, totalled per item or per slot (`detailed`) |
| `find_item` | item search by name or ID over all characters |
| `get_quests` | quest log with objectives, progress, quest text, rewards |
| `check_completed_quests` | whether given quest IDs are turned in |
| `get_reputation` | reputation with progress within the current standing |
| `get_skills` | professions and all skill lines (weapons, languages) |
| `get_talents` | points per talent tree, learned talents, Legacy trees |

Limits:

- The data is as fresh as the last `/reload` or logout. Every answer carries `snapshot_age`.
- The bank can only be read while it is open and keeps that state until the next visit.
- No snapshot is taken in combat; it follows when the fight ends.

## Development

A ready-made environment with every tool below, in Docker: [docs/dev-container.md](docs/dev-container.md).

```
cd app
./build.sh --source
"build/bin/WoW Tools Forever.exe"
```

The app is one Windows exe built with Go and [Wails](https://wails.io): its window is WebView2 (part of Windows 10 and 11) showing the page in `app/renderer/` (plain JavaScript, ES modules, embedded in the exe), and the Go code in `app/` does everything else. All numbers come from the bridge (`sim/bridge`, Go), which is built into the same exe: the app starts itself as `"WoW Tools Forever.exe" bridge <command>` for every calculation. `build.sh` needs Go and runs in Git Bash on Windows or in WSL and Linux (cross-compiled, no C compiler needed); the exe started with `--source` finds the checkout above itself. Without `--source` it behaves like the installed app.

| Check | Command |
| --- | --- |
| App: addon install, release download, update, translations | `cd app && go vet ./... && go test -race ./...` |
| Page: syntax, translations, the calls into the app | `cd app && find renderer -name '*.js' -print0 \| xargs -0 -n1 node --check && node --test renderer.test.js` (Node, no packages) |
| wowtools: calculations, reports, the app's JSON, translations, combat engine | `cd sim && go vet ./... && go test -race -short ./... && go test ./...` |
| MCP server | `uv run server/test_wow_mcp.py` |
| Screenshots of every page | `"app/build/bin/WoW Tools Forever.exe" --capture=captures` (into `app/captures`; add `--lang=de` for German) |
| The Windows installer | `cd app && ./build.sh --installer` (needs NSIS 3) |

No test needs the game. The Go tests read the game tables of the test folder (`scripts/fixtures/forever`) from `scripts/cache`; the first run downloads them from wago.tools.

### Translations

English is the language of the code. A text is written in English where it is used and translated in a catalog; a missing entry falls back to English.

| Part | Mark a text | German catalog | Test |
| --- | --- | --- | --- |
| wowtools | `i18n.T("…")`, `i18n.Mark("…")` from `sim/internal/i18n` | `sim/internal/i18n/locale_de.json` | `cd sim && go test ./internal/i18n` |
| App (Go) | `t("…")` from `app/i18n.go` | `app/locale_de.go` | `cd app && go test ./...` |
| App, window | `t('…')`, `mark('…')` from `app/renderer/i18n.js`; `data-i18n` in `index.html` | `app/renderer/locales/de.js` | `app/renderer.test.js` |

The tests fail when a text has no German entry, when an entry is no longer used or when the placeholders differ. For another language add a catalog and its code to the language lists of `sim/internal/i18n`, `app/i18n.go` and `app/renderer/i18n.js`.

### Releases

Releases are automatic. Raise the version in `app/VERSION` and push to `main`:

1. CI runs the tests on Linux and Windows, builds the Windows installer, installs it and starts the installed app once against test data.
2. If the version has no tag yet, CI creates the tag `v<version>` and starts the release workflow.
3. The release workflow builds the installer again from the tag and publishes it as a GitHub release, with a checksum and the commits since the last release.

A tag pushed by hand (`git tag v<version> && git push origin v<version>`) starts the same release workflow. The tag must match the version in `app/VERSION`.

Once the SignPath settings exist, the release workflow also signs the app, the uninstaller and the installer: [docs/code-signing.md](docs/code-signing.md).

The addons are released the same way from their own repositories, and from there also to CurseForge and Wago Addons once the project ids and API tokens are set (see the README of each addon). CurseForge and Wago host addons only, so the desktop app is published here on GitHub.

## Code signing policy

Free code signing provided by [SignPath.io](https://signpath.io/), certificate by [SignPath Foundation](https://signpath.org/). See [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md) for details on signed artifacts, build provenance, roles, and privacy.

## License

Licensed under the [GNU General Public License v3.0](LICENSE).
