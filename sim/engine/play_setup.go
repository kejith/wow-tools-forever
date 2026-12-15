package engine

import (
	"math"
	"math/rand/v2"
)

// The played fight: the priority rotation cast by cast. DoTs tick on their
// schedule and are refreshed when they fall off, Life Tap (or Dark
// Sacrifice) converts health on demand, a spell that returns health goes
// first when the health is too low to convert, the wand fills mana gaps,
// and spirit regeneration returns in full once five seconds pass without a
// cast. The fight ends when its time is up: a DoT cast late ticks only for
// what is left, and a cast or channel that runs past the end counts for the
// part inside the fight.
//
// Against several enemies a DoT or a debuff is kept on each of them (the
// first DoT on every enemy, then the second), an area spell hits them all
// with one cast, and every other spell is cast at the first enemy. A channel
// that damages its caster (Hellfire) goes in front of the filler for as many
// ticks as the health above the floor pays for.
//
// With a random source every cast rolls (hit, damage range, crit): that is
// one Monte-Carlo fight. Without one every cast is worth its expectation:
// the one fight an average of many would look like, which is what the
// rotation guide shows as a timeline.

const wandSwingSec = 1.5 // swing cadence used when no speed is exported

// minBurnShare is the least part of a channel that costs health (Hellfire)
// worth paying its mana for.
const minBurnShare = 1.0 / 3

// Event is one action of a played fight.
type Event struct {
	T       float64 `json:"t"`                 // seconds into the fight when the action starts
	Kind    string  `json:"kind"`              // the action's kind, "lifetap" or "wand"
	SpellID int     `json:"spellId,omitempty"` // 0 for the wand and for Life Tap from the spell text
	Mana    float64 `json:"mana"`              // before the action
	Health  float64 `json:"health"`
	Total   float64 `json:"total"` // damage or healing done before the action
}

// Playback is one fight played at the expectation of every cast.
type Playback struct {
	Value  float64 // the metric: damage or healing per second, or seconds until the mana is gone
	PerSec float64 // damage or healing per second
	// OOMSec is when the rotation could first not afford what it wanted to
	// cast and had nothing to convert; nil if that never happened.
	OOMSec *float64
	Events []Event
	// BySpell is the damage or healing each spell did over the fight (key 0:
	// the wand).
	BySpell map[int]float64
}

// Play runs the rotation once without dice and records what was cast when.
func Play(st *State, fight Fight, actions []Action, metric string) Playback {
	if fight.AddCount > 0 && fight.AddUptimePct > 0 && (metric == "dps" || metric == "tps") {
		w := math.Min(1, math.Max(0, fight.AddUptimePct/100))
		bossFight := fight
		bossFight.AddCount = 0
		bossFight.AddUptimePct = 0
		addFight := bossFight
		addFight.Targets = bossFight.Enemies() + fight.AddCount
		if addFight.Targets > MaxTargets {
			addFight.Targets = MaxTargets
		}
		pbBoss := Play(st, bossFight, actions, metric)
		pbAdd := Play(st, addFight, actions, metric)
		out := pbBoss
		out.PerSec = (1-w)*pbBoss.PerSec + w*pbAdd.PerSec
		out.Value = (1-w)*pbBoss.Value + w*pbAdd.Value
		return out
	}
	p := newPlayer(st, fight, actions, metric)
	rec := &record{bySpell: map[int]float64{}}
	value, oom := p.play(nil, rec)
	pb := Playback{Value: value, PerSec: value, Events: rec.events, BySpell: rec.bySpell}
	if oom < p.fight.Seconds {
		pb.OOMSec = &oom
	}
	if metric == "ttoom" {
		pb.Value = oom
	}
	return pb
}

// record is what a played fight notes down when asked to.
type record struct {
	events  []Event
	bySpell map[int]float64
}

