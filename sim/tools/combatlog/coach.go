package combatlog

// The fight coach: what the player's own log says they could do better, ranked by what it costs. It reads
// the same events as Compute and works on any class: casts (SPELL_CAST_START / SPELL_CAST_SUCCESS), the
// debuffs the character put on the main target (aura events), channels, the mana bar the advanced log
// carries, heals and overheals, and what the character took. The combat model prices the shortfalls: its
// per-cast numbers (which spell ranks exist, how long a channel is, what the GCD is) and its rotation plan
// (casts per minute, the damage per second of the filler).

import (
	"math"
	"path/filepath"
	"sort"

	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/run"
	"github.com/kejith/wow-tools-forever/sim/tools/rotations"
)

const (
	// idleGap: a pause between two actions longer than this is idle time (the rest is latency).
	idleGap = 1.5
	// defaultGCD is the global cooldown without haste.
	defaultGCD = 1.5
	// maxFindings is how many lines the coach gives.
	maxFindings = 6
	// maxCastRows is how many spells the casts-per-minute table has.
	maxCastRows = 12
	// maxGaps is how many idle gaps are named.
	maxGaps = 5
	// minCostPct: a shortfall that costs less than this share of the output is not worth a line.
	minCostPct = 0.5
	// redPct and yellowPct: the share of the output a shortfall costs for a red or yellow dot.
	redPct, yellowPct = 5.0, 1.5
	// goodUptime: a debuff that is up this long is not a finding.
	goodUptime = 90.0
	// unavoidableOverheal is the share of a heal that is wasted whatever the player does.
	unavoidableOverheal = 0.25
	// planShortfall: a spell cast less than this share of the plan's rate is a finding.
	planShortfall = 0.75
	// minPlanCasts: the plan must have the spell cast at least this often in the fight to compare.
	minPlanCasts = 1.5
	// longFight: the fight from which the plan's steady-state rates apply (a shorter one gets the quick plan).
	longFight = 25.0
)

// coachPlan is the model's rotation plan of a fight (one damage situation), by spell rank chain.
type coachPlan struct {
	key    string
	steps  map[int64]planStep
	order  []int64
	filler float64 // damage per second of casting time of the filler, 0 = none
}

type planStep struct {
	spell                   int64
	name, kind              string
	perMin, value, takenPct float64
}

// coachModel is what the combat model says: the per-rank numbers and the plans (nil when there is no model).
type coachModel struct {
	numbers map[int64]run.SpellNumbers
	plans   map[string]*coachPlan // "quick" and "standard"
}

// base is the first rank of a spell's chain, so that a lower rank in the log matches the plan's rank.
func (m *coachModel) base(id int64) int64 {
	if m != nil {
		if n, ok := m.numbers[id]; ok && n.BaseID != 0 {
			return int64(n.BaseID)
		}
	}
	return id
}

func (m *coachModel) gcd(id int64) float64 {
	if m != nil {
		if n, ok := m.numbers[id]; ok && n.GCDSec > 0 {
			return n.GCDSec
		}
		// A spell the model does not know (a potion, an item): the global cooldown of the spells it does.
		var all []float64
		for _, n := range m.numbers {
			if n.GCDSec > 0 {
				all = append(all, n.GCDSec)
			}
		}
		if len(all) > 0 {
			return pyfmt.Median(all)
		}
	}
	return defaultGCD
}

func planOf(m *coachModel, sits []run.Situation) map[string]*coachPlan {
	out := map[string]*coachPlan{}
	for _, want := range []string{"quick", "standard"} {
		for _, s := range sits {
			if s.Key != want || s.Metric != "dps" || s.Demand != nil {
				continue
			}
			p := &coachPlan{key: s.Key, steps: map[int64]planStep{}}
			for _, st := range s.Steps {
				if st.SpellID == 0 {
					continue
				}
				b := m.base(int64(st.SpellID))
				p.steps[b] = planStep{spell: int64(st.SpellID), name: st.Name, kind: st.Kind, perMin: st.PerMin,
					value: st.Value, takenPct: st.TakenPct}
				p.order = append(p.order, b)
				if st.Kind == "filler" && st.SharePct > 0 && st.Value/st.SharePct*100 > p.filler {
					p.filler = st.Value / st.SharePct * 100
				}
			}
			out[want] = p
			break
		}
	}
	return out
}

// logStats are facts of the whole log the single fights need: how long a debuff lasts when nobody
// refreshes it and how often it ticks.
type logStats struct {
	dotDur     map[string]float64
	tickPeriod map[string]float64
}

