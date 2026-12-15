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
- **Haste shortens cast times and the GCD, not channels or ticks.** Settled with a combat log (see "Validation against Combat Logs"): with 15% spell haste a 2.0 s cast takes 1.74 s, the GCD between two instants is 1.30 s (1.5 s without haste), while channel lengths and the tick periods of channels and DoTs stay as they are. `engine.GCDOf` scales a spell's GCD by `1 + haste` (not under 1.0 s, which no log has reached; physical abilities ignore spell haste); `Shape` already scaled the cast time and left channels and periods alone. Before this the GCD was fixed at 1.5 s.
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
- **Warlock pet and Demonic Sacrifice**: a warlock rotation has no pet unless one is chosen (`Fight.PetKind`: `imp`, `succubus`, `felhunter`). Sacrificed (`sacrifice-shadow`, `sacrifice-fire`, `sacrifice-other`, plain `sacrifice` = both schools) means no pet damage and +15% damage of one school (`engine.IsSacrifice`, `engine.SacrificeSchools`, applied in `ApplyRaidPreset`). `enginebundle.Start` decides it (`enginebundle/pet.go`, `resolvePet`): a pet the caller names (CLI `--pet`, app option; `none` counts as a choice) always wins; otherwise a warlock whose snapshot lists a sacrifice buff among `character.buffs` is rated sacrificed with the school of the buff (`SacrificeBuffs`: 18789 Burning Shadow = shadow, 18791 Touch of Fire = fire, 18790 Fel Stamina and 18792 Fel Energy = no damage; the ids and schools are checked against the DB2 tables by `TestSacrificeBuffsMatchDB2`); with no buff nothing changes. The snapshot's spell power does not include the buff (it is a damage-done aura, not spell power). `wowdev sim audit` and `explain` print the choice as an assumption line (`pet: sacrificed (buff 18789 active), +15% shadow damage`, `pet: imp (chosen)`, `pet: none (assumed)`; also `assumptions` in the JSON), and the coverage marks the Demonic Sacrifice talent as used (`sacrifice`) when the fight is sacrificed. A warlock who sacrificed was rated 15% too low before the buff was read. The Felhunter's and Voidwalker's buffs give mana regeneration and stamina, which the model does not count; the pet is gone all the same.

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

## Validation against Combat Logs

What the model was compared with, what matched, what was fixed and what stays unverified. Tools: `wowtools combatlog` (per-spell table of a log next to the model's numbers; the model is run on the character's snapshot with the log's spell power and, for a log from before the character's current level, at the level its casts show, see "Level of a log" below) and ad-hoc reading of the raw lines. No names from the logs are kept here.

**Logs that exist.** Two real Forever logs (build 1.60.1) of one level 60 Affliction warlock are in the game's `Logs` folder: 2026-11-20 (leveling and dungeon, 113 fights, 44 min in combat, spell power 209 to 231 in the log, 15% haste during about half of it) and 2026-11-27 (a dungeon, 4 fights of 32 to 73 s plus one short, spell power 343 to 365, no haste). A third file in the user's documents folder is a *retail* Midnight (12.0.1) Mythic+ log of a group of five (Shadow Priest, Beast Mastery Hunter, Protection Paladin, Frost Mage, Restoration Druid; no warlock, no Forever spell data): it cannot be matched to any Forever character and was not used. There is no Forever log of a healer, a tank or a melee class, so **healing/HPS, tank (EHP, threat, avoidance) and the physical classes are not validated by any log**.

**Log fields.** `SPELL_DAMAGE` and `SPELL_PERIODIC_DAMAGE` carry `amount` (after crit and target modifiers) and `baseAmount` (before crit, what the tooltip shows). The advanced block of a cast carries one spell power value. A crit divided by the same spell's non-crit `baseAmount` gives the crit multiplier.

### Matched

