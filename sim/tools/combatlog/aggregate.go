package combatlog

import (
	"math"
	"sort"

	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/run"
)

type rowKey struct {
	spell int64
	pet   string
}

// row is the sums of one spell (combatlog.new_row).
type row struct {
	spellID                                       int64
	name                                          string
	school                                        int64
	pet                                           string
	casts, hits, crits, ticks, tickCrits          int64
	misses                                        *omap[string, int64]
	damage, resisted, absorbed, healing, overheal float64
	heals                                         int64
	mana                                          float64
	energizes                                     int64
	selfDamage                                    float64
	hit, tick                                     []float64
	plain, crit                                   [2]float64
	gaps                                          []float64
	last                                          map[string]float64
	cover                                         []span
}

func newRow(e *event) *row {
	return &row{spellID: e.spell, name: e.name, school: e.school, pet: e.pet, misses: newOmap[string, int64](),
		last: map[string]float64{}}
}

// add is combatlog.add: books one event on its spell's row.
func add(rows *omap[rowKey, *row], e *event) *row {
	r := rows.setdefault(rowKey{e.spell, e.pet}, nil)
	if r == nil {
		r = newRow(e)
		rows.m[rowKey{e.spell, e.pet}] = r
	}
	switch e.kind {
	case "cast":
		r.casts++
	case "damage":
		full := e.amount + e.resisted + e.absorbed + e.blocked
		r.damage += e.amount
		r.resisted += e.resisted
		r.absorbed += e.absorbed
		if e.periodic {
			r.ticks++
		} else {
			r.hits++
		}
		if e.crit {
			if e.periodic {
				r.tickCrits++
			} else {
				r.crits++
			}
		}
		if e.base > 0 {
			if e.periodic {
				r.tick = append(r.tick, e.base)
			} else {
				r.hit = append(r.hit, e.base)
			}
			pair := &r.plain
			if e.crit {
				pair = &r.crit
			}
			pair[0] += full
			pair[1] += e.base
		}
		if e.periodic {
			if last, ok := r.last[e.dst]; ok && 0 < e.t-last && e.t-last <= 12 {
				r.gaps = append(r.gaps, e.t-last)
			}
			r.last[e.dst] = e.t
		}
	case "miss":
		n, _ := r.misses.get(e.how)
		r.misses.setdefault(e.how, 0)
		r.misses.m[e.how] = n + 1
	case "heal":
		r.healing += e.amount - e.over
		r.overheal += e.over
		r.heals++
	case "energize":
		r.mana += e.amount
		r.energizes++
	case "self":
		r.selfDamage += e.amount
	}
	return r
}

// merge is combatlog.merge: the game books some effects on a second spell of the same name (Life Tap's
// mana, the pulses of Hellfire and Rain of Fire). The row that was cast takes the rows of that name that
// never were.
func merge(rows *omap[rowKey, *row]) {
	type nameKey struct{ name, pet string }
	names := newOmap[nameKey, []rowKey]()
	for _, k := range rows.keys {
		r := rows.m[k]
		nk := nameKey{r.name, r.pet}
		keys, _ := names.get(nk)
		names.setdefault(nk, nil)
		names.m[nk] = append(keys, k)
	}
	for _, keys := range names.values() {
		var cast, rest []rowKey
		for _, k := range keys {
			if rows.m[k].casts != 0 {
				cast = append(cast, k)
			} else {
				rest = append(rest, k)
			}
		}
		if len(cast) != 1 || len(rest) == 0 {
			continue
		}
		into := rows.m[cast[0]]
		for _, k := range rest {
			r, _ := rows.pop(k)
			into.casts += r.casts
			into.hits += r.hits
			into.crits += r.crits
			into.ticks += r.ticks
			into.tickCrits += r.tickCrits
			for _, how := range r.misses.keys {
				n, _ := into.misses.get(how)
				into.misses.setdefault(how, 0)
				into.misses.m[how] = n + r.misses.m[how]
			}
			into.damage += r.damage
			into.resisted += r.resisted
			into.absorbed += r.absorbed
			into.healing += r.healing
			into.overheal += r.overheal
			into.heals += r.heals
			into.mana += r.mana
			into.energizes += r.energizes
			into.selfDamage += r.selfDamage
			into.hit = append(into.hit, r.hit...)
			into.tick = append(into.tick, r.tick...)
			into.plain = [2]float64{into.plain[0] + r.plain[0], into.plain[1] + r.plain[1]}
			into.crit = [2]float64{into.crit[0] + r.crit[0], into.crit[1] + r.crit[1]}
			into.gaps = append(into.gaps, r.gaps...)
			into.cover = append(into.cover, r.cover...)
		}
	}
}

