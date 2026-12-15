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
  - **Tank survivability & threat** (`tank.go`, rules in "Tank and Heal Rules"): EHP, armor DR, avoidance, block, crit/crush tables, incoming DTPS, and TPS (matched by spell `BaseID` with English name fallback so localized clients like `deDE` match accurately).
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

Rotation candidates (`shaman.ChoicesForSpec`): Stormstrike, Lava Lash (strikes with the off-hand weapon, twice as hard with Flametongue on it; needs an off-hand weapon), Flame Shock, Earth Shock, Searing Totem (Magma Totem against several enemies), white swings. Stormstrike leaves the target taking 20% more from the next Nature spell (`CritDebuff.OnHit`). Rage of the Farseer (+30% attack speed for 25 s every 3 min) counts when the talent is taken. Maelstrom Weapon (`Mods.Maelstrom`, `engine.maelstromRow`): landed main-hand hits make charges, five charges are one instant, free Lightning Bolt with the talent's damage per charge; that the talent's number (6 to 10) is charges per minute of swinging is an assumption.

A shaman wields two weapons only when the snapshot says so (`dualWield`): `upgrades.canDualWield` has no level rule for the class, so the AH upgrades never pair two one-handers for a shaman who cannot hold them.

Not modeled or not verified in the game: an off-hand hit of Stormstrike (spell 410156 exists, the spell text names one strike), Lightning Shield, Frost Shock, Molten Blast, Windfury Totem, whether Windfury's extra swings can trigger themselves or add Maelstrom charges, the off hand's half damage for Lava Lash, and which imbue the player would really use.

## Class Audit against the Client Tables (engine 0.13)

Every DPS spec was compared with a published Monte-Carlo simulator and its numbers checked against the DB2 tables. What changed:

- **Talents that are abilities** (`Catalog.TimedAbility`): a talent whose spell is not passive and has a cooldown, or a duration under five minutes, is no longer decoded as a permanent aura (Death Wish, Bestial Wrath, Arcane Power, Presence of Mind, Adrenaline Rush, ...). It is reported as "an ability you use yourself" unless the class registry plays it as a cooldown (`classHandler.cooldowns`: Death Wish, Avenging Wrath 20%, Power Infusion, Lightning Mastery, Rage of the Farseer, Rapid Fire). A cooldown may carry spell modifiers (`OnUseEffect.SpellMods`), spread over the fight by its uptime.
- **Weapon kinds** (`Weapon.Kind`, `Spell.WeaponMask`, `Mods.WeaponDamage` from `SpellEquippedItems`): an ability that needs a kind of weapon is dropped from the rotation when another kind is held (Backstab without a dagger; shots look at the ranged slot), and a weapon specialization counts only for its weapons and schools. Dual Wield Specialization (aura 122) raises the off hand.
- **Combo points** (`engine/combo.go`): finishers are cast as often as the builders pay for (five points each), with Seal Fate, Blood Frenzy, Ruthlessness and Relentless Strikes from the trait tables. The client's per-point values (`EffectPointsPerResource`) replace the former flat scaling of Eviscerate, Rupture, Rip and Ferocious Bite; their attack power shares are Classic's (the client has none). Slice and Dice is kept up from the same points and energy. Instant Poison is the client's proc spell for the level.
- **Costs**: talents lower rage and energy costs through the same modifier as mana (rage in tenths).
- **Cooldowns start when the cast ends** (Mind Blast, Aimed Shot, Chain Lightning): the cast time is part of the cycle, in the closed form and in the played fight.
- **Hunter**: Arcane Shot and Serpent Sting deal the client's base points (no attack power share); Aimed Shot and Multi-Shot share a cooldown (category 2); a shot with a cast time holds the Auto Shot back (`autoShotDelay`); Hunter's Mark adds its ranged attack power; talents that name the Auto Shot's class mask reach it (Mortal Shots).
- **Warrior**: Slam has its 15 s cooldown (no filler); Rend and Execute carry no attack power share; Execute deals its base points and is cast in the last fifth of the fight (`classHandler.executeShare`), alone on all rage when that is better; the breakdown blends both phases (`blendRows`).
- **Paladin**: Seal of Command is the client's proc spell (70% weapon damage as Holy, melee roll, spell power share), assumed 7 times a minute; Judgement deals the damage of the judged seal (Judgement of Command halved, as on a target that is not stunned); Judgement of the Crusader adds its Holy damage in full to weapon strikes and by the coefficient to spells (`State.DamageTaken`); Vengeance stacks five times for 30 s; Exorcism and Holy Wrath left the Retribution rotation (Undead and Demons only).
- **Shaman**: Searing Totem attacks every 2.2 s and the talents of its bolt reach it; Lightning Overload is half a bolt at the talent's chance; Lightning Mastery is a cooldown.
- **Mage**: Fire Vulnerability stacks from Scorch only (`StackProc.TriggerBases`), and Scorch may be cast every 15 s next to another filler; Arcane Blast cast back to back stands at four stacks of its own buff (`Spell.SelfStack`: +400% cost, 48% of the intellect as spell power).
- **Priest**: Improved Mind Flay (each tick 18/35% more than the one before); Power Infusion as a cooldown.
- **Druid**: Moonkin Form's +10% Arcane and Nature damage; Nature's Grace is +10% casting speed for 3 s; the cat's claw damage per level.