| Check | Log | Model | Note |
| --- | --- | --- | --- |
| Crit multiplier, direct spells | 1.50 (Shadow Bolt, Immolate, Hellfire and Rain of Fire pulses, Death Coil) | `SpellCritBonus` 0.5 | |
| Crit multiplier, DoT and drain ticks | 2.00 (Corruption, Curse of Agony, Siphon Life, Drain Life, Wrack) | 0.5 plus Pandemic 3/3 (+100%) | the talent is `dot_crit` in `overrides.json`; DoT ticks do crit in Forever |
| Cast time with 15% haste | Immolate 2.00 s to 1.74 s (21 and 10 casts), Summon Felsteed 3.0 s to 2.6 s | `castMs / (1 + haste)` | exactly 1/1.15 |
| Channel and tick periods with 15% haste | Wrack, Drain Life, Hellfire: 1.0 s ticks with and without; Curse of Agony 2.0 s, Corruption and Siphon Life 3.0 s (1.5 s while Wrack is channeled), Immolate 3.0 s; a full Wrack channel is 6 ticks either way | not hasted | matches |
| Soul Siphon (Wrack and Drain Life gain 12% per DoT of the caster on the target at 3/3) | Wrack tick 195 / 213 / 234 with 1 / 2 / 3 DoTs on the target | 192.8 / 213.4 / 234.0 | the three points fit within 1% |
| Misses | 0 of 20 casts at +0 levels and 0 of 26 at +1 (2026-11-27); no resists above 0.3% | no miss at the hit cap | no log has +3 targets |

### Per-cast numbers (2026-11-27, no haste, spell power 365 in the log)

The model's per-cast numbers are linear in spell power, so a log can be read as "which shadow spell power does this spell imply". With the log's value taken as the spell power of *every* school the model is 12 to 19% below the log for all shadow spells; with the shadow-only bonus of the snapshot added on top of it (shadow 481, fire 272 to 388: the only way to a consistent picture) the independent spells agree:

| Spell (rank) | Log average (before crit) | Model at shadow 481 | Log / model |
| --- | --- | --- | --- |
| Corruption (6), tick, 95 ticks | 179.4 | 185.4 | -3% |
| Curse of Agony (6), tick, 95 ticks | 127.6 | 133.1 | -4% |
| Siphon Life (4), tick, 63 ticks | 74.6 | 71.6 | +4% |
| Shadow Bolt (9), 3 casts | 714.3 | 729.5 | -2% |
| Wrack (1), tick, 3 DoTs on the target | 233.7 | 234.0 | 0% |
| Drain Life (6), tick, 8 ticks | 170.0 | 146 to 178 (1 to 3 DoTs) | in range |
| Death Coil (3), 1 cast | 702 | 619 | +13% (a single cast) |
| Hellfire (3), pulse, 38 | 214.4 | 216.2 | -1% |
| Immolate (7), hit / tick | 194.2 / 82.1 | 200.4 / 87.4 | -3% / -6% |

Coefficients, base points, Shadow Mastery and the other talent factors of Corruption, Curse of Agony, Siphon Life, Shadow Bolt and Wrack are therefore right to within the sample noise. What the logs cannot tell is the shadow spell power of the moment: the log has one number, the snapshot has one number per school, and they were taken at different times. On 2026-11-20 the same comparison matched with *all* schools at the log's value (Corruption 104.1 / 104.3, Siphon Life 44.1 / 44.6, Rain of Fire 165.0 / 163.0, Hellfire 147.4 / 145.0, Immolate 146.2 / 143.1, Death Coil 449 / 466, Wrack 132.7 / 117.1 and Drain Life 98.5 / 82.0 without the Soul Siphon DoTs). Curse of Agony was 14% below the model that day (66.1 / 77.1), a talent state the logs cannot show. `wowtools combatlog` keeps setting every school to the shift that puts the highest school at the log's spell power.

### Fixed

