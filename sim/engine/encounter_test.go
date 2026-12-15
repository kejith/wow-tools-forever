package engine

import "testing"

func TestApplyRaidPresetIdempotentAndScales(t *testing.T) {
	st := &State{
		Level:       60,
		ClassFile:   "WARRIOR",
		Spec:        "fury",
		Strength:    250,
		Agility:     120,
		AttackPower: 700,
		MeleeCrit:   20,
		MeleeHit:    6,
		HealthMax:   4500,
		MainHand:    Weapon{Min: 110, Max: 185, Speed: 2.6, DPS: 56.7},
		OffHand:     Weapon{Min: 70, Max: 120, Speed: 1.8, DPS: 52.8},
	}
	bs := &Spell{
		ID: 23881, BaseID: 23881, Name: "Bloodthirst", School: Physical, IsPhysical: true,
		Cost: Cost{Rage: 30}, CooldownMs: 6000, GCDMs: 1500,
		Direct: &Effect{BP: 315},
	}
	acts := []Action{{Kind: "autoattack"}, {Kind: "cooldown", Spell: bs}}

	solo := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3}, acts, "dps")
	dung := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, RaidPreset: RaidPresetDungeon}, acts, "dps")
	raid := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, RaidPreset: RaidPresetRaid}, acts, "dps")

	if dung.DPS <= solo.DPS {
		t.Fatalf("dungeon preset should beat solo: solo=%.1f dungeon=%.1f", solo.DPS, dung.DPS)
	}
	if raid.DPS <= dung.DPS {
		t.Fatalf("raid preset should beat dungeon: dungeon=%.1f raid=%.1f", dung.DPS, raid.DPS)
	}

	eff, f1 := ApplyRaidPreset(st, Fight{Seconds: 90, TargetDelta: 3, RaidPreset: RaidPresetRaid})
	if f1.RaidPreset != "" {
		t.Fatalf("ApplyRaidPreset should clear RaidPreset to prevent double application, got %q", f1.RaidPreset)
	}
	eff2, f2 := ApplyRaidPreset(eff, f1)
	if eff2 != eff || f2.TargetArmorReduction != f1.TargetArmorReduction {
		t.Fatalf("second ApplyRaidPreset call should be a no-op")
	}
}

func TestExecutePhaseIncreasesDPS(t *testing.T) {
	st := &State{
		Level:     60,
		ClassFile: "PALADIN",
		Spec:      "retribution",
		ManaMax:   15000,
		HealthMax: 4500,
		SP:        [NumSchools]float64{Holy: 200},
		Crit:      [NumSchools]float64{Holy: 15},
		Hit:       5,
		MP5:       300,
	}
	filler := &Spell{
		ID: 1, BaseID: 1, Name: "Exorcism", School: Holy, CastMs: 1500, GCDMs: 1500,
		Cost: Cost{Mana: 150}, Direct: &Effect{BP: 320, Coeff: 0.43},
	}
	exec := &Spell{
		ID: 24275, BaseID: 24275, Name: "Hammer of Wrath", School: Holy, CastMs: 1000, GCDMs: 1500, CooldownMs: 6000,
		Cost: Cost{Mana: 180}, Direct: &Effect{BP: 640, Coeff: 0.43},
	}
	acts := []Action{
		{Kind: "filler", Spell: filler},
		{Kind: "execute", Spell: exec},
	}

	mNoExec := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, ExecuteShare: 0}, acts, "dps")
	mExec := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, ExecuteShare: 0.20}, acts, "dps")
	if mExec.DPS <= mNoExec.DPS {
		t.Fatalf("Evaluate execute phase should raise DPS: noExec=%.1f exec=%.1f", mNoExec.DPS, mExec.DPS)
	}

	pNoExec := Play(st, Fight{Seconds: 90, TargetDelta: 3, ExecuteShare: 0}, acts, "dps")
	pExec := Play(st, Fight{Seconds: 90, TargetDelta: 3, ExecuteShare: 0.20}, acts, "dps")
	if pExec.PerSec <= pNoExec.PerSec {
		t.Fatalf("Play execute phase should raise DPS: noExec=%.1f exec=%.1f", pNoExec.PerSec, pExec.PerSec)
	}
}

func TestHasHealerLiftsHellfireBurnFloor(t *testing.T) {
	st := &State{
		Level:     60,
		ClassFile: "WARLOCK",
		HealthMax: 3000,
		ManaMax:   6000,
		SP:        [NumSchools]float64{Fire: 300},
		Crit:      [NumSchools]float64{Fire: 10},
		MP5:       40,
	}
	hellfire := &Spell{
		ID: 11684, BaseID: 1949, Name: "Hellfire", School: Fire,
		Channeled: true, Area: true, GCDMs: 1500, DurationMs: 15000,
		Cost:     Cost{Mana: 900},
		Periodic: &Effect{BP: 208, PeriodMs: 1000, Coeff: 0.33},
		SelfTick: &Effect{BP: 208, PeriodMs: 1000, Coeff: 0.33},
	}
	filler := &Spell{
		ID: 11678, BaseID: 5740, Name: "Rain of Fire", School: Fire,
		Channeled: true, Area: true, GCDMs: 1500, DurationMs: 8000,
		Cost:     Cost{Mana: 900},
		Periodic: &Effect{BP: 226, PeriodMs: 2000, Coeff: 0.33},
	}
	acts := []Action{
		{Kind: "burn", Spell: hellfire},
		{Kind: "filler", Spell: filler},
	}

	solo := Play(st, Fight{Seconds: 30, Targets: 5, HasHealer: false}, acts, "dps")
	healed := Play(st, Fight{Seconds: 30, Targets: 5, HasHealer: true}, acts, "dps")
	if healed.PerSec <= solo.PerSec {
		t.Fatalf("HasHealer should allow fuller Hellfire channeling: solo=%.1f healed=%.1f", solo.PerSec, healed.PerSec)
	}
}

// Demonic Sacrifice gives +15% damage in one school: shadow for the Succubus
// (Affliction), fire for the Imp (Destruction), not both.
func TestDemonicSacrificeBoostsOneSchool(t *testing.T) {
	for spec, want := range map[string]School{"affliction": Shadow, "destruction": Fire} {
		st := &State{Level: 60, ClassFile: "WARLOCK", Spec: spec, HealthMax: 4000, ManaMax: 10000}
		eff, f := ApplyRaidPreset(st, Fight{Seconds: 60, PetKind: "sacrifice"})
		if f.PetKind != "" {
			t.Fatalf("the sacrificed pet is gone, got %q", f.PetKind)
		}
		for _, sc := range []School{Shadow, Fire} {
			got := eff.Mods.SchoolDamagePct[sc] - st.Mods.SchoolDamagePct[sc]
			if sc == want && got != 15 || sc != want && got != 0 {
				t.Errorf("%s: school %d got +%.0f%%, want +%.0f%%", spec, sc, got, map[bool]float64{true: 15}[sc == want])
			}
		}
	}
}