Known gaps (reported as "not modeled" by the coverage, or assumptions marked `unverified` in `overrides.json`): Overpower, Deep Wounds, Recklessness and Reckless Swings (warrior); pet talents, Bestial Wrath and Summon Hawk (hunter); Unsealed Wrath and Sanctified Judgement (paladin); Missile Barrage, Pyroblast with Heating Up, Combustion, Arcane Wrath's mana share and weaving Arcane Blast with Arcane Missiles (mage); the Destruction and Demonology kits beyond Shadow Bolt and Immolate (warlock); Shifting Power, Rend and Tear and Eclipse's cast time (druid); Mutilate, Ambush and Adrenaline Rush's energy (rogue); Windfury Totem (shaman). The level-based partial resist and crit suppression against higher-level targets that other simulators assume are not applied: nothing in the client confirms them for Forever.

## Tank and Heal Rules (engine 0.13)

The tank metrics (`engine/tank.go`) and the healing demand plan (`engine/demand.go`) follow these rules. Everything marked *unverified* is an assumption: it has not been checked against a Forever combat log.

**Defense.** The addon exports `defense` from `UnitDefenseSkill` (base plus modifier; the old `UnitDefense` does not exist in Forever). When a snapshot has none (0), the engine takes 5 per level (`State.DefenseSkill`), and a defense delta of gear goes on top of that, not on top of zero. Each point of defense above the level's maximum also adds 0.04% dodge, parry and block (`ApplyDelta`): the character sheet counts them in, a delta does not.

**Attack table** (client `PaperDollFrameStats.lua`, checked for miss, crit and crush):

| Outcome | Rule |
| --- | --- |
| Miss | `5% - 0.04% * (boss skill - defense)`, clamped to 0..100 |
| Crit | `5% + 0.04% * (boss skill - defense)`, clamped to 0..100 (0% at 440 defense against a +3 boss) |
| Crushing blow | from a skill difference of 15 (a +3 boss): `2 * diff - 15`, with the defense counted only up to the level's maximum, so defense above it does not lower it; 0 for bosses below +3. The single roll squeezes it out: it only gets what miss, dodge, parry, block and crit leave of the 100% |
| Dodge, parry, block | the sheet's value (it includes defense above the maximum) minus 0.04% per point the boss's skill is above the level's maximum (0.6% against +3). Parry and block count only for a character who has them |

The old TBC-style rule (crush off at 102.4% table coverage) is gone: the client has no such threshold.

**Effective health (`EHP`).** `health * raw swing / expected swing`: how much raw boss damage the tank lasts, with armor, the table (avoidance, block value, crit, crush) and the unmitigated magic share of a hybrid boss in it. Dodge, parry, block and defense gear therefore raise it. It is capped at 100 times the health pool. `ArmorEHP` keeps the old armor-only number (`health / (1 - armor DR)`). The boss swing sizes (`standard`, `heavy`, `fast`, `magic`) are generic profiles, not measured bosses.