func statsOf(events []*event, deaths map[string][]float64, m *coachModel) *logStats {
	st := &logStats{dotDur: map[string]float64{}, tickPeriod: map[string]float64{}}
	type key struct {
		spell int64
		dst   string
	}
	type up struct {
		since   float64
		refresh bool
	}
	ups := map[key]*up{}
	type pk struct{ name, dst string }
	last := map[pk]float64{}
	gaps := map[string][]float64{}
	for _, e := range events {
		if e.pet != "" {
			continue
		}
		switch e.kind {
		case "aura+":
			k := key{e.spell, e.dst}
			if u := ups[k]; u != nil {
				u.refresh = true
			} else {
				ups[k] = &up{since: e.t}
			}
		case "aura-":
			k := key{e.spell, e.dst}
			u := ups[k]
			delete(ups, k)
			if u == nil || u.refresh || e.t-u.since > 120 {
				continue
			}
			died := false
			for _, d := range deaths[e.dst] {
				if math.Abs(d-e.t) < 1 {
					died = true
				}
			}
			if !died && e.t-u.since > st.dotDur[e.name] {
				st.dotDur[e.name] = e.t - u.since
			}
		case "damage":
			if !e.periodic {
				continue
			}
			k := pk{e.name, e.dst}
			if p, ok := last[k]; ok && e.t-p >= 0.4 && e.t-p <= 12 {
				gaps[e.name] = append(gaps[e.name], e.t-p)
			}
			last[k] = e.t
		}
	}
	for name, g := range gaps {
		st.tickPeriod[name] = pyfmt.Median(g)
	}
	if m != nil { // a debuff the log never saw run out: the model's ticks at the log's tick rate
		for _, e := range events {
			if e.kind != "aura+" || st.dotDur[e.name] != 0 {
				continue
			}
			if n, ok := m.numbers[e.spell]; ok && n.Periodic > 0 && n.Ticks > 0 && st.tickPeriod[e.name] > 0 {
				st.dotDur[e.name] = n.Ticks * st.tickPeriod[e.name]
			}
		}
	}
	return st
}

// What one fight adds up to; the sums of several fights are the coach of the whole log.
type coachGap struct {
	fight   int
	at, dur float64
}

type coachDot struct {
	spell                 int64
	name                  string
	seconds               float64 // seconds of the fights it was on the target in
	window, down, covered float64 // seconds it could have been up, was not up, was up in the fight
	applies, early        int
	lostTicks, damage     float64
	ticks                 int
}

type coachChan struct {
	spell                        int64
	name                         string
	casts, got, per              int64
	lostCut, lostShort, lostDied int64
	damage, tickSec              float64
	selfHurt                     bool
}

type coachCast struct {
	spell int64
	name  string
	casts int64
}

type coachBuff struct {
	spell   int64
	name    string
	covered float64
}

type coachDry struct {
	fight int
	at    float64
}

type rawFight struct {
	fights                  int
	seconds, damage         float64
	healing, overheal       float64 // effective healing, and what was wasted
	taken                   float64
	busy, idle              float64
	gaps                    []coachGap
	dots                    map[string]*coachDot
	chans                   map[int64]*coachChan
	casts                   map[int64]*coachCast
	taker                   map[string]float64
	buffs                   map[string]*coachBuff
	manaFights              int
	manaStart, manaEnd      float64 // percent, summed over the fights
	manaLow                 float64
	spent, regained, energy float64
	spentKnown              bool
	dry                     []coachDry
	dryLost                 float64 // output lost after the bar ran dry
	multi                   float64 // seconds of fights against three or more enemies the plan does not cover
}

func newRaw() *rawFight {
	return &rawFight{dots: map[string]*coachDot{}, chans: map[int64]*coachChan{}, casts: map[int64]*coachCast{},
		taker: map[string]float64{}, buffs: map[string]*coachBuff{}, manaLow: 100}
}

func (r *rawFight) add(o *rawFight) {
	r.fights += o.fights
	r.seconds += o.seconds
	r.damage += o.damage
	r.healing += o.healing
	r.overheal += o.overheal
	r.taken += o.taken
	r.busy += o.busy
	r.idle += o.idle
	r.gaps = append(r.gaps, o.gaps...)
	for k, d := range o.dots {
		x := r.dots[k]
		if x == nil {
			c := *d
			r.dots[k] = &c
			continue
		}
		x.seconds += d.seconds
		x.window += d.window
		x.down += d.down
		x.covered += d.covered
		x.applies += d.applies
		x.early += d.early
		x.lostTicks += d.lostTicks
		x.damage += d.damage
		x.ticks += d.ticks
	}
	for k, c := range o.chans {
		x := r.chans[k]
		if x == nil {
			cc := *c
			r.chans[k] = &cc
			continue
		}
		x.casts += c.casts
		x.got += c.got
		x.lostCut += c.lostCut
		x.lostShort += c.lostShort
		x.lostDied += c.lostDied
		x.damage += c.damage
		x.selfHurt = x.selfHurt || c.selfHurt
	}
	for k, c := range o.casts {
		x := r.casts[k]
		if x == nil {
			cc := *c
			r.casts[k] = &cc
			continue
		}
		x.casts += c.casts
	}
	for k, v := range o.taker {
		r.taker[k] += v
	}
	for k, b := range o.buffs {
		x := r.buffs[k]
		if x == nil {
			bb := *b
			r.buffs[k] = &bb
			continue
		}
		x.covered += b.covered
	}
	r.manaFights += o.manaFights
	r.manaStart += o.manaStart
	r.manaEnd += o.manaEnd
	r.manaLow = math.Min(r.manaLow, o.manaLow)
	r.spent += o.spent
	r.regained += o.regained
	r.energy += o.energy
	r.spentKnown = r.spentKnown || o.spentKnown
	r.dry = append(r.dry, o.dry...)
	r.dryLost += o.dryLost
	r.multi += o.multi
}

