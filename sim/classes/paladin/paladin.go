// Package paladin models the Paladin: Holy healing (Holy Light, Flash of Light,
// Holy Shock, Illumination crit refunds, Blessing of Wisdom) and Holy spell damage
// (Exorcism, Hammer of Wrath, Consecration, Holy Wrath). Phase 3 adds Retribution melee.
package paladin

import (
	"sync"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// First ranks of Paladin spells (Forever DB2 IDs).
const (
	HolyLight        = 635
	FlashOfLight     = 19750
	HolyShockHeal    = 25914
	HolyShockDmg     = 25912
	Exorcism         = 879
	HammerOfWrath    = 24275
	Consecration     = 26573
	HolyWrath        = 2812
	BlessingOfWisdom    = 19742
	HolyStrike          = 679
	HammerRighteous     = 407632
	SealOfRighteousness = 20154
	SealOfCommand       = 20375
	Judgement           = 20271
	HolyShield          = 20925
)

const (
	auraPeriodicMana = 24
)

var healChains = []int{HolyLight, FlashOfLight}

// Prepare links Consecration with its periodic AoE pulse spell and flags Holy Wrath as AoE.
func Prepare(cat *catalog.Catalog) {
	cat.PrepareOnce(prepare)
}

func prepare(cat *catalog.Catalog) {
	cat.LinkAreaDummyPulse(Consecration, true, false, false)
	for _, id := range cat.Chains[HolyWrath] {
		if sp := cat.Spells[id]; sp != nil {
			sp.Area = true
		}
	}
	for _, id := range cat.Chains[HolyStrike] {
		if sp := cat.Spells[id]; sp != nil {
			sp.IsPhysical = true
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 10000 // the client's category cooldown
			}
		}
	}
	if sp := cat.Spells[sealOfCommandProc]; sp != nil {
		// The proc is a melee attack of its own, not a cast.
		sp.IsPhysical = true
		sp.GCDMs, sp.CastMs = 0, 0
	}
	for _, id := range cat.Chains[Judgement] {
		if sp := cat.Spells[id]; sp != nil && sp.CooldownMs == 0 {
			sp.CooldownMs = 10000
		}
	}
	for _, id := range cat.Chains[HolyShield] {
		if sp := cat.Spells[id]; sp != nil {
			if sp.CooldownMs == 0 {
				sp.CooldownMs = 10000
			}
			if sp.Direct == nil {
				// Holy Shield reactive block Holy damage (~4 blocks per 10s CD).
				sp.School = engine.Holy
				sp.Direct = &engine.Effect{BP: 260, Coeff: 0.20}
			}
		}
	}
}

// sealOfCommandProc is the attack Seal of Command triggers (aura 42 of every
// rank): 70% weapon damage as Holy with a spell power coefficient of 0.29,
// rolled like a melee attack. Improved Seals covers it by its class mask.
const sealOfCommandProc = 20424

// sealOfCommandPPM: the seal's procs per minute are Classic's 7. The table
// that would hold the client's rate is not in the cache: unverified.
const sealOfCommandPPM = 7.0

// judgementsOfCommand are the damage spells of a Judgement with Seal of
// Command up, by the seal's rank. Their base damage is what the target takes
// while stunned; the tooltip gives half of it for a target that is not.
var judgementsOfCommand = []int{20467, 20963, 20964, 20965, 20966}

// judgementOfRighteousness is the first rank of the damage spell of a
// Judgement with Seal of Righteousness up (one rank per seal rank).
const judgementOfRighteousness = 20187

// SealProc returns the Retribution melee Seal proc effect (Seal of Command 7 PPM
// or Seal of Righteousness 100% on-hit Holy bonus) if known.
func SealProc(cat *catalog.Catalog, known map[int]bool, level int, mh engine.Weapon, holySP float64) (*engine.ProcEffect, *engine.Spell) {
	if sp := cat.BestRank(SealOfCommand, known, level); sp != nil {
		proc := &engine.ProcEffect{
			Name:         sp.Name,
			SpellID:      sp.ID,
			Trigger:      engine.TriggerMeleeHit,
			PPM:          sealOfCommandPPM,
			DamageSchool: engine.Holy,
		}
		if hit := cat.Spells[sealOfCommandProc]; hit != nil && hit.Direct != nil {
			// The engine takes the attack's damage for the weapon, attack
			// power and spell power of each evaluation.
			proc.Spell = hit
		} else {
			proc.DamageBonus = mh.Avg()*0.70 + holySP*0.29
		}
		return proc, sp
	}
	if sp := cat.BestRank(SealOfRighteousness, known, level); sp != nil {
		speed := mh.Speed
		if speed <= 0 {
			speed = 2.6
		}
		dmg := float64(level)*0.85*speed/2.0 + holySP*0.10*speed
		return &engine.ProcEffect{
			Name:         sp.Name,
			SpellID:      sp.ID,
			Trigger:      engine.TriggerMeleeHit,
			ChancePct:    100,
			DamageBonus:  dmg,
			DamageSchool: engine.Holy,
		}, sp
	}
	return nil, nil
}

