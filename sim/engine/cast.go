package engine

import (
	"math"
	"math/rand/v2"
)

// CastResult is what one cast of a spell is worth. With rng == nil every
// field is an expectation; with an rng it is one sampled outcome.
type CastResult struct {
	Damage      float64
	Healing     float64
	ManaCost    float64
	RageCost    float64
	EnergyCost  float64
	ExecuteSec  float64 // time the cast occupies (max of cast time and GCD)
	CooldownSec float64 // cooldown after modifiers
	DurationSec float64 // periodic effects: duration after modifiers
	Leech       float64 // health the caster gains from the damage (Drain Life, Siphon Life, Death Coil)
}

const defaultGCDMs = 1500

// minHastedGCDSec is the shortest global cooldown spell haste can bring a
// spell down to (the usual client floor; the logs only show 15% haste, which
// stays above it).
const minHastedGCDSec = 1.0

// GCDOf is the global cooldown of a spell in seconds. Spell haste shortens it
// like the cast time: a Forever combat log shows 1.5 s without haste and 1.3 s
// (1.5 / 1.15) with 15% haste, and the same cast times (Immolate 2.0 s to 1.74 s).
// Physical abilities are not scaled by spell haste, and no GCD is lowered under
// minHastedGCDSec (a base GCD that is already shorter stays as it is).
func GCDOf(baseMs int, hastePct float64, physical bool) float64 {
	if baseMs <= 0 {
		baseMs = defaultGCDMs
	}
	gcd := float64(baseMs) / 1000
	if physical || hastePct <= 0 {
		return gcd
	}
	return math.Max(math.Min(gcd, minHastedGCDSec), gcd/(1+hastePct/100))
}

// ExpectedSpellResist returns the expected damage fraction resisted by a target
// with magic resistance `res` against a caster of `casterLevel` with `spellPen`.
// Formula from Forever's Camelot/PaperDollFrameStats.lua:234:
//   ExpectedSpellResistance = 0.75 * resistance / (casterLevel * 5), capped at 0.75.
func ExpectedSpellResist(casterLevel int, res, spellPen float64) float64 {
	if res <= 0 || casterLevel <= 0 {
		return 0
	}
	eff := res - spellPen
	if eff <= 0 {
		return 0
	}
	r := 0.75 * eff / float64(casterLevel*5)
	if r > 0.75 {
		return 0.75
	}
	return r
}

// hitChance returns the chance (0..1) that a spell lands.
func hitChance(sp *Spell, st *State, tgt Target) float64 {
	miss, ok := SpellMiss[tgt.LevelDelta]
	if !ok {
		miss = SpellMiss[3]
	}
	miss -= st.Hit
	miss -= st.Mods.flat(OpHit, sp)
	if miss < MinMiss {
		miss = MinMiss
	}
	if miss > 100 {
		miss = 100
	}
	return 1 - miss/100
}

// CastShape is one spell's numbers against a target, all modifiers applied:
// what the deterministic cycle and the Monte-Carlo loop share. Direct values
// are pre-crit and pre-hit; the caller rolls or weighs those.
type CastShape struct {
	School      School
	ExecuteSec  float64
	CastSec     float64 // cast time or channel length; 0 for an instant
	GCDSec      float64
	CooldownSec float64
	ManaCost    float64
	RageCost    float64
	EnergyCost  float64
	HitChance   float64 // 0..1; 1 for heals
	CritPct     float64 // chance in percent
	CritBonus   float64 // extra damage factor on a crit (0.5 for spells)
	IsHeal      bool
	// Direct portion (0 when absent): the modded average and the width of
	// its range as a share of that average.
	DirectAvg      float64
	DirectVariance float64
	// Periodic portion (Ticks 0 when absent): modded value per tick; DotCrit
	// says whether ticks crit (weighed in per tick, not rolled).
	TickValue   float64
	TickBase    float64 // the tick before the crit expectation: what a tooltip shows
	RampBase    float64 // the part of TickValue that follows the spell's Ramp (0: flat)
	Ticks       float64
	PeriodSec   float64
	DurationSec float64
	// Share of the damage that returns as health (0 = none).
	DirectLeech float64
	TickLeech   float64
	// Area: one cast hits multiple enemies (capped at AreaMax when > 0, with
	// per-jump multiplier ChainFalloff when in (0, 1)).
	Area         bool
	AreaMax      int
	ChainFalloff float64
	// SelfTick is the health each tick of the channel costs the caster.
	SelfTick float64
}