// outSample is one hit or heal of the character (and its pets): when, how much.
type outSample struct{ t, v float64 }

type action struct {
	spell  int64
	t0, t1 float64
}

// coacher reads the events of one character.
type coacher struct {
	events []*event
	deaths map[string][]float64
	me     string
	m      *coachModel
	st     *logStats
}

// firstAt is the index of the first event at or after t.
func (c *coacher) firstAt(t float64) int {
	return sort.Search(len(c.events), func(i int) bool { return c.events[i].t >= t })
}

// after is the index of the first event after t (the log's times are large: no epsilon).
func (c *coacher) after(t float64) int {
	return sort.Search(len(c.events), func(i int) bool { return c.events[i].t > t })
}

// fight reads one fight (a to b, the n-th of the report).
func (c *coacher) fight(n int, a, b float64) *rawFight {
	r := newRaw()
	r.fights = 1
	r.seconds = math.Max(b-a, 1.0)
	lo, hi := c.firstAt(a-stale), c.after(b)
	var in []*event // the fight's own events
	for i := c.firstAt(a); i < hi; i++ {
		in = append(in, c.events[i])
	}
	dmgBy := map[string]float64{}        // main target: whom the character hurt most
	var out, healOut, dmgOut []outSample // the output: damage, or effective healing
	names := map[int64]string{}
	for _, e := range in {
		switch e.kind {
		case "damage":
			r.damage += e.amount
			dmgOut = append(dmgOut, outSample{e.t, e.amount})
			if e.hostile && e.pet == "" {
				dmgBy[e.dst] += e.amount
			}
		case "heal":
			r.healing += e.amount - e.over
			r.overheal += e.over
			healOut = append(healOut, outSample{e.t, e.amount - e.over})
		case "taken":
			r.taken += e.amount
			if e.amount > 0 {
				src := "melee"
				if e.spell != 0 {
					src = "physical"
					if s, ok := schools[e.school]; ok {
						src = s
					}
				}
				r.taker[src] += e.amount
			}
		case "cast":
			if e.pet == "" {
				names[e.spell] = e.name
			}
		}
	}
	healer := r.healing > r.damage
	out = dmgOut
	if healer {
		out = healOut
	}
	main, best := "", 0.0
	for dst, d := range dmgBy {
		if d > best {
			main, best = dst, d
		}
	}
	enemies := 0
	for _, d := range dmgBy {
		if d >= best*0.1 {
			enemies++
		}
	}
	if enemies >= 3 {
		r.multi = r.seconds
	}

	// Actions: what the character was busy with, from the start of a cast to the end of its global cooldown
	// (a channel: to its last tick).
	wlo, whi := c.firstAt(a-15), c.after(b+15)
	w := c.events[wlo:whi]
	var acts []action
	for i, e := range w {
		if e.kind != "cast" || e.pet != "" || e.t < a || e.t > b {
			continue
		}
		r.casts[c.m.base(e.spell)] = c.castOf(r.casts, e)
		t0 := e.t
		for j := i - 1; j >= 0 && w[j].t >= e.t-15; j-- {
			if w[j].kind == "cast" && w[j].t < e.t {
				break
			}
			if w[j].kind == "start" && w[j].spell == e.spell {
				t0 = w[j].t
				break
			}
		}
		gcd := c.m.gcd(e.spell)
		t1 := math.Max(e.t, t0+gcd)
		if c.m != nil {
			if nn, ok := c.m.numbers[e.spell]; ok && nn.Channeled && nn.CastSec > 0 {
				t1 = math.Max(e.t+nn.CastSec, e.t+gcd)
			}
		}
		acts = append(acts, action{e.spell, t0, t1})
	}
	sort.SliceStable(acts, func(i, j int) bool { return acts[i].t0 < acts[j].t0 })
	for i := range acts { // a channel ends where the next action starts
		if i+1 < len(acts) && acts[i+1].t0 < acts[i].t1 {
			acts[i].t1 = math.Max(acts[i+1].t0, acts[i].t0)
		}
	}
	var busy []span
	for _, x := range acts {
		busy = append(busy, span{math.Max(x.t0, a), math.Min(x.t1, b)})
	}
	r.busy = covered(busy)
	var gaps []coachGap
	if len(acts) > 0 {
		end := acts[0].t0
		for _, x := range acts {
			if x.t0-end > idleGap && !c.diedBetween(end, x.t0) {
				gaps = append(gaps, coachGap{n, end - a, x.t0 - end})
			}
			end = math.Max(end, x.t1)
		}
	}

	// Debuffs on the main target.
	if main != "" {
		c.debuffs(r, lo, hi, a, b, main)
	}
	c.ownBuffs(r, lo, hi, a, b)

	// Channels: how many ticks came of how many.
	if c.m != nil && len(c.m.numbers) > 0 {
		for id, ch := range channels(w, []span{{a, b}}, c.deaths, c.m.numbers) {
			x := &coachChan{spell: id, name: names[id], casts: ch.casts, got: ch.sum, per: ch.ticks,
				lostCut: ch.lost["cut"], lostShort: ch.lost["short"], lostDied: ch.lost["died"]}
			if nn, ok := c.m.numbers[id]; ok && ch.ticks > 0 {
				x.tickSec = nn.CastSec / float64(ch.ticks)
			}
			for _, e := range in {
				if e.kind == "damage" && e.pet == "" && e.name == x.name {
					x.damage += e.amount
				}
				if e.kind == "self" && e.name == x.name {
					x.selfHurt = true // it costs health: stopping it early is the player's call, not a mistake
				}
			}
			if ch.casts > 0 {
				r.chans[id] = x
			}
		}
	}

	// Mana.
	c.mana(r, n, in, a, b, out)
	// Idle gaps after the bar ran dry belong to the mana, not to the player's pace.
	dryAt := math.Inf(1)
	for _, d := range r.dry {
		dryAt = math.Min(dryAt, a+d.at)
	}
	for _, g := range gaps {
		if a+g.at >= dryAt {
			continue
		}
		r.idle += g.dur
		r.gaps = append(r.gaps, g)
	}
	return r
}

