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

What the model was compared with, what matched, what was fixed and what stays unverified. Tools: `wowtools combatlog` (per-spell table of a log next to the model's numbers; the model is run on the character's snapshot with the log's spell power) and ad-hoc reading of the raw lines. No names from the logs are kept here.

**Logs that exist.** Two real Forever logs (build 1.60.1) of one Affliction warlock (level about 51 on the first day, 60 on the second) are in the game's `Logs` folder: 2026-11-20 (leveling and dungeon, 113 fights, 44 min in combat, spell power 209 to 231 in the log, 15% haste during about half of it) and 2026-11-27 (a dungeon, 4 fights of 32 to 73 s plus one short, spell power 343 to 365, no haste). A third file in the user's documents folder is a *retail* Midnight (12.0.1) Mythic+ log of a group of five (Shadow Priest, Beast Mastery Hunter, Protection Paladin, Frost Mage, Restoration Druid; no warlock, no Forever spell data): it cannot be matched to any Forever character and was not used. There is no Forever log of a healer, a tank or a melee class, so **healing/HPS, tank (EHP, threat, avoidance) and the physical classes are not validated by any log**.

**Log fields.** `SPELL_DAMAGE` and `SPELL_PERIODIC_DAMAGE` carry `amount` (after crit and target modifiers) and `baseAmount` (before crit, what the tooltip shows). The advanced block of a cast carries one spell power value. A crit divided by the same spell's non-crit `baseAmount` gives the crit multiplier.

### Matched

| Check | Log | Model | Note |
| --- | --- | --- | --- |
| Crit multiplier, direct spells | 1.50 (Shadow Bolt, Immolate, Hellfire and Rain of Fire pulses, Death Coil) | `SpellCritBonus` 0.5 | |
| Crit multiplier, DoT and drain ticks | 2.00 (Corruption, Curse of Agony, Siphon Life, Drain Life, Wrack) | 0.5 plus Pandemic 3/3 (+100%) | the talent is `dot_crit` in `overrides.json`; DoT ticks do crit in Forever |
| Cast time with 15% haste | Immolate 2.00 s to 1.74 s (21 and 10 casts), Summon Felsteed 3.0 s to 2.6 s | `castMs / (1 + haste)` | exactly 1/1.15 |
| Channel and tick periods with 15% haste | Wrack, Drain Life, Hellfire: 1.0 s ticks with and without; Curse of Agony 2.0 s, Corruption and Siphon Life 3.0 s (1.5 s while Wrack is channeled), Immolate 3.0 s; a full Wrack channel is 6 ticks either way | not hasted | matches |
| Soul Siphon (Wrack and Drain Life gain 12% per DoT of the caster on the target at 3/3) | Wrack tick 195 / 213 / 232 with 1 / 2 / 3 DoTs on the target (2026-11-27); Drain Life 81.5 / 92.5 / 101.1 / 110.2 with 0 / 1 / 2 / 3 (2026-11-20) | Wrack 188.8 / 209.1 / 229.3; Drain Life 82.0 / 91.8 / 101.7 / 111.5 | the steps are 12% of the no-DoT tick each; the levels agree within 3% |
| Misses | 0 of 20 casts at +0 levels and 0 of 26 at +1 (2026-11-27); no resists above 0.3% | no miss at the hit cap | no log has +3 targets |

### Per-cast numbers (2026-11-27, no haste, spell power 365 in the log)

The model's per-cast numbers are linear in spell power, so a log can be read as "which shadow spell power does this spell imply". With the log's value as the spell power of every school the model is 12 to 19% below the log for all shadow spells and fire is right. The reason is the Demonic Sacrifice buff, which is up for 56% of the fight time in this log: **+15% shadow damage** (Burning Shadow, spell 18789; the aura is `SCHOOL_DAMAGE_PCT` 15 with school mask 32, and the Imp's buff 18791 is the same for fire). It multiplies the whole tick, so it looks like 116 more shadow spell power (the "shadow 481" an earlier version of this section needed) but is not. When all of the player's buffs fell off at once (a death) the Corruption ticks dropped from 180 to 151 (-16%: the 15% and a little spell power). `wowtools combatlog` now scales the model's numbers of the school by 1.15 when such a buff is up for more than half of the fight time. With that and every school at the log's 365:

| Spell (rank) | Log average (before crit) | Model | Log / model |
| --- | --- | --- | --- |
| Corruption (6), tick, 95 ticks | 179.4 | 180.9 | -1% |
| Curse of Agony (6), tick, 95 ticks | 127.6 | 131.6 | -3% (the ramp below averages out) |
| Siphon Life (4), tick, 63 ticks | 74.6 | 75.0 | -1% |
| Shadow Bolt (9), 3 casts | 714.3 | 713.2 | 0% |
| Death Coil (3), 1 cast | 702 | 681 | +3% (a single cast) |
| Wrack (1), tick, mix of 1 to 3 DoTs | 226.1 | 168.6 (no DoT) | Soul Siphon, see below |
| Drain Life (6), tick, 8 ticks | 170.0 | 132.8 (no DoT) | Soul Siphon, see below |
| Hellfire (3), pulse, 38 | 214.4 | 216.2 | -1% |
| Immolate (7), hit / tick | 194.2 / 82.1 | 200.4 / 87.4 | -3% / -6% |

Coefficients, base points, Shadow Mastery and the other talent factors of Corruption, Curse of Agony, Siphon Life, Shadow Bolt and Wrack are right to within the sample noise (at most 3%, except Immolate's tick). On 2026-11-20 (no sacrifice buff, spell power 231 in every school) the same comparison matched at the log's value (Corruption 104.1 / 104.3, Siphon Life 44.1 / 44.6, Rain of Fire 165.0 / 163.0, Hellfire 147.4 / 145.0, Immolate 146.2 / 143.1, Death Coil 449 / 466).

**Wrack and Drain Life are Soul Siphon.** The model's "tick" of both is without DoTs on the target, the log is a mix. Split by the number of the caster's DoTs on the target the log's ticks are Drain Life 81.5 / 92.5 / 101.1 / 110.2 with 0 / 1 / 2 / 3 DoTs on 2026-11-20 (the model: 82.0 without DoTs and +12% each) and Wrack 195 / 213 / 232 with 1 / 2 / 3 DoTs on 2026-11-27 (the model 189 / 209 / 229: the no-DoT tick of the table above plus 12% per DoT). The 2026-11-20 Wrack number (log 132.7, model 117.1) had a second cause: the model ran Wrack at level 60 (base points 25.2 + 1.75 per level above 40) while the character was about level 51 that day (read from the highest ranks it cast and from the Wrack ticks): at level 51 and three DoTs the model is 135.7 against 136.1 in the log. The shadow-spell-power workaround is therefore not needed and the model's coefficients for these two are right.

**Curse of Agony (Bane of Agony) ramps.** The ticks of one application are not equal. The base-points part of a tick is 50% in the first third of the 24 s, 100% in the second and 150% in the last, on top of a flat spell power part (the tooltip says "damage is initially low and increases until the full duration"). From the logs: the ticks of 2026-11-20 came in triples such as 51 / 71 / 91, 55 / 75 / 95 (the step is +20 = 0.5 * 33 base points * 1.21 of the modifiers) and those of 2026-11-27 as 99 / 131 / 163 (+32 = 0.5 * 46 * 1.39). Over the whole duration the average is the tooltip's number, so the steady-state solver is unchanged; what changes is a DoT that is refreshed or cut short. That is why the whole log's Curse of Agony average is 14% below the model on 2026-11-20 (66.1 against 77.1; by time since application: 1.00 of the model's number in the first third, about 1.36 in the second and 1.72 in the last).

### Fixed

- **Haste now shortens the GCD of spells** (`engine.GCDOf`, used by `Shape`, Life Tap and mana converters). Before, an instant took 1.5 s at any haste, so instants (Corruption, Curse of Agony, Siphon Life, Death Coil, Life Tap, every instant heal) were cast 15% too rarely with 15% haste. The effect on the three characters that are on the machine: Affliction warlock 515.9 to 529.4 DPS (+2.6%; Wrack, a 6 s channel, is 75% of its time and is not hasted), Discipline priest 170.1 to 173.0 HPS (+1.7%, the best rotation changed to Power Word: Shield, Renew and Lesser Heal), Enhancement shaman unchanged (physical abilities). The synthetic test character of the CLI goldens gains 2.4% DPS in the steady state and 7.6% in a 15 s fight.
- The spellbook tooltip check (`enginebundle.TooltipCheck`) compares the game's cast time with `max(cast, GCD)` of the spell (`run.SpellNumbers.GCDSec`), not with a fixed 1.5 s.

Golden files regenerated for this: `sim/bridge/testdata/golden.json.gz` and `sim/cli/testdata/{consumables-brakk-en,consumables-brakk-value-en,damage-brakk-en,ingame-de,ingame-en,rotations-brakk-de,upgrades-brakk-en}.txt`; every change is the test warlock's DPS with its haste (`hastePct` of the fixture) and the rotation numbers that follow from it.

- **Curse of Agony / Bane of Agony ramps in the discrete play** (`engine.Spell.Ramp`, set for the whole chain in `classes/warlock`; `CastShape.RampBase` is the base-points part of a tick, `RampFactor` the -50% / 0 / +50% by third of the duration; used in `Play.advance`). The closed-form solver stays flat. Effect on the test warlock of the CLI goldens (rotation guide): Quick kill (15 s) 287.7 to 280.4 DPS (the curse is 78.3 to 60.4 DPS there, and the guide adds Immolate and Death Coil to the list), Normal fight 315.2 to 313.2, Boss 279.2 to 280.7, Many enemies (20 s) 713.3 to 700.3 (the curse drops out of the list; Hellfire and Rain of Fire are all it plays), maximum damage of the damage report 316.5 to 315.7. For an Affliction warlock at level 60 in a 15 s fight 492.1 to 479.1 (-2.6%) and in a 20 s fight against many 1158 to 1117 (-3.5%); in a 180 s fight +0.7%.
- **Demonic Sacrifice gives +15% damage of one school** (`ApplyRaidPreset`: shadow, or fire for a Destruction warlock), not of both. It was shadow and fire together. Only runs with `PetKind` "sacrifice" change.

Golden files regenerated for these two changes: `sim/bridge/testdata/golden.json.gz`, `sim/cli/testdata/damage-brakk-en.txt` and `sim/cli/testdata/rotations-brakk-de.txt` (the other CLI goldens do not move: their numbers are closed-form, a different spell or no curse).

### Not matched, not fixed, or not verifiable

- **DPS of a whole fight.** The best single-target fight of the 2026-11-27 log (one enemy one level above, 75 s, 32.1 thousand damage) did 427.7 DPS; all five fights together did 408 over 180 s. The model with the same stats (spell power 365, no haste, sacrifice, no Curse of the Elements as the log has none, 75 s, +1 level): closed form 535.8 DPS (+25%, mana 68.8 of 71.5 per second), the played 75 s fight of the rotation guide 497.4 (+16%) and its 180 s boss fight 453.7. An earlier version of this section compared 500 to 522 with the "shadow 481" and found +27%; the number itself moved only a little (543.0 to 535.8), the reason it was needed was the sacrifice. What is left is the player, not the formulas: Wrack is 43 to 53% of the time in the log against 79% in the closed form (the log's channels are cut short: 3.8 of 6 ticks on average, 13 of 17 recast before the end), the DoTs lose 68 DPS to the ramp, clipping and start-up (Curse of Agony 45, Siphon Life 12, Corruption 11), and the player casts Immolate (23 DPS) and Death Coil (9) that the model's best rotation leaves out. The log spends about 100 mana a second (model 69 to 76) because of those casts. The model's numbers are a ceiling for a player who channels every Wrack to the end; no change was made to its Wrack share. A single-target dummy log with a fixed rotation would be the clean test.
- **Self-healing of leech spells.** An earlier version of this section reported healing plus overhealing per damage of 1.06 (Drain Life), 1.21 (Siphon Life) and 1.4 to 1.5 (Death Coil): that was a mistake, the heal event's `amount` already includes the overheal and was counted twice. Healing (amount) per damage is 0.89 to 1.00 for Drain Life, 0.87 for Siphon Life and 0.87 to 0.97 for Death Coil, and per base amount 0.97 to 1.04: a leech heals the same number as the damage tick (a crit heals double too). The model's 1.0 is right; some ticks heal a few percent less than they hurt (probably a reduction of healing taken on the player). `wowtools combatlog` shows healing and overhealing separately and their sum is `amount`.
- **Crit chance per spell.** The logs show 9 to 11% on DoT ticks and 5 to 6% on direct fire spells on 2026-11-20 (13 to 20% on DoT ticks and about 10% on Hellfire pulses on 2026-11-27); the model has one crit chance per school from the sheet. The sheet of the day is not in the log, so this is not checked.
- **The snapshot's 15% haste is a temporary buff** (Warchief's Blessing, from the herald in the capital; 49% of the 2026-11-20 fight time). Ratings and DPS shown with it include a buff the player may not have in a fight; the engine treats the sheet as the truth.
- **Healing, tanking, melee and ranged classes**: no log data, see above. The other Class Audit claims stay as reported there.
- Curse of the Elements, fire/shadow vulnerability and pet damage were not compared (the Imp's damage on 2026-11-20 is 5% of the total). Demonic Sacrifice is not applied automatically: the talent is `unknown` in the audit and the fight's pet choice "sacrifice" must be picked; the snapshot (spell power, crit) is taken as it is, with or without the buff.
- **Character level of a log.** The advanced block's last field is not the level (it reads 37 to 53 for one character within a log); the level of 2026-11-20 (about 51) was inferred from the ranks cast. The tool still runs the model at the level of the snapshot, so on a log from before the character's level-up the numbers of level-scaled spells (Wrack) are off by the level difference.
- **Soul Siphon, Pandemic and haste of the closed form** are checked against the ticks above (12% per DoT, 2.0 on crit, ticks not hasted) but the number of DoTs the player has up is a property of the fight, not of the model: the "no DoT" numbers of Wrack and Drain Life in the tool are lower bounds.

## Healer and tank formula audit

No healer or tank combat logs exist, so the healing and tank numbers were checked against documented Classic mechanics, the Forever spell tables, and the game's own spellbook tooltips (`tooltipCheck` in `sim/tools/enginebundle/check.go` compares the model with the amounts, costs and cast times the client prints). The tests that pin the formulas are `sim/run/healaudit_test.go` (real DB2 cache, synthetic stats) and `sim/engine/audit_test.go` (hand-computed values in the comments).

### Verified

- **Direct heal coefficient = cast time / 3.5 s** (Forever bakes it into `SpellEffect.EffectBonusCoefficient`): Flash Heal and Lesser Healing Wave and Flash of Light 0.429, Holy Light and Chain Heal 0.714 (2.5 s), Greater Heal and Healing Wave 0.857, Healing Touch 1.0, Prayer of Healing 0.286. At 1000 healing the top ranks gain exactly that many points (`TestDirectHealCoefficientIsCastTimeOver3Point5`).
- **Over-time coefficient = duration / 15 s**: Renew 1.0 (5 ticks of 0.2), Rejuvenation 0.8, Regrowth 0.286 direct + 7 ticks of 0.071 (Classic: 0.2857 + 0.5), Riptide 0.5 (`TestHoTCoefficientIsDurationOver15`).
- **Outgrown ranks** lose 5% of the bonus per level above max level + 12 (max level = learned at + 5): Flash Heal at level 60 loses 100/85/55/25/0% on ranks 1-5 (`TestOutgrownRanksLoseBonus`). The game's own tooltips agree on 13 priest ranks (9 match completely: Lesser Heal 1-3, Renew 1-3, Heal 1-2, Flash Heal 1) and on every Healing Wave, Lesser Healing Wave and Chain Heal rank of a level-53 shaman, with amounts, mana costs and cast times.
- **Heal crit multiplier** 1.5 (`SpellCritBonus` 0.5), applied to direct heals only; HoT ticks and shields never crit (`TestHealCritIsOnePointFive`, `TestShieldAddsTenPercentOfHealing`).
- **Power Word: Shield** adds 0.1 x healing bonus and is not outgrown.
- **Mana regeneration** is `6.25 + 0.125 x spirit` per second out of the five-second rule (the sheet of a priest with 110 spirit shows 20.0, a warlock with 191 shows 30.125, a shaman with 89 shows 17.375), plus mp5/5 that works all the time. Casting regeneration is mp5/5 plus the talent share (Meditation, Spiritual Guidance) of the spirit part. `planOf` counts the five-second rule as `free = max(0, 1 - 5 x casts per second)`, which is exact for evenly spaced casts.
- **Chain Heal** falls off by 50% per jump (1 + 0.5 + 0.25 = 1.75 over three targets); Chain Lightning by 30%; Prayer of Healing and Holy Nova use area targets without falloff (`TestChainHealFalloff`).
- **Overheal defaults** 10% direct, 20% HoT, 15% group heals, none for shields (`TestOverhealDefaultsAndOverride`); effective HPS is the healing that lands, not the healing done.
- **Armor** `DR = armor / (armor + 400 + 85 x attacker level)`, capped at 75%: 17265 armor reaches the cap against a level 63 boss (`TestArmorReductionFormula`).
- **Attack table** in one roll in the order miss/dodge/parry, block, crit, crush, hit; crit 2.0x, crush 1.5x, block value after armor; miss and crit move 0.04% per point of skill difference (4.4% miss, 5.6% crit at 300 defense against a level 63 boss); crush is `2 x diff - 15` from a difference of 15 and is squeezed out by the single roll; 440 defense is crit immune; a boss with more weapon skill than the level's maximum takes 0.04% per point off dodge, parry and block (`TestTankEHPHandComputed`, `TestBlockCountsAfterTheAvoidanceRolls`, `TestTankTableMatchesTheClient`).
- **EHP** = health x raw swing / expected swing, hand-computed in the tests (6000 health, 6000 armor, 300 defense, level 63 boss: 11274.6).
- **Rage conversion** `c = 0.0091107836 L^2 + 3.225598133 L + 4.2652911` (230.6 at level 60) and rage = 7.5 x damage / c from damage dealt (`TestRageConversionFormula`).
- Healing and tank displays (`app/renderer/pages/healing.js`, tank box in `pages/upgrades/shared.js`): labels and units match the numbers behind them (mana per 5 s is 5 x the per-second regeneration, coefficient is bonus / healing bonus in percent, avoidance is miss + dodge + parry, critable is the boss's crit chance in percent).

### Fixed

- **Mana Tide Totem** gave 24% of the maximum mana (a later version's rule). Forever's totem casts a group aura (spell id + 1: 16191, 17355, 17360, 1325257) restoring 88/133/197/290 mana every 3 s for the 12 s the totem stands: 4 ticks, 352/532/788/1160 mana by rank, independent of the mana pool. The shaman module now reads the aura from the spell tables (`Action.ManaFlat`; the catalog keeps the group energize aura as a raw effect). A 9000 mana pool used to get 2160 from it, a 3000 pool 720; both now get 1160 (`TestManaTideIsAFixedAmount`).
- **Mana regeneration of snapshots without a sheet value** used base 7.5 + 0.10 x spirit for shaman, druid, paladin and hunter and base 6.5 for priests. The sheet shows 6.25 + 0.125 x spirit for every class checked, so one line serves all (`run/coverage.go`). The base is replaced by the sheet's value when it is there, but the slope (0.10 instead of 0.125) fed spirit upgrades of those classes; for a snapshot without the sheet value the idle regeneration changes by -1.25 + 0.025 x spirit per second (shaman, druid, paladin, hunter) and by -0.25 (priest). The fixtures that hand-computed the priest's 6.5 now use 6.25 (`healtable_test`, `priest_test`, `coverage_test`, `shield_test`, `situations_test`). No golden file moved: they carry sheet regeneration.

### Not verified

- **Power Word: Shield amount is lower than the game's tooltip.** On a level-29 Discipline priest with Improved Power Word: Shield 3/3 (+20%) and 247 healing, the tooltips give ranks 1-4 absorbing 110 / 168 / 277 / 393; the model gives 82.3 / 135.1 / 219.1 / 307.9 (`(base + level scaling) x 1.2 + 0.1 x healing`). Ranks 2-4 fit `tooltip = 1.56 x base + 24.7`, an unexplained extra x1.3 on the base points (24.7 is exactly the 0.1 coefficient); rank 1 deviates differently. No set bonus, aura or table row explains the factor (spells 24191 and 468278 carry unexplained +35 and +25 modifiers on the class). The model therefore undercounts shields by up to about 25% on that snapshot; fixing it needs a second character to tell a gear effect from a coefficient, so it is left as it is.
- **Armor formula for a level 63 boss.** The code uses the vanilla community formula (400 + 85 x level); a TBC-style piecewise constant would give 7285 instead of 5755 at level 63. The client computes its armor tooltip in native code, so no Lua formula can settle it. Sensitivity: 5000 armor is 46.5% against 400 + 85 x 63 and 40.7% against the piecewise value.
- **Same-op talent modifiers multiply** (`Mods.pct`: Spiritual Healing 1.10 x Improved Renew 1.15 = 1.265); Classic adds them (1.25). The client tooltips of the checked ranks have no case with two stacked modifiers. The same code serves damage talents, so it was left alone.
- **Illumination** refunds the trait value (rank 5: 50% of the base mana on a heal crit); Classic is a 20-100% chance of 60% of the base cost. Forever's own tooltip text for it was not available.
- **Threat** values come from the client's aura (Defensive Stance +80%, Bear Form +115%, Righteous Fury +80% all and +90% on Holy, multiplied) and have no log behind them.
- **Holy Shield uptime** 85% of +30% block, and the **warrior rage model** (7.5 x damage / c from damage dealt; about 5 rage per second taken when tanking from the front instead of 2.5 x damage / c) are assumptions, not measurements.
- **Mana Tide** counts the shaman's own share only and assumes the totem is cast once per cooldown within the fight; **Innervate** gives 4 x spirit regeneration extra over 20 s; both follow the spell text, not a log.
- Spiritual Guidance, Meditation and the other regeneration talents are decoded from the trait tables and checked for the numbers they produce, but not against a measured casting regeneration.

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