// judgements holds the Judgement spell with the damage of the judged seal,
// by catalog and damage spell: built once, so a rotation keeps one pointer.
var judgements sync.Map

type judgementKey struct {
	cat    *catalog.Catalog
	damage int
}

// JudgementOf is Judgement with the damage it deals for the seal the model
// keeps up: Judgement itself is a script effect without numbers, the damage
// is a spell of its own per seal and rank. With Seal of Command that is
// Judgement of Command, a melee attack for half its base against a target
// that is not stunned; else Judgement of Righteousness.
func JudgementOf(cat *catalog.Catalog, known map[int]bool, level int) *engine.Spell {
	judge := cat.BestRank(Judgement, known, level)
	if judge == nil {
		return nil
	}
	var damage *engine.Spell
	command := false
	if seal := cat.BestRank(SealOfCommand, known, level); seal != nil {
		if r := cat.RankNumber(seal.ID); r >= 1 && r <= len(judgementsOfCommand) {
			damage, command = cat.Spells[judgementsOfCommand[r-1]], true
		}
	} else if seal := cat.BestRank(SealOfRighteousness, known, level); seal != nil {
		if chain := cat.Chains[judgementOfRighteousness]; len(chain) > 0 {
			r := cat.RankNumber(seal.ID)
			if r < 1 {
				r = 1
			}
			if r > len(chain) {
				r = len(chain)
			}
			damage = cat.Spells[chain[r-1]]
		}
	}
	if damage == nil || damage.Direct == nil {
		return nil
	}
	key := judgementKey{cat, damage.ID}
	if sp, ok := judgements.Load(key); ok {
		return sp.(*engine.Spell)
	}
	sp := *judge
	d := *damage.Direct
	if command {
		d.BP /= 2
		d.PerLevel /= 2
		d.Coeff /= 2
		sp.IsPhysical = true // rolled like a melee attack; Holy, so no armor
	}
	sp.Direct = &d
	sp.School, sp.SchoolMask = damage.School, damage.SchoolMask
	sp.Levels = damage.Levels
	sp.ClassMask = damage.ClassMask // Improved Seals covers the judgements
	actual, _ := judgements.LoadOrStore(key, &sp)
	return actual.(*engine.Spell)
}

// AreaSpells are the best known ranks of Paladin AoE spells.
func AreaSpells(cat *catalog.Catalog, known map[int]bool, level int) []*engine.Spell {
	var out []*engine.Spell
	for _, base := range []int{Consecration, HolyWrath} {
		if sp := cat.BestRank(base, known, level); sp != nil && sp.Area {
			out = append(out, sp)
		}
	}
	return out
}

// ChoicesForSpec returns Holy or Retribution damage rotation candidates.
func ChoicesForSpec(spec string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices {
	if spec == "retribution" || spec == "" {
		best := func(base int) *engine.Spell { return cat.BestRank(base, known, level) }
		c := engine.Choices{}
		// Exorcism and Holy Wrath are left out: the spellbook holds the
		// ranks that work on Undead and Demons only, and the model's enemy
		// is neither.
		if sp := best(HolyStrike); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
		if sp := JudgementOf(cat, known, level); sp != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
		if sp := best(Consecration); sp != nil && sp.Periodic != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
		}
		if sp := best(HammerOfWrath); sp != nil && sp.Direct != nil {
			c.Tail = append(c.Tail, engine.Action{Kind: "execute", Spell: sp})
		}
		c.Tail = append(c.Tail, engine.Action{Kind: "autoattack"})
		return c
	}
	return Choices(cat, known, level, enemies)
}

