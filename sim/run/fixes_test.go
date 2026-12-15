package run

import (
	"math"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/classes/hunter"
	"github.com/kejith/wow-tools-forever/sim/classes/warrior"
	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/talents"
)

func decodeReal(t *testing.T, class string, ranks map[int]int) (*catalog.Catalog, engine.Mods, map[int]talents.Info) {
	t.Helper()
	cache, build := realCacheBuild(t)
	cat, err := catalog.Build(cache, build, "enUS", class)
	if err != nil {
		t.Fatal(err)
	}
	mods, infos, err := talents.Decode(cat, ranks)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int]talents.Info{}
	for _, info := range infos {
		byID[info.SpellID] = info
	}
	return cat, mods, byID
}

// A talent that is an ability with a cooldown or a short duration does not
// change the character all the time: its auras are not decoded as passive.
func TestTimedTalentsAreNotPermanent(t *testing.T) {
	for _, tc := range []struct {
		class string
		spell int
		name  string
	}{
		{"WARRIOR", 12328, "Death Wish"},
		{"HUNTER", 19574, "Bestial Wrath"},
		{"MAGE", 12043, "Presence of Mind"},
		{"MAGE", 12042, "Arcane Power"},
		{"ROGUE", 13750, "Adrenaline Rush"},
	} {
		_, mods, infos := decodeReal(t, tc.class, map[int]int{tc.spell: 1})
		info := infos[tc.spell]
		if info.Status != talents.StatusUnmodeled || info.Reason != "active" {
			t.Errorf("%s: status %q, reason %q", tc.name, info.Status, info.Reason)
		}
		if len(mods.SpellMods) != 0 || len(info.Mods) != 0 {
			t.Errorf("%s: permanent spell mods %+v", tc.name, mods.SpellMods)
		}
		for sc, pct := range mods.SchoolDamagePct {
			if pct != 0 {
				t.Errorf("%s: permanent +%g%% damage of school %d", tc.name, pct, sc)
			}
		}
	}
	// A buff of minutes without a cooldown is kept up.
	if _, _, infos := decodeReal(t, "HUNTER", map[int]int{1299346: 1}); infos[1299346].Reason == "active" {
		t.Error("Trueshot Aura counts as an ability used for a while")
	}
}

// The rules added for the class audits decode the client's numbers.
func TestAuditRules(t *testing.T) {
	_, rogue, _ := decodeReal(t, "ROGUE", map[int]int{14186: 3, 14156: 3, 14179: 5})
	almost := func(name string, got, want, eps float64) {
		t.Helper()
		if math.Abs(got-want) > eps {
			t.Errorf("%s = %g, want %g", name, got, want)
		}
	}
	almost("Seal Fate", rogue.ComboCritPointPct, 100, 0.5)
	almost("Ruthlessness", rogue.FinisherPointPct, 60, 1e-9)
	almost("Relentless Strikes", rogue.FinisherEnergy, 25, 1e-9)

	_, shaman, infos := decodeReal(t, "SHAMAN", map[int]int{408438: 3, 408498: 5})
	if shaman.Maelstrom == nil {
		t.Fatal("Maelstrom Weapon not decoded")
	}
	almost("Maelstrom Weapon rate", shaman.Maelstrom.PPM, 10, 1e-9)
	almost("Maelstrom Weapon damage per charge", shaman.Maelstrom.PctPerStack, 15, 1e-9)
	if shaman.Maelstrom.Stacks != 5 {
		t.Errorf("Maelstrom Weapon charges = %d", shaman.Maelstrom.Stacks)
	}
	overload := 0.0
	for _, m := range infos[408438].Mods {
		if m.Op == engine.OpDamage && m.Pct {
			overload += m.Value
		}
	}
	almost("Lightning Overload", overload, 15, 1e-9) // 30% for half the damage

	_, mage, _ := decodeReal(t, "MAGE", map[int]int{11095: 3})
	if len(mage.StackProcs) != 1 || !mage.StackProcs[0].TriggerBases[2948] || len(mage.StackProcs[0].TriggerBases) != 1 {
		t.Errorf("Improved Scorch: %+v", mage.StackProcs)
	}

	_, druid, _ := decodeReal(t, "DRUID", map[int]int{24858: 1})
	almost("Moonkin Form, Arcane", druid.SchoolDamagePct[engine.Arcane], 10, 1e-9)
	almost("Moonkin Form, Nature", druid.SchoolDamagePct[engine.Nature], 10, 1e-9)

	// The growth per tick is the build's own number: 10/20% up to build
	// 71037, 18/35% from 71346 on.
	priestCat, priest, _ := decodeReal(t, "PRIEST", map[int]int{1225139: 2})
	growth, exact := priestCat.TalentValue(1225139, 0, 2, 0)
	if !exact || (growth != 20 && growth != 35) {
		t.Errorf("Improved Mind Flay growth at rank 2 = %g (exact %v), want 20 or 35", growth, exact)
	}
	r := 1 + growth/100
	almost("Improved Mind Flay", priest.BaseDamagePct[15407], ((1+r+r*r)/3-1)*100, 1e-9)
}