**Threat** (`sim/data/threat.json`, from the client's aura 10 `MOD_THREAT`): Defensive Stance +80% (spell 7376), Bear Form +115% (21178), Righteous Fury +80% on everything and +90% more on Holy attacks (25780; the two are multiplied: *unverified*). Defiance (12792, 7/13/20% by rank from the trait tables, a shield needed) comes through `Mods.ThreatPct` and multiplies the stance, as the client's tooltip of Defensive Stance does. Feral Instinct has no threat effect in Forever (Swipe damage and prowl stealth only) and Improved Righteous Fury lowers damage taken, so neither adds threat. Sunder Armor's flat threat is DB2's spell effect 63 (206 at rank 5). Still *unverified*: the flat threat of Heroic Strike, Revenge, Shield Slam and Cleave and the 1.75 multiplier of Maul and Swipe (the client tables have no threat effect for them; Classic values), the 20% extra threat of Holy Shield (tooltip), and every combined number against a combat log.

**Holy Shield** counts as +30% block (spell 20925, aura 51) at an assumed 85% uptime, and only for a protection paladin who has the talent (`Mods.TalentRanks`) and a shield.

**Overhealing.** Healing in a demand plan is healing that lands: single-target heals lose `DefaultOverhealDirect` (10%), the ticks of a HoT `DefaultOverhealHoT` (20%), shields nothing. `HealSource.OverhealPct` overrides both for any source (negative = none; group heals set their own, 10 to 15%). The percentages are assumptions. The plain `hps` metric of the closed-form solver (`cycle.go`, used to rate gear) is still raw healing, so gear ranking is unchanged; only the demand-based guides (`healing`, `rotations`) show effective numbers.

**Not modeled:** Holy Shield's own damage threat, tank-specific avoidance from talents beyond the sheet, block value from strength changes in a delta, and rating conversion of defense, dodge, parry and block rating on items: the item stats are added as skill points and percent without a rating divisor (*unverified*; the client text says "defense rating").

## Open Questions

- **Haste and the GCD / channel length.** Whether haste shortens the global cooldown and channeled spells in Forever is *unverified*. The snapshots of three characters (a warlock, a priest and a shaman) all show 15% spell haste, and Wrack is 75% of the warlock rotation, so the answer moves that spec's numbers by a large amount. The engine does not change its haste or GCD handling until this is settled. A combat log settles it: cast Shadow Bolt and a channel (Drain Life) on a target dummy with and without a known haste value and compare `SPELL_CAST_START` to `SPELL_CAST_SUCCESS` times (cast time) and the time between two instant casts (GCD) with the sheet's haste from `UnitSpellHaste`; the channel length is the time from `SPELL_CAST_SUCCESS` to the last `SPELL_PERIODIC_DAMAGE` tick.
- **Dodge, parry and block and the defense double count.** The tank table assumes the exported `GetDodgeChance`, `GetParryChance` and `GetBlockChance` already include the defense above the level's maximum, as the client's defense tooltip says. If they do not, the avoidance of a tank with defense gear is understated.
- **Defense and avoidance rating.** Whether item "defense rating", "dodge rating" and so on are ratings with a divisor in Forever (like hit and crit), or skill points and percent.
## Talent Point Optimizer (`sim/tools/talents`, bridge command `talents`)

Rates every talent point of a character on its gear and searches the re-specs that gain the most of the default metric (`run.DefaultMetric`: DPS, HPS for healers).

- **Tree**: the legal space comes from the trait tables (`LoadTree`: TraitNode, TraitNodeEntry, TraitEdge, TraitNodeGroupXTraitNode, TraitNodeGroupXTraitCond, TraitCond; downloaded into the cache like the other tables), not from the old Talent/TalentTab tables. A node is available when the points spent in the rows above reach the row's condition (the node's own points do not count) and when its prerequisite nodes are at maximum rank; edges are oriented by their Y position because the tables list some twice or reversed. Choice nodes cannot be moved. The snapshot lists only talents with points, so the exported groups give the three spec trees and `TraitDefinition.SpellID` maps talents to nodes.
- **Value of a point** (`Searcher.Points`): the metric one point less and one more, from `run.Prepare` on the real input with the candidate's talent ranks. Talents that are part of the character sheet (hit, crit, attributes, spell power from intellect, ...) are applied as a stat delta (`talents.SheetChange`), as the snapshot's sheet already contains them. Talents whose sheet effect has no delta are `unknown`.
- **Kinds** (from the coverage): `exact`, `partial` (some effects modeled: a lower bound), `unknown` ("not modeled, value unknown") and `none` (cannot change the metric: range, threat, a spell the rotation never casts). Points are only taken from `exact` or `none` talents and only go into `exact` or `partial` ones; `none` talents are flagged "no effect" in the plan because they may matter outside the model.
- **Search** (`Searcher.Search`): a hill climb over single-point and whole-transfer moves (and unspent points), at most five moves, within a time budget of a few seconds on all cores; the character's spec stays the biggest tree. Candidates per round are ordered by the single-point values and then rated by the engine.
- **Not given**: the gold cost of a re-spec (no table has it). A move is a modeled gain, not a guarantee: values come from the engine's fight, not from the game.

## Testing & Verification

```bash
cd sim
go vet ./...
go test -race -count=1 ./...
```

- `sim/bridge/golden_test.go` verifies every bridge command against `sim/bridge/testdata/golden.json.gz`. It reads the DB2 tables from the cache (downloaded once) but downloads no icon pictures: the icons case stubs the download (`icons.StubFetch`), so its answer does not depend on wago.tools.
- `sim/internal/i18n/i18n_test.go` walks the Go AST to verify 100% English/German translation parity and placeholder consistency.
- Real-cache integration tests (`sim/run/casters_test.go`, `sim/run/physical_test.go`) automatically select the newest cached DB2 build in `scripts/cache` when present and skip cleanly otherwise.
