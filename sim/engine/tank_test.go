package engine

import (
	"math"
	"testing"
)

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

}

func TestHolyShieldNeedsTheTalent(t *testing.T) {
	fight := Fight{Seconds: 180, TargetDelta: 3}
	pal := &State{
		Level: 60, ClassFile: "PALADIN", Spec: "protection",
		HealthMax: 6500, Armor: 8500, Defense: 440, Dodge: 12, Parry: 10, Block: 30, BlockValue: 180,
	}
	without := EvaluateTank(pal, fight, 180)
	// The sheet's 30% minus 0.6% for the +3 boss's weapon skill.
	if math.Abs(without.BlockPct-29.4) > 1e-9 {
		t.Fatalf("no Holy Shield talent: block %.2f, want the sheet's 29.4", without.BlockPct)
	}
	pal.Mods.TalentRanks = map[int]int{holyShieldTalent: 1}
	with := EvaluateTank(pal, fight, 180)
	if want := 29.4 + holyShieldBlockPct*holyShieldUptime; math.Abs(with.BlockPct-want) > 1e-9 {
		t.Fatalf("Holy Shield talent: block %.2f, want %.2f", with.BlockPct, want)
	}
	pal.Block = 0 // no shield: nothing to raise
	if m := EvaluateTank(pal, fight, 180); m.BlockPct != 0 {
		t.Fatalf("no shield: block %.2f, want 0", m.BlockPct)
	}
}

func TestDefenseDeltaStartsFromTheLevelsSkill(t *testing.T) {
	st := &State{Level: 60, ClassFile: "WARRIOR", Dodge: 5, Parry: 5, Block: 10}
	got := st.ApplyDelta(map[string]float64{"defense": 10})
	if got.Defense != 310 {
		t.Fatalf("unknown defense + 10 = %.0f, want 5*level + 10 = 310", got.Defense)
	}
	if math.Abs(got.Dodge-5.4) > 1e-9 || math.Abs(got.Parry-5.4) > 1e-9 || math.Abs(got.Block-10.4) > 1e-9 {
		t.Fatalf("10 defense should add 0.4%% dodge, parry and block: dodge %.2f parry %.2f block %.2f", got.Dodge, got.Parry, got.Block)
	}
	st.Defense = 350
	if got := st.ApplyDelta(map[string]float64{"defense": 10}); got.Defense != 360 {
		t.Fatalf("known defense 350 + 10 = %.0f, want 360", got.Defense)
	}
	// Below the level's maximum nothing is gained for dodge, parry and block.
	st.Defense = 280
	if got := st.ApplyDelta(map[string]float64{"defense": 10}); got.Dodge != 5 || got.Defense != 290 {
		t.Fatalf("defense 280 + 10: defense %.0f dodge %.2f, want 290 and 5", got.Defense, got.Dodge)
	}
}

func TestEHPCountsAvoidanceAndDefense(t *testing.T) {
	fight := Fight{Seconds: 180, TargetDelta: 3}
	naked := &State{Level: 60, ClassFile: "WARRIOR", Spec: "protection", HealthMax: 6000, Armor: 6000}
	base := EvaluateTank(naked, fight, 100)
	if base.EHP >= base.ArmorEHP {
		t.Fatalf("crits and crushes cost more than a miss saves: ehp %.0f, armor-only %.0f", base.EHP, base.ArmorEHP)
	}
	dodger := *naked
	dodger.Dodge = 10
	if m := EvaluateTank(&dodger, fight, 100); m.EHP <= base.EHP {
		t.Fatalf("dodge must raise EHP: %.0f -> %.0f", base.EHP, m.EHP)
	}
	parrier := *naked
	parrier.Parry = 10
	if m := EvaluateTank(&parrier, fight, 100); m.EHP <= base.EHP {
		t.Fatalf("parry must raise EHP: %.0f -> %.0f", base.EHP, m.EHP)
	}
	blocker := *naked
	blocker.Block, blocker.BlockValue = 20, 150
	if m := EvaluateTank(&blocker, fight, 100); m.EHP <= base.EHP {
		t.Fatalf("block must raise EHP: %.0f -> %.0f", base.EHP, m.EHP)
	}
	// Defense gear on a snapshot without a defense value.
	geared := naked.ApplyDelta(map[string]float64{"defense": 20})
	if m := EvaluateTank(geared, fight, 100); m.EHP <= base.EHP {
		t.Fatalf("defense gear must raise EHP: %.0f -> %.0f", base.EHP, m.EHP)
	}
	// Armor-only EHP is unchanged by avoidance.
	if m := EvaluateTank(&dodger, fight, 100); m.ArmorEHP != base.ArmorEHP {
		t.Fatalf("armor-only EHP moved with dodge: %.0f vs %.0f", m.ArmorEHP, base.ArmorEHP)
	}
	// A table that leaves nothing to hit is capped, not infinite.
	wall := *naked
	wall.Dodge, wall.Parry, wall.Block = 60, 40, 50
	if m := EvaluateTank(&wall, fight, 100); math.IsInf(m.EHP, 0) || m.EHP > wall.HealthMax*maxEHPFactor+1e-6 {
		t.Fatalf("EHP of an unhittable tank = %v", m.EHP)
	}
}

