// Package rogue models the Rogue: Assassination, Combat, and Subtlety melee DPS
// rotations (Dual-Wield Auto-Attacks, Sinister Strike, Backstab, Hemorrhage,
// Ghostly Strike, Shank, Rupture, and Eviscerate under the 10 energy/s budget).
package rogue

import (
	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// First ranks of Rogue DPS abilities (Forever DB2 IDs).
const (
	SinisterStrike = 1752
	Backstab       = 53
	Hemorrhage     = 16511
	GhostlyStrike  = 14278
	Shank          = 1329283
	Eviscerate     = 2098
	Rupture        = 1943
	SliceAndDice   = 5171
)

// Prepare configures Rogue physical scaling and the finishing moves.
func Prepare(cat *catalog.Catalog) {
	cat.PrepareOnce(prepare)
}

// A finishing move's numbers at its combo points come from the client
// (SpellEffect.EffectPointsPerResource; the engine spends finishers at five
// points). The share of the attack power is Classic's rule, which the
// client's tables do not hold: 3% per point for Eviscerate, 24% over the
// whole Rupture. Unverified for Forever.
const (
	eviscerateAPCoeff = 0.15
	ruptureAPCoeff    = 0.24
	// A finisher's duration grows with the points: Rupture 6 s + 2 s per
	// point, Slice and Dice 6 s + 3 s per point (SpellDuration 553 and 185).
	ruptureMs      = 16000
	sliceAndDiceMs = 21000
	// sliceAndDiceUptime: the buff is missing while the first points come in.
	sliceAndDiceUptime = 0.95
)

func prepare(cat *catalog.Catalog) {
	for _, id := range cat.Chains[Eviscerate] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			sp.Cost.ComboPoints = true
			sp.APCoeff = eviscerateAPCoeff
			if sp.GCDMs == 0 {
				sp.GCDMs = 1000
			}
		}
	}
	for _, id := range cat.Chains[Rupture] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			sp.Cost.ComboPoints = true
			sp.APCoeff = ruptureAPCoeff
			sp.DurationMs = ruptureMs
			if sp.GCDMs == 0 {
				sp.GCDMs = 1000
			}
		}
	}
	for _, id := range cat.Chains[SliceAndDice] {
		if sp := cat.Spells[id]; sp != nil {
			sp.Cost.ComboPoints = true
			sp.DurationMs = sliceAndDiceMs
		}
	}
	for _, base := range []int{SinisterStrike, Backstab, Hemorrhage, GhostlyStrike, Shank} {
		for _, id := range cat.Chains[base] {
			if sp := cat.Spells[id]; sp != nil {
				sp.IsPhysical = true
				// Shank returns energy and awards no combo point.
				sp.NoCombo = base == Shank
				if sp.GCDMs == 0 {
					sp.GCDMs = 1000
				}
			}
		}
	}
	for _, id := range instantPoisonProcs {
		if sp := cat.Spells[id]; sp != nil {
			sp.GCDMs, sp.CastMs = 0, 0
		}
	}
}

// SliceAndDiceUpkeep is the attack speed of Slice and Dice and what keeping it up
// takes: one five-point finisher per duration, with its energy. The engine
// takes both off what the other finishers get (Mods.ComboUpkeep...).
func SliceAndDiceUpkeep(cat *catalog.Catalog, known map[int]bool, level int, st *engine.State) (hastePct, pointsPS, energyPS float64, sp *engine.Spell) {
	sp = cat.BestRank(SliceAndDice, known, level)
	if sp == nil {
		return 0, 0, 0, nil
	}
	// Aura 319 of the rank: 20% melee attack speed, 30% from rank 2.
	pct := 20.0
	if cat.RankNumber(sp.ID) >= 2 {
		pct = 30.0
	}
	dur := engine.DebuffSec(sp, st) // Improved Slice and Dice lengthens it
	if dur <= 0 {
		return 0, 0, 0, nil
	}
	return pct * sliceAndDiceUptime, engine.MaxComboPoints / dur, sp.Cost.Energy / dur, sp
}

// instantPoisonProcs are the damage spells of Instant Poison I to VI, with
// the level each poison is usable from (the item's required level).
var instantPoisonProcs = []int{8680, 8685, 8689, 11335, 11336, 11337}
var instantPoisonLevels = []int{20, 28, 36, 44, 52, 60}

// instantPoisonValues are the proc spells' base points, for a catalog that
// does not hold them.
var instantPoisonValues = []float64{18, 28, 40, 61, 85, 106}

// InstantPoisonProc models Instant Poison on both weapons: a 20% chance per
// landed hit (SpellItemEnchantment) of the proc spell of the best poison for
// the level. Improved Poisons raises the chance, Vile Poisons the damage;
// the proc rolls to hit and crit as a spell.
func InstantPoisonProc(cat *catalog.Catalog, level int, st *engine.State) *engine.ProcEffect {
	rank := -1
	for i, lvl := range instantPoisonLevels {
		if level >= lvl {
			rank = i
		}
	}
	if rank < 0 {
		return nil
	}
	proc := &engine.ProcEffect{
		Name:         "Instant Poison",
		Trigger:      engine.TriggerMeleeHit,
		ChancePct:    20,
		DamageBonus:  instantPoisonValues[rank],
		DamageSchool: engine.Nature,
	}
	if sp := cat.Spells[instantPoisonProcs[rank]]; sp != nil && sp.Direct != nil {
		proc.Spell = sp
		proc.SpellID = sp.ID
		proc.ChancePct += st.Mods.FlatFor(engine.OpProcChance, sp)
	}
	return proc
}

// finisherMinCycleSec is the least time between two finishing moves of one
// kind: the abilities in between take longer than that.
const finisherMinCycleSec = 4

// Choices returns Rogue DPS rotation candidates.
func Choices(cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices {
	best := func(base int) *engine.Spell { return cat.BestRank(base, known, level) }
	c := engine.Choices{}
	if sp := best(Rupture); sp != nil && sp.Periodic != nil {
		c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
	}
	if sp := best(Eviscerate); sp != nil && sp.Direct != nil {
		// As often as the combo points allow (engine/combo.go); the cycle
		// only bounds it.
		c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp, CycleSec: finisherMinCycleSec})
	}
	for _, base := range []int{GhostlyStrike, Shank} {
		if sp := best(base); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
	}
	for _, base := range []int{SinisterStrike, Backstab, Hemorrhage} {
		if sp := best(base); sp != nil && sp.Direct != nil {
			c.Fillers = append(c.Fillers, sp)
		}
	}
	c.Tail = append(c.Tail, engine.Action{Kind: "autoattack"})
	return c
}

// Rotations returns single-target Rogue DPS rotations.
func Rotations(cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action {
	return Choices(cat, known, level, 1).Rotations()
}
