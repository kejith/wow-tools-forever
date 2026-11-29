package engine

import "testing"

func TestForeverMeleeTableAndExpertise(t *testing.T) {
	boss := NewTarget(60, 3)
	// Behind boss, 0 expertise: Forever miss 9.0%, dodge 6.5%, parry 0%.
	tbl := MeleeTableForever(boss, 300, 25, 0, false)
	almost(t, "boss miss", tbl.Miss, 9.0, 1e-9)
	almost(t, "boss dodge", tbl.Dodge, 6.5, 1e-9)
	almost(t, "behind parry", tbl.Parry, 0, 1e-9)
	almost(t, "boss glancing", tbl.Glancing, 40.0, 1e-9)

	// 6.5% expertise caps dodge completely.
	capped := MeleeTableForever(boss, 300, 25, 6.5, false)
	almost(t, "dodge capped", capped.Dodge, 0, 1e-9)

	// Front of boss: leftover expertise above dodge reduces parry.
	bossFront := boss
	bossFront.FromFront = true
	front0 := MeleeTableForever(bossFront, 300, 25, 0, false)
	almost(t, "front parry 0 exp", front0.Parry, 14.0, 1e-9)
	almost(t, "front block", front0.Block, 5.0, 1e-9)
	front10 := MeleeTableForever(bossFront, 300, 25, 10.0, false)
	almost(t, "front dodge 10 exp", front10.Dodge, 0, 1e-9)
	almost(t, "front parry 10 exp", front10.Parry, 10.5, 1e-9) // 14 - (10 - 6.5)

	// Dual-wield adds +19% miss.
	dw := MeleeTableForever(boss, 300, 25, 0, true)
	almost(t, "dw miss", dw.Miss, 28.0, 1e-9)
}

func TestTargetArmorFromJSONAndDebuffs(t *testing.T) {
	// sim/data/targets.json defines level 60 = 3100, level 63 = 3731.
	almost(t, "level 60 armor", DefaultTargetArmor(60), 3100, 1e-9)
	almost(t, "level 63 armor", DefaultTargetArmor(63), 3731, 1e-9)

	boss := NewTarget(60, 3)
	raw := ArmorMultiplierTarget(60, boss, 0)
	// With Sunder (2250) + Faerie Fire (505) + CoR (640) = 3395 reduction -> 336 armor left.
	debuffed := boss
	debuffed.ArmorReduction = 3395
	withDebuffs := ArmorMultiplierTarget(60, debuffed, 0)
	if withDebuffs <= raw {
		t.Fatalf("armor debuffs must raise physical multiplier: raw=%g debuffed=%g", raw, withDebuffs)
	}
	// Armor penetration reduces remaining armor down to 0 (multiplier 1.0).
	fullPen := ArmorMultiplierTarget(60, debuffed, 400)
	almost(t, "zero armor mult", fullPen, 1.0, 1e-9)
}

func TestExpectedSpellResistAndBinary(t *testing.T) {
	// Forever PaperDollFrameStats.lua: 0.75 * res / (level * 5).
	// At level 60 with 100 res -> 0.75 * 100 / 300 = 0.25.
	almost(t, "100 res at 60", ExpectedSpellResist(60, 100, 0), 0.25, 1e-9)
	almost(t, "100 res with 40 spellPen", ExpectedSpellResist(60, 100, 40), 0.15, 1e-9)
	almost(t, "over-capped spellPen", ExpectedSpellResist(60, 100, 150), 0, 1e-9)

	st := mcState()
	st.Level = 60
	tgt := NewTarget(60, 3)
	tgt.Resistance[Shadow] = 100
	nonBin := bolt()
	bin := bolt()
	bin.Binary = true

	shPlain := Shape(nonBin, st, NewTarget(60, 3))
	shRes := Shape(nonBin, st, tgt)
	almost(t, "non-binary partial resist reduces avg by 25%", shRes.DirectAvg, shPlain.DirectAvg*0.75, 1e-6)
	almost(t, "non-binary hit unchanged", shRes.HitChance, shPlain.HitChance, 1e-9)

	shBin := Shape(bin, st, tgt)
	almost(t, "binary avg unchanged", shBin.DirectAvg, shPlain.DirectAvg, 1e-6)
	almost(t, "binary hit reduced by 25%", shBin.HitChance, shPlain.HitChance*0.75, 1e-9)
}
