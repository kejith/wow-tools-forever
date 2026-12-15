package engine

import (
	"math"
	"testing"
)

// A DoT that ramps (Bane of Agony): the base-points part of each tick is
// 50%, 100% and 150% in the three thirds of the duration, the spell power
// part is flat. All numbers here are synthetic.
func rampState() *State {
	return &State{
		Level: 60, ClassFile: "WARLOCK", Spec: "affliction",
		ManaMax: 100000, HealthMax: 4000, MP5: 0,
		SP: [NumSchools]float64{Shadow: 100},
	}
}

func rampSpell(ramp bool) *Spell {
	return &Spell{
		ID: 980, BaseID: 980, Name: "Bane of Agony", School: Shadow, GCDMs: 1500, DurationMs: 24000, Ramp: ramp,
		Cost: Cost{Mana: 100}, Periodic: &Effect{BP: 40, PeriodMs: 2000, Coeff: 0.1},
	}
}

func TestRampShapeSplitsBasePointsFromSpellPower(t *testing.T) {
	st := rampState()
	sh := Shape(rampSpell(true), st, Target{})
	// tick = 40 + 0.1*100 = 50; the ramping part is the 40 base points.
	if math.Abs(sh.TickValue-50) > 1e-6 || math.Abs(sh.RampBase-40) > 1e-6 {
		t.Fatalf("tick %.3f ramp base %.3f, want 50 and 40", sh.TickValue, sh.RampBase)
	}
	want := map[float64]float64{2: -0.5, 8: -0.5, 8.5: 0, 16: 0, 18: 0.5, 24: 0.5}
	for since, f := range want {
		if got := sh.RampFactor(since); got != f {
			t.Errorf("ramp factor %.1f s after applying = %.1f, want %.1f", since, got, f)
		}
	}
	if flat := Shape(rampSpell(false), st, Target{}); flat.RampBase != 0 || flat.RampFactor(20) != 0 {
		t.Fatalf("a flat DoT must not ramp: %+v", flat.RampBase)
	}
}

func TestRampingDoTAveragesToFlatOverFullDurationAndLosesWhenCutShort(t *testing.T) {
	st := rampState()
	acts := func(ramp bool) []Action { return []Action{{Kind: "dot", Spell: rampSpell(ramp)}} }
	full := func(ramp bool, secs float64) float64 {
		return Play(st, Fight{Seconds: secs, TargetDelta: 0}, acts(ramp), "dps").Value
	}
	// The whole duration: 12 ticks, 4 each at 30, 50 and 70 = 12*50.
	if a, b := full(true, 24), full(false, 24); math.Abs(a-b) > b*0.01 {
		t.Fatalf("over the full duration ramping %.1f must equal flat %.1f", a, b)
	}
	// A fight that ends after the first third only gets the weak ticks:
	// 4 ticks of 30 instead of 4 of 50.
	short := full(true, 8.6)
	flat := full(false, 8.6)
	if r := short / flat; math.Abs(r-0.6) > 0.03 {
		t.Fatalf("ramping/flat damage in the first third = %.3f, want about 0.6 (30/50)", r)
	}
}
