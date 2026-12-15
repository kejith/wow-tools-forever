// Package shaman models the Shaman: Elemental caster DPS (Lightning Bolt, Chain
// Lightning, Lava Burst, Shocks), Restoration healing (Healing Wave, Lesser
// Healing Wave, Chain Heal, Riptide, Mana Tide Totem) and Enhancement melee
// (white swings, Stormstrike, Lava Lash, the shocks, the weapon imbues).
package shaman

import (
	"math"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// First ranks of Shaman caster and healer spells (Forever DB2 IDs).
const (
	LightningBolt     = 403
	ChainLightning    = 421
	FlameShock        = 8050
	EarthShock        = 8042
	FrostShock        = 8056
	LavaBurst         = 408490
	HealingWave       = 331
	LesserHealingWave = 8004
	ChainHeal         = 1064
	Riptide           = 408521
	ManaTideTotem     = 16190
	Stormstrike       = 17364
	SearingTotem      = 3599
	MagmaTotem        = 8190
	LavaLash          = 408507
	WindfuryWeapon    = 8232
	FlametongueWeapon = 8024
	RageOfTheFarseer  = 425336
	LightningMastery  = 16166
	elementalWeapons  = 16266 // the talent
)

// shockCategory is SpellCategories.Category of Earth Shock, Flame Shock and
// Frost Shock: the three share one cooldown of 6 s (CategoryRecoveryTime).
const shockCategory = 19

// lavaLashFlametonguePct is Lava Lash's second effect: that much more damage
// when the off-hand weapon carries Flametongue (the spell text's $s2).
const lavaLashFlametonguePct = 100

// Windfury Weapon by the rank the shaman casts: the spell of its proc (the
// attack power of the extra attacks: aura 99, with the points per level
// between the rank's base and max level) and the enchantment it puts on the
// weapon. Every rank's enchantment triggers spell 439431: 20% per hit, at
// most once per 1.5 s (SpellAuraOptions.ProcChance, ProcCategoryRecovery), for
// 2 extra attacks (the proc's effect 19).
type windfuryRank struct {
	proc, enchant int
	ap, perLevel  float64
	base, max     int
}

var windfuryRanks = map[int]windfuryRank{
	8232:  {8233, 283, 46, 7.2, 30, 38},
	8235:  {8236, 284, 119, 12.8, 40, 48},
	10486: {10484, 525, 249, 8.3, 50, 58},
	16362: {16361, 1669, 333, 12.5, 60, 68},
}

const (
	windfuryChancePct = 20
	windfuryICDSec    = 1.5
	windfuryAttacks   = 2
)

// Flametongue Weapon by the rank the shaman casts: each hit of the weapon
// deals m1/100 Fire damage per second of weapon speed (the spell text: m1/77
// for the fastest weapon, m1/25 for the slowest; m1 is the dummy effect of
// the rank's "Flametongue Weapon Proc" spell) plus the spell power share of
// its "Flametongue Attack" spell (coefficient 0.1). The spells the shaman
// casts have no spell family row, so they are not in the catalog: the rank is
// known from the spellbook export, else from the level it is trained at.
type flametongueRank struct {
	attack, enchant int
	m1, perLevel    float64
	base, max       int // the proc's level bounds; base is also the level the rank is trained at
}

var flametongueRanks = map[int]flametongueRank{
	8024:  {29469, 5, 326, 19, 10, 16},
	8027:  {29470, 4, 479, 29, 18, 24},
	8030:  {10444, 3, 716, 42, 26, 34},
	16339: {10444, 523, 1144, 73, 36, 44},
	16341: {10444, 1665, 1876, 62, 46, 54},
	16342: {10444, 1666, 2498, 78, 56, 64},
}

// bestFlametongue is the highest Flametongue Weapon rank the shaman has (0 = none).
func bestFlametongue(known map[int]bool, level int) int {
	best, bestLevel := 0, -1
	for id, r := range flametongueRanks {
		if (known[id] || level >= r.base) && r.base <= level && r.base > bestLevel {
			best, bestLevel = id, r.base
		}
	}
	return best
}

// flametongueMask is the spell family mask of the Flametongue spells: what
// Elemental Weapons raises.
const flametongueMask = 0x200000

// leveled is a value that grows per level between a rank's base and max level.
func leveled(bp, perLevel float64, base, max, level int) float64 {
	l := level
	if max > 0 && l > max {
		l = max
	}
	if l < base {
		l = base
	}
	return bp + perLevel*float64(l-base)
}

// imbueOf is the imbue of the rank with this spell id (nil for another spell).
func imbueOf(cat *catalog.Catalog, st *engine.State, cast int) *engine.WeaponImbue {
	if imb := windfuryImbue(cat, st, cast); imb != nil {
		return imb
	}
	return flametongueImbue(cat, st, cast)
}

func windfuryImbue(cat *catalog.Catalog, st *engine.State, cast int) *engine.WeaponImbue {
	r, ok := windfuryRanks[cast]
	if !ok {
		return nil
	}
	ap := leveled(r.ap, r.perLevel, r.base, r.max, st.Level)
	if proc := cat.Spells[r.proc]; proc != nil {
		// The catalog's own numbers, with the talents that raise them
		// (Elemental Weapons changes the points of this effect).
		if eff := cat.RawEffects[r.proc][0]; eff != nil {
			ap = engine.EffectPoints(proc, eff, st)
		}
	}
	return &engine.WeaponImbue{Kind: engine.ImbueWindfury, SpellID: cast, Name: cat.Name(cast),
		ChancePct: windfuryChancePct, ICDSec: windfuryICDSec, Attacks: windfuryAttacks, BonusAP: ap}
}

func flametongueImbue(cat *catalog.Catalog, st *engine.State, cast int) *engine.WeaponImbue {
	r, ok := flametongueRanks[cast]
	if !ok {
		return nil
	}
	hit := cat.Spells[r.attack]
	if hit == nil || hit.Direct == nil {
		hit = &engine.Spell{ID: r.attack, BaseID: r.attack, Name: cat.Name(cast), School: engine.Fire,
			SchoolMask: 1 << uint(engine.Fire), ClassMask: [4]uint32{flametongueMask}, Direct: &engine.Effect{Coeff: 0.1}}
	}
	return &engine.WeaponImbue{Kind: engine.ImbueFlametongue, SpellID: cast, Name: cat.Name(cast), Hit: hit,
		PerSpeed: leveled(r.m1, r.perLevel, r.base, r.max, st.Level) / 100}
}

// SelfBuffs sets what an Enhancement shaman has up in every fight: the weapon
// imbues and what Stormstrike leaves on the enemy.
//
// The imbue of a hand is the one the snapshot's weapon carried (Windfury or
// Flametongue of that rank; any other temporary enchant means none here:
// Rockbiter's attack power is in the character sheet already). A weapon
// without one at the snapshot is taken as imbued with the best the shaman
// knows: Windfury on the main hand, else Flametongue; Flametongue on the off
// hand, which is what Lava Lash wants there.
func SelfBuffs(cat *catalog.Catalog, known map[int]bool, level int, st *engine.State, talentMods *engine.Mods, support map[int]string) {
	byEnchant := func(enchant int) int { // the rank whose enchantment this is (0 = another enchant)
		for id, r := range windfuryRanks {
			if r.enchant == enchant {
				return id
			}
		}
		for id, r := range flametongueRanks {
			if r.enchant == enchant {
				return id
			}
		}
		return 0
	}
	windfury := 0
	if cast := cat.BestRank(WindfuryWeapon, known, level); cast != nil {
		windfury = cast.ID
	}
	flametongue := bestFlametongue(known, level)
	hand := func(enchant int, assume ...int) *engine.WeaponImbue {
		if enchant != 0 {
			return imbueOf(cat, st, byEnchant(enchant))
		}
		for _, cast := range assume {
			if imb := imbueOf(cat, st, cast); imb != nil {
				return imb
			}
		}
		return nil
	}
	st.MainHandImbue = hand(st.MainHandEnchant, windfury, flametongue)
	st.OffHandImbue = hand(st.OffHandEnchant, flametongue)
	for _, imb := range []*engine.WeaponImbue{st.MainHandImbue, st.OffHandImbue} {
		if imb != nil {
			support[imb.SpellID] = "buff"
			// Elemental Weapons changes the points of the imbue's effect.
			support[elementalWeapons] = "imbue"
		}
	}

	// Maelstrom Weapon casts the best Lightning Bolt the shaman knows.
	if st.Mods.Maelstrom != nil {
		if lb := cat.BestRank(LightningBolt, known, level); lb != nil && lb.Direct != nil {
			mw := *st.Mods.Maelstrom
			mw.Spell = lb
			st.Mods.Maelstrom, talentMods.Maelstrom = &mw, &mw
			support[lb.ID] = "maelstrom"
		}
	}

	// Stormstrike: the target takes more damage from the shaman's next Nature
	// spell (aura 271 with the masks of Lightning Bolt, Chain Lightning and
	// Earth Shock; one charge, for the spell's duration).
	if ss := cat.BestRank(Stormstrike, known, level); ss != nil && ss.DurationMs > 0 {
		pct := 0.0
		for _, a := range cat.Auras[ss.ID] {
			if a.Aura == auraModDamageFromCaster {
				pct = a.BP
			}
		}
		if pct > 0 {
			d := engine.CritDebuff{Pct: pct, Charges: 1, DurationSec: float64(ss.DurationMs) / 1000,
				TriggerBase: ss.BaseID, SchoolMask: 1 << uint(engine.Nature), OnHit: true}
			st.Mods.CritDebuffs = append(st.Mods.CritDebuffs, d)
			talentMods.CritDebuffs = append(talentMods.CritDebuffs, d)
		}
	}
}

// auraModDamageFromCaster is the client's aura 271: damage taken from the
// caster's spells of a spell family mask.
const auraModDamageFromCaster = 271

// Prepare configures Enhancement melee scaling.
func Prepare(cat *catalog.Catalog) {
	cat.PrepareOnce(prepare)
}

var searingRanks = map[int]struct {
	bp    float64
	durMs int
}{
	3599:  {10, 30000}, // Rank 1 (bolt 3606)
	6363:  {15, 35000}, // Rank 2 (bolt 6350)
	6364:  {22, 40000}, // Rank 3 (bolt 6351)
	6365:  {30, 45000}, // Rank 4 (bolt 6352)
	10437: {39, 50000}, // Rank 5 (bolt 10435)
	10438: {47, 55000}, // Rank 6 (bolt 10436)
}

var magmaRanks = map[int]float64{
	8190:  20, // Rank 1 (pulse 8187)
	10585: 35, // Rank 2 (pulse 10579)
	10586: 52, // Rank 3 (pulse 10580)
	10587: 73, // Rank 4 (pulse 10581)
}

// The Searing Totem's bolt: its cast time and its class mask.
const (
	searingBoltMs   = 2200
	searingBoltMask = 0x40000000
)

func prepare(cat *catalog.Catalog) {
	for _, id := range cat.Chains[Stormstrike] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 8000
			}
		}
	}
	// The three shocks share one cooldown.
	for _, first := range []int{EarthShock, FlameShock, FrostShock} {
		for _, id := range cat.Chains[cat.BaseOf[first]] {
			if sp := cat.Spells[id]; sp != nil {
				sp.CooldownGroup = shockCategory
			}
		}
	}
	// Lava Lash strikes with the off-hand weapon (SPELL_ATTR3 requires one),
	// for more when it carries Flametongue.
	for _, id := range cat.Chains[cat.BaseOf[LavaLash]] {
		if sp := cat.Spells[id]; sp != nil && id == LavaLash {
			sp.OffHand = true
			sp.ImbueBonusKind, sp.ImbueBonusPct = engine.ImbueFlametongue, lavaLashFlametonguePct
		}
	}
	for _, id := range cat.Chains[ChainLightning] {
		if sp := cat.Spells[id]; sp != nil {
			sp.Area = true
			sp.AreaMax = 3
			sp.ChainFalloff = 0.7
		}
	}
	for _, id := range cat.Chains[SearingTotem] {
		if sp := cat.Spells[id]; sp != nil && sp.Periodic == nil {
			// Searing Totem's bolt (spells 3606..10436: coefficient 0.017) has
			// a 2.2 s cast, so the totem attacks every 2.2 s. The talents that
			// name the bolt's class mask reach it (Call of Flame, Elemental
			// Fury): the mask goes on the totem spell, which stands for it.
			sp.School = engine.Fire
			sp.ClassMask[0] |= searingBoltMask
			bp := float64(sp.Levels.Spell)*0.75 + 2.5
			if r, ok := searingRanks[id]; ok {
				bp = r.bp
				if sp.DurationMs <= 0 {
					sp.DurationMs = r.durMs
				}
			}
			if sp.DurationMs <= 0 {
				sp.DurationMs = 55000
			}
			sp.Periodic = &engine.Effect{BP: bp, PeriodMs: searingBoltMs, Coeff: 0.017, Crits: true}
		}
	}
	for _, id := range cat.Chains[MagmaTotem] {
		if sp := cat.Spells[id]; sp != nil && sp.Periodic == nil {
			// Magma Totem pulses AoE Fire damage every 2.0 s for 20 s (DB2 pulse spells 8187..10581: Coeff 0.033).
			sp.School = engine.Fire
			sp.Area = true
			if sp.DurationMs <= 0 {
				sp.DurationMs = 20000
			}
			bp := float64(sp.Levels.Spell)*1.25 + 10
			if v, ok := magmaRanks[id]; ok {
				bp = v
			}
			sp.Periodic = &engine.Effect{BP: bp, PeriodMs: 2000, Coeff: 0.033, Crits: true}
		}
	}
}