// channeled says that the model knows the spell as a channel.
func (c *coacher) channeled(id int64) bool {
	if c.m == nil {
		return false
	}
	n, ok := c.m.numbers[id]
	return ok && n.Channeled
}

func (c *coacher) castOf(m map[int64]*coachCast, e *event) *coachCast {
	x := m[c.m.base(e.spell)]
	if x == nil {
		x = &coachCast{spell: e.spell, name: e.name}
	}
	x.casts++
	return x
}

func (c *coacher) diedBetween(a, b float64) bool {
	for _, d := range c.deaths[c.me] {
		if a <= d && d <= b {
			return true
		}
	}
	return false
}

// debuffs follows the character's debuffs on the main target through the fight.
func (c *coacher) debuffs(r *rawFight, lo, hi int, a, b float64, main string) {
	type state struct {
		up           bool
		since, apply float64
		spans        []span
		name         string
		first        float64
		applies      int
		early        int
		lost         float64
	}
	states := map[int64]*state{}
	for _, e := range c.events[lo:hi] {
		if e.dst != main || e.pet != "" || (e.kind != "aura+" && e.kind != "aura-") {
			continue
		}
		s := states[e.spell]
		if s == nil {
			s = &state{name: e.name, first: math.Inf(1)}
			states[e.spell] = s
		}
		inFight := e.t >= a && e.t <= b
		if e.kind == "aura+" {
			if s.up {
				if inFight {
					age := e.t - s.apply
					dur, period := c.st.dotDur[e.name], c.st.tickPeriod[e.name]
					if dur > age && period > 0 {
						if lost := math.Floor((dur-age)/period + 1e-9); lost >= 1 {
							s.early++
							s.lost += lost
						}
					}
				}
			} else {
				s.up, s.since = true, e.t
			}
			s.apply = e.t
			if inFight {
				s.applies++
				s.first = math.Min(s.first, e.t)
			}
			continue
		}
		if s.up && e.t > a {
			s.spans = append(s.spans, span{math.Max(s.since, a), math.Min(e.t, b)})
		}
		s.up = false
	}
	// Damage of the ticks on the main target, by name.
	tickDmg, ticks := map[string]float64{}, map[string]int{}
	for _, e := range c.events[c.firstAt(a):hi] {
		if e.kind == "damage" && e.periodic && e.dst == main && e.pet == "" {
			tickDmg[e.name] += e.amount
			ticks[e.name]++
		}
	}
	end := b
	for _, d := range c.deaths[main] {
		if a <= d && d <= b+2 {
			end = math.Min(end, d)
		}
	}
	for id, s := range states {
		if c.channeled(id) {
			continue // the aura of a channel lasts as long as the channel: its ticks are the measure
		}
		if s.up && s.since >= a-stale {
			s.spans = append(s.spans, span{math.Max(s.since, a), end})
		}
		if len(s.spans) == 0 && s.applies == 0 {
			continue
		}
		cov := covered(s.spans)
		d := &coachDot{spell: id, name: s.name, seconds: r.seconds, covered: cov, applies: s.applies, early: s.early, lostTicks: s.lost,
			damage: tickDmg[s.name], ticks: ticks[s.name]}
		if s.applies > 0 || cov > 0 {
			// It could have been up from its first application to the end, less the tick that would not land.
			from := a
			if !math.IsInf(s.first, 1) {
				from = math.Min(math.Max(s.first, a), end)
			}
			to := end - c.st.tickPeriod[s.name]
			if to > from {
				var in []span
				for _, x := range s.spans {
					in = append(in, span{math.Max(x.a, from), math.Min(x.b, to)})
				}
				d.window = to - from
				d.down = math.Max(0, d.window-covered(in))
			}
		}
		if old := r.dots[s.name]; old != nil {
			old.seconds += d.seconds
			old.window += d.window
			old.down += d.down
			old.covered += d.covered
			old.applies += d.applies
			old.early += d.early
			old.lostTicks += d.lostTicks
			continue
		}
		r.dots[s.name] = d
	}
}

