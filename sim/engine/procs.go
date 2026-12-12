package engine

import (
	"math"
	"math/rand/v2"
)

// ProcTrigger identifies which combat event can trigger a ProcEffect.
type ProcTrigger string

const (
	TriggerSpellHit     ProcTrigger = "spell_hit"
	TriggerSpellCrit    ProcTrigger = "spell_crit"
	TriggerSpellCast    ProcTrigger = "spell_cast"
	TriggerPeriodicTick ProcTrigger = "periodic_tick"
	TriggerMeleeHit     ProcTrigger = "melee_hit"
	TriggerMeleeCrit    ProcTrigger = "melee_crit"
	TriggerHealCrit     ProcTrigger = "heal_crit"
)

// ProcEffect models a chance-on-event or PPM proc from a talent, trinket,
// weapon enchant, or set bonus (with optional internal cooldown and buff duration).
type ProcEffect struct {
	Name          string             `json:"name,omitempty"`
	SpellID       int                `json:"spellId,omitempty"`
	Trigger       ProcTrigger        `json:"trigger"`
	ChancePct     float64            `json:"chancePct,omitempty"`     // direct trigger chance (0..100)
	PPM           float64            `json:"ppm,omitempty"`           // procs per minute (uses weapon/cast speed)
	ICDSec        float64            `json:"icdSec,omitempty"`        // internal cooldown in seconds
	DurationSec   float64            `json:"durationSec,omitempty"`   // buff duration (0 = instant proc)
	// MaxStacks > 1: every trigger adds one application of the buff, up to
	// that many, and renews its duration (Vengeance: five).
	MaxStacks     int                `json:"maxStacks,omitempty"`
	// Swings > 0: the buff lasts for that many of the character's next white
	// swings instead of a time (Flurry: the next 3); DurationSec then only
	// bounds it.
	Swings        int                `json:"swings,omitempty"`
	SchoolMask    uint32             `json:"schoolMask,omitempty"`    // 0 = any school
	StatDelta     map[string]float64 `json:"statDelta,omitempty"`     // temporary stats while buff is active
	DamagePct     float64            `json:"damagePct,omitempty"`     // +% damage while active (e.g. Vengeance)
	DamageBonus   float64            `json:"damageBonus,omitempty"`   // flat instant proc damage (e.g. Fiery/DMC)
	DamageSchool  School             `json:"damageSchool,omitempty"`  // school of DamageBonus
	ExtraAttack   bool               `json:"extraAttack,omitempty"`   // triggers an extra main-hand swing
	// Spell: the proc casts this spell (a poison, Seal of Command). Its
	// damage is the spell's expected damage for the character as it is when
	// evaluated, misses and crits included, so it follows weapon swaps and
	// stat changes; DamageBonus is then not used.
	Spell *Spell `json:"-"`
	CostRefundPct float64            `json:"costRefundPct,omitempty"` // e.g. 100 for Clearcasting next-cast free
}

// OnUseEffect models an activated cooldown or on-use trinket buff.
type OnUseEffect struct {
	Name          string             `json:"name,omitempty"`
	SpellID       int                `json:"spellId,omitempty"`
	CooldownSec   float64            `json:"cooldownSec"`
	DurationSec   float64            `json:"durationSec"`
	StatDelta     map[string]float64 `json:"statDelta,omitempty"`
	DamagePct     float64            `json:"damagePct,omitempty"`   // +% damage while active (Arcane Power, Death Wish)
	CostPct       float64            `json:"costPct,omitempty"`     // +% mana cost while active (Arcane Power +30%)
	HastePct      float64            `json:"hastePct,omitempty"`    // +% spell/melee/ranged haste while active
	EnergyRegenX  float64            `json:"energyRegenX,omitempty"` // extra energy regen multiplier (Adrenaline Rush = 1.0 -> 2x)
	SharedLockout bool               `json:"sharedLockout,omitempty"` // true for on-use trinkets (2nd trinket waits DurationSec)
	// SpellMods are talent-style modifiers of the character's spells while
	// the effect is active (Lightning Mastery: Lightning Bolt casts 0.5 s
	// faster, Chain Lightning has no cooldown). The model spreads them over
	// the fight by the effect's uptime.
	SpellMods []SpellMod `json:"-"`
}