// slot is one spell of the rotation with its numbers worked out.
type slot struct {
	act   Action
	shape CastShape
	cycle float64 // cooldown slots: seconds between two casts
	grp   int     // 1-based index of the cooldown its spell shares with others (the shocks); 0 = its own
}

// player is a rotation prepared for playing: every spell's shape is worked
// out once (without static debuff/DoT-stack multipliers, which playWith
// evaluates dynamically against the live target state), the rolls stay per cast.
type player struct {
	st     *State
	fight  Fight
	metric string

	enemies         int
	dots, cooldowns []slot
	filler, recover *slot
	execute         *slot // execute-phase finisher (Execute, Hammer of Wrath)
	onSwing         *slot // on-next-swing ability (Heroic Strike, Cleave) fired on MH swing without GCD
	procCast        *slot // Nightfall instant Shadow Bolt when another filler is active
	procCastBeats   bool  // whether casting instant procCast beats the active filler
	burn            *slot // a channel that costs health (Hellfire)
	channelFactor   []float64
	leecher         *slot // what is cast for health when a conversion is blocked
	hasStackProcs   bool
	hasCritDebuffs  bool
	hasInstantProcs bool

	conv        *converter
	netHealth   bool
	healthFloor float64 // Life Tap keeps the health above it
	burnFloor   float64 // a channel that costs health stops there
	wandDPS     float64
	passiveDPS  float64
	cdGroups    []int // Spell.CooldownGroup values in use; a slot's grp indexes it from 1
	resourceMax float64
	startRes    float64
	nonMana     bool
	usesEnergy  bool
	usesRage    bool
	// Discrete MH/OH swing-timer rage generation (Warrior)
	discreteSwings bool
	mhDmg, mhSec   float64
	ohDmg, ohSec   float64
	rageConv       float64
	// Discrete Hunter Auto-Shot timing (subject to casted-shot clipping)
	discreteAutoShot         bool
	autoShotDmg, autoShotSec float64
	regenCast                float64
	regenIdle                float64
	drainPS                  float64
	fullAt                   float64
	refillPS                 float64
}