// covered is the seconds covered by at least one of the spans.
func covered(spans []span) float64 {
	s := append([]span(nil), spans...)
	sort.Slice(s, func(i, j int) bool {
		if s[i].a != s[j].a {
			return s[i].a < s[j].a
		}
		return s[i].b < s[j].b
	})
	total, end := 0.0, math.Inf(-1)
	for _, x := range s {
		if x.b > end {
			total += x.b - math.Max(x.a, end)
			end = x.b
		}
	}
	return total
}

func optRound(ok bool, x float64, n int) any {
	if !ok {
		return nil
	}
	return pyfmt.Round(x, n)
}

func fmean(xs []float64) float64 { return pyfmt.Fsum(xs) / float64(len(xs)) }

// finished is a spell's row as it is given out, with the values the callers read again.
type finished struct {
	obj                               *pyjson.Obj
	spellID                           int64
	pet, name                         string
	school                            int64
	casts                             int64
	damage, healing, mana, selfDamage int64
}

// finish is combatlog.finish: a spell's row as it is given out: sums, averages, shares.
func finish(r *row, seconds float64, model *run.SpellNumbers) finished {
	gaps := append([]float64(nil), r.gaps...)
	sort.Float64s(gaps)
	missed := int64(0)
	misses := pyjson.New()
	for _, how := range r.misses.keys {
		n := r.misses.m[how]
		misses.Set(how, n)
		if !notAMiss[how] {
			missed += n
		}
	}
	attempts := r.casts
	if attempts == 0 {
		attempts = r.hits + missed
	}
	full := r.damage + r.resisted + r.absorbed
	f := finished{spellID: r.spellID, pet: r.pet, name: r.name, school: r.school, casts: r.casts,
		damage: pyfmt.RoundInt(r.damage), healing: pyfmt.RoundInt(r.healing), mana: pyfmt.RoundInt(r.mana),
		selfDamage: pyfmt.RoundInt(r.selfDamage)}
	perMin, dps := any(0.0), any(0.0)
	if seconds != 0 {
		perMin = pyfmt.Round(float64(r.casts)/seconds*60, 1)
		dps = pyfmt.Round(r.damage/seconds, 1)
	}
	resistedPct := any(0.0)
	if full != 0 {
		resistedPct = pyfmt.Round(r.resisted/full*100, 1)
	}
	var avgHit, avgTick any
	if len(r.hit) > 0 {
		avgHit = pyfmt.Round(fmean(r.hit), 1)
	}
	if len(r.tick) > 0 {
		avgTick = pyfmt.Round(fmean(r.tick), 1)
	}
	var tickSec, fast, slow any
	if len(gaps) > 0 {
		tickSec = pyfmt.Round(pyfmt.Median(gaps), 2)
		fast = pyfmt.Round(gaps[len(gaps)/10], 2)
		slow = pyfmt.Round(gaps[len(gaps)*9/10], 2)
	}
	var uptime any
	if len(r.cover) > 0 && seconds != 0 {
		uptime = pyfmt.Round(covered(r.cover)/seconds*100, 1)
	}
	var critMult any
	if r.crit[1] != 0 && r.plain[1] != 0 && r.plain[0] != 0 {
		critMult = pyfmt.Round(r.crit[0]/r.crit[1]/(r.plain[0]/r.plain[1]), 2)
	}
	missPct := any(nil)
	if attempts != 0 {
		missPct = pyfmt.Round(math.Min(float64(missed)/float64(attempts), 1)*100, 1)
	}
	out := pyjson.New("spellId", r.spellID, "name", r.name, "school", r.school, "pet", r.pet, "casts", r.casts,
		"hits", r.hits, "crits", r.crits, "ticks", r.ticks, "tickCrits", r.tickCrits, "misses", misses,
		"damage", f.damage, "resisted", pyfmt.RoundInt(r.resisted), "absorbed", pyfmt.RoundInt(r.absorbed),
		"healing", f.healing, "overheal", pyfmt.RoundInt(r.overheal), "heals", r.heals, "mana", f.mana,
		"energizes", r.energizes, "selfDamage", f.selfDamage,
		"castsPerMin", perMin, "dps", dps,
		"critPct", optRound(r.hits != 0, float64(r.crits)/float64(r.hits)*100, 1),
		"tickCritPct", optRound(r.ticks != 0, float64(r.tickCrits)/float64(r.ticks)*100, 1),
		"missed", missed, "missPct", missPct, "resistedPct", resistedPct,
		"avgHit", avgHit, "avgTick", avgTick,
		// What the enemies added to or took off the amount before any resist, and what a crit multiplies.
		"takenPct", optRound(r.plain[1] != 0, (r.plain[0]/r.plain[1]-1)*100, 1),
		"critMult", critMult, "tickSec", tickSec, "tickSecFast", fast, "tickSecSlow", slow,
		"uptimePct", uptime)
	if model != nil {
		m := pyjson.New()
		has := map[string]float64{}
		setM := func(k string, v float64) { m.Set(k, v); has[k] = v }
		if model.DirectMin != 0 || model.DirectMax != 0 {
			setM("hit", pyfmt.Round((model.DirectMin+model.DirectMax)/2, 1))
		}
		if model.Periodic != 0 && model.Ticks != 0 {
			setM("tick", pyfmt.Round(model.Periodic/model.Ticks, 1))
		}
		_, hasHit := has["hit"]
		tick, hasTick := has["tick"]
		if sv.Truthy(avgHit) && !sv.Truthy(avgTick) && !hasHit && hasTick {
			// An area channel: the log has every pulse as a hit of its own.
			m = pyjson.New()
			delete(has, "tick")
			setM("hit", tick)
		}
		for _, p := range []struct {
			mine   any
			theirs string
		}{{avgHit, "hit"}, {avgTick, "tick"}} {
			if v, ok := has[p.theirs]; ok && sv.Truthy(p.mine) && v != 0 {
				m.Set(p.theirs+"DiffPct", pyfmt.Round((p.mine.(float64)/v-1)*100, 1))
			}
		}
		if len(m.Keys()) > 0 {
			out.Set("model", m)
		}
	}
	f.obj = out
	return f
}

