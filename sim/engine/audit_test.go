package engine

import "testing"

// Healer and tank formula audit (docs/combat-engine.md). Expected values are
// worked out by hand from the documented Classic rules.

// Armor: DR = armor / (armor + 400 + 85 * attacker level), at most 75%.
// Against a level 63 boss 400 + 85*63 = 5755, so 5000 armor is
// 5000/10755 = 46.49% and 3 * 5755 = 17265 armor is the 75% cap.
func TestArmorReductionFormula(t *testing.T) {
	almost(t, "5000 armor vs 63", ArmorDR(5000, 63), 5000.0/10755, 1e-12)
	almost(t, "5000 armor vs 60", ArmorDR(5000, 60), 5000.0/(5000+400+85*60), 1e-12)
	almost(t, "cap needs 17265 vs 63", ArmorDR(17265, 63), 0.75, 1e-12)
	almost(t, "above the cap", ArmorDR(40000, 63), 0.75, 1e-12)
	almost(t, "no armor", ArmorDR(0, 63), 0, 0)
	if ArmorDR(6000, 63) >= ArmorDR(6000, 60) {
		t.Errorf("a higher level attacker must be mitigated less")
	}
}

// Expected swing of a level 63 boss (raw swing 2400, a swing every 2 s) on a
// tank with 300 defense (skill gap 315 - 300 = 15), 6000 armor and 6000 health,
// no dodge, parry or block:
//
//	armor DR      6000 / (6000 + 400 + 85*63) = 6000/11755 = 51.04%
//	table         miss 5 - 15*0.04 = 4.4, crit 5 + 15*0.04 = 5.6, crush 2*15 - 15 = 15
//	one roll      4.4 miss | 5.6 crit | 15 crush | 75 hit
//	swing         h * (75 + 5.6*2.0 + 15*1.5) / 100 = h * 1.087, h = 2400 * (1 - DR)
//	EHP           health * raw swing / expected swing = 6000 / (1.087 * (1 - DR)) = 11274.6
func TestTankEHPHandComputed(t *testing.T) {
	st := &State{Level: 60, ClassFile: "WARRIOR", Spec: "protection", HealthMax: 6000, Armor: 6000, Defense: 300}
	m := EvaluateTank(st, Fight{Seconds: 180, TargetDelta: 3}, 100)
	almost(t, "armor mitigation", m.ArmorMitigationPct, 100*6000.0/11755, 1e-9)
	want := 6000 / (1.087 * (5755.0 / 11755))
	almost(t, "EHP", m.EHP, want, 1e-6)
	almost(t, "incoming per second", m.IncomingDTPS, 1.087*2400*(5755.0/11755)/2, 1e-6)
	almost(t, "armor-only pool", m.ArmorEHP, 6000/(5755.0/11755), 1e-6)
}

// Block comes after miss, dodge and parry and before crit and crush, and its
// value comes off after armor. A tank with 300 defense, no armor and Block 100
// against a level 63 boss: the boss's weapon skill is 15 above the level's
// maximum, which takes 0.6 off the sheet's block (99.4), and the single roll is
//
//	4.4 miss | 95.6 block (the 99.4 does not fit in what the miss leaves) | 0 crit | 0 crush
//
// A hit of 2400 blocked for 300 does 2100:
//
//	swing 95.6 * 2100 / 100 = 2007.6, EHP = 6000 * 2400 / 2007.6 = 7172.7
func TestBlockCountsAfterTheAvoidanceRolls(t *testing.T) {
	st := &State{Level: 60, ClassFile: "WARRIOR", Spec: "protection", HealthMax: 6000, Defense: 300, Block: 100, BlockValue: 300}
	m := EvaluateTank(st, Fight{Seconds: 180, TargetDelta: 3}, 100)
	almost(t, "EHP by hand", m.EHP, 6000.0*2400/2007.6, 1e-6)
	if m.CrushChancePct != 0 {
		t.Errorf("a full table squeezes the crush out: %.2f", m.CrushChancePct)
	}
}