var healChains = []int{HealingWave, LesserHealingWave, ChainHeal}

func manaTide(cat *catalog.Catalog, known map[int]bool, level int) *engine.Action {
	sp := cat.BestRank(ManaTideTotem, known, level)
	if sp == nil {
		return nil
	}
	// Forever's Mana Tide Totem is a fixed amount, not the 24% of the maximum
	// mana of later versions: the totem (13 s, "${$d-1}" = 12 s in its text)
	// casts a group aura on the spell one above it (16190 -> 16191 ... 1325256
	// -> 1325257) that restores base points mana every 3 s (88/133/197/290 per
	// tick by rank, 4 ticks = 352/532/788/1160), on a 5 min cooldown. The
	// shaman is one of the group members.
	for _, eff := range cat.RawEffects[sp.ID+1] {
		if eff.BP <= 0 || eff.PeriodMs <= 0 {
			continue
		}
		ticks := math.Floor((float64(sp.DurationMs) - 1000) / float64(eff.PeriodMs))
		if ticks < 1 {
			ticks = 1
		}
		return &engine.Action{Kind: "mana", Spell: sp, ManaFlat: ticks * eff.BP}
	}
	return nil
}

// AreaSpells returns known Shaman AoE spells (Chain Lightning, Magma Totem).
func AreaSpells(cat *catalog.Catalog, known map[int]bool, level int) []*engine.Spell {
	var out []*engine.Spell
	for _, base := range []int{ChainLightning, MagmaTotem} {
		if sp := cat.BestRank(base, known, level); sp != nil && sp.Area {
			out = append(out, sp)
		}
	}
	return out
}

