package engine

import "testing"

func TestHunterPetInheritsHitExpertiseAndRAP(t *testing.T) {
	tgt := NewTargetForFight(60, Fight{TargetDelta: 3})
	base := &State{Level: 60, ClassFile: "HUNTER", RangedAttackPower: 800, MeleeHit: 0, Expertise: 0}
	withHit := &State{Level: 60, ClassFile: "HUNTER", RangedAttackPower: 800, MeleeHit: 6, Expertise: 0}
	withExp := &State{Level: 60, ClassFile: "HUNTER", RangedAttackPower: 800, MeleeHit: 6, Expertise: 5}
	withRAP := &State{Level: 60, ClassFile: "HUNTER", RangedAttackPower: 1400, MeleeHit: 6, Expertise: 5}

	dBase := PetDPS(base, tgt)
	dHit := PetDPS(withHit, tgt)
	dExp := PetDPS(withExp, tgt)
	dRAP := PetDPS(withRAP, tgt)

	if dHit <= dBase {
		t.Fatalf("Hunter pet should inherit owner hit: base=%.2f hit=%.2f", dBase, dHit)
	}
	if dExp <= dHit {
		t.Fatalf("Hunter pet should inherit owner expertise: hit=%.2f exp=%.2f", dHit, dExp)
	}
	if dRAP <= dExp {
		t.Fatalf("Hunter pet should scale with owner RAP: exp=%.2f rap=%.2f", dExp, dRAP)
	}
}

func TestWarlockPetScalesWithHitAndSP(t *testing.T) {
	tgt := NewTargetForFight(60, Fight{TargetDelta: 3})
	base := &State{Level: 60, ClassFile: "WARLOCK", SP: [NumSchools]float64{Fire: 100, Shadow: 100}, Hit: 0}
	geared := &State{Level: 60, ClassFile: "WARLOCK", SP: [NumSchools]float64{Fire: 500, Shadow: 500}, Hit: 10}

	dBase := PetDPS(base, tgt)
	dGeared := PetDPS(geared, tgt)
	if dBase <= 0 || dGeared <= dBase {
		t.Fatalf("Warlock pet should deal positive DPS and scale with SP/hit: base=%.2f geared=%.2f", dBase, dGeared)
	}
}
