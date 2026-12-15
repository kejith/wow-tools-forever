package engine

import "testing"

// An ability that asks for a kind of weapon looks at the slot it uses: a
// shot at the ranged weapon, everything else at the main hand.
func TestUsableWithWeaponKinds(t *testing.T) {
	const sword, dagger, bow, thrown = 7 + 1, 15 + 1, 2 + 1, 16 + 1
	backstab := &Spell{ID: 53, WeaponMask: 1 << 15}
	shot := &Spell{ID: 19434, WeaponMask: 1<<2 | 1<<3 | 1<<18}
	st := &State{}
	st.MainHand.Kind, st.Ranged.Kind = sword, bow
	if backstab.UsableWith(st) {
		t.Error("Backstab with a sword")
	}
	if !shot.UsableWith(st) {
		t.Error("a shot with a bow, whatever the main hand holds")
	}
	st.Ranged.Kind = thrown
	if shot.UsableWith(st) {
		t.Error("a shot with a thrown weapon")
	}
	st.MainHand.Kind = dagger
	if !backstab.UsableWith(st) {
		t.Error("Backstab with a dagger")
	}
	st.MainHand.Kind = 0 // a weapon of unknown kind fits
	if !backstab.UsableWith(st) || !(&Spell{}).UsableWith(st) {
		t.Error("an unknown weapon, or no requirement, must fit")
	}

	st.MainHand.Kind = sword
	plain := &Spell{ID: 1752}
	got := usableActions(st, []Action{{Kind: "filler", Spell: backstab}, {Kind: "filler", Spell: plain}, {Kind: "autoattack"}})
	if len(got) != 2 || got[0].Spell != plain || got[1].Kind != "autoattack" {
		t.Errorf("usableActions = %+v", got)
	}
}

// A cast holds the next Auto Shot back for the part of it that overlaps
// the shot's timer.
func TestAutoShotDelay(t *testing.T) {
	almost(t, "longer than the timer", autoShotDelay(3, 2.7), 3-2.7/2, 1e-12)
	almost(t, "shorter than the timer", autoShotDelay(2, 4), 2*2/(2*4.0), 1e-12)
	almost(t, "instant", autoShotDelay(0, 2.7), 0, 0)
}

// A stacking debuff that names its trigger grows only from that spell.
func TestStackProcTrigger(t *testing.T) {
	bySchool := StackProc{SchoolMask: 1 << Fire}
	scorchOnly := StackProc{SchoolMask: 1 << Fire, TriggerBases: map[int]bool{2948: true}}
	fireball, scorch := &Spell{BaseID: 133, School: Fire}, &Spell{BaseID: 2948, School: Fire}
	if !bySchool.triggeredBy(fireball, Fire) || bySchool.triggeredBy(fireball, Frost) {
		t.Error("a stack proc without a trigger list goes by school")
	}
	if scorchOnly.triggeredBy(fireball, Fire) || !scorchOnly.triggeredBy(scorch, Fire) || scorchOnly.triggeredBy(nil, Fire) {
		t.Error("a stack proc with a trigger list goes by spell")
	}
}

// A spell's own stacking buff at full stacks: more cost, spell power from
// the intellect.
func TestSelfStack(t *testing.T) {
	st := testState()
	st.Intellect = 200
	tgt := NewTarget(st.Level, 0)
	plain := bolt()
	stacked := bolt()
	stacked.SelfStack = &SelfStack{CostPct: 400, SPFromIntPct: 48}
	a, b := Shape(plain, st, tgt), Shape(stacked, st, tgt)
	almost(t, "cost", b.ManaCost, 5*a.ManaCost, 1e-9)

	more := *st
	more.SP[Shadow] += 200 * 0.48
	almost(t, "spell power", b.DirectAvg, Shape(plain, &more, tgt).DirectAvg, 1e-9)
}

// What the target takes more from a school counts like spell power on a
// spell (Judgement of the Crusader on a Holy spell).
func TestDamageTakenOnSpells(t *testing.T) {
	st := testState()
	tgt := NewTarget(st.Level, 0)
	with := *st
	with.DamageTaken[Shadow] = 50
	more := *st
	more.SP[Shadow] += 50
	almost(t, "direct", Shape(bolt(), &with, tgt).DirectAvg, Shape(bolt(), &more, tgt).DirectAvg, 1e-9)
	almost(t, "tick", Shape(corruption(), &with, tgt).TickValue, Shape(corruption(), &more, tgt).TickValue, 1e-9)
}

// Talents lower rage and energy costs through the cost modifier: energy as
// it stands, rage in tenths.
func TestCostModsOnRageAndEnergy(t *testing.T) {
	st := testState()
	tgt := NewTarget(st.Level, 0)
	mask := [4]uint32{1}
	st.Mods.SpellMods = []SpellMod{{Op: OpCost, Value: -5, Mask: mask}}
	strike := &Spell{ID: 1752, BaseID: 1752, IsPhysical: true, ClassMask: mask, Cost: Cost{Energy: 45}, Direct: &Effect{BP: 10}}
	almost(t, "energy", Shape(strike, st, tgt).EnergyCost, 40, 1e-9)

	st.Mods.SpellMods = []SpellMod{{Op: OpCost, Value: -30, Mask: mask}}
	heroic := &Spell{ID: 78, BaseID: 78, IsPhysical: true, ClassMask: mask, Cost: Cost{Rage: 15}, Direct: &Effect{BP: 10}}
	almost(t, "rage", Shape(heroic, st, tgt).RageCost, 12, 1e-9)

	st.Mods.SpellMods = []SpellMod{{Op: OpCost, Value: -999, Mask: mask}}
	almost(t, "never below zero", Shape(strike, st, tgt).EnergyCost, 0, 0)
}