// RampFactor is how much of the base-points part of a tick is dealt, minus
// one, when the tick lands the given time after the DoT was applied: -0.5,
// 0 and +0.5 in the three thirds of its duration. A DoT without Ramp (or
// without a duration) is flat.
func (s *CastShape) RampFactor(sinceApplied float64) float64 {
	if s.RampBase <= 0 || s.DurationSec <= 0 {
		return 0
	}
	phase := int((sinceApplied - 1e-9) / (s.DurationSec / 3))
	switch {
	case phase <= 0:
		return -0.5
	case phase == 1:
		return 0
	}
	return 0.5
}

// AreaHits returns how many enemies one cast of this spell hits in a fight with
// the given enemy count.
func (s *CastShape) AreaHits(enemies int) int {
	if !s.Area || enemies <= 1 {
		return 1
	}
	if s.AreaMax > 0 && enemies > s.AreaMax {
		return s.AreaMax
	}
	return enemies
}

// TargetMult returns the damage multiplier for the idx-th target hit (0-based).
func (s *CastShape) TargetMult(idx int) float64 {
	if idx <= 0 || s.ChainFalloff <= 0 || s.ChainFalloff == 1 {
		return 1
	}
	return math.Pow(s.ChainFalloff, float64(idx))
}

// AreaDamageMult returns the total damage multiplier across all targets hit by
// one cast in a fight with the given enemy count.
func (s *CastShape) AreaDamageMult(enemies int) float64 {
	hits := s.AreaHits(enemies)
	if hits <= 1 {
		return 1
	}
	if s.ChainFalloff <= 0 || s.ChainFalloff == 1 {
		return float64(hits)
	}
	sum := 0.0
	for i := 0; i < hits; i++ {
		sum += s.TargetMult(i)
	}
	return sum
}

// Context is what a spell's numbers depend on beyond the character: the
// DoTs the rotation keeps on the target (base ids), which some talents
// count (Soul Siphon). nil means none.
//
// Taken is how much more damage of each school the enemy takes, in percent,
// from the debuffs the rotation keeps up (Curse of the Elements). They are
// first in the priority list, so every other cast counts as landing under
// them.
type Context struct {
	Dots  map[int]bool
	Taken [NumSchools]float64
}

// DebuffSec is how long a debuff without ticks stays on the enemy.
func DebuffSec(sp *Spell, st *State) float64 {
	ms := float64(sp.DurationMs) + st.Mods.flat(OpDuration, sp)
	ms *= st.Mods.pct(OpDuration, sp)
	return math.Max(0, ms/1000)
}

// ContextOf reads the context from a rotation.
func ContextOf(actions []Action) *Context {
	ctx := &Context{Dots: map[int]bool{}}
	for _, a := range actions {
		if a.Kind == "dot" && a.Spell != nil {
			ctx.Dots[a.Spell.BaseID] = true
		}
		if a.Kind == "debuff" && a.Spell != nil {
			for sc := School(0); sc < NumSchools; sc++ {
				if a.TakenMask&(1<<uint(sc)) != 0 {
					ctx.Taken[sc] += a.TakenPct
				}
			}
		}
	}
	return ctx
}