// ChoicesForSpec returns Elemental or Enhancement damage rotation candidates.
func ChoicesForSpec(spec string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices {
	if spec == "enhancement" {
		best := func(base int) *engine.Spell { return cat.BestRank(base, known, level) }
		c := engine.Choices{}
		if sp := best(Stormstrike); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
		if sp := best(LavaLash); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
		if sp := best(FlameShock); sp != nil && (sp.Direct != nil || sp.Periodic != nil) {
			c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
		}
		if sp := best(EarthShock); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
		if enemies > 1 {
			if sp := best(MagmaTotem); sp != nil && sp.Periodic != nil {
				c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
			}
		} else if sp := best(SearingTotem); sp != nil && sp.Periodic != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
		}
		c.Tail = append(c.Tail, engine.Action{Kind: "autoattack"})
		return c
	}
	return Choices(cat, known, level, enemies)
}

// RotationsForSpec returns Shaman rotation candidates for the given spec and metric.
func RotationsForSpec(spec, metric string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action {
	if metric == "dps" {
		return ChoicesForSpec(spec, cat, known, level, 1).Rotations()
	}
	return Rotations(metric, cat, known, level)
}

// Choices returns the Elemental damage rotation candidates.
func Choices(cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices {
	best := func(base int) *engine.Spell { return cat.BestRank(base, known, level) }
	c := engine.Choices{}
	if sp := best(FlameShock); sp != nil && (sp.Direct != nil || sp.Periodic != nil) {
		c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
	}
	if enemies > 1 {
		if sp := best(MagmaTotem); sp != nil && sp.Periodic != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
		}
	} else if sp := best(SearingTotem); sp != nil && sp.Periodic != nil {
		c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
	}
	for _, base := range []int{LavaBurst, ChainLightning, EarthShock} {
		if sp := best(base); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
	}
	if sp := best(LightningBolt); sp != nil && sp.Direct != nil {
		c.Fillers = append(c.Fillers, sp)
	}
	if tide := manaTide(cat, known, level); tide != nil {
		c.Tail = append(c.Tail, *tide)
	}
	return c
}

// HealSources returns every known Shaman HoT and direct heal rank for the demand planner.
func HealSources(cat *catalog.Catalog, known map[int]bool, level, targets int) ([]engine.HealSource, *engine.Action) {
	var out []engine.HealSource
	for _, rip := range cat.KnownRanks(Riptide, known, level) {
		if rip.Periodic != nil {
			out = append(out, engine.HealSource{Action: engine.Action{Kind: "hot", Spell: rip}, Targets: targets, Group: Riptide})
		}
	}
	seen := map[int]bool{}
	for _, base := range healChains {
		for _, rank := range cat.KnownRanks(base, known, level) {
			if seen[rank.ID] || rank.Direct == nil {
				continue
			}
			seen[rank.ID] = true
			src := engine.HealSource{Action: engine.Action{Kind: "heal", Spell: rank}}
			if base == ChainHeal && targets > 1 {
				jumps := targets
				if jumps > 3 {
					jumps = 3
				}
				src.AreaTargets = jumps
				src.ChainFalloff = 0.5
				src.OverhealPct = 0.10
			}
			out = append(out, src)
		}
	}
	return out, manaTide(cat, known, level)
}

// Rotations returns the Shaman rotation candidates for the given metric.
func Rotations(metric string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action {
	if metric == "dps" {
		return Choices(cat, known, level, 1).Rotations()
	}
	tide := manaTide(cat, known, level)
	var rots [][]engine.Action
	add := func(prefix []engine.Action, filler *engine.Spell) {
		r := append([]engine.Action{}, prefix...)
		r = append(r, engine.Action{Kind: "heal", Spell: filler})
		if tide != nil {
			r = append(r, *tide)
		}
		rots = append(rots, r)
	}
	var prefixes [][]engine.Action
	prefixes = append(prefixes, nil)
	for _, rip := range cat.KnownRanks(Riptide, known, level) {
		if rip.Periodic != nil {
			prefixes = append(prefixes, []engine.Action{{Kind: "hot", Spell: rip}})
		}
	}
	seen := map[int]bool{}
	for _, base := range healChains {
		for _, rank := range cat.KnownRanks(base, known, level) {
			if seen[rank.ID] || rank.Direct == nil {
				continue
			}
			seen[rank.ID] = true
			for _, p := range prefixes {
				add(p, rank)
			}
		}
	}
	return rots
}