// The spell modifiers of a timed ability count for its share of the fight.
func TestOnUseSpellModsByUptime(t *testing.T) {
	st := testState()
	mask := [4]uint32{1}
	st.Mods.OnUse = []OnUseEffect{{Name: "Lightning Mastery", CooldownSec: 120, DurationSec: 15,
		SpellMods: []SpellMod{{Op: OpCastTime, Value: -500, Mask: mask}}}}
	fight := Fight{Seconds: 120}
	got := withOnUseSpellMods(st, fight)
	if got == st || len(got.Mods.SpellMods) != 1 {
		t.Fatalf("mods = %+v", got.Mods.SpellMods)
	}
	up := OnUseUptime(120, 15, 120, 0)
	if up <= 0 || up >= 1 {
		t.Fatalf("uptime = %g", up)
	}
	almost(t, "value", got.Mods.SpellMods[0].Value, -500*up, 1e-9)
	if len(st.Mods.SpellMods) != 0 || len(st.Mods.OnUse[0].SpellMods) != 1 {
		t.Error("the state passed in was changed")
	}
	if len(got.Mods.OnUse) != 1 || got.Mods.OnUse[0].SpellMods != nil {
		t.Error("the modifiers must be spent on the copy")
	}
	if plain := testState(); withOnUseSpellMods(plain, fight) != plain {
		t.Error("a state without such effects is returned as it is")
	}
}

// Two phases of a fight share their rows by time.
func TestBlendRows(t *testing.T) {
	normal := []Row{{SpellID: 1, Label: "Strike", Kind: "cooldown", Value: 100, SharePct: 25}, {Label: "Auto Attack", Kind: "autoattack", Value: 50}}
	exec := []Row{{SpellID: 2, Label: "Execute", Kind: "filler", Value: 300, SharePct: 100}, {Label: "Auto Attack", Kind: "autoattack", Value: 50}}
	got := blendRows(normal, 0.8, exec, 0.2)
	if len(got) != 3 {
		t.Fatalf("rows = %+v", got)
	}
	almost(t, "strike", got[0].Value, 80, 1e-9)
	almost(t, "strike share", got[0].SharePct, 20, 1e-9)
	almost(t, "auto attack", got[1].Value, 50, 1e-9)
	almost(t, "execute", got[2].Value, 60, 1e-9)
	if got[2].Kind != "execute" {
		t.Errorf("the execute ability's row is %q", got[2].Kind)
	}
}

// In the execute phase the execute ability replaces the filler; with a
// short resource it may be the only ability cast.
func TestExecutePhase(t *testing.T) {
	st := mcState()
	finisher := &Spell{ID: 5308, BaseID: 5308, Name: "Execute", School: Shadow, Cost: Cost{Mana: 10}, Direct: &Effect{BP: 500}}
	actions := []Action{{Kind: "filler", Spell: bolt()}, {Kind: "execute", Spell: finisher}}
	without := Evaluate(st, Fight{Seconds: 60, TargetDelta: 2}, actions, "dps")
	with := Evaluate(st, Fight{Seconds: 60, TargetDelta: 2, ExecuteShare: 0.2}, actions, "dps")
	if with.DPS <= without.DPS {
		t.Fatalf("execute phase: %g, without: %g", with.DPS, without.DPS)
	}
	sum, found := 0.0, false
	for _, r := range with.Breakdown {
		sum += r.Value
		if r.Kind == "execute" && r.SpellID == 5308 {
			found = true
			almost(t, "execute share", r.SharePct, 20, 1e-6)
		}
	}
	if !found {
		t.Errorf("no execute row: %+v", with.Breakdown)
	}
	almost(t, "rows add up", sum, with.DPS, 1e-6)
}

// Maelstrom Weapon: main-hand hits make charges, a full set is one free
// Lightning Bolt.
func TestMaelstromRow(t *testing.T) {
	st := testState()
	st.Level = 60
	st.AttackPower = 500
	st.MainHand = Weapon{Min: 100, Max: 200, Speed: 3.0, DPS: 50, NormSpeed: 3.3}
	tgt := NewTarget(60, 0)
	lb := &Spell{ID: 403, BaseID: 403, Name: "Lightning Bolt", School: Nature, CastMs: 3000, Direct: &Effect{BP: 400}}
	if _, ok := maelstromRow(st, tgt, 0); ok {
		t.Error("no talent, no row")
	}
	st.Mods.Maelstrom = &MaelstromWeapon{PPM: 10, PctPerStack: 3, Stacks: 5, Spell: lb}
	row, ok := maelstromRow(st, tgt, 0)
	if !ok || row.SpellID != 403 || row.Value <= 0 {
		t.Fatalf("row = %+v, %v", row, ok)
	}
	// Twice the rate, twice the bolts; weapon strikes add hits.
	st.Mods.Maelstrom = &MaelstromWeapon{PPM: 5, PctPerStack: 3, Stacks: 5, Spell: lb}
	half, _ := maelstromRow(st, tgt, 0)
	almost(t, "rate", half.Value*2, row.Value, 1e-9)
	more, _ := maelstromRow(st, tgt, 0.1)
	if more.Value <= half.Value {
		t.Error("weapon strikes must add charges")
	}
	st.Mods.Maelstrom = &MaelstromWeapon{PPM: 5, PctPerStack: 3, Stacks: 5}
	if _, ok := maelstromRow(st, tgt, 0); ok {
		t.Error("without a Lightning Bolt there is no row")
	}
}
