package engine

import "testing"

// Spell haste shortens the cast time and the global cooldown alike. A Forever
// combat log of a caster with 15% spell haste has casts of 2.0 s at 1.74 s and
// instants 1.30 s apart, where they are 1.50 s apart without haste. Channel
// ticks and periodic ticks stay at their period.
func TestGCDOf(t *testing.T) {
	almost(t, "no haste", GCDOf(0, 0, false), 1.5, 1e-9)
	almost(t, "15% haste", GCDOf(0, 15, false), 1.5/1.15, 1e-9)
	almost(t, "explicit 1.5 s", GCDOf(1500, 15, false), 1.5/1.15, 1e-9)
	almost(t, "haste cannot go under the floor", GCDOf(1500, 100, false), 1.0, 1e-9)
	almost(t, "a short base GCD stays", GCDOf(1000, 30, false), 1.0, 1e-9)
	almost(t, "a base GCD under the floor is not raised", GCDOf(750, 30, false), 0.75, 1e-9)
	almost(t, "physical abilities ignore spell haste", GCDOf(1500, 15, true), 1.5, 1e-9)
	almost(t, "negative haste does not lengthen it", GCDOf(0, -10, false), 1.5, 1e-9)
}

func TestHasteShortensCastTimeAndGCD(t *testing.T) {
	st := testState()
	st.HastePct = 15
	tgt := NewTarget(20, 2)

	dot := Shape(corruption(), st, tgt)
	almost(t, "instant: GCD", dot.GCDSec, 1.5/1.15, 1e-9)
	almost(t, "instant: time it occupies", dot.ExecuteSec, 1.5/1.15, 1e-9)
	almost(t, "tick period is not hasted", dot.PeriodSec, 3, 1e-9)
	almost(t, "duration is not hasted", dot.DurationSec, 18, 1e-9)

	hit := bolt()
	hit.CastMs = 2000
	cast := Shape(hit, st, tgt)
	almost(t, "cast time", cast.CastSec, 2.0/1.15, 1e-9)
	almost(t, "cast time over the GCD", cast.ExecuteSec, 2.0/1.15, 1e-9)

	quick := bolt()
	quick.CastMs = 1500
	short := Shape(quick, st, tgt)
	almost(t, "a cast as long as the GCD", short.ExecuteSec, 1.5/1.15, 1e-9)

	channel := Shape(drain(), st, tgt)
	almost(t, "a channel keeps its length", channel.CastSec, 5, 1e-9)
	almost(t, "a channel keeps its tick period", channel.PeriodSec, 1, 1e-9)
	almost(t, "a channel keeps its ticks", channel.Ticks, 5, 1e-9)

	st.HastePct = 0
	almost(t, "without haste", Shape(corruption(), st, tgt).ExecuteSec, 1.5, 1e-9)
}

func TestHasteRaisesInstantFillerRate(t *testing.T) {
	// Instants fill the time between a channel's casts: with haste the same
	// rotation fits more GCDs, so the filler spell does more damage per second.
	run := func(haste float64) float64 {
		st := testState()
		st.HastePct = haste
		st.ManaMax = 1e9
		fight := Fight{Seconds: 300, Targets: 1}
		bolt := bolt()
		bolt.CastMs = 0 // an instant filler is limited by the GCD alone
		m := Evaluate(st, fight, []Action{{Kind: "filler", Spell: bolt}}, "dps")
		return m.DPS
	}
	base, fast := run(0), run(15)
	almost(t, "instant filler damage scales with 1+haste", fast/base, 1.15, 1e-3)
}