// Holy Shield (spell 20925) is +30% block while its charges last; the model
// takes 85% of it: 10 - 0.6 (the boss's skill) + 30 * 0.85 = 34.9.
func TestHolyShieldRaisesBlock(t *testing.T) {
	st := &State{Level: 60, ClassFile: "PALADIN", Spec: "protection", HealthMax: 6000, Block: 10, Defense: 300}
	st.Mods.TalentRanks = map[int]int{holyShieldTalent: 1}
	m := EvaluateTank(st, Fight{Seconds: 180, TargetDelta: 3}, 100)
	// the sheet's 10% loses the boss's 0.6% skill penalty
	almost(t, "block with Holy Shield", m.BlockPct, 10-0.6+30*holyShieldUptime, 1e-9)
	st.Mods.TalentRanks = nil
	m = EvaluateTank(st, Fight{Seconds: 180, TargetDelta: 3}, 100)
	almost(t, "block without the talent", m.BlockPct, 10-0.6, 1e-9)
}

// Rage conversion (level-dependent c): c = 0.0091107836 L^2 + 3.225598133 L + 4.2652911,
// 230.6 at level 60; a hit deals 7.5 * damage / c rage.
func TestRageConversionFormula(t *testing.T) {
	almost(t, "c at 60", rageConversion(60), 0.0091107836*3600+3.225598133*60+4.2652911, 1e-9)
	almost(t, "c at 60 (rounded)", rageConversion(60), 230.6, 0.01)
	almost(t, "rage budget", rageBudgetPS(60, 100), 2.0+100*7.5/rageConversion(60), 1e-9)
}

// Chain Heal: every jump heals half as much as the one before (1 + 0.5 + 0.25
// = 1.75 of the first heal over three targets), and so does a tool that asks
// for fewer: 2 jumps give 1.5.
func TestChainHealFalloff(t *testing.T) {
	st := &State{Level: 60, ClassFile: "SHAMAN", ManaMax: 6000, RegenBasePS: 10}
	chain := &Spell{ID: 1, BaseID: 1, Name: "Chain", School: Nature, IsHeal: true, CastMs: 2500, Cost: Cost{Mana: 100}, Direct: &Effect{BP: 1000}}
	perCast := func(targets int, falloff float64) float64 {
		opts := healOptionsOf(st, []HealSource{{Action: Action{Kind: "heal", Spell: chain}, OverhealPct: -1, AreaTargets: targets, ChainFalloff: falloff}})
		if len(opts) != 1 {
			t.Fatalf("%d options", len(opts))
		}
		return opts[0].perCast
	}
	almost(t, "three jumps", perCast(3, 0.5), 1750, 1e-9)
	almost(t, "two jumps", perCast(2, 0.5), 1500, 1e-9)
	almost(t, "an area heal with no falloff (Prayer of Healing, 5 members)", perCast(5, 0), 5000, 1e-9)
}

// A heal crits for 150% (spell crit bonus 0.5); a HoT tick never crits; the
// expected direct heal is avg * (1 + crit * 0.5).
func TestHealCritIsOnePointFive(t *testing.T) {
	st := &State{Level: 60, ClassFile: "PRIEST", ManaMax: 6000, Healing: 0}
	st.Crit[Holy] = 20
	direct := &Spell{ID: 1, BaseID: 1, Name: "Direct", School: Holy, IsHeal: true, CastMs: 2000, Direct: &Effect{BP: 1000}}
	sh := Shape(direct, st, Target{})
	almost(t, "crit bonus", sh.CritBonus, 0.5, 1e-12)
	almost(t, "expected direct heal", sh.SampleDirect(nil), 1000*(1+0.2*0.5), 1e-9)
	hot := &Spell{ID: 2, BaseID: 2, Name: "Hot", School: Holy, IsHeal: true, DurationMs: 15000, Periodic: &Effect{BP: 20, PeriodMs: 3000}}
	sh = Shape(hot, st, Target{})
	almost(t, "a HoT does not crit", sh.Ticks*sh.TickValue, 100, 1e-9)
}