// ownBuffs adds up how long the character's own buffs on itself were up (a tank's active mitigation).
func (c *coacher) ownBuffs(r *rawFight, lo, hi int, a, b float64) {
	type state struct {
		since float64
		spell int64
		spans []span
	}
	states := map[string]*state{}
	for _, e := range c.events[lo:hi] {
		if (e.kind != "buff+" && e.kind != "buff-") || !e.own {
			continue
		}
		s := states[e.name]
		if s == nil {
			s = &state{since: math.Inf(-1), spell: e.spell}
			states[e.name] = s
		}
		if e.kind == "buff+" {
			if math.IsInf(s.since, -1) {
				s.since = e.t
			}
		} else if !math.IsInf(s.since, -1) {
			if e.t > a {
				s.spans = append(s.spans, span{math.Max(s.since, a), math.Min(e.t, b)})
			}
			s.since = math.Inf(-1)
		}
	}
	for name, s := range states {
		if !math.IsInf(s.since, -1) && s.since >= a-stale {
			s.spans = append(s.spans, span{math.Max(s.since, a), b})
		}
		if cov := covered(s.spans); cov > 0 {
			r.buffs[name] = &coachBuff{spell: s.spell, name: name, covered: cov}
		}
	}
}

// mana reads the mana bar at the casts: how far it fell, what it cost, when it ran dry and what that cost.
func (c *coacher) mana(r *rawFight, n int, in []*event, a, b float64, out []outSample) {
	var samples []*event
	for _, e := range in {
		if e.kind == "cast" && e.pet == "" && e.manaMax > 0 {
			samples = append(samples, e)
		}
		if e.kind == "energize" {
			r.energy += e.amount
		}
	}
	if len(samples) == 0 {
		return
	}
	pct := func(e *event) float64 { return e.mana / e.manaMax * 100 }
	r.manaFights = 1
	r.manaStart, r.manaEnd = pct(samples[0]), pct(samples[len(samples)-1])
	cheapest := math.Inf(1)
	spent := 0.0
	for _, e := range in {
		if e.kind != "cast" || e.pet != "" || c.m == nil {
			continue
		}
		if nn, ok := c.m.numbers[e.spell]; ok && nn.Mana > 0 {
			spent += nn.Mana
			cheapest = math.Min(cheapest, nn.Mana)
		}
	}
	for _, e := range samples {
		r.manaLow = math.Min(r.manaLow, pct(e))
	}
	if spent > 0 {
		r.spentKnown = true
		r.spent = spent
		first, last := samples[0], samples[len(samples)-1]
		r.regained = math.Max(0, last.mana-first.mana+spent)
	}
	dryAt := math.Inf(1)
	for _, e := range samples {
		if pct(e) <= 5 || (!math.IsInf(cheapest, 1) && e.mana < cheapest) {
			dryAt = e.t
			break
		}
	}
	if math.IsInf(dryAt, 1) {
		return
	}
	r.dry = append(r.dry, coachDry{n, dryAt - a})
	if dryAt-a < 5 || b-dryAt < 3 {
		return
	}
	before, after := 0.0, 0.0
	for _, o := range out {
		if o.t < dryAt {
			before += o.v
		} else {
			after += o.v
		}
	}
	if lost := before/(dryAt-a) - after/(b-dryAt); lost > 0 {
		r.dryLost += lost * (b - dryAt)
	}
}

// finding is one line of the coach: what to do, and what not doing it costs per second of the fight.
type finding struct {
	cost float64
	obj  *pyjson.Obj
}

// stepRate is what a step of the plan is worth per second: its damage, or for a debuff that makes the
// target take more the share of everything else.
func stepRate(st planStep, perSec float64) float64 {
	if st.value > 0 {
		return st.value
	}
	return perSec * st.takenPct / 100
}

// dotRate is what a debuff is worth per second while it is up: its ticks on the main target, else what the
// plan says a debuff that makes the target take more is worth.
func dotRate(d *coachDot, plan *coachPlan, base int64, perSec float64) float64 {
	if d.damage > 0 && d.covered > 0 {
		return d.damage / d.covered
	}
	if plan != nil {
		if st, ok := plan.steps[base]; ok && st.takenPct > 0 {
			return perSec * st.takenPct / 100
		}
	}
	return 0
}

func severity(cost, perSec float64) string {
	share := 0.0
	if perSec > 0 {
		share = cost / perSec * 100
	}
	switch {
	case share >= redPct:
		return "red"
	case share >= yellowPct:
		return "yellow"
	}
	return "green"
}