// The client's PaperDollFrameStats.lua: miss 5 - 0.04*diff, crit 5 + 0.04*diff,
// crush 2*diff - 15 from a diff of 15, defense counted up to the level's maximum.
func TestTankTableMatchesTheClient(t *testing.T) {
	boss := Fight{Seconds: 180, TargetDelta: 3}
	st := &State{Level: 60, ClassFile: "WARRIOR", Spec: "protection", HealthMax: 6000, Armor: 6000, Defense: 300}
	m := EvaluateTank(st, boss, 100)
	if math.Abs(m.AvoidancePct-4.4) > 1e-9 || math.Abs(m.CritablePct-5.6) > 1e-9 || math.Abs(m.CrushChancePct-15) > 1e-9 {
		t.Fatalf("defense 300 vs +3: miss+dodge+parry %.2f crit %.2f crush %.2f, want 4.4, 5.6, 15", m.AvoidancePct, m.CritablePct, m.CrushChancePct)
	}
	// Defense above the level's maximum raises miss and lowers crit, not crush.
	st.Defense = 440
	m = EvaluateTank(st, boss, 100)
	if math.Abs(m.AvoidancePct-10) > 1e-9 || m.CritablePct != 0 || math.Abs(m.CrushChancePct-15) > 1e-9 {
		t.Fatalf("defense 440 vs +3: miss %.2f crit %.2f crush %.2f, want 10, 0, 15", m.AvoidancePct, m.CritablePct, m.CrushChancePct)
	}
	// Below the maximum, each point is 2% more crush.
	st.Defense = 290
	if m = EvaluateTank(st, boss, 100); math.Abs(m.CrushChancePct-35) > 1e-9 {
		t.Fatalf("defense 290 vs +3: crush %.2f, want 2*25-15 = 35", m.CrushChancePct)
	}
	// Bosses less than 3 levels above never crush.
	st.Defense = 300
	if m = EvaluateTank(st, Fight{Seconds: 180, TargetDelta: 2}, 100); m.CrushChancePct != 0 {
		t.Fatalf("+2 boss: crush %.2f, want 0", m.CrushChancePct)
	}
	// Only the single roll squeezes it out: avoidance and block that fill the table.
	st.Dodge, st.Parry, st.Block = 25, 20, 60
	if m = EvaluateTank(st, boss, 100); m.CrushChancePct != 0 {
		t.Fatalf("a full table leaves crush %.2f, want 0", m.CrushChancePct)
	}
}

