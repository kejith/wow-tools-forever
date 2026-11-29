package engine

import "testing"

func TestDiscreteEnergyTicksComboPointsAndAdrenalineRush(t *testing.T) {
	base := &State{
		Level: 60, ClassFile: "ROGUE", Spec: "combat",
		AttackPower: 800, MeleeCrit: 25, MeleeHit: 6, HealthMax: 4000,
		MainHand: Weapon{Min: 90, Max: 160, Speed: 2.6, DPS: 48.1},
		OffHand:  Weapon{Min: 55, Max: 95, Speed: 1.5, DPS: 50.0},
	}
	ss := &Spell{
		ID: 1752, BaseID: 1752, Name: "Sinister Strike", School: Physical, IsPhysical: true,
		GCDMs: 1000, Cost: Cost{Energy: 40}, WeaponPct: 100, Direct: &Effect{BP: 68},
	}
	evis := &Spell{
		ID: 2098, BaseID: 2098, Name: "Eviscerate", School: Physical, IsPhysical: true,
		GCDMs: 1000, Cost: Cost{Energy: 35, ComboPoints: true}, APCoeff: 0.15, Direct: &Effect{BP: 900},
	}
	acts := []Action{
		{Kind: "cooldown", Spell: evis, CycleSec: 12},
		{Kind: "filler", Spell: ss},
		{Kind: "autoattack"},
	}

	pbBase := Play(base, Fight{Seconds: 60, TargetDelta: 3}, acts, "dps")
	if pbBase.PerSec <= 0 {
		t.Fatalf("expected positive Rogue DPS, got %.1f", pbBase.PerSec)
	}
	// Verify Eviscerate actually fired via live combo points.
	evisCasts := 0
	for _, ev := range pbBase.Events {
		if ev.SpellID == 2098 {
			evisCasts++
		}
	}
	if evisCasts < 3 {
		t.Fatalf("expected live combo points to fire multiple Eviscerates over 60s, got %d", evisCasts)
	}

	// Adrenaline Rush doubles discrete 2s energy ticks (+40 instead of +20).
	withAR := *base
	withAR.Mods.OnUse = []OnUseEffect{{Name: "Adrenaline Rush", CooldownSec: 300, DurationSec: 15, EnergyRegenX: 1.0}}
	pbAR := Play(&withAR, Fight{Seconds: 60, TargetDelta: 3}, acts, "dps")
	if pbAR.PerSec <= pbBase.PerSec {
		t.Fatalf("Adrenaline Rush should raise Rogue DPS via 2x energy ticks: base=%.1f ar=%.1f", pbBase.PerSec, pbAR.PerSec)
	}
}

func TestDiscreteWarriorSwingsAndOnSwingHeroicStrike(t *testing.T) {
	st := &State{
		Level: 60, ClassFile: "WARRIOR", Spec: "fury",
		AttackPower: 1600, MeleeCrit: 30, MeleeHit: 6, HealthMax: 4800,
		MainHand: Weapon{Min: 140, Max: 240, Speed: 2.6, DPS: 73.1},
		OffHand:  Weapon{Min: 90, Max: 150, Speed: 1.8, DPS: 66.7},
	}
	bt := &Spell{
		ID: 23881, BaseID: 23881, Name: "Bloodthirst", School: Physical, IsPhysical: true,
		GCDMs: 1500, CooldownMs: 6000, Cost: Cost{Rage: 30}, APCoeff: 0.45, Direct: &Effect{BP: 0},
	}
	hs := &Spell{
		ID: 78, BaseID: 78, Name: "Heroic Strike", School: Physical, IsPhysical: true, OnSwing: true,
		GCDMs: 1500, Cost: Cost{Rage: 15}, Direct: &Effect{BP: 157},
	}

	fight := Fight{Seconds: 60, TargetDelta: 3, TargetArmorReduction: 3395}
	noHS := Play(st, fight, []Action{{Kind: "cooldown", Spell: bt}, {Kind: "autoattack"}}, "dps")
	withHS := Play(st, fight, []Action{{Kind: "cooldown", Spell: bt}, {Kind: "filler", Spell: hs}, {Kind: "autoattack"}}, "dps")
	if withHS.PerSec <= noHS.PerSec {
		t.Fatalf("OnSwing Heroic Strike should dump excess rage on MH swings for higher DPS: noHS=%.1f withHS=%.1f", noHS.PerSec, withHS.PerSec)
	}

	// Tanking from front adds incoming damage rage -> more HS dumps / higher DPS.
	frontFight := fight
	frontFight.FromFront = true
	front := Play(st, frontFight, []Action{{Kind: "cooldown", Spell: bt}, {Kind: "filler", Spell: hs}, {Kind: "autoattack"}}, "dps")
	if front.PerSec <= 0 {
		t.Fatalf("expected positive Warrior front DPS, got %.1f", front.PerSec)
	}
}