func newPlayer(st *State, fight Fight, actions []Action, metric string) *player {
	if fight.Seconds <= 0 {
		fight.Seconds = 60
	}
	if (fight.RaidPreset != "" && fight.RaidPreset != RaidPresetNone) || fight.WorldBuffs ||
		fight.PetKind == string(PetSacrifice) || len(fight.CustomBuffs) > 0 {
		st, fight = ApplyRaidPreset(st, fight)
	}
	actions = usableActions(st, actions)
	st = withOnUseSpellMods(st, fight)
	tgt := NewTargetForFight(st.Level, fight)
	p := &player{
		st: st, fight: fight, metric: metric, enemies: 1,
		hasStackProcs:   metric == "dps" && len(st.Mods.StackProcs) > 0,
		hasCritDebuffs:  metric == "dps" && len(st.Mods.CritDebuffs) > 0,
		hasInstantProcs: metric == "dps" && len(st.Mods.InstantProcs) > 0,
	}
	if metric == "dps" {
		p.enemies = fight.Enemies()
	}
	autoAtk, autoShot, pet := 0.0, 0.0, 0.0
	if metric == "dps" {
		autoAtk, autoShot, pet = passiveSources(st, tgt, fight, actions)
		p.passiveDPS = autoAtk + autoShot + pet
	}
	usesRage, usesEnergy := usesNonMana(actions)
	p.nonMana = usesRage || usesEnergy
	p.usesEnergy = usesEnergy
	p.usesRage = usesRage
	if usesRage && metric == "dps" && st.MainHand.Speed > 0 {
		mhDmg, mhSec, ohDmg, ohSec := meleeSwingHits(st, tgt)
		if mhSec > 0 {
			p.discreteSwings = true
			p.mhDmg, p.mhSec, p.ohDmg, p.ohSec = mhDmg, mhSec, ohDmg, ohSec
			p.rageConv = rageConversion(st.Level)
			p.passiveDPS -= autoAtk
			if p.passiveDPS < 0 {
				p.passiveDPS = 0
			}
		}
	}
	if autoAtk > 0 && !p.discreteSwings {
		// The swings are not played one by one: the white damage with the haste
		// of swing buffs and cooldowns on average, and the weapon imbues.
		p.passiveDPS += PassiveMeleeFor(st, tgt, fight, actions).Total() - autoAtk
	}
	if autoShot > 0 && metric == "dps" && st.Ranged.Speed > 0 {
		asDmg, asSec := rangedAutoShotHit(st, tgt)
		if asSec > 0 {
			p.discreteAutoShot = true
			p.autoShotDmg, p.autoShotSec = asDmg, asSec
			p.passiveDPS -= autoShot
			if p.passiveDPS < 0 {
				p.passiveDPS = 0
			}
		}
	}
	for _, a := range actions {
		if a.Kind == "wand" || a.Kind == "mana" || a.Kind == "autoattack" || a.Kind == "autoshot" || a.Kind == "pet" || a.Spell == nil {
			continue
		}
		// Base shape without static Context: debuffs and DoT-stacks are
		// evaluated dynamically per target during playback.
		s := slot{act: a, shape: ShapeIn(a.Spell, st, tgt, nil)}
		if usesEnergy {
			s.shape.ManaCost = math.Max(0, s.shape.EnergyCost-s.act.Spell.EnergyGain)
		} else if usesRage {
			s.shape.ManaCost = s.shape.RageCost
		}
		s.cycle = math.Max(s.shape.CooldownSec, a.CycleSec)
		if g := a.Spell.CooldownGroup; g != 0 && s.shape.CooldownSec > 0 {
			for i, have := range p.cdGroups {
				if have == g {
					s.grp = i + 1
				}
			}
			if s.grp == 0 {
				p.cdGroups = append(p.cdGroups, g)
				s.grp = len(p.cdGroups)
			}
		}
		switch a.Kind {
		case "dot", "hot":
			if s.shape.Ticks > 0 {
				p.dots = append(p.dots, s)
			}
		case "debuff": // kept up like a DoT, without ticks
			if s.shape.DurationSec = DebuffSec(a.Spell, st); s.shape.DurationSec > 0 {
				p.dots = append(p.dots, s)
			}
		case "cooldown":
			if s.cycle > 0 {
				p.cooldowns = append(p.cooldowns, s)
			}
		case "filler", "heal":
			if a.Spell.OnSwing && p.discreteSwings {
				if p.onSwing == nil {
					osw := s
					p.onSwing = &osw
				}
			} else if p.filler == nil {
				f := s
				p.filler = &f
			}
		case "recover":
			if p.recover == nil {
				r := s
				p.recover = &r
			}
		case "proc_cast":
			if p.procCast == nil {
				pc := s
				p.procCast = &pc
			}
		case "burn":
			if p.burn == nil && s.shape.Ticks > 0 && s.shape.SelfTick > 0 && p.enemies > 1 {
				b := s
				p.burn = &b
			}
		case "execute":
			if p.execute == nil {
				ex := s
				p.execute = &ex
			}
		}
	}
	p.channelFactor = make([]float64, len(p.dots))
	for d := range p.dots {
		p.channelFactor[d] = 1
		if p.filler != nil {
			p.channelFactor[d] += st.Mods.channelHaste(p.filler.act.Spell, p.dots[d].act.Spell) / 100
		}
	}
	if p.hasInstantProcs && p.procCast != nil && p.procCast.shape.GCDSec > 0 {
		instantDPS := p.procCast.shape.SampleDirect(nil) / p.procCast.shape.GCDSec
		fillerDPS := 0.0
		if p.filler != nil && p.filler.shape.ExecuteSec > 0 {
			fsh := &p.filler.shape
			fillerDPS = (fsh.SampleDirect(nil) + fsh.Ticks*fsh.TickValue*fsh.HitChance) / fsh.ExecuteSec
			for d := range p.dots {
				if p.channelFactor[d] > 1 && p.dots[d].shape.PeriodSec > 0 {
					fillerDPS += (p.dots[d].shape.TickValue / p.dots[d].shape.PeriodSec) * (p.channelFactor[d] - 1)
				}
			}
		}
		p.procCastBeats = instantDPS > fillerDPS
	}
	leeches := func(s *slot) bool { return s != nil && (s.shape.DirectLeech > 0 || s.shape.TickLeech > 0) }
	switch {
	case leeches(p.filler):
		p.leecher = p.filler
	case leeches(p.recover):
		p.leecher = p.recover
	}
	// What converts health into mana: Life Tap, or the rotation's "mana"
	// action (Dark Sacrifice). A damage dealer may take the health down to a
	// floor that leech and hp5 refill; a healer pays the health with healing,
	// so it comes off the result, and converts only if the mana heals more
	// than the health costs.
	p.conv = converterOf(st, fight, actions)
	p.netHealth = metric != "dps"
	p.healthFloor = (1 - healthUseFraction) * st.HealthMax
	p.burnFloor = (1 - burnUseFraction) * st.HealthMax
	if fight.HasHealer {
		p.healthFloor = 0
		p.burnFloor = 0
	}
	p.wandDPS = WandDPS(st, tgt)
	extraRegenPct := 0.0
	if len(st.Mods.CastRegenProcs) > 0 {
		rates := map[int]float64{}
		for _, a := range actions {
			if a.Spell == nil {
				continue
			}
			sh := Shape(a.Spell, st, tgt)
			cd := sh.CooldownSec
			if cd <= 0 {
				cd = sh.ExecuteSec
			}
			if cd > 0 {
				rates[a.Spell.BaseID] += 1 / cd
			}
		}
		extraRegenPct = st.CastRegenBonusPct(rates)
	}
	p.regenCast, p.regenIdle = st.RegenWithExtra(fight, extraRegenPct)
	p.resourceMax, p.startRes = st.ManaMax, st.ManaMax
	if usesEnergy {
		p.wandDPS = 0
		p.resourceMax, p.startRes = 100, 100
		// Discrete 2.0 s ticks (+20 energy per tick) replace continuous regen.
		p.regenCast, p.regenIdle = 0, 0
	} else if usesRage {
		p.wandDPS = 0
		p.resourceMax, p.startRes = 100, 25
		if p.discreteSwings {
			// Swings generate rage discretely; tanking from front adds incoming damage rage (~5/s).
			inRage := 0.0
			if fight.FromFront {
				inRage = 5.0
			}
			p.regenCast, p.regenIdle = inRage, inRage
		} else {
			r := rageBudgetPS(st.Level, autoAtk)
			p.regenCast, p.regenIdle = r, r
		}
	}
	// What the full rotation drains per second beyond the regeneration. When
	// the mana will not last for the rest of the fight, the player converts
	// as soon as the health bar is full, so that no leech is wasted.
	// Full means: the next cast would return more health than fits.
	p.fullAt, p.refillPS = st.HealthMax, st.HP5/5
	if p.conv != nil {
		// The closed form of the rotation without its standby spell: the
		// player decides by the health when to cast that one.
		var plain []Action
		for _, a := range actions {
			if a.Kind != "recover" {
				plain = append(plain, a)
			}
		}
		closed := Evaluate(st, fight, plain, metric)
		p.drainPS = closed.ManaSpentPS - p.regenCast
		next := p.conv.gcd
		if p.filler != nil {
			next = p.filler.shape.ExecuteSec
		}
		p.refillPS += closed.selfHealEven
		p.fullAt -= p.refillPS * next
		if p.netHealth && metric != "ttoom" {
			perMana := 0.0 // healing per mana of what the mana is spent on
			if p.filler != nil && p.filler.shape.ManaCost > 0 {
				perMana = p.filler.shape.SampleDirect(nil) / p.filler.shape.ManaCost
			} else {
				for _, d := range p.dots {
					if d.shape.ManaCost > 0 {
						perMana = math.Max(perMana, d.shape.Ticks*d.shape.TickValue/d.shape.ManaCost)
					}
				}
			}
			if p.conv.mana*perMana <= p.conv.health {
				p.conv = nil
			}
		}
	}
	return p
}

