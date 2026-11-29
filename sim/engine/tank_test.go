package engine

import "testing"

func TestTankEHPDefenseAndCrushImmunity(t *testing.T) {
	fight := Fight{Seconds: 180, TargetDelta: 3}
	base := &State{
		Level: 60, ClassFile: "WARRIOR", Spec: "protection",
		HealthMax: 6000, Armor: 7000, Defense: 350, Dodge: 12, Parry: 10, Block: 15, BlockValue: 180,
	}
	tanky := &State{
		Level: 60, ClassFile: "WARRIOR", Spec: "protection",
		HealthMax: 7500, Armor: 10000, Defense: 440, Dodge: 18, Parry: 14, Block: 65, BlockValue: 250,
	}

	mBase := EvaluateTank(base, fight, 250)
	mTanky := EvaluateTank(tanky, fight, 250)

	if mTanky.EHP <= mBase.EHP {
		t.Fatalf("more HP & armor should increase EHP: base=%.0f tanky=%.0f", mBase.EHP, mTanky.EHP)
	}
	if mTanky.IncomingDTPS >= mBase.IncomingDTPS {
		t.Fatalf("better mitigation should lower incoming DTPS: base=%.1f tanky=%.1f", mBase.IncomingDTPS, mTanky.IncomingDTPS)
	}
	if mBase.CritablePct <= 0 {
		t.Fatalf("350 defense vs +3 boss should still be critable, got %.2f", mBase.CritablePct)
	}
	if mTanky.CritablePct != 0 {
		t.Fatalf("440 defense vs +3 boss should be crit immune (0%%), got %.2f", mTanky.CritablePct)
	}
	if mTanky.CrushChancePct != 0 {
		t.Fatalf(">=102.4%% table coverage should push crushing blows off, got %.2f (table=%.2f)", mTanky.CrushChancePct, mTanky.TotalTablePct)
	}
	if mBase.TPS <= 250 {
		t.Fatalf("Defensive Stance TPS should exceed raw DPS: tps=%.1f", mBase.TPS)
	}
}

func TestGroupHealingMultiTargetSources(t *testing.T) {
	st := &State{
		Level: 60, ClassFile: "PRIEST", Healing: 600, ManaMax: 6000, MP5: 60, Spirit: 250,
		RegenBasePS: 13, RegenSpiritFactor: 0.25,
	}
	flashHeal := &Spell{
		ID: 2061, BaseID: 2061, Name: "Flash Heal", School: Holy, IsHeal: true,
		CastMs: 1500, GCDMs: 1500, Cost: Cost{Mana: 380},
		Direct: &Effect{BP: 850, Coeff: 0.43},
	}
	poh := &Spell{
		ID: 596, BaseID: 596, Name: "Prayer of Healing", School: Holy, IsHeal: true,
		CastMs: 3000, GCDMs: 1500, Cost: Cost{Mana: 1070},
		Direct: &Effect{BP: 1050, Coeff: 0.28},
	}
	singleSources := []HealSource{
		{Action: Action{Kind: "heal", Spell: flashHeal}},
	}
	groupSources := []HealSource{
		{Action: Action{Kind: "heal", Spell: flashHeal}},
		{Action: Action{Kind: "heal", Spell: poh}, AreaTargets: 5, OverhealPct: 0.15},
	}

	maxSingle := MaxHealing(st, singleSources)
	maxGroup := MaxHealing(st, groupSources)
	if maxGroup <= maxSingle*1.5 {
		t.Fatalf("5-target Prayer of Healing should significantly exceed single-target Flash Heal max HPS: single=%.1f group=%.1f", maxSingle, maxGroup)
	}

	plan := PlanDemand(st, Fight{Seconds: 180}, groupSources, maxGroup*0.65, nil)
	foundPoH := false
	for _, l := range plan.Lines {
		if l.Action.Spell != nil && l.Action.Spell.ID == 596 {
			foundPoH = true
		}
	}
	if !foundPoH {
		t.Fatalf("group demand plan should pick Prayer of Healing for high group healing demand")
	}
}

func TestTankBossProfilesHolyShieldAndAbilityTPS(t *testing.T) {
	st := &State{
		Level: 60, ClassFile: "WARRIOR", Spec: "protection",
		HealthMax: 7000, Armor: 9000, Defense: 420, Dodge: 14, Parry: 12, Block: 20, BlockValue: 220,
	}
	std := EvaluateTank(st, Fight{Seconds: 180, TargetDelta: 3, BossProfile: "standard"}, 200)
	heavy := EvaluateTank(st, Fight{Seconds: 180, TargetDelta: 3, BossProfile: "heavy"}, 200)
	magic := EvaluateTank(st, Fight{Seconds: 180, TargetDelta: 3, BossProfile: "magic"}, 200)

	if heavy.IncomingDTPS <= std.IncomingDTPS {
		t.Fatalf("heavy boss profile should deal higher DTPS than standard: std=%.1f heavy=%.1f", std.IncomingDTPS, heavy.IncomingDTPS)
	}
	if magic.EHP >= std.EHP {
		t.Fatalf("magic boss profile should reduce armor-weighted EHP vs physical-only: std=%.0f magic=%.0f", std.EHP, magic.EHP)
	}

	// Ability-weighted TPS with Shield Slam + Revenge + Sunder Armor in breakdown beats bare DPS.
	mWithAbilities := Metrics{
		DPS: 200,
		Breakdown: []Row{
			{Label: "Shield Slam", Value: 60, PerMin: 10},
			{Label: "Revenge", Value: 40, PerMin: 12},
			{Label: "Sunder Armor", Value: 1, PerMin: 18},
		},
	}
	tpsAbilities := EvaluateTankWithBreakdown(st, Fight{Seconds: 180, TargetDelta: 3}, mWithAbilities)
	if tpsAbilities.TPS <= 200*1.30+150 {
		t.Fatalf("ability-weighted TPS should include Shield Slam/Revenge/Sunder flat threat, got %.1f", tpsAbilities.TPS)
	}

	// Protection Paladin Holy Shield adds +25.5% effective block chance.
	pal := &State{
		Level: 60, ClassFile: "PALADIN", Spec: "protection",
		HealthMax: 6500, Armor: 8500, Defense: 440, Dodge: 12, Parry: 10, Block: 30, BlockValue: 180,
	}
	palM := EvaluateTank(pal, Fight{Seconds: 180, TargetDelta: 3}, 180)
	if palM.BlockPct < 50 {
		t.Fatalf("Protection Paladin should get Holy Shield active block boost, got BlockPct=%.1f", palM.BlockPct)
	}
}