// RankBonusShare is the share of the healing bonus an outgrown heal rank
// still gets: 5 % less per caster level beyond twelve levels above the last
// level its base points grow at (SpellLevels.MaxLevel), down to none.
//
// Measured on a level-27 priest's tooltips with 124 healing: Lesser Heal
// rank 1 (max level 3) 0.39, rank 2 (max level 9) 0.71, Renew rank 1 (max
// level 13) 0.90, every rank with a max level of 15 or more in full. Most
// ranks stop growing five levels after they are learned, which gives the
// rule as players state it: 1 - (level - 17 - learned at) * 0.05. Damage
// spells keep their full bonus whatever the rank (Corruption rank 1 at
// level 51, Smite rank 1 at 27), and so does the shield. A spell without a
// max level (talent spells) has no ranks to outgrow.
func RankBonusShare(level int, lv Levels) float64 {
	if lv.Max <= 0 {
		return 1
	}
	share := 1 - float64(level-lv.Max-rankGraceLevels)*rankLossPerLevel
	return math.Max(0, math.Min(1, share))
}

const (
	rankGraceLevels  = 12
	rankLossPerLevel = 0.05
)

// Shape computes a spell's cast shape for this state and target, outside
// any rotation.
func Shape(sp *Spell, st *State, tgt Target) CastShape {
	return ShapeIn(sp, st, tgt, nil)
}

// CostModified reports whether a talent changes what the spell costs. The
// game's own cost of a spell without such a talent tells the base mana.
func CostModified(sp *Spell, st *State) bool {
	return st.Mods.flat(OpCost, sp) != 0 || st.Mods.pct(OpCost, sp) != 1 || st.Mods.SchoolCostPct[bestSchool(sp, st)] != 0
}

// EffectPoints is an effect's base value at the character's level with the
// talents that change its points: what a class module reads for an effect the
// catalog does not decode (the attack power of a Windfury proc).
func EffectPoints(sp *Spell, e *Effect, st *State) float64 {
	return st.Mods.points(e.avgBase(st.Level, sp.Levels), e, sp)
}

// CooldownSec is a spell's cooldown after the talents (Soul Warding).
func CooldownSec(sp *Spell, st *State) float64 {
	ms := float64(sp.CooldownMs) + st.Mods.flat(OpCooldown, sp)
	ms *= st.Mods.pct(OpCooldown, sp)
	if ms < 0 {
		ms = 0
	}
	return ms / 1000
}

// bestSchool picks the strongest school from sp.SchoolMask for multi-school
// spells (in WoW a multi-school spell benefits from the highest SP/crit
// among its schools). Single-school spells return sp.School directly.
func bestSchool(sp *Spell, st *State) School {
	mask := sp.SchoolMask
	if mask == 0 || mask&(mask-1) == 0 {
		return sp.School
	}
	best := sp.School
	bestSP := st.SP[best]
	bestCrit := st.Crit[best]
	for sc := Holy; sc < NumSchools; sc++ {
		if mask&(1<<uint(sc)) == 0 {
			continue
		}
		if st.SP[sc] > bestSP || (st.SP[sc] == bestSP && st.Crit[sc] > bestCrit) {
			best, bestSP, bestCrit = sc, st.SP[sc], st.Crit[sc]
		}
	}
	return best
}