// lands rolls whether a cast hits; without dice it is the chance itself,
// which then weighs what the cast does.
func lands(rng *rand.Rand, chance float64) float64 {
	if rng == nil {
		return chance
	}
	if rng.Float64() < chance {
		return 1
	}
	return 0
}

// playScratch holds per-fight mutable state so Monte-Carlo workers reuse
// slices across iterations with zero per-iteration heap allocations.
type playScratch struct {
	dotOff     []int
	dotCnt     []int
	dotEnd     []float64
	dotRem     []float64
	dotOn      []float64
	dotSnap    []float64 // snapshotted damage multiplier from temporary procs/on-use buffs at cast time
	dotReady   []float64
	cdReady    []float64
	grpReady   []float64 // [slot.grp]: when a shared cooldown is over
	swStacks   []float64 // [procIdx * enemies + target]
	swEnd      []float64
	isbCharges []float64 // [critDebuffIdx * enemies + target]
	isbEnd     []float64
	nfEnd      []float64 // [instantProcIdx]
	nfAcc      []float64 // deterministic fractional proc accumulator
	procs      *procRuntime
}

func (p *player) newScratch() playScratch {
	sc := playScratch{
		dotOff:   make([]int, len(p.dots)),
		dotCnt:   make([]int, len(p.dots)),
		dotReady: make([]float64, len(p.dots)),
		cdReady:  make([]float64, len(p.cooldowns)),
		grpReady: make([]float64, len(p.cdGroups)+1),
		procs:    newProcRuntime(p.st.Mods),
	}
	sc.procs.resolveSpells(p.st, NewTargetForFight(p.st.Level, p.fight))
	total := 0
	for d := range p.dots {
		n := 1
		if !p.dots[d].shape.Area {
			n = KeptOn(p.enemies, p.dots[d].shape.DurationSec, p.dots[d].shape.CooldownSec)
		}
		sc.dotOff[d] = total
		sc.dotCnt[d] = n
		total += n
	}
	sc.dotEnd = make([]float64, total)
	sc.dotRem = make([]float64, total)
	sc.dotOn = make([]float64, total)
	sc.dotSnap = make([]float64, total)
	if p.hasStackProcs {
		n := len(p.st.Mods.StackProcs) * p.enemies
		sc.swStacks = make([]float64, n)
		sc.swEnd = make([]float64, n)
	}
	if p.hasCritDebuffs {
		n := len(p.st.Mods.CritDebuffs) * p.enemies
		sc.isbCharges = make([]float64, n)
		sc.isbEnd = make([]float64, n)
	}
	if p.hasInstantProcs {
		n := len(p.st.Mods.InstantProcs)
		sc.nfEnd = make([]float64, n)
		sc.nfAcc = make([]float64, n)
	}
	return sc
}

func (sc *playScratch) reset() {
	clear(sc.dotEnd)
	clear(sc.dotRem)
	clear(sc.dotOn)
	clear(sc.dotSnap)
	clear(sc.dotReady)
	clear(sc.cdReady)
	clear(sc.grpReady)
	clear(sc.swStacks)
	clear(sc.swEnd)
	clear(sc.isbCharges)
	clear(sc.isbEnd)
	clear(sc.nfEnd)
	clear(sc.nfAcc)
	sc.procs.reset()
}

// play runs one fight and returns the damage or healing per second and when
// the mana ran out (the fight's length if it never did).
func (p *player) play(rng *rand.Rand, rec *record) (perSec, oom float64) {
	sc := p.newScratch()
	return p.playWith(rng, rec, &sc)
}