// withOnUseSpellMods returns the state with the spell modifiers of its
// on-use effects added at their share of the fight (the state itself when
// there are none).
func withOnUseSpellMods(st *State, fight Fight) *State {
	var mods []SpellMod
	for _, u := range st.Mods.OnUse {
		if len(u.SpellMods) == 0 {
			continue
		}
		up := OnUseUptime(u.CooldownSec, u.DurationSec, fight.Seconds, 0)
		for _, m := range u.SpellMods {
			m.Value *= up
			mods = append(mods, m)
		}
	}
	if len(mods) == 0 {
		return st
	}
	out := *st
	out.Mods = st.Mods.Clone()
	out.Mods.SpellMods = append(out.Mods.SpellMods, mods...)
	// The on-use entries keep their other effects; the modifiers are spent.
	for i := range out.Mods.OnUse {
		out.Mods.OnUse[i].SpellMods = nil
	}
	return &out
}

// OnUseUptime returns the fraction of fightSec during which an on-use buff
// starting at delaySec is active.
func OnUseUptime(cooldownSec, durationSec, fightSec, delaySec float64) float64 {
	if fightSec <= 0 || durationSec <= 0 || delaySec >= fightSec {
		return 0
	}
	if cooldownSec < durationSec {
		cooldownSec = durationSec
	}
	active := 0.0
	for start := delaySec; start < fightSec; start += cooldownSec {
		end := math.Min(fightSec, start+durationSec)
		active += end - start
	}
	return math.Min(1, active/fightSec)
}

// ProcUptime returns the steady-state active fraction (0..1) of a proc with
// trigger rate triggerRatePS (events/s), direct chance or PPM, internal
// cooldown icdSec, and buff duration durationSec.
func ProcUptime(triggerRatePS, chancePct, ppm, speedSec, icdSec, durationSec float64) float64 {
	if triggerRatePS <= 0 || durationSec <= 0 {
		return 0
	}
	chance := chancePct / 100
	if chance <= 0 && ppm > 0 {
		if speedSec <= 0 {
			speedSec = 2.4
		}
		chance = math.Min(1, ppm*speedSec/60.0)
	}
	if chance <= 0 {
		return 0
	}
	procRate := triggerRatePS * chance
	if procRate <= 0 {
		return 0
	}
	meanTimeToProc := 1.0 / procRate
	// After a proc fires, it cannot fire again for at least icdSec; once the ICD
	// expires (or immediately if icdSec == 0), the next proc arrives in meanTimeToProc.
	cycle := math.Max(icdSec, 0) + meanTimeToProc
	if icdSec <= 0 {
		// Refreshable buff without ICD: Poisson coverage 1 - exp(-procRate * duration).
		return 1 - math.Exp(-procRate*durationSec)
	}
	return math.Min(1, durationSec/cycle)
}

// ProcSummary aggregates expected steady-state proc and on-use effects for
// closed-form evaluation (cycle.go).
type ProcSummary struct {
	StatDelta       map[string]float64
	DamageMult      float64
	CostMult        float64
	BonusDPS        float64
	ExtraAttackRate float64
	// Rows are the procs that deal damage of their own (a poison, Seal of
	// Command, a weapon enchant), for the breakdown: BonusDPS is their sum.
	Rows []Row
}