// ShapeIn computes a spell's cast shape within a rotation.
func ShapeIn(sp *Spell, st *State, tgt Target, ctx *Context) CastShape {
	sc := bestSchool(sp, st)
	critBonus := SpellCritBonus * st.Mods.pct(OpCritDamage, sp)
	if sp.IsPhysical {
		critBonus = WhiteCritBonus * st.Mods.pct(OpCritDamage, sp)
	} else if extra := st.Mods.SchoolCritBonusPct[sc]; !sp.IsHeal && extra > 0 {
		// Ignite adds extra% of the total crit damage (1 + critBonus) over 4 s.
		critBonus += (1 + critBonus) * (extra / 100)
	}
	s := CastShape{School: sc, IsHeal: sp.IsHeal, CritBonus: critBonus,
		Area: sp.Area, AreaMax: sp.AreaMax, ChainFalloff: sp.ChainFalloff}

	// Time: talents may shorten the cast; haste shortens it further, and the
	// GCD as well (GCDOf). Channels and periodic ticks are not hasted.
	castMs := float64(sp.CastMs) + st.Mods.flat(OpCastTime, sp)
	castMs *= st.Mods.pct(OpCastTime, sp)
	if castMs < 0 {
		castMs = 0
	}
	castSec := castMs / 1000 / (1 + st.HastePct/100)
	s.GCDSec = GCDOf(sp.GCDMs, st.HastePct, sp.IsPhysical)
	s.ExecuteSec = castSec
	if s.GCDSec > s.ExecuteSec {
		s.ExecuteSec = s.GCDSec
	}
	s.CastSec = castSec
	if sp.Channeled && sp.DurationMs > 0 { // a channel occupies its full duration (not haste-scaled in Classic)
		s.CastSec = float64(sp.DurationMs) / 1000
		if s.CastSec > s.ExecuteSec {
			s.ExecuteSec = s.CastSec
		}
	}
	s.CooldownSec = CooldownSec(sp, st)

	// Cost: a fixed amount, or a share of the base mana.
	cost := sp.Cost.Mana + sp.Cost.PctBase/100*st.BaseMana + st.Mods.flat(OpCost, sp)
	cost *= st.Mods.pct(OpCost, sp) * (1 + st.Mods.SchoolCostPct[sc]/100)
	if sp.SelfStack != nil {
		cost *= 1 + sp.SelfStack.CostPct/100
	}
	if cost < 0 {
		cost = 0
	}
	s.ManaCost = cost
	// Talents lower rage and energy costs through the same modifier as mana
	// costs. The client counts rage in tenths there (Improved Heroic Strike
	// is -10 per rank for one point of rage), energy in whole points
	// (Ferocity: -1 per rank).
	costPct := st.Mods.pct(OpCost, sp)
	s.RageCost = math.Max(0, (sp.Cost.Rage+st.Mods.flat(OpCost, sp)/10)*costPct)
	s.EnergyCost = math.Max(0, (sp.Cost.Energy+st.Mods.flat(OpCost, sp))*costPct)
	if sp.Cost.Rage <= 0 {
		s.RageCost = 0
	}
	if sp.Cost.Energy <= 0 {
		s.EnergyCost = 0
	}

	// Power and modifiers. The client keeps direct and periodic amounts
	// apart: SpellModOp 0 changes the direct part, op 22 the periodic one
	// (Shadow Mastery carries both, each with its own spell mask).
	power := st.SP[sc] + st.DamageTaken[sc]
	if sp.SelfStack != nil {
		power += st.Intellect * sp.SelfStack.SPFromIntPct / 100
	}
	schoolPct := 1 + st.schoolDamagePct(sc)/100
	if pct, ok := st.Mods.BaseDamagePct[sp.BaseID]; ok && !sp.IsHeal {
		schoolPct *= 1 + pct/100
	}
	if sp.IsHeal {
		power = st.Healing * RankBonusShare(st.Level, sp.Levels)
		schoolPct = 1 + st.Mods.HealingPct/100
	} else if ctx != nil {
		schoolPct *= st.Mods.dotStackPct(sp, ctx.Dots)
		schoolPct *= 1 + ctx.Taken[sc]/100
	}
	directPct := schoolPct * st.Mods.pct(OpDamage, sp)
	tickPct := schoolPct * st.Mods.pct(OpPeriodic, sp)

	if sp.IsPhysical {
		skill := float64(st.Level * 5)
		if sp.IsRanged {
			if st.Ranged.Skill > 0 {
				skill = st.Ranged.Skill
			}
			miss := RangedMiss(skill, tgt.Defense) - st.MeleeHit - st.Mods.flat(OpHit, sp)
			if miss < 0 {
				miss = 0
			}
			s.HitChance = 1 - miss/100
			s.CritPct = st.RangedCrit - (tgt.Defense-skill)*0.2 + st.Mods.flat(OpCrit, sp)
		} else {
			if st.MainHand.Skill > 0 {
				skill = st.MainHand.Skill
			}
			tbl := MeleeTableForever(tgt, skill, st.MeleeCrit, st.Expertise, false)
			miss := math.Max(0, tbl.Miss-st.MeleeHit-st.Mods.flat(OpHit, sp))
			s.HitChance = math.Max(0, 1-(miss+tbl.Dodge+tbl.Parry)/100)
			s.CritPct = tbl.Crit + st.Mods.flat(OpCrit, sp)
		}
		s.CritPct = math.Min(100, math.Max(0, s.CritPct))
		// An off-hand strike needs a weapon there (a shield or nothing: no hit).
		if sp.Direct != nil && !(sp.OffHand && st.OffHand.Speed <= 0) {
			base := st.Mods.points(sp.Direct.avgBase(st.Level, sp.Levels)+comboBase(sp, sp.Direct), sp.Direct, sp)
			wep := 0.0
			if sp.WeaponPct > 0 {
				wep = WeaponHitAvg(st, sp) * (sp.WeaponPct / 100)
			}
			if sp.OffHand && sp.ImbueBonusPct != 0 && st.OffHandImbue != nil && st.OffHandImbue.Kind == sp.ImbueBonusKind {
				directPct *= 1 + sp.ImbueBonusPct/100
			}
			ap := EffectiveAP(st)
			if sp.IsRanged {
				ap = st.RangedAttackPower
			}
			armor := 1.0
			if sp.School == Physical {
				armor = ArmorMultiplierTarget(st.Level, tgt, st.ArmorPen)
			}
			// A weapon strike of a magic school carries a spell power
			// coefficient in the client (Holy Strike: 0.429). Physical
			// strikes keep the column's default of 1 without using it.
			bonus := 0.0
			if sp.School != Physical {
				taken := st.DamageTaken[sc]
				bonus = sp.Direct.Coeff*(power-taken) + taken
			}
			s.DirectAvg = (wep + base + sp.APCoeff*ap + bonus + st.Mods.flat(OpDamage, sp)) * armor * directPct
			s.DirectLeech = sp.Direct.Leech
			// On-next-swing abilities (Heroic Strike, Cleave) fire on MH swing cadence instead of GCD,
			// replacing the white MH hit without double-counting the auto-attack weapon damage.
			if sp.OnSwing && st.MainHand.Speed > 0 {
				swingSec := st.MainHand.Speed / (1 + st.MeleeHastePct/100)
				if swingSec > 0 {
					s.GCDSec = 0
					s.ExecuteSec = swingSec
				}
				if sp.WeaponPct > 0 {
					mhWhite := WeaponHitAvg(st, sp) * armor
					if s.DirectAvg > mhWhite {
						s.DirectAvg -= mhWhite
					}
				}
			}
		}
		if sp.Periodic != nil && sp.DurationMs > 0 {
			durMs := float64(sp.DurationMs) + st.Mods.flat(OpDuration, sp)
			durMs *= st.Mods.pct(OpDuration, sp)
			s.DurationSec = durMs / 1000
			s.PeriodSec = float64(sp.Periodic.PeriodMs) / 1000
			if s.PeriodSec > 0 {
				s.Ticks = s.DurationSec / s.PeriodSec
			}
			base := st.Mods.points(sp.Periodic.avgBase(st.Level, sp.Levels)+comboBase(sp, sp.Periodic), sp.Periodic, sp)
			ap := EffectiveAP(st)
			if sp.IsRanged {
				ap = st.RangedAttackPower
			}
			// Bleeds ignore armor and scale with AP.
			apTick := 0.0
			if s.Ticks > 0 && sp.APCoeff > 0 {
				apTick = sp.APCoeff * ap / s.Ticks
			}
			s.TickValue = (base + apTick) * tickPct
			s.TickBase = s.TickValue
		}
		return s
	}

	s.CritPct = math.Min(100, math.Max(0, st.Crit[sc]+st.Mods.flat(OpCrit, sp)))
	s.HitChance = 1.0
	resistMult := 1.0
	if !sp.IsHeal {
		s.HitChance = hitChance(sp, st, tgt)
		if res := ExpectedSpellResist(st.Level, tgt.Resistance[sc], st.SpellPen); res > 0 {
			if sp.Binary {
				// Binary spells cannot partially resist; resistance reduces full hit chance.
				s.HitChance *= 1 - res
			} else {
				resistMult = 1 - res
			}
		}
	}

	if sp.Direct != nil {
		base := st.Mods.points(sp.Direct.avgBase(st.Level, sp.Levels), sp.Direct, sp)
		s.DirectAvg = (base + st.Mods.flat(OpDamage, sp) + sp.Direct.Coeff*power) * directPct * resistMult
		// The range comes from the base points alone: the bonus from spell
		// power is the same on every cast (the tooltips show it: Shadow Bolt
		// rank 7 spans 18 points at 148 base and 0.114 variance).
		if s.DirectAvg > 0 {
			s.DirectVariance = sp.Direct.Variance * base * directPct * resistMult / s.DirectAvg
		}
		s.DirectLeech = sp.Direct.Leech
	}
	if sp.Absorb != nil && sp.Direct == nil {
		// A shield: its amount plus the healing bonus; talents change the
		// base points (Improved Power Word: Shield). It cannot crit or miss,
		// and "healing done" percentages do not apply to it.
		base := st.Mods.points(sp.Absorb.avgBase(st.Level, sp.Levels), sp.Absorb, sp)
		s.DirectAvg = base + sp.Absorb.Coeff*st.Healing
		s.IsHeal, s.HitChance, s.CritPct = true, 1, 0
	}
	if sp.Periodic != nil && sp.DurationMs > 0 {
		durMs := float64(sp.DurationMs) + st.Mods.flat(OpDuration, sp)
		durMs *= st.Mods.pct(OpDuration, sp)
		s.DurationSec = durMs / 1000
		s.PeriodSec = float64(sp.Periodic.PeriodMs) / 1000
		if s.PeriodSec > 0 {
			s.Ticks = s.DurationSec / s.PeriodSec
		}
		base := st.Mods.points(sp.Periodic.avgBase(st.Level, sp.Levels), sp.Periodic, sp)
		s.TickValue = (base + sp.Periodic.Coeff*power) * tickPct * resistMult
		s.TickBase = s.TickValue
		s.TickLeech = sp.Periodic.Leech
		// DoTs crit only when a talent says so; the crit is weighed into the
		// tick value (per-tick rolls would barely move the variance).
		critFactor := 1.0
		if !sp.IsHeal && (sp.Periodic.Crits || st.Mods.dotMayCrit(sc)) {
			critFactor = 1 + s.CritPct/100*s.CritBonus
			s.TickValue *= critFactor
		}
		if sp.Ramp {
			s.RampBase = base * tickPct * resistMult * critFactor
		}
	}
	if sp.SelfTick != nil {
		// What the channel does to its caster: the tooltip shows the same
		// number as for the enemies, so spell power counts; talents that
		// raise the damage are taken as not raising this.
		s.SelfTick = sp.SelfTick.avgBase(st.Level, sp.Levels) + sp.SelfTick.Coeff*power
	}
	return s
}

