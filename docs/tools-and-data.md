# Tools, Data & Companion Integrations

## `wowtools` CLI (`sim/cmd/wowtools`, `sim/cli`, `sim/tools/*`)

All desktop app calculations are exposed as both JSON bridge commands (`wowtools bridge <cmd>`) and human-readable CLI reports (`wowtools <cmd>`). Every command accepts `--wow <folder>`, `--lang auto|en|de`, and `--json`.

| Package | Purpose |
| --- | --- |
| `sim/tools/upgrades` | AH + owned gear upgrade scoring, knapsack shopping list optimizer, and multi-source BiS catalog/ranking (`bis_catalog.go`, `bis_addons.go`, `bis_db2.go`). |
| `sim/tools/writs` | Crafting writs (net silver per reputation) and trade crates (silver per Merchant's Favor). Embedded item names live in `sim/data/item_names.json`. |
| `sim/tools/recipes` | Crafting profit for known and missing profession recipes, with vendor/drop sources and AH material costs. |
| `sim/tools/enchants` | Combat-engine-backed enchant recommendations per equipped slot, comparing cost per DPS/HPS gain. |
| `sim/tools/consumables` | Optimal fight consumable loadout (flasks, elixirs, food, oils, scrolls, potions, runes) plus level-appropriate recovery items. |
| `sim/tools/trainer` | Trainer check: the class spells and ranks the character could learn at their level (`catalog.MissingTrainerSpells`), each rated by the combat engine against the current spellbook (bridge command `trainer`, shown on Home). |
| `sim/tools/prep` | Raid prep: the readiness checklist for the next dungeon or raid evening (bridge command `prep`, tab "Prep" of the Character page, one entry on Home). It composes `enchants.Compute`, `consumables.Compute` and `trainer.Compute` with the snapshot: empty gear slots, missing enchants the engine recommends (with the gold cost), weapon oil, flask/elixir and food among the buffs on the character, the recommended consumables counted for an evening (potions and runes per fight, timed buffs per renewal, at most twice an hour) against bags and bank, durability, free bag slots, unspent talent points, unlearned trainer ranks and the two primary profession slots. Every check has a weight; the Prep percent is the weighted score of the checks that have data. A check whose data the snapshot or a tool lacks is left out with its reason (`skipped`), never guessed: the repair bill and trainer prices are not exported. The missing consumables with a price form the shopping list (`shopping.items`), which the app sends as the custom consumables list of the addon. `Evaluate` is pure (tool answers + snapshot in, report out) and tested on made-up answers; `TestComputeFixture` runs the whole command on the anonymous test characters. |
| `sim/tools/rotations` | Situation-based rotation guides (quick, standard, max/free-mana, boss, endurance, multi-target, healer demand ladder). |
| `sim/tools/damage` & `sim/tools/healing` | Per-rank spell tables (DPS/DPM, HPS/HPM, effective coefficients, outgrown bonus loss) and stat weights. |
| `sim/tools/combatlog` | Parses `WoWCombatLog*.txt` (`parse.go`), aggregates casts/uptimes/DPS (`aggregate.go`), and compares actual fights against the combat engine. `coach.go` is the Fight coach (bridge command `combatcoach`): per fight and for the whole log it finds idle gaps over 1.5 s, DoT/debuff uptime on the main target, DoTs refreshed too early, channels cut short, cast counts against the rotation plan, mana spent/regained and when it ran dry (healers: overheal; tanks: damage taken and own buffs, only if the events allow), prices every shortfall in DPS with the engine's per-cast numbers, and ranks at most six findings. Tests use a hand-written synthetic log (`coach_test.go`). |
| `sim/tools/goldperhour` | Parses `GoldPerHourDB` (`goldperhour.go`, `wealth.go`, `activity.go`): live sessions, wealth history, always-on loot/zones, dungeon runs, top drops, AH sales, and cashflow ledger. |
| `sim/tools/pricehistory` & `sim/tools/marketsync` | Auctionator local price history merged with optional community sync snapshots (`ah.sane.run`). |
| `sim/tools/ingame` | Generates `Interface\AddOns\WoWToolsForever\AppData.lua` with per-character in-game lists, tooltips, Auctionator shopping lists, and vendor alerts. |
| `sim/tools/icons` | Resolves and caches WoW item/spell icons from DB2/wago.tools. |

### The upgrade package (`sim/tools/upgrades/compute.go`)

- **Choice:** a knapsack over one option per slot group (`bestPackage`: ring and trinket pairs, main hand + off hand as a combination), then units that add nothing on top of the rest are dropped, then a local search valued as a whole set: per round the one best move (another option of a group, a group dropped, a set bundle), until no move improves the package, `packageRounds` at most. A move raises the value or lowers the cost without lowering the value.
- **Buying order:** built from the top. What is owned comes first, then always the purchase that adds the most per gold on top of the rows above it, valued as a set (gains of single swaps do not add up: the hit cap, a mana budget). When a main hand and an off hand replace a two-hander, the off hand never comes before the main hand, and the two are also offered as one purchase (the main hand alone is often worse than the two-hander, so its row can be negative; the window marks it "paired swap"). Each row's `gain` and `cumGain` are those of stopping at that row.
- **Not in it:** the BiS package (`bis_package.go`) keeps its own order (biggest gain first) and its own three search rounds.

### Alt gear (`sim/tools/upgrades/altgear.go`, bridge command `altgear`)

`Compute` with `Options.AltGear` rates what the character's other characters on the same realm and faction hold (bags, bank) or wear, against what the character wears, with the same engine and set tracking as the AH upgrades. It needs no price scan and answers rows instead of slot lists: `gain`, `gainPct`, `slotName`, `replaces`, `from`, `source` (`bags`, `bank`, `equipped`), `transferable` and, for the best sendable piece of a slot, `best`. Rows that can be sent come first, each group by gain; the Home page lists the `best` ones as free "Alt gear" actions above everything with a price. A piece is not sendable (`ItemBound`) when the snapshot flags it `bound`, its tooltip says soulbound or binds on pickup, its bind type is on pickup, or it is worn and not of bind type 0 (equipping binds "on equip" and "on use" pieces); it stays in the answer with `transferable=false` and is shown apart. What the character holds itself shadows an alt's copy. Gains are against the current gear and do not add up within a slot. Not covered: bound-to-account pieces (the snapshot does not say), other realms, mail delay, class- or race-locked items beyond the tooltip's class line.

## Shared Foundations (`sim/internal/`)

- **`sim/internal/game`:** Locates `_forever_`, account folders, SavedVariables (`WoWToolsForever.lua`, `Auctionator.lua`, `GoldPerHour.lua`), and parses `Config.wtf`.
- **`sim/internal/sv`:** Zero-dependency Lua SavedVariables parser.
- **`sim/internal/snapshot`:** Shared character snapshot helpers (`ClassAllowed`, `LoadVendor`, `ClientBuildLocale`).
- **`sim/internal/i18n`:** Concurrency-safe (`sync.RWMutex`) gettext-style English/German localization (`locale_de.json` embedded).
- **`sim/internal/pyjson` & `sim/internal/pyfmt`:** Deterministic ordered-object JSON serialization (emitting RFC-8259 `null` for `NaN`/`±Inf`) and Python-style named formatting.

## MCP Server (`server/wow_mcp.py`)

Exposes character SavedVariables (`WoWToolsForever.lua`) to MCP clients via `uv run server/wow_mcp.py`. Reads only per-character SavedVariables (`*/*/*/SavedVariables/WoWToolsForever.lua`) to avoid parsing multi-MB account files on every request.

Tools: `list_characters`, `get_character`, `get_equipment`, `get_inventory`, `find_item`, `get_quests`, `check_completed_quests`, `get_reputation`, `get_skills`, `get_talents`.

Tests: `uv run server/test_wow_mcp.py`.

## Companion Addons (Separate Repositories)

- **`kejith/WoWToolsForever`:** Exports character snapshots, spellbooks, gear, bags/bank, quests, reputation, professions, talents, and AH item stats; renders in-game lists and tooltips from `AppData.lua`.
- **`kejith/GoldPerHour`:** Tracks gold/hour sessions, wealth snapshots, always-on loot/zones, dungeon runs, AH sales, and cashflow.
