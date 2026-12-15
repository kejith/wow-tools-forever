// Package warrior models the Warrior: Arms and Fury melee DPS rotations
// (Auto-Attacks with MH/OH, Mortal Strike, Bloodthirst, Whirlwind, Overpower,
// Rend, Heroic Strike, Slam, and Cleave against multiple enemies).
package warrior

import (
	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// First ranks of Warrior DPS abilities (Forever DB2 IDs).
const (
	HeroicStrike = 78
	Rend         = 772
	Overpower    = 7384
	Cleave       = 845
	Slam         = 1240193
	Whirlwind    = 1680
	Bloodthirst  = 23881
	MortalStrike = 12294
	ThunderClap  = 6343
	Execute      = 5308
	ShieldSlam   = 23922
	Revenge      = 6572
	SunderArmor  = 7386
)

// Prepare configures Warrior physical scaling, AoE flags, and fallback cooldowns.
func Prepare(cat *catalog.Catalog) {
	cat.PrepareOnce(prepare)
}

func prepare(cat *catalog.Catalog) {
	for _, id := range cat.Chains[Bloodthirst] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			sp.APCoeff = 0.45
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 6000
			}
		}
	}
	for _, id := range cat.Chains[MortalStrike] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 6000
			}
		}
	}
	for _, id := range cat.Chains[Whirlwind] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			sp.Area = true
			sp.AreaMax = 4
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 10000
			}
		}
	}
	for _, id := range cat.Chains[Overpower] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 5000
			}
		}
	}
	for _, id := range cat.Chains[HeroicStrike] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			sp.OnSwing = true
		}
	}
	for _, id := range cat.Chains[Cleave] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			sp.OnSwing = true
			sp.Area = true
			sp.AreaMax = 2
		}
	}
	// Execute's damage is a script on a dummy effect: its base points, plus
	// 3/6/9/12/15 per point of rage beyond the cost (EffectChainAmplitude),
	// no share of the attack power. The model casts it at its cost, so only
	// the base points count.
	for _, id := range cat.Chains[Execute] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			if bp, ok := executeBase[id]; ok && sp.Direct == nil {
				sp.Direct = &engine.Effect{BP: bp}
			}
		}
	}
	for _, id := range cat.Chains[ShieldSlam] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 6000
			}
		}
	}
	for _, id := range cat.Chains[Revenge] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 5000
			}
		}
	}
	for _, id := range cat.Chains[SunderArmor] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			if sp.Direct == nil {
				// Sunder Armor deals 0 direct damage but generates 260 flat threat in threat.json.
				sp.Direct = &engine.Effect{BP: 1}
			}
		}
	}
	// Rend deals its base points per tick: the client gives it no share of
	// the attack power.
	for _, id := range cat.Chains[Rend] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
		}
	}
}

// AreaSpells returns Warrior multi-target abilities.
func AreaSpells(cat *catalog.Catalog, known map[int]bool, level int) []*engine.Spell {
	var out []*engine.Spell
	for _, base := range []int{Whirlwind, Cleave} {
		if sp := cat.BestRank(base, known, level); sp != nil && sp.Area {
			out = append(out, sp)
		}
	}
	return out
}

// executeBase is the base damage of each Execute rank (effect 0, a dummy).
var executeBase = map[int]float64{5308: 125, 20658: 200, 20660: 325, 20661: 450, 20662: 600}

// Choices returns candidate Arms/Fury DPS rotation building blocks.
func Choices(cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices {
	best := func(base int) *engine.Spell { return cat.BestRank(base, known, level) }
	c := engine.Choices{}
	// Slam has a 15 s cooldown in Forever (SpellCooldowns, category 2412;
	// Improved Slam shortens it): one cast per cooldown, not a filler.
	for _, base := range []int{MortalStrike, Bloodthirst, Whirlwind, Slam} {
		if sp := best(base); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
	}
	if sp := best(Rend); sp != nil && sp.Periodic != nil {
		c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
	}
	if sp := best(Execute); sp != nil && sp.Direct != nil {
		c.Tail = append(c.Tail, engine.Action{Kind: "execute", Spell: sp})
	}
	if sp := best(HeroicStrike); sp != nil && sp.Direct != nil {
		c.Fillers = append(c.Fillers, sp)
	}
	if enemies > 1 {
		if sp := best(Cleave); sp != nil && sp.Direct != nil {
			c.Fillers = append(c.Fillers, sp)
		}
	}
	c.Tail = append(c.Tail, engine.Action{Kind: "autoattack"})
	return c
}

// TankChoices returns Protection Warrior tank rotation candidates (Shield Slam,
// Revenge, Sunder Armor, Heroic Strike/Cleave, Auto-Attack).
func TankChoices(cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices {
	best := func(base int) *engine.Spell { return cat.BestRank(base, known, level) }
	c := engine.Choices{}
	for _, base := range []int{ShieldSlam, Revenge, Bloodthirst, MortalStrike} {
		if sp := best(base); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
	}
	if sp := best(SunderArmor); sp != nil && sp.Direct != nil {
		c.Fillers = append(c.Fillers, sp)
	}
	if sp := best(HeroicStrike); sp != nil && sp.Direct != nil {
		c.Fillers = append(c.Fillers, sp)
	}
	if enemies > 1 {
		if sp := best(Cleave); sp != nil && sp.Direct != nil {
			c.Fillers = append(c.Fillers, sp)
		}
	}
	c.Tail = append(c.Tail, engine.Action{Kind: "autoattack"})
	return c
}

// Rotations returns single-target Warrior DPS rotations.
func Rotations(cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action {
	return Choices(cat, known, level, 1).Rotations()
}

// RotationsForSpec returns Tank rotations for protection / ehp / tps, else DPS rotations.
func RotationsForSpec(spec, metric string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action {
	if metric == "ehp" || metric == "tps" || spec == "protection" {
		if rots := TankChoices(cat, known, level, 1).Rotations(); len(rots) > 0 {
			return rots
		}
	}
	return Choices(cat, known, level, 1).Rotations()
}
