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
- **Hit of the gear:** the snapshot's `spellHit` and `meleeHit` are `GetSpellHitModifier` and `GetHitModifier`: talents and auras, without the gear's hit rating (the game's character window adds `GetCombatRatingBonus`). `enginebundle.Start` therefore takes the percent the equipped items give (`enginebundle.Gear.Hit`, summed by `upgrades.EquippedStats`) and adds it to both; the Character page shows the same sum (`gearHit` of the `character` answer). Until 3.16.0 the engine rated without it, so hit beyond the cap kept its value. Not added: hit rating from a set bonus (`itemsets` does not tell it from a flat hit aura, which the sheet has).
- **Meals and drinks are no trinkets:** an on-use effect whose cooldown category is eating (11) or drinking (59), on the item effect or on its spell (`SpellCategories`), is skipped by `LoadTrinkets`: its regeneration ends when the character stands up. Some equippable items carry the drink of their level with a cooldown on the item (a tankard), which until 3.16.0 counted as several hundred mana per 5 s in every fight. Without the `SpellCategories` table no on-use item gives regeneration.
- **Outgrown heal ranks:** Heal ranks lose 5% healing bonus per caster level beyond `MaxLevel + 12` (clamped to `[0, 1]`).
- **Trait-table talents:** Exact per-rank values come from `TraitDefinition` + `TraitDefinitionEffectPoints` + `CurvePoint` with fallback to `SpellEffect.EffectBasePoints`.

## Melee and Weapons (engine 0.12)

- **Weapon swaps are weapon states, not stat deltas.** A swap that touches slot 16 or 17 names the weapons afterwards (`run.Evaluation.Weapons`, built by `enginebundle.WeaponSwapFor` from the item records: speed and damage range from the tooltip, two-hander / off-hand weapon / shield from `equipLoc`). The weapons' damage per second is then taken out of the stat delta (`upgrades.engineWeapons`), and the best rotation is picked again for that evaluation. Until 0.11 a swap was `weaponDps` added to the main hand at its old speed, also for an off-hand weapon. An evaluation that only adds stats (`pt:` keys) still uses the delta.
- **White swings** (`engine.meleeSwings`): Forever's miss/dodge/parry table, glancing blows, +19% miss with two weapons, the off hand at half damage, armor, and the talents' percent physical damage (`Mods.SchoolDamagePct[Physical]`: the weapon's numbers come from the item, so the sheet has not counted it).
- **Weapon imbues** (`engine/imbue.go`, `State.MainHandImbue` / `OffHandImbue`): worked out against the weapons of the moment, so they follow a swap. Windfury Weapon: 20% per weapon hit, at most once per 1.5 s, two extra main-hand swings with the rank's attack power on top (333 at rank 4; Elemental Weapons raises it). Flametongue Weapon: per hit `m1/100` Fire damage per second of weapon speed (bounded 1.3 to 4.0) plus 10% of the Fire spell power, as a spell hit. The rotation's weapon abilities (Stormstrike, Lava Lash) trigger them like a white hit. `shaman.SelfBuffs` takes the imbue the snapshot's weapon carried (`character.weaponEnchants`; another temporary enchant such as Rockbiter means none, its attack power is in the sheet); a weapon without one is taken as imbued with Windfury (main hand) and Flametongue (off hand).
- **Buffs counted in swings** (`ProcEffect.Swings`, Flurry: the next 3 swings): on a swing when one of the swings before it triggered them, whatever the weapon speed. Until 0.11 Flurry was a 6 s buff, which favoured fast weapons.
- **Shared cooldowns** (`Spell.CooldownGroup`): Earth, Flame and Frost Shock share `SpellCategories.Category` 19. The spell higher in the priority list takes its casts, the next one gets what is left of the cooldown; the played fight keeps one ready time per group.
- **Costs in percent of the base mana** (`Cost.PctBase` from `SpellPower.PowerCostPct`, `State.BaseMana`): what Forever's newer spells cost (Stormstrike 8%, Arcane Shot 11%, Judgement 6%, ...). Until 0.11 they were free. The base mana is read off the game's own cost of such a spell in the spellbook export (`Character.SpellCosts`), else estimated as the pool minus the intellect's share.
- **Not enough mana for the maintenance:** the mana goes to the spells in the order of their damage (or healing) per mana, a spell that costs nothing is never cut. Until 0.11 everything was cut alike. The played fight still casts by priority.
- **A talent's cast is known only with the talent** (`Catalog.AssumedSpellbook`): Stormstrike and Rage of the Farseer are in the trait tables, so the assumed spellbook has them only with a point in them.

### Enhancement shaman

Rotation candidates (`shaman.ChoicesForSpec`): Stormstrike, Lava Lash (strikes with the off-hand weapon, twice as hard with Flametongue on it; needs an off-hand weapon), Flame Shock, Earth Shock, Searing Totem (Magma Totem against several enemies), white swings. Stormstrike leaves the target taking 20% more from the next Nature spell (`CritDebuff.OnHit`). Rage of the Farseer (+30% attack speed for 25 s every 3 min) counts when the talent is taken.

Not modeled or not verified in the game: an off-hand hit of Stormstrike (spell 410156 exists, the spell text names one strike), Lightning Shield, Frost Shock, Molten Blast, Maelstrom-style procs, whether Windfury's extra swings can trigger themselves, the off hand's half damage for Lava Lash, which imbue the player would really use, and that a shaman may wield two weapons from level 40 without the game saying so (`canDualWield`).

## Testing & Verification

```bash
cd sim
go vet ./...
go test -race -count=1 ./...
```

- `sim/bridge/golden_test.go` verifies every bridge command against `sim/bridge/testdata/golden.json.gz`. It reads the DB2 tables from the cache (downloaded once) but downloads no icon pictures: the icons case stubs the download (`icons.StubFetch`), so its answer does not depend on wago.tools.
- `sim/internal/i18n/i18n_test.go` walks the Go AST to verify 100% English/German translation parity and placeholder consistency.
- Real-cache integration tests (`sim/run/casters_test.go`, `sim/run/physical_test.go`) automatically select the newest cached DB2 build in `scripts/cache` when present and skip cleanly otherwise.