// report is the coach of what was read: the findings, ranked by what they cost, and the tables behind them.
func (c *coacher) report(r *rawFight, label rotations.Labeler, plan *coachPlan) *pyjson.Obj {
	secs := math.Max(r.seconds, 1.0)
	unit, output := "dps", r.damage
	if r.healing > r.damage {
		unit, output = "hps", r.healing
	}
	perSec := output / secs
	filler := 0.0 // output per second of casting
	if plan != nil && plan.filler > 0 && unit == "dps" {
		filler = plan.filler
	} else if r.busy > 0 {
		filler = output / r.busy
	}
	var found []finding
	push := func(cost float64, kind string, pairs ...any) {
		if cost <= 0 || perSec <= 0 || cost < perSec*minCostPct/100 {
			return
		}
		o := pyjson.New("kind", kind, "severity", severity(cost, perSec), "cost", pyfmt.Round(cost, 1))
		for i := 0; i+1 < len(pairs); i += 2 {
			o.Set(pairs[i].(string), pairs[i+1])
		}
		found = append(found, finding{cost, o})
	}

	// Pace: the pauses between two actions.
	sort.SliceStable(r.gaps, func(i, j int) bool { return r.gaps[i].dur > r.gaps[j].dur })
	idlePct := math.Min(r.idle/secs*100, 100)
	busyPct := math.Min(r.busy/secs*100, 100)
	gapList := []any{}
	for i, g := range r.gaps {
		if i == maxGaps {
			break
		}
		gapList = append(gapList, pyjson.New("fight", g.fight, "at", pyfmt.Round(g.at, 1), "seconds", pyfmt.Round(g.dur, 1)))
	}
	if r.idle > 0 && len(r.gaps) > 0 {
		g := r.gaps[0]
		push(r.idle*filler/secs, "idle", "idlePct", pyfmt.Round(idlePct, 1), "gaps", len(r.gaps),
			"longest", pyfmt.Round(g.dur, 1), "at", pyfmt.Round(g.at, 1), "fight", g.fight)
	}

	// Debuffs on the main target.
	var dots []*coachDot
	for _, d := range r.dots {
		dots = append(dots, d)
	}
	sort.Slice(dots, func(i, j int) bool {
		if dots[i].damage != dots[j].damage {
			return dots[i].damage > dots[j].damage
		}
		return dots[i].name < dots[j].name
	})
	uptimes := []any{}
	var bestOK *coachDot
	uptimeFound := false
	for _, d := range dots {
		up := math.Min(d.covered/math.Max(d.seconds, 1)*100, 100)
		lbl := label(int(d.spell), d.name, 0)
		uptimes = append(uptimes, pyjson.New("spellId", d.spell, "label", lbl, "uptimePct", pyfmt.Round(up, 1),
			"applies", d.applies, "early", d.early, "lostTicks", pyfmt.Round(d.lostTicks, 0),
			"damage", pyfmt.RoundInt(d.damage)))
		if d.window < 3 {
			continue
		}
		inWindow := (1 - d.down/d.window) * 100
		if inWindow < goodUptime {
			rate := dotRate(d, plan, c.m.base(d.spell), perSec)
			before := len(found)
			push(rate*d.down/secs, "uptime", "spellId", d.spell, "label", lbl, "uptimePct", pyfmt.Round(up, 1),
				"downSeconds", pyfmt.Round(d.down, 1), "applies", d.applies)
			uptimeFound = uptimeFound || len(found) > before
		} else if bestOK == nil && d.damage > 0 {
			bestOK = d
		}
		if d.lostTicks >= 1 && d.ticks > 0 {
			push(d.lostTicks*d.damage/float64(d.ticks)/secs, "clip", "spellId", d.spell, "label", lbl,
				"refreshes", d.early, "lostTicks", pyfmt.Round(d.lostTicks, 0))
		}
	}

	// Channels cut short.
	var chans []*coachChan
	for _, ch := range r.chans {
		chans = append(chans, ch)
	}
	sort.Slice(chans, func(i, j int) bool { return chans[i].damage > chans[j].damage })
	chanList := []any{}
	for _, ch := range chans {
		lbl := label(int(ch.spell), ch.name, 0)
		full := ch.casts * ch.per
		lost := ch.lostCut + ch.lostShort
		chanList = append(chanList, pyjson.New("spellId", ch.spell, "label", lbl, "casts", ch.casts, "ticks", ch.got,
			"fullTicks", full, "lostCut", ch.lostCut, "lostShort", ch.lostShort, "lostDied", ch.lostDied))
		if lost == 0 || ch.got == 0 || ch.selfHurt {
			continue
		}
		tick := ch.damage / float64(ch.got)
		cost := float64(ch.lostCut)*math.Max(0, tick-ch.tickSec*filler) + float64(ch.lostShort)*tick
		push(cost/secs, "channel", "spellId", ch.spell, "label", lbl, "ticks", ch.got, "fullTicks", full,
			"lostTicks", lost, "casts", ch.casts)
	}

	// Casts per minute against the plan.
	castRows := []any{}
	if unit == "dps" && plan != nil && secs >= 10 && r.multi < secs/2 {
		for _, b := range plan.order {
			if len(castRows) >= maxCastRows {
				break
			}
			st := plan.steps[b]
			switch st.kind {
			case "recover", "mana", "wand":
				continue
			}
			actual := int64(0)
			if x := r.casts[b]; x != nil {
				actual = x.casts
			}
			planned := st.perMin * secs / 60
			castRows = append(castRows, pyjson.New("spellId", st.spell, "label", label(int(st.spell), st.name, 0),
				"kind", st.kind, "casts", actual, "perMin", pyfmt.Round(float64(actual)/secs*60, 1),
				"planPerMin", pyfmt.Round(st.perMin, 1)))
			if planned < minPlanCasts || float64(actual) >= planShortfall*planned {
				continue
			}
			switch {
			case st.kind == "cooldown" || (actual == 0 && (st.kind == "dot" || st.kind == "debuff")):
				kind := "casts"
				if actual == 0 {
					kind = "missing"
				}
				push(stepRate(st, perSec)*(1-float64(actual)/planned), kind, "spellId", st.spell,
					"label", label(int(st.spell), st.name, 0), "perMin", pyfmt.Round(float64(actual)/secs*60, 1),
					"planPerMin", pyfmt.Round(st.perMin, 1))
			}
		}
	}

	// Mana.
	var manaObj any
	if r.manaFights > 0 {
		endPct := r.manaEnd / float64(r.manaFights)
		m := pyjson.New("startPct", pyfmt.RoundInt(r.manaStart/float64(r.manaFights)), "endPct", pyfmt.RoundInt(endPct),
			"lowPct", pyfmt.RoundInt(r.manaLow))
		if r.spentKnown {
			m.Set("spent", pyfmt.RoundInt(r.spent))
			m.Set("regained", pyfmt.RoundInt(r.regained))
		}
		if r.energy > 0 {
			m.Set("fromSpells", pyfmt.RoundInt(r.energy))
		}
		dry := []any{}
		for i, d := range r.dry {
			if i == 3 {
				break
			}
			dry = append(dry, pyjson.New("fight", d.fight, "at", pyfmt.Round(d.at, 1)))
		}
		m.Set("dry", dry)
		m.Set("dryFights", len(r.dry))
		manaObj = m
		if len(r.dry) > 0 {
			d := r.dry[0]
			push(r.dryLost/secs, "mana", "at", pyfmt.Round(d.at, 1), "fight", d.fight, "endPct", pyfmt.RoundInt(endPct))
		}
	}

	// Healing.
	var healObj any
	if total := r.healing + r.overheal; total > 0 && unit == "hps" {
		share := r.overheal / total
		healObj = pyjson.New("healing", pyfmt.RoundInt(r.healing), "overheal", pyfmt.RoundInt(r.overheal),
			"overhealPct", pyfmt.Round(share*100, 1))
		push(math.Max(0, r.overheal-unavoidableOverheal*total)/secs, "overheal",
			"overhealPct", pyfmt.Round(share*100, 1))
	}

	// A tank's view: what it took and which own buffs were up.
	var takenObj, buffObj any
	if r.taken > 0 && r.taken >= r.damage {
		var rows []*coachBuff
		for _, b := range r.buffs {
			rows = append(rows, b)
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].covered != rows[j].covered {
				return rows[i].covered > rows[j].covered
			}
			return rows[i].name < rows[j].name
		})
		var src []string
		for k := range r.taker {
			src = append(src, k)
		}
		sort.Slice(src, func(i, j int) bool {
			if r.taker[src[i]] != r.taker[src[j]] {
				return r.taker[src[i]] > r.taker[src[j]]
			}
			return src[i] < src[j]
		})
		tl := []any{}
		for _, k := range src {
			tl = append(tl, pyjson.New("source", k, "amount", pyfmt.RoundInt(r.taker[k]),
				"pct", pyfmt.Round(r.taker[k]/r.taken*100, 1)))
		}
		takenObj = pyjson.New("total", pyfmt.RoundInt(r.taken), "perSec", pyfmt.Round(r.taken/secs, 1), "sources", tl)
		bl := []any{}
		for _, b := range rows {
			if len(bl) == 5 {
				break
			}
			bl = append(bl, pyjson.New("spellId", b.spell, "label", label(int(b.spell), b.name, 0),
				"uptimePct", pyfmt.Round(math.Min(b.covered/secs*100, 100), 1)))
		}
		if len(bl) > 0 {
			buffObj = bl
		}
	}

	// The ranked lines: what costs most first, then what is fine.
	sort.SliceStable(found, func(i, j int) bool { return found[i].cost > found[j].cost })
	lines := []any{}
	kinds := map[string]bool{}
	for _, f := range found {
		kinds[f.obj.Get("kind").(string)] = true
		if len(lines) < maxFindings {
			lines = append(lines, f.obj)
		}
	}
	ok := func(kind string, pairs ...any) {
		if len(lines) >= maxFindings {
			return
		}
		o := pyjson.New("kind", kind, "severity", "green", "cost", 0.0)
		for i := 0; i+1 < len(pairs); i += 2 {
			o.Set(pairs[i].(string), pairs[i+1])
		}
		lines = append(lines, o)
	}
	if secs >= 10 && perSec > 0 {
		if !kinds["idle"] && len(r.gaps) == 0 && r.busy > 0 {
			ok("idleOk", "busyPct", pyfmt.Round(busyPct, 1))
		}
		if bestOK != nil && !uptimeFound {
			ok("uptimeOk", "spellId", bestOK.spell, "label", label(int(bestOK.spell), bestOK.name, 0),
				"uptimePct", pyfmt.Round(math.Min(bestOK.covered/math.Max(bestOK.seconds, 1)*100, 100), 1))
		}
		if r.manaFights > 0 && len(r.dry) == 0 {
			ok("manaOk", "endPct", pyfmt.RoundInt(r.manaEnd/float64(r.manaFights)))
		}
	}

	castTable := castRows
	rest := []*coachCast{}
	for b, x := range r.casts {
		if plan != nil && unit == "dps" {
			if _, ok := plan.steps[b]; ok {
				continue
			}
		}
		rest = append(rest, x)
	}
	sort.Slice(rest, func(i, j int) bool {
		if rest[i].casts != rest[j].casts {
			return rest[i].casts > rest[j].casts
		}
		return rest[i].name < rest[j].name
	})
	for _, x := range rest {
		if len(castTable) >= maxCastRows || x.casts < 2 {
			break
		}
		castTable = append(castTable, pyjson.New("spellId", x.spell, "label", label(int(x.spell), x.name, 0),
			"kind", "", "casts", x.casts, "perMin", pyfmt.Round(float64(x.casts)/secs*60, 1), "planPerMin", nil))
	}

	return pyjson.New("seconds", pyfmt.Round(secs, 1), "unit", unit, "output", pyfmt.RoundInt(output),
		"perSec", pyfmt.Round(perSec, 1), "findings", lines,
		"usage", pyjson.New("busyPct", pyfmt.Round(busyPct, 1), "idlePct", pyfmt.Round(idlePct, 1),
			"idleSeconds", pyfmt.Round(r.idle, 1), "gaps", gapList),
		"uptimes", uptimes, "channels", chanList, "casts", castTable, "mana", manaObj, "heal", healObj,
		"taken", takenObj, "buffs", buffObj, "plan", plan != nil)
}