func TestDiscreteHunterAutoShotClipping(t *testing.T) {
	st := &State{
		Level: 60, ClassFile: "HUNTER", Spec: "marksmanship",
		RangedAttackPower: 1000, RangedCrit: 20, MeleeHit: 6, ManaMax: 5000, MP5: 100, HealthMax: 3500,
		Ranged: Weapon{Min: 110, Max: 180, Speed: 2.4, DPS: 60.4},
	}
	// A 3.0s casted shot with 0 damage should CLIP Auto-Shot and lower DPS compared to pure Auto-Shot!
	dummyCast := &Spell{
		ID: 99999, BaseID: 99999, Name: "Slow Cast", School: Physical, IsPhysical: true, IsRanged: true,
		CastMs: 3000, GCDMs: 1500, CooldownMs: 6000, Cost: Cost{Mana: 100}, Direct: &Effect{BP: 1},
	}
	pureAS := Play(st, Fight{Seconds: 60, TargetDelta: 3}, []Action{{Kind: "autoshot"}}, "dps")
	clipped := Play(st, Fight{Seconds: 60, TargetDelta: 3}, []Action{{Kind: "cooldown", Spell: dummyCast}, {Kind: "autoshot"}}, "dps")
	if clipped.PerSec >= pureAS.PerSec {
		t.Fatalf("3.0s casted shot should clip 2.4s Auto-Shot timer: pureAS=%.1f clipped=%.1f", pureAS.PerSec, clipped.PerSec)
	}
}

func TestWorldBuffsMovementAndWarlockDemons(t *testing.T) {
	st := &State{
		Level: 60, ClassFile: "WARLOCK", Spec: "affliction",
		Intellect: 250, Spirit: 150, HealthMax: 3500, ManaMax: 15000, MP5: 300,
		SP:   [NumSchools]float64{Shadow: 400, Fire: 400},
		Crit: [NumSchools]float64{Shadow: 12, Fire: 12},
		Hit:  8,
	}
	corr := &Spell{
		ID: 172, BaseID: 172, Name: "Corruption", School: Shadow, GCDMs: 1500, DurationMs: 18000,
		Cost: Cost{Mana: 290}, Periodic: &Effect{BP: 137, PeriodMs: 3000, Coeff: 0.167},
	}
	sb := &Spell{
		ID: 686, BaseID: 686, Name: "Shadow Bolt", School: Shadow, CastMs: 2500, GCDMs: 1500,
		Cost: Cost{Mana: 370}, Direct: &Effect{BP: 480, Coeff: 0.857},
	}
	acts := []Action{{Kind: "dot", Spell: corr}, {Kind: "filler", Spell: sb}}

	// World buffs boost DPS meaningfully.
	base := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3}, acts, "dps")
	wb := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, WorldBuffs: true}, acts, "dps")
	if wb.DPS <= base.DPS*1.05 {
		t.Fatalf("WorldBuffs should notably boost DPS: base=%.1f wb=%.1f", base.DPS, wb.DPS)
	}

	// Movement downtime lowers casted-filler DPS in both Evaluate and Play.
	movEval := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, MovementPct: 25}, acts, "dps")
	if movEval.DPS >= base.DPS {
		t.Fatalf("MovementPct should lower casted DPS in Evaluate: base=%.1f mov=%.1f", base.DPS, movEval.DPS)
	}
	pBase := Play(st, Fight{Seconds: 90, TargetDelta: 3}, acts, "dps")
	pMov := Play(st, Fight{Seconds: 90, TargetDelta: 3, MovementPct: 25}, acts, "dps")
	if pMov.PerSec >= pBase.PerSec {
		t.Fatalf("MovementPct should lower casted DPS in Play: base=%.1f mov=%.1f", pBase.PerSec, pMov.PerSec)
	}

	// Warlock demon selection: Imp, Succubus, Felhunter, and Demonic Sacrifice (+15%) all beat PetNone.
	for _, kind := range []string{"imp", "succubus", "felhunter", "sacrifice"} {
		m := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, PetKind: kind}, acts, "dps")
		if m.DPS <= base.DPS {
			t.Fatalf("Warlock pet=%q should increase DPS over none: base=%.1f got=%.1f", kind, base.DPS, m.DPS)
		}
	}
}

