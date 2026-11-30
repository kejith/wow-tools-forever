# Combat Engine (`sim/`)

The combat engine (`github.com/kejith/wow-tools-forever/sim`) is a data-driven per-class simulator for World of Warcraft: Forever. It is compiled into `wowtools` and directly into the desktop app binary.

## Architecture

- **`sim/db2` & `sim/internal/tables`:** Downloads and caches WoW Forever DB2 CSVs from wago.tools (`scripts/cache` or `WOW_TOOLS_CACHE`). `Table.RequireCols` validates required schema columns when building a catalog.
- **`sim/catalog`:** Builds spell catalogs per class, rank chains (`enUS` reference names + `SpellClassMask` + `SpellLevels`), talent curves (`TraitDefinition` -> `TraitDefinitionEffectPoints` -> `CurvePoint`), and shared area-spell linking (`LinkPeriodicTrigger`, `LinkAreaDummyPulse`).
- **`sim/talents`, `sim/enchants`, `sim/itemsets`, `sim/internal/wowdb`:** Generic aura decoding (shared in `sim/internal/wowdb/aura.go`) plus curated Forever rules in `sim/data/overrides.json` and `sim/data/threat.json`.
- **`sim/engine`:** Pure compute engine:
  - **Closed-form steady-state solver** (`cycle.go`, `lp.go`): evaluates maintenance spells (DoTs, HoTs, debuffs, cooldowns), fillers, standby recovery spells, and mana converters (`Life Tap`, `Dark Sacrifice`).
  - **Discrete cast-by-cast & Monte-Carlo player** (`play.go`, `mc.go`, `procs.go`): plays rotations event-by-event with deterministic expectation (`Play`) or parallel Monte-Carlo trials (`RunMC`, using per-worker `playScratch` state).
  - **Melee/ranged auto-attacks & pets** (`attack.go`, `pet.go`): shared white-hit table (`autoAttackDPS`) for melee/ranged DPS and Warlock/Hunter pet models.
  - **Healing demand planner** (`demand.go`): LP-based spell mix across demand tiers (light, steady, heavy, burst, group) accounting for the 5-second rule and outgrown heal rank bonus loss.
  - **Tank survivability & threat** (`tank.go`): EHP, armor DR, avoidance, block, crit/crush tables, incoming DTPS, and TPS (matched by spell `BaseID` with English name fallback so localized clients like `deDE` match accurately).
- **`sim/classes/<class>`:** Class-specific spell definitions, area spell preparation, and candidate rotation generators for all 9 Classic/Forever classes (`druid`, `hunter`, `mage`, `paladin`, `priest`, `rogue`, `shaman`, `warlock`, `warrior`).
- **`sim/run`:** Unified entry point (`run.Run`, `run.Input`, `run.Output`) dispatching via `classRegistry` (`sim/run/registry.go`), computing baseline metrics, batch item/stat deltas, rotation situations (`situations.go`), heal tables (`healtable.go`), damage tables (`damagetable.go`), and coverage/tooltip checks.
- **`sim/tools/enginebundle`:** Bridges SavedVariables snapshots (`WoWToolsForever.lua`) to `run.Input`, resolving spec, gear deltas, enchants, set bonuses, buffs, raid/world buff presets, and spellbook tooltip verification.

## Forever-Specific Mechanics

- **Zero miss floor (`MIN_MISS = 0`):** Once spell hit reaches the miss chance (4/5/6/17% for +0/+1/+2/+3 levels), no residual 1% miss remains.
- **Shared ratings:** Forever uses unified hit/crit ratings (`ITEM_MOD_HIT_RATING_SHORT`, `ITEM_MOD_CRIT_RATING_SHORT`).
- **Outgrown heal ranks:** Heal ranks lose 5% healing bonus per caster level beyond `MaxLevel + 12` (clamped to `[0, 1]`).
- **Trait-table talents:** Exact per-rank values come from `TraitDefinition` + `TraitDefinitionEffectPoints` + `CurvePoint` with fallback to `SpellEffect.EffectBasePoints`.

## Testing & Verification

```bash
cd sim
go vet ./...
go test -race -count=1 ./...
```

- `sim/bridge/golden_test.go` verifies every bridge command against `sim/bridge/testdata/golden.json.gz`.
- `sim/internal/i18n/i18n_test.go` walks the Go AST to verify 100% English/German translation parity and placeholder consistency.
- Real-cache integration tests (`sim/run/casters_test.go`, `sim/run/physical_test.go`) automatically select the newest cached DB2 build in `scripts/cache` when present and skip cleanly otherwise.