// ended is how one spell's channels ended.
type ended struct {
	casts, ticks, sum, full, died, cut, short, missed, clipped int64
	lost                                                       map[string]int64
}

func (c *ended) obj() *pyjson.Obj {
	var avg any
	if c.casts != 0 {
		avg = pyfmt.Round(float64(c.sum)/float64(c.casts), 2)
	}
	return pyjson.New("casts", c.casts, "ticks", c.ticks, "full", c.full, "died", c.died, "cut", c.cut,
		"short", c.short, "missed", c.missed, "clipped", c.clipped,
		"lost", pyjson.New("died", c.lost["died"], "cut", c.lost["cut"], "short", c.lost["short"]),
		"avgTicks", avg)
}

// channels is combatlog.channels: how the channels ended, per spell the model calls channeled.
func channels(events []*event, spans []span, deaths map[string][]float64, numbers map[int64]run.SpellNumbers) map[int64]*ended {
	known := map[int64]run.SpellNumbers{}
	for id, n := range numbers {
		if n.Channeled && n.Ticks != 0 && n.CastSec != 0 {
			known[id] = n
		}
	}
	var own []*event
	if len(known) > 0 {
		for _, e := range events {
			if e.pet == "" {
				own = append(own, e)
			}
		}
	}
	out := map[int64]*ended{}
	s := 0
	for i, e := range own {
		n, ok := known[e.spell]
		if e.kind != "cast" || !ok {
			continue
		}
		for s < len(spans) && spans[s].b < e.t {
			s++
		}
		if s == len(spans) || spans[s].a > e.t {
			continue // not in a fight
		}
		ticks, dur := pyfmt.RoundInt(n.Ticks), n.CastSec
		single := e.hostile
		var following *float64
		var seen []float64
		missed := false
		for _, x := range own[i+1:] {
			if x.t > e.t+dur+slack {
				break
			}
			k := x.kind
			if k == "cast" || k == "start" {
				if following == nil && x.t > e.t {
					t := x.t
					following = &t
				}
				if k == "cast" && x.name == e.name {
					break // the next channel of the same spell: what follows are its ticks
				}
			} else if x.name == e.name && (k == "damage" || k == "self" || k == "miss") && (!single || x.dst == e.dst) {
				if k == "miss" && !x.periodic {
					missed = missed || single
				} else if x.t > e.t+0.05 {
					seen = append(seen, x.t)
				}
			}
		}
		sort.Float64s(seen)
		got, last := int64(0), math.Inf(-1)
		for _, t := range seen {
			if t-last > pulse {
				got++
			}
			last = t
		}
		if got > ticks {
			got = ticks
		}
		c := out[e.spell]
		if c == nil {
			c = &ended{ticks: ticks, lost: map[string]int64{"died": 0, "cut": 0, "short": 0}}
			out[e.spell] = c
		}
		if missed && got == 0 {
			c.missed++
			continue
		}
		c.casts++
		c.sum += got
		if got >= ticks {
			c.full++
			continue
		}
		died := false
		if single {
			for _, d := range deaths[e.dst] {
				if e.t <= d && d <= e.t+dur+slack && (following == nil || d <= *following+0.1) {
					died = true
					break
				}
			}
		}
		how := "short"
		if died {
			how = "died"
		} else if following != nil && *following < e.t+dur-0.05 {
			how = "cut"
		}
		switch how {
		case "died":
			c.died++
		case "cut":
			c.cut++
		default:
			c.short++
		}
		c.lost[how] += ticks - got
		if how == "cut" && got == ticks-1 {
			c.clipped++
		}
	}
	return out
}

// clockOf is combatlog.clock_of: the time of day of a log time.
