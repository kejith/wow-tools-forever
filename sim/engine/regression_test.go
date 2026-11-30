package engine

import (
	"math"
	"reflect"
	"testing"
)

// TestRunMCWithProcsRaceFree verifies parallel Monte-Carlo execution with procs
// and on-use effects has no data race on procRuntime and is deterministic.
func TestRunMCWithProcsRaceFree(t *testing.T) {
	st := mcState()
	st.Mods.Procs = []ProcEffect{
		{
			Name:        "Test SP Proc",
			Trigger:     TriggerSpellHit,
			ChancePct:   25,
			ICDSec:      15,
			DurationSec: 10,
			StatDelta:   map[string]float64{"sp": 120},
		},
		{
			Name:          "Clearcasting",
			Trigger:       TriggerSpellCast,
			ChancePct:     15,
			CostRefundPct: 100,
		},
	}
	st.Mods.OnUse = []OnUseEffect{
		{
			Name:        "Test Trinket",
			CooldownSec: 60,
			DurationSec: 15,
			StatDelta:   map[string]float64{"sp": 150},
		},
	}
	fight := Fight{Seconds: 90, TargetDelta: 2}
	a := RunMC(st, fight, mcActions(), "dps", 512, 42)
	b := RunMC(st, fight, mcActions(), "dps", 512, 42)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("MC with procs not deterministic:\n a=%+v\n b=%+v", a, b)
	}
	if a.Mean <= 0 {
		t.Fatalf("expected positive MC mean DPS, got %v", a.Mean)
	}
}

// TestPlayEnergyAndRageRetainedAcrossDoT ensures instant Energy/Rage DoTs
// (Rupture, Rend) do not clamp remaining Energy/Rage against st.ManaMax (= 0).
func TestPlayEnergyAndRageRetainedAcrossDoT(t *testing.T) {
	// Rogue with ManaMax = 0, Energy filler (Sinister Strike) + Energy DoT (Rupture).
	rogue := &State{
		ClassFile: "ROGUE", Spec: "combat", Level: 60,
		HealthMax: 3500, ManaMax: 0,
		AttackPower: 750, MeleeCrit: 25, MeleeHit: 9,
		MainHand: Weapon{Min: 100, Max: 180, Speed: 2.6, NormSpeed: 2.4, DPS: 53.8, Skill: 300},
		OffHand:  Weapon{Min: 60, Max: 100, Speed: 1.6, NormSpeed: 1.7, DPS: 50.0, Skill: 300},
	}
	ss := &Spell{
		ID: 11294, BaseID: 1752, Name: "Sinister Strike", School: Physical, IsPhysical: true,
		GCDMs: 1000, Cost: Cost{Energy: 40},
		Direct: &Effect{BP: 180, Coeff: 0.15},
	}
	rupture := &Spell{
		ID: 11275, BaseID: 1943, Name: "Rupture", School: Physical, IsPhysical: true,
		GCDMs: 1000, DurationMs: 16000, Cost: Cost{Energy: 25, ComboPoints: true},
		Periodic: &Effect{BP: 120, PeriodMs: 2000, Coeff: 0.04},
	}
	acts := []Action{
		{Kind: "dot", Spell: rupture},
		{Kind: "filler", Spell: ss},
		{Kind: "autoattack"},
	}
	pb := Play(rogue, Fight{Seconds: 30, TargetDelta: 2}, acts, "dps")
	// After Rupture fires (costs 25 energy out of 100, refunds CP*5), energy must NOT drop to 0.
	sawRupture := false
	for i, ev := range pb.Events {
		if ev.SpellID == rupture.ID && i+1 < len(pb.Events) {
			sawRupture = true
			if pb.Events[i+1].Mana <= 0 {
				t.Fatalf("Energy wiped to %v after Rupture cast (before=%.1f)", pb.Events[i+1].Mana, ev.Mana)
			}
			break
		}
	}
	if !sawRupture {
		t.Fatalf("expected at least one Rupture cast in 30s playback, got %d events", len(pb.Events))
	}
	// Also verify Adrenaline Rush EnergyRegenX boosts DPS cleanly.
	withAR := *rogue
	withAR.Mods.OnUse = []OnUseEffect{{
		Name: "Adrenaline Rush", SpellID: 13750, CooldownSec: 300, DurationSec: 15, EnergyRegenX: 1.0,
	}}
	pbAR := Play(&withAR, Fight{Seconds: 30, TargetDelta: 2}, acts, "dps")
	if pbAR.PerSec <= pb.PerSec {
		t.Fatalf("Adrenaline Rush should increase Rogue DPS: base=%.2f withAR=%.2f", pb.PerSec, pbAR.PerSec)
	}
}

// TestTankTPSLocalizedByBaseID verifies threat.json matching uses BaseID so
// German (deDE) and other non-English spell labels compute identical TPS.
func TestTankTPSLocalizedByBaseID(t *testing.T) {
	st := &State{
		ClassFile: "WARRIOR", Spec: "protection", Level: 60,
		HealthMax: 5500, Armor: 8500, Defense: 440, Dodge: 12, Parry: 10, Block: 15, BlockValue: 180,
	}
	fight := Fight{Seconds: 120, TargetDelta: 3, FromFront: true}
	en := Metrics{
		DPS: 220,
		Breakdown: []Row{
			{SpellID: 23925, BaseID: 23922, Label: "Shield Slam", Value: 90, SharePct: 25, PerMin: 10},
			{SpellID: 25269, BaseID: 6572, Label: "Revenge", Value: 45, SharePct: 15, PerMin: 10},
			{SpellID: 11597, BaseID: 7386, Label: "Sunder Armor", Value: 0, SharePct: 20, PerMin: 12},
		},
	}
	de := Metrics{
		DPS: 220,
		Breakdown: []Row{
			{SpellID: 23925, BaseID: 23922, Label: "Schildschlag", Value: 90, SharePct: 25, PerMin: 10},
			{SpellID: 25269, BaseID: 6572, Label: "Rache", Value: 45, SharePct: 15, PerMin: 10},
			{SpellID: 11597, BaseID: 7386, Label: "Rüstung zerreißen", Value: 0, SharePct: 20, PerMin: 12},
		},
	}
	tmEN := EvaluateTankWithBreakdown(st, fight, en)
	tmDE := EvaluateTankWithBreakdown(st, fight, de)
	if math.Abs(tmEN.TPS-tmDE.TPS) > 1e-9 {
		t.Fatalf("localized TPS mismatch: en=%.2f de=%.2f", tmEN.TPS, tmDE.TPS)
	}
	if tmDE.TPS <= 220*1.45 {
		t.Fatalf("expected bonus ability threat above base stance DPS, got TPS=%.2f", tmDE.TPS)
	}
}