// EvaluateProcs computes the expected steady-state contribution of all active
// OnUseEffect and ProcEffect entries over a fight.
func EvaluateProcs(st *State, fight Fight, castRatePS, critRatePS, tickRatePS, meleeRatePS, meleeCritRatePS float64) ProcSummary {
	sum := ProcSummary{DamageMult: 1, CostMult: 1}
	if len(st.Mods.OnUse) == 0 && len(st.Mods.Procs) == 0 {
		return sum
	}
	addDelta := func(delta map[string]float64, weight float64) {
		if weight <= 0 || len(delta) == 0 {
			return
		}
		if sum.StatDelta == nil {
			sum.StatDelta = map[string]float64{}
		}
		for k, v := range delta {
			sum.StatDelta[k] += v * weight
		}
	}

	// On-use effects: stagger shared-lockout trinkets back-to-back.
	trinketDelay := 0.0
	for _, u := range st.Mods.OnUse {
		delay := 0.0
		if u.SharedLockout {
			delay = trinketDelay
			trinketDelay += u.DurationSec
		}
		up := OnUseUptime(u.CooldownSec, u.DurationSec, fight.Seconds, delay)
		if up <= 0 {
			continue
		}
		addDelta(u.StatDelta, up)
		if u.DamagePct != 0 {
			sum.DamageMult *= 1 + up*u.DamagePct/100
		}
		if u.CostPct != 0 {
			sum.CostMult *= 1 + up*u.CostPct/100
		}
		if u.HastePct != 0 {
			addDelta(map[string]float64{"haste": u.HastePct, "meleeHaste": u.HastePct}, up)
		}
	}

	speedSec := st.MainHand.Speed
	if speedSec <= 0 {
		speedSec = 2.4
	}
	for _, p := range st.Mods.Procs {
		var rate float64
		switch p.Trigger {
		case TriggerSpellHit, TriggerSpellCast:
			rate = castRatePS
		case TriggerSpellCrit, TriggerHealCrit:
			rate = critRatePS
		case TriggerPeriodicTick:
			rate = tickRatePS
		case TriggerMeleeHit:
			rate = meleeRatePS
		case TriggerMeleeCrit:
			rate = meleeCritRatePS
		}
		if rate <= 0 {
			continue
		}
		if p.Swings > 0 {
			// A buff counted in swings: weighed by the swings it is on.
			w := swingProcWeight(p, meleeRatePS, meleeCritRatePS)
			addDelta(p.StatDelta, w)
			if p.DamagePct != 0 {
				sum.DamageMult *= 1 + w*p.DamagePct/100
			}
		} else if p.DurationSec > 0 {
			up := ProcUptime(rate, p.ChancePct, p.PPM, speedSec, p.ICDSec, p.DurationSec)
			if p.MaxStacks > 1 {
				up *= avgProcStacks(p, rate, speedSec, fight.Seconds)
			}
			addDelta(p.StatDelta, up)
			if p.DamagePct != 0 {
				sum.DamageMult *= 1 + up*p.DamagePct/100
			}
		} else {
			// Instant proc (Clearcasting mana refund, extra attack, or direct damage proc).
			chance := p.ChancePct / 100
			if chance <= 0 && p.PPM > 0 {
				chance = math.Min(1, p.PPM*speedSec/60.0)
			}
			effRate := rate * chance
			if p.ICDSec > 0 && effRate > 0 {
				effRate = 1.0 / (p.ICDSec + 1.0/effRate)
			}
			if p.CostRefundPct > 0 && castRatePS > 0 {
				// Fraction of casts that become cheaper (e.g. Clearcasting: 10% proc -> 10% cheaper).
				savedFrac := math.Min(1, effRate/castRatePS) * (p.CostRefundPct / 100)
				sum.CostMult *= math.Max(0, 1-savedFrac)
			}
			procDPS := effRate * p.DamageBonus
			if p.Spell != nil {
				tgt := NewTargetForFight(st.Level, fight)
				procDPS = effRate * ResolveCast(p.Spell, st, tgt, nil).Damage
			}
			if procDPS > 0 {
				sum.BonusDPS += procDPS
				row := Row{SpellID: p.SpellID, Label: p.Name, Kind: "imbue", Value: procDPS}
				if p.Spell != nil {
					row.SpellID, row.BaseID = p.Spell.ID, p.Spell.BaseID
					if row.Label == "" {
						row.Label = p.Spell.Name
					}
				}
				sum.Rows = append(sum.Rows, row)
			}
			if p.ExtraAttack {
				sum.ExtraAttackRate += effRate
			}
		}
	}
	return sum
}

// avgProcStacks is how many applications a stacking buff holds on average
// while it is up: it climbs by one per trigger from the start of the fight
// and then stays at its most.
func avgProcStacks(p ProcEffect, ratePS, speedSec, fightSec float64) float64 {
	chance := p.ChancePct / 100
	if chance <= 0 && p.PPM > 0 {
		chance = math.Min(1, p.PPM*speedSec/60.0)
	}
	perSec := ratePS * math.Min(1, chance)
	most := float64(p.MaxStacks)
	if perSec <= 0 || fightSec <= 0 {
		return 1
	}
	ramp := most / perSec // seconds until the last application
	if fightSec <= ramp {
		return math.Max(1, 0.5*perSec*fightSec)
	}
	return most * (1 - 0.5*ramp/fightSec)
}

// procRuntime tracks live active timers for OnUseEffects and ProcEffects during
// discrete combat playback (play.go) and supports DoT snapshotting.
type procRuntime struct {
	onUse          []OnUseEffect
	procs          []ProcEffect
	useEnd         []float64
	useReady       []float64
	trinketLockEnd float64
	procEnd        []float64
	procICD        []float64
	procAcc        []float64 // deterministic fractional accumulator
	procSwings     []int     // swings a buff counted in swings (Flurry) still lasts
	procStacks     []int     // applications of a stacking buff (Vengeance)
	freeNextCast   float64   // cost refund percent on next cast (Clearcasting)
	speedSec       float64   // the main hand's speed, for procs counted per minute
}