// CoachCompute is the coach of a combat log: for the whole log and for each fight Compute lists, the lines
// that cost the most, with the tables behind them. model asks the combat engine for its numbers and plan.
func CoachCompute(wow, char, file string, gap float64, model bool) (*pyjson.Obj, error) {
	path, log, me, _, err := openLog(wow, char, file)
	if err != nil {
		return nil, err
	}
	spans := fightsOf(me.events, gap)
	snapshot, err := snapshotOf(wow, me.name)
	if err != nil {
		return nil, err
	}
	fights, power := coachFights(log, me, spans)
	var m *coachModel
	modelError := ""
	if model {
		power0 := int64(0)
		if len(power) > 0 {
			power0 = pyfmt.RoundInt(pyfmt.Median(power))
		}
		eng, numbers, err := modelEngine(wow, me.name, power0, 0)
		if err != nil {
			modelError = err.Error()
		} else {
			m = &coachModel{numbers: numbers}
			// A class without a plan still has its numbers.
			if sits, err := eng.Situations(); err == nil {
				m.plans = planOf(m, sits)
			}
		}
	}
	return coachOf(filepath.Base(path), log, me, fights, rotations.NewLabeler(snapshot), m, modelError), nil
}

type fightSpan struct {
	a, b float64
	boss string
}

