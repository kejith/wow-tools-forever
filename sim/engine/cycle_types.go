package engine

import (
	"math"
	"strconv"
)

type Action struct {
	// Kind "recover" is a second filler that returns health (Drain Life):
	// the played fight casts it when the health is too low to convert. The
	// closed form gives it the share of the fight that pays most (see
	// Evaluate).
	//
	// Kind "debuff" is a spell kept on the enemy for what it does to the
	// other spells (Curse of the Elements): it deals nothing itself, and
	// while it is up the enemy takes TakenPct percent more damage of the
	// schools in TakenMask (bit = 1 << School).
	//
	// Kind "burn" is a channel that damages its own caster (Hellfire): the
	// played fight channels it in front of the filler for as long as the
	// health allows. The closed form leaves it out.
	Kind      string // "dot", "hot", "cooldown", "filler", "heal", "wand", "mana", "recover", "debuff", "burn"
	Spell     *Spell
	TakenPct  float64
	TakenMask uint32
	// CycleSec is the least time between two casts when something other
	// than the spell's own cooldown limits it: Weakened Soul after Power
	// Word: Shield on the one target the model heals.
	CycleSec float64
	// Kind "mana" is a spell that restores mana on a cooldown (Dark Sacrifice,
	// Evocation, Innervate, Mana Tide Totem): it returns Spell.Energize per
	// tick over its duration, plus ManaPerSpirit*spirit, ManaRegenMult*duration*RegenPS,
	// ManaPctMax*ManaMax or ManaFlat, and optionally costs HealthCost per tick.
	HealthCost    *Effect
	ManaPerSpirit float64
	ManaRegenMult float64 // extra multiples of spirit regeneration over duration (Evocation 15, Innervate 4)
	ManaPctMax    float64 // fraction of ManaMax restored per cast
	ManaFlat      float64 // mana restored per cast, a fixed amount (Mana Tide Totem: the ticks of its group aura)
}

// converter is what turns health into mana when the rotation runs short:
// the Warlock's Life Tap (numbers from the spell text in the snapshot) or a
// "mana" action of the rotation.
type converter struct {
	kind     string  // row kind: "lifetap" or "mana"
	spell    *Spell  // nil for Life Tap
	mana     float64 // per cast
	health   float64 // per cast
	gcd      float64
	duration float64 // seconds over which the mana arrives; 0 = at once
	cooldown float64 // seconds; 0 = none
	maxRate  float64 // casts per second the cooldown allows over the fight; 0 = no limit
}

func converterOf(st *State, fight Fight, actions []Action) *converter {
	if mana := st.LifeTap.ManaPerCast * (1 + st.Mods.LifeTapPct/100); mana > 0 {
		return &converter{kind: "lifetap", mana: mana, health: st.LifeTap.HealthPerCast, gcd: GCDOf(0, st.HastePct, false)}
	}
	for _, a := range actions {
		if a.Kind != "mana" || a.Spell == nil {
			continue
		}
		if a.Spell.Energize == nil && a.ManaRegenMult <= 0 && a.ManaPctMax <= 0 && a.ManaFlat <= 0 {
			continue
		}
		sp := a.Spell
		ticks := 1.0
		duration := float64(sp.DurationMs) / 1000
		if sp.Energize != nil && sp.Energize.PeriodMs > 0 && sp.DurationMs > 0 {
			ticks = float64(sp.DurationMs) / float64(sp.Energize.PeriodMs)
		}
		c := &converter{kind: "mana", spell: sp, gcd: GCDOf(sp.GCDMs, st.HastePct, sp.IsPhysical), duration: duration,
			cooldown: CooldownSec(sp, st)}
		if sp.Channeled && duration > c.gcd {
			c.gcd = duration
		}
		if sp.Energize != nil {
			c.mana += ticks * sp.Energize.avgBase(st.Level, sp.Levels)
		}
		c.mana += a.ManaPerSpirit * st.Spirit
		if a.ManaRegenMult > 0 && duration > 0 {
			c.mana += a.ManaRegenMult * duration * st.RegenPS()
		}
		if a.ManaPctMax > 0 {
			c.mana += a.ManaPctMax * st.ManaMax
		}
		c.mana += a.ManaFlat
		if a.HealthCost != nil {
			c.health = ticks * a.HealthCost.avgBase(st.Level, sp.Levels)
		}
		if c.cooldown < duration {
			c.cooldown = duration // it cannot overlap itself
		}
		if c.mana <= 0 || c.cooldown <= 0 {
			continue
		}
		// Casts that pay out within the fight: the first right away, another
		// one per cooldown; a fight shorter than the effect gets its share.
		casts := fight.Seconds / c.cooldown
		if duration > 0 {
			if fight.Seconds < duration {
				casts = fight.Seconds / duration
			} else {
				casts = 1 + math.Floor((fight.Seconds-duration)/c.cooldown)
			}
		}
		c.maxRate = casts / fight.Seconds
		return c
	}
	return nil
}