// SampleDirect rolls one direct hit of the shape: damage (or healing) after
// the hit, variance and crit rolls. With rng == nil it is the expectation.
func (s *CastShape) SampleDirect(rng *rand.Rand) float64 {
	if s.DirectAvg == 0 {
		return 0
	}
	val := s.DirectAvg
	if rng != nil {
		if rng.Float64() >= s.HitChance {
			return 0
		}
		if s.DirectVariance > 0 {
			span := val * s.DirectVariance
			val = val - span/2 + rng.Float64()*span
		}
		if rng.Float64() < s.CritPct/100 {
			val *= 1 + s.CritBonus
		}
		return val
	}
	return val * (1 + s.CritPct/100*s.CritBonus) * s.HitChance
}

// SampleLanded rolls the direct part of a cast that already hit: the damage
// range and the crit. With rng == nil it is the expectation of a hit.
func (s *CastShape) SampleLanded(rng *rand.Rand) float64 {
	if s.DirectAvg == 0 {
		return 0
	}
	val := s.DirectAvg
	if rng == nil {
		return val * (1 + s.CritPct/100*s.CritBonus)
	}
	if s.DirectVariance > 0 {
		span := val * s.DirectVariance
		val = val - span/2 + rng.Float64()*span
	}
	if rng.Float64() < s.CritPct/100 {
		val *= 1 + s.CritBonus
	}
	return val
}