// coachFights are the fights Compute lists (those with damage or healing) and the spell power of the casts.
func coachFights(log *logData, me *logChar, spans []span) ([]fightSpan, []float64) {
	events := me.events
	var fights []fightSpan
	var power []float64
	i := 0
	for _, sp := range spans {
		dmg, heal := 0.0, 0.0
		for i < len(events) && events[i].t <= sp.b {
			e := events[i]
			i++
			if e.t < sp.a {
				continue
			}
			switch e.kind {
			case "damage":
				dmg += e.amount
			case "heal":
				heal += e.amount - e.over
			case "cast":
				if e.hpMax != 0 {
					power = append(power, e.power)
				}
			}
		}
		if dmg == 0 && heal == 0 {
			continue
		}
		boss := ""
		for _, x := range log.encounters {
			xEnd := x.start
			if x.ended && x.end != 0 {
				xEnd = x.end
			}
			if x.start <= sp.b && xEnd >= sp.a {
				boss = x.name
				break
			}
		}
		fights = append(fights, fightSpan{sp.a, sp.b, boss})
	}
	return fights, power
}

// coachOf reads the fights and writes the coach of each and of all together.
func coachOf(file string, log *logData, me *logChar, fights []fightSpan, label rotations.Labeler, m *coachModel,
	modelError string) *pyjson.Obj {
	c := &coacher{events: me.events, deaths: log.deaths, me: me.guid, m: m}
	c.st = statsOf(me.events, log.deaths, m)
	planFor := func(secs float64) *coachPlan {
		if m == nil {
			return nil
		}
		if secs < longFight {
			return m.plans["quick"]
		}
		return m.plans["standard"]
	}
	all := newRaw()
	list := []any{}
	for n, f := range fights {
		raw := c.fight(n+1, f.a, f.b)
		all.add(raw)
		list = append(list, pyjson.New("n", n+1, "encounter", f.boss, "start", clockOf(f.a),
			"seconds", pyfmt.Round(raw.seconds, 1), "coach", c.report(raw, label, planFor(raw.seconds))))
	}
	unit := "dps"
	if all.healing > all.damage {
		unit = "hps"
	}
	return pyjson.New("file", file, "name", me.name, "unit", unit, "model", m != nil,
		"modelError", modelError, "fights", list, "all", c.report(all, label, planFor(longFight)))
}