func TestCooldownSyncHoldsFinalChargeForExecute(t *testing.T) {
	pr := newProcRuntime(Mods{
		OnUse: []OnUseEffect{{Name: "Death Wish", CooldownSec: 120, DurationSec: 20, DamagePct: 20}},
	})
	// 180s fight with 20% execute (execute starts at 144s).
	// Opener fires at t=0 (ready again at 120s). At t=120s, 120+120 >= 180 (last charge),
	// so it should hold until execute starts at 144s!
	pr.activateReadyFor(0, 180, 0.20)
	if pr.useEnd[0] != 20 {
		t.Fatalf("expected opener activation at t=0, end=20; got %.1f", pr.useEnd[0])
	}
	pr.activateReadyFor(120, 180, 0.20)
	if pr.useEnd[0] > 20 {
		t.Fatalf("expected final charge at t=120 to hold until execute (t=144), but activated early (end=%.1f)", pr.useEnd[0])
	}
	pr.activateReadyFor(144, 180, 0.20)
	if pr.useEnd[0] != 164 {
		t.Fatalf("expected held final charge to fire at execute t=144 (end=164), got %.1f", pr.useEnd[0])
	}
}

func TestCustomBuffsAddPhasesAndMCHistogram(t *testing.T) {
	st := &State{
		Level: 60, ClassFile: "MAGE", Spec: "frost",
		Intellect: 280, Spirit: 150, HealthMax: 3200, ManaMax: 14000, MP5: 250,
		SP:   [NumSchools]float64{Frost: 400},
		Crit: [NumSchools]float64{Frost: 15},
		Hit:  6,
	}
	fb := &Spell{
		ID: 116, BaseID: 116, Name: "Frostbolt", School: Frost, CastMs: 2500, GCDMs: 1500,
		Cost: Cost{Mana: 260}, Direct: &Effect{BP: 460, Coeff: 0.814, Variance: 0.10},
	}
	bliz := &Spell{
		ID: 10, BaseID: 10, Name: "Blizzard", School: Frost, Channeled: true, Area: true,
		GCDMs: 1500, DurationMs: 8000, Cost: Cost{Mana: 1160},
		Periodic: &Effect{BP: 149, PeriodMs: 1000, Coeff: 0.125},
	}
	acts := []Action{{Kind: "filler", Spell: fb}}
	aoeActs := []Action{{Kind: "filler", Spell: bliz}}

	base := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3}, acts, "dps")
	withPI := Evaluate(st, Fight{Seconds: 90, TargetDelta: 3, CustomBuffs: "bloodlust,pi,coe"}, acts, "dps")
	if withPI.DPS <= base.DPS*1.12 {
		t.Fatalf("CustomBuffs (bloodlust+pi+coe) should significantly increase DPS: base=%.1f custom=%.1f", base.DPS, withPI.DPS)
	}

	// Dynamic add phases boost AoE spell DPS in both Evaluate and Play.
	aoeBoss := Evaluate(st, Fight{Seconds: 60, TargetDelta: 3}, aoeActs, "dps")
	aoeAdds := Evaluate(st, Fight{Seconds: 60, TargetDelta: 3, AddCount: 3, AddUptimePct: 30}, aoeActs, "dps")
	if aoeAdds.DPS <= aoeBoss.DPS*1.5 {
		t.Fatalf("3 adds for 30%% uptime should boost Blizzard DPS: boss=%.1f adds=%.1f", aoeBoss.DPS, aoeAdds.DPS)
	}
	pbBoss := Play(st, Fight{Seconds: 60, TargetDelta: 3}, aoeActs, "dps")
	pbAdds := Play(st, Fight{Seconds: 60, TargetDelta: 3, AddCount: 3, AddUptimePct: 30}, aoeActs, "dps")
	if pbAdds.PerSec <= pbBoss.PerSec*1.5 {
		t.Fatalf("Play add phase should boost Blizzard DPS: boss=%.1f adds=%.1f", pbBoss.PerSec, pbAdds.PerSec)
	}

	// Monte-Carlo produces 12 histogram buckets summing to iterations.
	mc := RunMC(st, Fight{Seconds: 60, TargetDelta: 3}, acts, "dps", 200, 42)
	if len(mc.Buckets) != 12 {
		t.Fatalf("expected 12 MC histogram buckets, got %d", len(mc.Buckets))
	}
	sum := 0
	for _, b := range mc.Buckets {
		sum += b.Count
	}
	if sum != 200 {
		t.Fatalf("MC histogram bucket counts should sum to 200, got %d", sum)
	}
}