// ResolveCast evaluates one cast of a spell against the target, outside any
// rotation.
func ResolveCast(sp *Spell, st *State, tgt Target, rng *rand.Rand) CastResult {
	return ResolveCastIn(sp, st, tgt, nil, rng)
}

// ResolveCastIn evaluates one cast of a spell within a rotation.
// Heals use the healing bonus and never miss; damage rolls the spell hit
// table. Partial resists are not modeled in Stage 1 (noted in the docs).
func ResolveCastIn(sp *Spell, st *State, tgt Target, ctx *Context, rng *rand.Rand) CastResult {
	s := ShapeIn(sp, st, tgt, ctx)
	manaCost := s.ManaCost
	if manaCost > 0 && s.CritPct > 0 && len(st.Mods.CritManaRefunds) > 0 {
		refundPct := 0.0
		for _, ref := range st.Mods.CritManaRefunds {
			if ref.HealOnly && !s.IsHeal {
				continue
			}
			if ref.SchoolMask != 0 && ref.SchoolMask&(1<<uint(s.School)) == 0 {
				continue
			}
			refundPct += ref.Pct
		}
		if refundPct > 100 {
			refundPct = 100
		}
		if refundPct > 0 {
			// Base mana cost refund on crit (Illumination, Master of Elements).
			manaCost -= sp.Cost.Mana * (refundPct / 100) * s.HitChance * (s.CritPct / 100)
			if manaCost < 0 {
				manaCost = 0
			}
		}
	}
	r := CastResult{ManaCost: manaCost, RageCost: s.RageCost, EnergyCost: s.EnergyCost, ExecuteSec: s.ExecuteSec, CooldownSec: s.CooldownSec, DurationSec: s.DurationSec}

	direct := s.SampleDirect(rng)

	// Periodic portion: binary application (the whole DoT/HoT misses or
	// lands), value per tick.
	periodic := 0.0
	if s.Ticks > 0 {
		land := s.HitChance
		if rng != nil {
			if rng.Float64() < s.HitChance {
				land = 1
			} else {
				land = 0
			}
		}
		periodic = s.Ticks * s.TickValue * land
	}

	if s.IsHeal {
		r.Healing = direct + periodic
	} else {
		r.Damage = direct + periodic
		r.Leech = direct*s.DirectLeech + periodic*s.TickLeech
	}
	return r
}

// comboBase is what a finishing move gains from its combo points: the model
// spends finishers at five points.
func comboBase(sp *Spell, e *Effect) float64 {
	if !sp.Cost.ComboPoints {
		return 0
	}
	return e.PerPoint * MaxComboPoints
}