// RotationsForSpec returns Paladin rotation candidates for the given spec and metric.
func RotationsForSpec(spec, metric string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action {
	if metric == "ehp" || metric == "tps" || spec == "protection" {
		best := func(base int) *engine.Spell { return cat.BestRank(base, known, level) }
		c := engine.Choices{}
		for _, base := range []int{HolyShield, Judgement, HolyStrike} {
			sp := best(base)
			if base == Judgement {
				sp = JudgementOf(cat, known, level)
			}
			if sp != nil && sp.Direct != nil {
				c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
			}
		}
		if sp := best(Consecration); sp != nil && sp.Periodic != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
		}
		c.Tail = append(c.Tail, engine.Action{Kind: "autoattack"})
		if rots := c.Rotations(); len(rots) > 0 {
			return rots
		}
	}
	if metric == "dps" {
		return ChoicesForSpec(spec, cat, known, level, 1).Rotations()
	}
	return Rotations(metric, cat, known, level)
}

// Choices returns the Holy spell damage rotation candidates (Phase 3 extends with Retribution melee).
func Choices(cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices {
	best := func(base int) *engine.Spell { return cat.BestRank(base, known, level) }
	c := engine.Choices{}
	for _, base := range []int{Exorcism, HammerOfWrath, HolyShockDmg} {
		if sp := best(base); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
	}
	if sp := best(Consecration); sp != nil && sp.Periodic != nil {
		c.Optional = append(c.Optional, engine.Action{Kind: "dot", Spell: sp})
	}
	if enemies > 1 {
		if sp := best(HolyWrath); sp != nil && sp.Direct != nil {
			c.Optional = append(c.Optional, engine.Action{Kind: "cooldown", Spell: sp})
		}
	}
	// Ensure at least one filler exists when no melee swing is modeled yet.
	if sp := best(Exorcism); sp != nil && sp.Direct != nil {
		c.Fillers = append(c.Fillers, sp)
	} else if sp := best(Consecration); sp != nil && sp.Periodic != nil {
		c.Fillers = append(c.Fillers, sp)
	}
	return c
}

// HealSources returns every known Paladin heal rank for the demand planner.
func HealSources(cat *catalog.Catalog, known map[int]bool, level, targets int) ([]engine.HealSource, *engine.Action) {
	var out []engine.HealSource
	for _, hs := range cat.KnownRanks(HolyShockHeal, known, level) {
		if hs.Direct != nil {
			out = append(out, engine.HealSource{Action: engine.Action{Kind: "cooldown", Spell: hs}, Targets: targets, Group: HolyShockHeal})
		}
	}
	seen := map[int]bool{}
	for _, base := range healChains {
		for _, rank := range cat.KnownRanks(base, known, level) {
			if seen[rank.ID] || rank.Direct == nil {
				continue
			}
			seen[rank.ID] = true
			out = append(out, engine.HealSource{Action: engine.Action{Kind: "heal", Spell: rank}})
		}
	}
	return out, nil
}

// Rotations returns the Paladin rotation candidates for the given metric.
func Rotations(metric string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action {
	if metric == "dps" {
		return Choices(cat, known, level, 1).Rotations()
	}
	var rots [][]engine.Action
	var prefixes [][]engine.Action
	prefixes = append(prefixes, nil)
	if hs := cat.BestRank(HolyShockHeal, known, level); hs != nil && hs.Direct != nil {
		prefixes = append(prefixes, []engine.Action{{Kind: "cooldown", Spell: hs}})
	}
	seen := map[int]bool{}
	for _, base := range healChains {
		for _, rank := range cat.KnownRanks(base, known, level) {
			if seen[rank.ID] || rank.Direct == nil {
				continue
			}
			seen[rank.ID] = true
			for _, p := range prefixes {
				r := append([]engine.Action{}, p...)
				r = append(r, engine.Action{Kind: "heal", Spell: rank})
				rots = append(rots, r)
			}
		}
	}
	return rots
}

// sealOfTheCrusader is the first rank of Seal of the Crusader; its
// judgement makes the target take more Holy damage (aura 14, school mask
// Holy), by the seal's rank.
const sealOfTheCrusader = 21082

var crusaderJudgement = map[int]float64{21082: 23, 20162: 35, 20305: 58, 20306: 92, 20307: 127, 20308: 161}

// JudgementOfTheCrusader returns the Holy damage the target takes more
// while the paladin's Judgement of the Crusader is on it, and the seal that
// was judged (nil when the paladin knows none). It is judged once at the
// pull and the paladin's melee hits keep it up.
func JudgementOfTheCrusader(cat *catalog.Catalog, known map[int]bool, level int) (float64, *engine.Spell) {
	sp := cat.BestRank(sealOfTheCrusader, known, level)
	if sp == nil {
		return 0, nil
	}
	if v, ok := crusaderJudgement[sp.ID]; ok {
		return v, sp
	}
	return 0, nil
}