- **Haste now shortens the GCD of spells** (`engine.GCDOf`, used by `Shape`, Life Tap and mana converters). Before, an instant took 1.5 s at any haste, so instants (Corruption, Curse of Agony, Siphon Life, Death Coil, Life Tap, every instant heal) were cast 15% too rarely with 15% haste. The effect on the three characters that are on the machine: Affliction warlock 515.9 to 529.4 DPS (+2.6%; Wrack, a 6 s channel, is 75% of its time and is not hasted), Discipline priest 170.1 to 173.0 HPS (+1.7%, the best rotation changed to Power Word: Shield, Renew and Lesser Heal), Enhancement shaman unchanged (physical abilities). The synthetic test character of the CLI goldens gains 2.4% DPS in the steady state and 7.6% in a 15 s fight.
- The spellbook tooltip check (`enginebundle.TooltipCheck`) compares the game's cast time with `max(cast, GCD)` of the spell (`run.SpellNumbers.GCDSec`), not with a fixed 1.5 s.

Golden files regenerated for this: `sim/bridge/testdata/golden.json.gz` and `sim/cli/testdata/{consumables-brakk-en,consumables-brakk-value-en,damage-brakk-en,ingame-de,ingame-en,rotations-brakk-de,upgrades-brakk-en}.txt`; every change is the test warlock's DPS with its haste (`hastePct` of the fixture) and the rotation numbers that follow from it.

### Level of a log

The snapshot is of today's character; the log may be from earlier, with fewer ranks and a lower level. `combatlog.LevelOfCasts` takes the highest level a rank cast by the player was learned at (`run.SpellNumbers.Level`; the pet's casts and ranks learned below level 10 do not count, as every level casts the starter ranks). If that is below the snapshot's level, the model is run again at that level (`character.level` of the snapshot is set before the engine starts), the enemy levels in the log are compared with it, and the report prints "The ranks cast in the log show level N at least, the snapshot has level M" (`levelFromCasts` in the JSON, present only then). It is a lower bound: a character a few levels past his newest rank, or one who casts an old rank on purpose, is rated a few levels low, and a log that only casts starter ranks keeps the snapshot's level. The 2026-11-20 log (leveling) is now rated at level 50 instead of 60; its Corruption tick still matches (104.1 in the log, 104.3 in the model). Gear, stats and talents are those of the snapshot at any level: the logs' character had other ones then, which no snapshot shows.

### Not matched, not fixed, or not verifiable

- **DPS of a whole fight.** The 2026-11-27 fights (several enemies at once, deaths, movement) did 408 DPS over 187 s. The model's steady state on one target with the same stats (shadow 481, no haste, 12 to 17% crit) is 500 to 522 DPS. The log spends fewer seconds casting (Wrack 5.7 casts a minute, about half of the time; the model plans 75%) and spends about 100 mana a second (model 76); both are properties of those pulls, not a calibration of the formula. A fixed-duration single-target log of a training dummy would be the clean test.
- **Self-healing of leech spells.** Healing plus overhealing per damage of the same tick is 1.06 for Drain Life, 1.21 for Siphon Life and 1.4 to 1.5 for Death Coil (4 samples); the model returns 1.0 of the damage. Heal is not reduced to the damage after the target's modifiers either. Why it is above 1 (healing bonus on the sheet? a different base?) is unknown; the effect is small (health feeds Life Tap) and it is left as it is.
- **Crit chance per spell.** The logs show 9 to 11% on DoT ticks and 5 to 6% on direct fire spells on 2026-11-20 (13 to 20% on DoT ticks and about 10% on Hellfire pulses on 2026-11-27); the model has one crit chance per school from the sheet. The sheet of the day is not in the log, so this is not checked.
- **The snapshot's 15% haste is a temporary buff** (Warchief's Blessing, from the herald in the capital; 49% of the 2026-11-20 fight time). Ratings and DPS shown with it include a buff the player may not have in a fight; the engine treats the sheet as the truth.
- **Healing, tanking, melee and ranged classes**: no log data, see above. The other Class Audit claims stay as reported there.
- Curse of the Elements, fire/shadow vulnerability, pet damage and Demonic Sacrifice (the log has the Imp's sacrifice buff 56% of the time) were not compared. The model now applies the sacrifice from the buff (see Warlock pet and Demonic Sacrifice above), but the +15% itself is the client's aura value, not measured in a log.

## Open Questions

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
