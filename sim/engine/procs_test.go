package engine

import "testing"

func TestOnUseUptimeAndSharedTrinketLockout(t *testing.T) {
	// Single trinket: 15 s duration, 90 s CD, 180 s fight -> uses at t=0 and t=90 -> 30/180.
	almost(t, "single trinket", OnUseUptime(90, 15, 180, 0), 30.0/180.0, 1e-9)

	// Two shared-lockout trinkets (15s/90s and 20s/120s) over 60 s:
	// Trinket 1 runs 0..15 (15s), Trinket 2 waits 15s and runs 15..35 (20s).
	st := mcState()
	st.Mods.OnUse = []OnUseEffect{
		{Name: "ToEP", CooldownSec: 90, DurationSec: 15, StatDelta: map[string]float64{"sp": 175}, SharedLockout: true},
		{Name: "ZHC", CooldownSec: 120, DurationSec: 20, StatDelta: map[string]float64{"sp": 120}, SharedLockout: true},
	}
	sum := EvaluateProcs(st, Fight{Seconds: 60}, 0.5, 0.05, 0.5, 0, 0)
	wantSP := 175.0*(15.0/60.0) + 120.0*(20.0/60.0)
	almost(t, "staggered trinket SP", sum.StatDelta["sp"], wantSP, 1e-9)
}

func TestProcUptimeWithICDAndPPM(t *testing.T) {
	// 10% proc chance at 0.5 casts/s = 0.05 procs/s (mean 20s), 45s ICD, 15s duration -> 15 / 65.
	almost(t, "chance + ICD", ProcUptime(0.5, 10, 0, 0, 45, 15), 15.0/65.0, 1e-9)
	// 1 PPM on 2.4 s weapon -> 4% chance per swing; at 1 swing/2.4s = 1/60 procs/s (mean 60s), 0 ICD, 15s dur -> 1 - exp(-0.25).
	up := ProcUptime(1.0/2.4, 0, 1.0, 2.4, 0, 15)
	if up <= 0.20 || up >= 0.25 {
		t.Errorf("unexpected 1-PPM uptime: %g", up)
	}
}

func TestDoTSnapshottingWithOnUseCooldown(t *testing.T) {
	// Arcane Power (+30% damage for 15 s) active at t=0:
	// Corruption cast at t=0 snapshots +30% damage for all 6 ticks (t=3..18),
	// even the final tick at t=18 after the buff ended at t=15!
	stPlain := mcState()
	stBuff := mcState()
	stBuff.Mods.OnUse = []OnUseEffect{
		{Name: "Arcane Power", CooldownSec: 180, DurationSec: 15, DamagePct: 30},
	}
	actions := []Action{{Kind: "dot", Spell: corruption()}}
	fight := Fight{Seconds: 18, TargetDelta: 2}
	pbPlain := Play(stPlain, fight, actions, "dps")
	pbBuff := Play(stBuff, fight, actions, "dps")
	// All 6 ticks of Corruption (t=3,6,9,12,15,18) should inherit the +30% snapshot from t=0.
	almost(t, "snapshotted DoT damage", pbBuff.BySpell[172], pbPlain.BySpell[172]*1.30, 1e-6)
}

func TestClearcastingManaRefund(t *testing.T) {
	// With 100% Clearcasting proc on spell hit, every cast after the first costs 0 mana.
	stPlain := mcState()
	stPlain.ManaMax = 400
	stCC := mcState()
	stCC.ManaMax = 400
	stCC.Mods.Procs = []ProcEffect{
		{Name: "Clearcasting", Trigger: TriggerSpellHit, ChancePct: 100, CostRefundPct: 100},
	}
	actions := []Action{{Kind: "filler", Spell: bolt()}, {Kind: "wand"}}
	fight := Fight{Seconds: 30, TargetDelta: 2}
	pbPlain := Play(stPlain, fight, actions, "dps")
	pbCC := Play(stCC, fight, actions, "dps")
	if pbCC.Value <= pbPlain.Value {
		t.Fatalf("Clearcasting should prevent OOM and increase DPS: plain=%g cc=%g", pbPlain.Value, pbCC.Value)
	}
	// Closed form also reflects Clearcasting mana savings.
	evPlain := Evaluate(stPlain, fight, actions, "dps")
	evCC := Evaluate(stCC, fight, actions, "dps")
	if evCC.DPS <= evPlain.DPS {
		t.Fatalf("closed-form Clearcasting should increase DPS: plain=%g cc=%g", evPlain.DPS, evCC.DPS)
	}
}