// The class modules take the client's numbers, not Classic's.
func TestClassModulesFollowTheClient(t *testing.T) {
	cache, build := realCacheBuild(t)
	war, err := catalog.Build(cache, build, "enUS", "WARRIOR")
	if err != nil {
		t.Fatal(err)
	}
	warrior.Prepare(war)
	known := war.AssumedSpellbook(60, map[int]int{12294: 1})
	c := warrior.Choices(war, known, 60, 1)
	slam, execute := false, false
	for _, a := range c.Optional {
		if a.Spell.BaseID == warrior.Slam && a.Kind == "cooldown" {
			slam = true
		}
		// Rend ticks for its base points: no share of the attack power.
		if a.Kind == "dot" && a.Spell.APCoeff != 0 {
			t.Errorf("%s: attack power share %g", a.Spell.Name, a.Spell.APCoeff)
		}
	}
	for _, sp := range c.Fillers {
		if sp.BaseID == warrior.Slam {
			t.Error("Slam is a filler")
		}
	}
	for _, a := range c.Tail {
		if a.Kind == "execute" && a.Spell.Direct != nil && a.Spell.Direct.BP == 600 && a.Spell.APCoeff == 0 {
			execute = true
		}
	}
	if !slam || !execute {
		t.Errorf("Slam on cooldown: %v, Execute with its base points: %v", slam, execute)
	}

	hun, err := catalog.Build(cache, build, "enUS", "HUNTER")
	if err != nil {
		t.Fatal(err)
	}
	hunter.Prepare(hun)
	book := hun.AssumedSpellbook(60, nil)
	aimed, multi, arcane := hun.BestRank(hunter.AimedShot, book, 60), hun.BestRank(hunter.MultiShot, book, 60), hun.BestRank(hunter.ArcaneShot, book, 60)
	if aimed == nil || multi == nil || arcane == nil {
		t.Fatalf("shots: %v %v %v", aimed, multi, arcane)
	}
	if aimed.CooldownGroup == 0 || aimed.CooldownGroup != multi.CooldownGroup {
		t.Errorf("Aimed Shot and Multi-Shot share a cooldown: %d, %d", aimed.CooldownGroup, multi.CooldownGroup)
	}
	if arcane.APCoeff != 0 {
		t.Errorf("Arcane Shot: attack power share %g", arcane.APCoeff)
	}
	if rap, mark := hunter.HuntersMark(hun, book, 60); mark == nil || rap <= 0 {
		t.Errorf("Hunter's Mark: %g, %v", rap, mark)
	}
	if hun.Spells[hunter.AutoShot] == nil {
		t.Error("the catalog has no Auto Shot")
	}
}
