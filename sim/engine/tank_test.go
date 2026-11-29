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
