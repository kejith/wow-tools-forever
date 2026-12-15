package engine

import (
	"math"
	"testing"
)

// Demonic Sacrifice raises one school by 15% and removes the pet: the school the sacrifice buff names. A
// shadow-only rotation gains the full 15% from the shadow kind and nothing from the fire and mana kinds.
func TestSacrificeKindsRaiseTheirSchoolOnly(t *testing.T) {
	st := &State{
		Level: 60, ClassFile: "WARLOCK", Spec: "affliction",
		Intellect: 250, Spirit: 150, HealthMax: 3500, ManaMax: 15000, MP5: 300,
		SP:   [NumSchools]float64{Shadow: 400, Fire: 400},
		Crit: [NumSchools]float64{Shadow: 12, Fire: 12},
		Hit:  8,
	}
	sb := &Spell{
		ID: 686, BaseID: 686, Name: "Shadow Bolt", School: Shadow, CastMs: 2500, GCDMs: 1500,
		Cost: Cost{Mana: 370}, Direct: &Effect{BP: 480, Coeff: 0.857},
	}
	acts := []Action{{Kind: "filler", Spell: sb}}
	dps := func(kind string) float64 {
		return Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, PetKind: kind}, acts, "dps").DPS
	}
	base := dps("")
	if got := dps("sacrifice-shadow"); math.Abs(got/base-1.15) > 0.001 {
		t.Errorf("sacrifice-shadow DPS = %.1f, want 15%% above %.1f", got, base)
	}
	if got := dps("sacrifice"); math.Abs(got/base-1.15) > 0.001 {
		t.Errorf("sacrifice DPS = %.1f, want 15%% above %.1f (both schools)", got, base)
	}
	for _, kind := range []string{"sacrifice-fire", "sacrifice-other"} {
		if got := dps(kind); math.Abs(got/base-1) > 1e-9 {
			t.Errorf("%s DPS = %.1f, want the base %.1f for a shadow rotation", kind, got, base)
		}
	}
	for _, kind := range []string{"sacrifice", "sacrifice-shadow", "sacrifice-fire", "sacrifice-other", " Sacrifice-Fire "} {
		if !IsSacrifice(kind) || PetDPSForKind(st, Target{}, PetKind(kind)) != 0 {
			t.Errorf("%q should be a sacrifice without pet damage", kind)
		}
	}
	if IsSacrifice("") || IsSacrifice("imp") {
		t.Error("no pet and an imp are no sacrifice")
	}
}