// resolveSpells gives the procs that cast a spell (Seal of Command, a
// poison) that spell's expected damage for this character, and takes the
// main hand's speed for the procs counted per minute.
func (pr *procRuntime) resolveSpells(st *State, tgt Target) {
	if pr == nil {
		return
	}
	pr.speedSec = st.MainHand.Speed
	procs := append([]ProcEffect(nil), pr.procs...)
	for i := range procs {
		if procs[i].Spell != nil {
			procs[i].DamageBonus = ResolveCast(procs[i].Spell, st, tgt, nil).Damage
		}
	}
	pr.procs = procs
}

// swingProcSec bounds a buff counted in swings that names no duration.
const swingProcSec = 15.0

func newProcRuntime(mods Mods) *procRuntime {
	if len(mods.OnUse) == 0 && len(mods.Procs) == 0 {
		return nil
	}
	return &procRuntime{
		onUse:    mods.OnUse,
		procs:    mods.Procs,
		useEnd:   make([]float64, len(mods.OnUse)),
		useReady: make([]float64, len(mods.OnUse)),
		procEnd:  make([]float64, len(mods.Procs)),
		procICD:  make([]float64, len(mods.Procs)),
		procAcc:  make([]float64, len(mods.Procs)),
		procSwings: make([]int, len(mods.Procs)),
		procStacks: make([]int, len(mods.Procs)),
	}
}

// swingDone counts one white swing off the buffs that last for a number of
// swings. Call it after the swing's own haste has been read.
func (pr *procRuntime) swingDone(now float64) {
	if pr == nil {
		return
	}
	for i, p := range pr.procs {
		if p.Swings > 0 && pr.procSwings[i] > 0 && pr.procEnd[i] > now+1e-9 {
			if pr.procSwings[i]--; pr.procSwings[i] == 0 {
				pr.procEnd[i] = now
			}
		}
	}
}

func (pr *procRuntime) reset() {
	if pr == nil {
		return
	}
	clear(pr.useEnd)
	clear(pr.useReady)
	pr.trinketLockEnd = 0
	clear(pr.procEnd)
	clear(pr.procICD)
	clear(pr.procAcc)
	clear(pr.procSwings)
	pr.freeNextCast = 0
}

// activateReady triggers any ready OnUseEffects (respecting shared trinket lockout).
func (pr *procRuntime) activateReady(now float64) {
	pr.activateReadyFor(now, 0, 0)
}

// activateReadyFor activates ready OnUse trinkets and class cooldowns,
// holding the final charge to align with the execute phase when doing so
// does not lose a cast.
func (pr *procRuntime) activateReadyFor(now, fightSec, executeShare float64) {
	if pr == nil {
		return
	}
	execStart := 0.0
	if fightSec > 0 && executeShare > 0 {
		execStart = fightSec * (1 - executeShare)
	}
	for i, u := range pr.onUse {
		if now < pr.useReady[i]-1e-9 {
			continue
		}
		if u.SharedLockout && now < pr.trinketLockEnd-1e-9 {
			continue
		}
		cd := u.CooldownSec
		if cd < u.DurationSec {
			cd = u.DurationSec
		}
		// Hold the final use until execute phase if it won't sacrifice an extra use.
		if now > 1e-9 && execStart > now+1e-9 && now+cd >= fightSec-1e-9 && fightSec-execStart >= u.DurationSec {
			continue
		}
		pr.useEnd[i] = now + u.DurationSec
		pr.useReady[i] = now + cd
		if u.SharedLockout {
			pr.trinketLockEnd = now + u.DurationSec
		}
	}
}