func TestTankThreatFromTheClientMultipliers(t *testing.T) {
	fight := Fight{Seconds: 180, TargetDelta: 3}
	war := &State{Level: 60, ClassFile: "WARRIOR", Spec: "protection", HealthMax: 6000, Armor: 6000, Block: 10}
	// Defensive Stance +80%, a Sunder Armor every 3 s without a breakdown.
	m := EvaluateTank(war, fight, 100)
	if want := (100 + 206.0/3) * 1.8; math.Abs(m.TPS-want) > 1e-6 {
		t.Fatalf("warrior TPS %.2f, want %.2f", m.TPS, want)
	}
	// Defiance (3/3 = 20%) multiplies the stance, with a shield.
	war.Mods.ThreatPct = 20
	withDefiance := EvaluateTank(war, fight, 100)
	if math.Abs(withDefiance.TPS-m.TPS*1.2) > 1e-6 {
		t.Fatalf("Defiance: TPS %.2f, want %.2f", withDefiance.TPS, m.TPS*1.2)
	}
	war.Block = 0 // no shield: Defiance does nothing
	if got := EvaluateTank(war, fight, 100); math.Abs(got.TPS-m.TPS) > 1e-6 {
		t.Fatalf("Defiance without a shield: TPS %.2f, want %.2f", got.TPS, m.TPS)
	}
	// Bear Form +115%; Feral Instinct is no threat talent in Forever.
	bear := &State{Level: 60, ClassFile: "DRUID", Spec: "feral", HealthMax: 6000, Armor: 6000}
	if got := EvaluateTank(bear, fight, 100); math.Abs(got.TPS-215) > 1e-6 {
		t.Fatalf("bear TPS %.2f, want 215", got.TPS)
	}
	// Righteous Fury: +80% on everything, Holy attacks +90% more.
	pal := &State{Level: 60, ClassFile: "PALADIN", Spec: "protection", HealthMax: 6000, Armor: 6000}
	breakdown := Metrics{DPS: 100, Breakdown: []Row{
		{Label: "Consecration", BaseID: 26573, Value: 40},
		{Label: "Auto attack", Value: 60},
	}}
	got := EvaluateTankWithBreakdown(pal, fight, breakdown)
	if want := (100 + 40*0.9) * 1.8; math.Abs(got.TPS-want) > 1e-6 {
		t.Fatalf("paladin TPS %.2f, want %.2f (Holy share +90%% on top of +80%%)", got.TPS, want)
	}
}

func TestOverhealDefaultsAndOverride(t *testing.T) {
	st := &State{Level: 60, ClassFile: "PRIEST", Healing: 0, ManaMax: 6000, Spirit: 100, RegenBasePS: 10, RegenSpiritFactor: 0.25}
	flash := &Spell{ID: 1, BaseID: 1, Name: "Direct", School: Holy, IsHeal: true, CastMs: 2000, Cost: Cost{Mana: 10}, Direct: &Effect{BP: 100}}
	renew := &Spell{ID: 2, BaseID: 2, Name: "Hot", School: Holy, IsHeal: true, DurationMs: 15000, Cost: Cost{Mana: 10},
		Periodic: &Effect{BP: 20, PeriodMs: 3000}}
	perCast := func(sp *Spell, kind string, oh float64) float64 {
		opts := healOptionsOf(st, []HealSource{{Action: Action{Kind: kind, Spell: sp}, OverhealPct: oh}})
		if len(opts) != 1 {
			t.Fatalf("%s: %d options", sp.Name, len(opts))
		}
		return opts[0].perCast
	}
	if got := perCast(flash, "heal", 0); math.Abs(got-100*(1-DefaultOverhealDirect)) > 1e-9 {
		t.Fatalf("direct heal default: %.2f", got)
	}
	if got := perCast(flash, "heal", -1); got != 100 {
		t.Fatalf("explicit none: %.2f, want 100", got)
	}
	if got := perCast(flash, "heal", 0.3); math.Abs(got-70) > 1e-9 {
		t.Fatalf("OverhealPct on a single-target heal must count: %.2f, want 70", got)
	}
	if got := perCast(renew, "hot", 0); math.Abs(got-100*(1-DefaultOverhealHoT)) > 1e-9 { // 5 ticks of 20
		t.Fatalf("HoT default: %.2f, want %.2f", got, 100*(1-DefaultOverhealHoT))
	}
	if got := perCast(renew, "hot", 0.5); math.Abs(got-50) > 1e-9 {
		t.Fatalf("HoT override: %.2f, want 50", got)
	}
	shield := shieldSpell()
	if got := perCast(shield, "cooldown", 0); got != perCast(shield, "cooldown", -1) {
		t.Fatalf("a shield has no default overheal: %.2f vs %.2f", got, perCast(shield, "cooldown", -1))
	}
}