// Row is one line of the metric breakdown shown in the app.
type Row struct {
	SpellID  int     `json:"spellId,omitempty"`
	BaseID   int     `json:"-"`
	Label    string  `json:"label"`
	Value    float64 `json:"value"`            // contribution to the metric per second
	SharePct float64 `json:"sharePct"`         // share of the fight time spent on it
	Kind     string  `json:"kind"`             // action kind, or "lifetap"
	PerMin   float64 `json:"perMin,omitempty"` // casts per minute (regen rows)
	Rank     int     `json:"rank,omitempty"`   // the spell's rank number (run.go fills it in)
	Leech    float64 `json:"leech,omitempty"`  // health per second the spell returns to the caster
	Absorb   bool    `json:"absorb,omitempty"` // the value is damage a shield absorbs
	// A debuff row: how much more damage the enemy takes while it is up, in
	// percent. Its own value is 0; what it adds is in the other rows.
	TakenPct float64 `json:"takenPct,omitempty"`
	// Rows that trade health for mana (Life Tap, Dark Sacrifice), per second
	// of the fight. A healer's health cost is taken off the healing.
	ManaGain   float64 `json:"manaGain,omitempty"`
	HealthCost float64 `json:"healthCost,omitempty"`
}

// Metrics is the result of one evaluation.
type Metrics struct {
	Metric       string   `json:"metric"`
	Value        float64  `json:"value"`
	DPS          float64  `json:"dps"`
	HPS          float64  `json:"hps"`
	TTOOMSec     *float64 `json:"ttoomSeconds"`         // nil = never runs out of mana
	ManaSpentPS  float64  `json:"manaSpentPs"`          // of the unconstrained rotation
	ManaBudgetPS float64  `json:"manaBudgetPs"`         // pool over the fight + regeneration
	SelfHealPS   float64  `json:"selfHealPs,omitempty"` // health per second from leech spells (feeds Life Tap)
	selfHealEven float64  // the same with every maintenance spell cut alike when the mana is short (see Evaluate)
	// Combo points per second the rotation makes and spends (energy users).
	comboMade, comboSpent float64
	// KillBuffPct is the share of the fight a buff from kills is up (Spirit
	// Tap), by the kills the fight assumes.
	KillBuffPct float64      `json:"killBuffPct,omitempty"`
	Breakdown   []Row        `json:"breakdown"`
	MC          *MCStats     `json:"mc,omitempty"`   // set when the Monte-Carlo runs played the rotation
	Tank        *TankMetrics `json:"tank,omitempty"` // set when evaluating tank metrics (ehp, tps)
}

// KeptOn is how many of the fight's enemies a DoT or a debuff is kept on:
// all of them, unless its cooldown allows fewer casts within its duration
// (Devouring Plague's cooldown is its duration: one enemy).
func KeptOn(enemies int, durationSec, cooldownSec float64) int {
	if cooldownSec > 0 && durationSec > 0 {
		if most := int(durationSec / cooldownSec); most < enemies {
			enemies = most
		}
	}
	if enemies < 1 {
		return 1
	}
	return enemies
}

// healthUseFraction is how much of the health pool the model lets Life Tap
// consume over a fight (rule of thumb; bandages/healers refill the rest).
// On top of that Life Tap may spend what the character regenerates (hp5) and
// what the rotation's leech spells return (Siphon Life, Drain Life, Death
// Coil): the model taps early enough that this health is never wasted on a
// full health bar.
const healthUseFraction = 0.4

// HealthFloorPct is the share of the health pool a played fight keeps from
// Life Tap, in percent.
const HealthFloorPct = (1 - healthUseFraction) * 100

// burnUseFraction is how much of the health pool a channel that burns its
// caster (Hellfire) may take: more than Life Tap, because it is cast against
// several enemies, where a group and its healer are the rule. In the combat
// log of 2026-11-20 (mostly a dungeon run) the health went below 60 % in
// twelve of the 22 fights with Hellfire and below 40 % in four.
const burnUseFraction = 0.6

// BurnFloorPct is the share of the health pool at which a played fight
// stops such a channel, in percent.
const BurnFloorPct = (1 - burnUseFraction) * 100

// blendRows joins the rows of two phases of a fight, each weighted by its
// share of the time; a row both phases have is one row.
func blendRows(a []Row, wa float64, b []Row, wb float64) []Row {
	out := make([]Row, 0, len(a)+len(b))
	at := map[[2]string]int{}
	add := func(rows []Row, w float64) {
		for _, r := range rows {
			key := [2]string{r.Label, r.Kind}
			if r.SpellID != 0 {
				key[0] = strconv.Itoa(r.SpellID)
			}
			r.Value *= w
			r.SharePct *= w
			r.PerMin *= w
			r.Leech *= w
			r.ManaGain *= w
			r.HealthCost *= w
			if i, ok := at[key]; ok {
				out[i].Value += r.Value
				out[i].SharePct += r.SharePct
				out[i].PerMin += r.PerMin
				out[i].Leech += r.Leech
				out[i].ManaGain += r.ManaGain
				out[i].HealthCost += r.HealthCost
				continue
			}
			if r.Kind == "filler" && w == wb && len(a) > 0 {
				// The execute ability stands in for the filler in its phase.
				r.Kind = "execute"
			}
			at[key] = len(out)
			out = append(out, r)
		}
	}
	add(a, wa)
	add(b, wb)
	return out
}