// onEvent evaluates matching ProcEffects at time now and returns any instant
// proc damage triggered.
func (pr *procRuntime) onEvent(trig ProcTrigger, sc School, now, weight float64, rng *rand.Rand) (instantDmg float64) {
	if pr == nil || weight <= 0 {
		return 0
	}
	for i, p := range pr.procs {
		if p.Trigger != trig {
			continue
		}
		if p.SchoolMask != 0 && p.SchoolMask&(1<<uint(sc)) == 0 {
			continue
		}
		if p.ICDSec > 0 && now < pr.procICD[i]-1e-9 {
			continue
		}
		chance := p.ChancePct / 100 * weight
		if chance <= 0 && p.PPM > 0 {
			speed := pr.speedSec
			if speed <= 0 {
				speed = 2.4
			}
			chance = math.Min(1, p.PPM*speed/60.0) * weight
		}
		if chance <= 0 {
			continue
		}
		fired := false
		if rng != nil {
			fired = rng.Float64() < chance
		} else {
			pr.procAcc[i] += chance
			if pr.procAcc[i] >= 1.0-1e-9 {
				pr.procAcc[i] -= 1.0
				fired = true
			}
		}
		if !fired {
			continue
		}
		if p.ICDSec > 0 {
			pr.procICD[i] = now + p.ICDSec
		}
		if p.Swings > 0 {
			pr.procSwings[i] = p.Swings
			dur := p.DurationSec
			if dur <= 0 {
				dur = swingProcSec
			}
			pr.procEnd[i] = now + dur
		} else if p.DurationSec > 0 {
			if p.MaxStacks > 1 {
				if pr.procEnd[i] <= now+1e-9 {
					pr.procStacks[i] = 0
				}
				if pr.procStacks[i] < p.MaxStacks {
					pr.procStacks[i]++
				}
			}
			pr.procEnd[i] = now + p.DurationSec
		}
		if p.CostRefundPct > pr.freeNextCast {
			pr.freeNextCast = p.CostRefundPct
		}
		if p.DamageBonus > 0 {
			instantDmg += p.DamageBonus
		}
	}
	return instantDmg
}

// liveDamageMult returns the active damage multiplier from OnUse + Proc buffs
// (including temporary SP/AP converted relative to baseline cast scaling).
func (pr *procRuntime) liveDamageMult(now float64, sc School, st *State) float64 {
	if pr == nil {
		return 1
	}
	mult := 1.0
	extraSP := 0.0
	for i, u := range pr.onUse {
		if pr.useEnd[i] <= now+1e-9 {
			continue
		}
		if u.DamagePct != 0 {
			mult *= 1 + u.DamagePct/100
		}
		extraSP += u.StatDelta["sp"] + u.StatDelta["spDamage"]
	}
	for i, p := range pr.procs {
		if pr.procEnd[i] <= now+1e-9 {
			continue
		}
		if p.SchoolMask != 0 && p.SchoolMask&(1<<uint(sc)) == 0 {
			continue
		}
		if p.DamagePct != 0 {
			stacks := 1.0
			if p.MaxStacks > 1 && pr.procStacks[i] > 1 {
				stacks = float64(pr.procStacks[i])
			}
			mult *= 1 + p.DamagePct/100*stacks
		}
		extraSP += p.StatDelta["sp"] + p.StatDelta["spDamage"]
	}
	if extraSP > 0 && st != nil && sc != Physical {
		// Approximate relative spell damage boost from temporary SP buff
		// (typical base + SP spell ~500 + SP -> SP/(500+SP) scaling).
		base := 500.0 + st.SP[sc]
		if base > 0 {
			mult *= 1 + extraSP/base
		}
	}
	return mult
}

// liveCostMult returns the active mana cost multiplier (including Clearcasting
// consumption if consume is true).
func (pr *procRuntime) liveCostMult(now float64, consume bool) float64 {
	if pr == nil {
		return 1
	}
	mult := 1.0
	for i, u := range pr.onUse {
		if pr.useEnd[i] > now+1e-9 && u.CostPct != 0 {
			mult *= 1 + u.CostPct/100
		}
	}
	if pr.freeNextCast > 0 {
		mult *= math.Max(0, 1-pr.freeNextCast/100)
		if consume {
			pr.freeNextCast = 0
		}
	}
	return mult
}

// liveEnergyRegenMult returns the active energy regeneration multiplier
// (e.g. 2.0 while Adrenaline Rush is active).
func (pr *procRuntime) liveEnergyRegenMult(now float64) float64 {
	if pr == nil {
		return 1
	}
	mult := 1.0
	for i, u := range pr.onUse {
		if pr.useEnd[i] > now+1e-9 && u.EnergyRegenX > 0 {
			mult += u.EnergyRegenX
		}
	}
	return mult
}

// liveMeleeHastePct returns active temporary melee/ranged haste percent from OnUse + Proc buffs.
func (pr *procRuntime) liveMeleeHastePct(now float64) float64 {
	if pr == nil {
		return 0
	}
	pct := 0.0
	for i, u := range pr.onUse {
		if pr.useEnd[i] > now+1e-9 {
			pct += u.HastePct + u.StatDelta["meleeHaste"]
		}
	}
	for i, p := range pr.procs {
		if pr.procEnd[i] > now+1e-9 {
			pct += p.StatDelta["meleeHaste"]
		}
	}
	return pct
}
