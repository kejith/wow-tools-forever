package run

import (
	"math"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/db2"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// Healer formula audit (see docs/combat-engine.md, "Healer and tank formula
// audit"). The expected values come from the documented Classic rules, not
// from the engine:
//
//	direct heal coefficient = min(cast time, 3.5 s) / 3.5       (Flash Heal 1.5/3.5 = 0.4286)
//	over-time coefficient   = duration / 15 s, capped at 1       (Renew 15/15 = 1.0, Rejuvenation 12/15 = 0.8)
//	rank outgrown           = bonus * (1 - 0.05 * (level - maxLevel - 12)), clamped to 0..1
//	mana regeneration       = 6.25 + 0.125 * spirit + mp5/5      (Forever's character sheet)
//
// Forever bakes the cast-time coefficient into the spell effects, and the
// spell levels (max level = learned at + 5) drive the outgrown rule.

type auditClass struct {
	classFile, spec string
	talents         map[string]int
}

var auditClasses = []auditClass{
	{"PRIEST", "holy", nil},
	{"SHAMAN", "restoration", map[string]int{"16190": 1}},
	{"DRUID", "restoration", nil},
	{"PALADIN", "holy", nil},
}

// auditHealTable runs a level-60 character with synthetic stats: 1000
// healing, no crit, no talents beyond the given ones.
func auditHealTable(t *testing.T, c auditClass, mod func(*Stats)) Output {
	t.Helper()
	cache, build := realCacheBuild(t)
	stats := Stats{Healing: 1000, Spirit: 200, MP5: 10, HealthMax: 3200, ManaMax: 6000}
	if mod != nil {
		mod(&stats)
	}
	out := Run(Input{
		CacheDir: cache, Build: build, Locale: "enUS",
		Character: Character{ClassFile: c.classFile, Level: 60, SpecOverride: c.spec, Talents: c.talents, Stats: stats},
		Fight:     engine.Fight{Seconds: 90, TargetDelta: 2}, Metric: "hps", HealTable: true, Situations: true,
	})
	if out.Error != "" {
		t.Fatal(out.Error)
	}
	return out
}

func healRows(out Output, name string) []HealRow {
	var rows []HealRow
	for _, r := range out.HealTable.Rows {
		if r.Name == name {
			rows = append(rows, r)
		}
	}
	return rows
}

// Every direct heal of the four healer classes gets min(cast, 3.5)/3.5 of the
// healing bonus at its top rank (1000 healing -> 1000 * coefficient).
func TestDirectHealCoefficientIsCastTimeOver3Point5(t *testing.T) {
	cases := []struct {
		class auditClass
		spell string
		want  float64 // documented: cast time / 3.5
	}{
		{auditClasses[0], "Flash Heal", 1.5 / 3.5},
		{auditClasses[0], "Greater Heal", 3.0 / 3.5},
		{auditClasses[1], "Healing Wave", 3.0 / 3.5},
		{auditClasses[1], "Lesser Healing Wave", 1.5 / 3.5},
		{auditClasses[1], "Chain Heal", 2.5 / 3.5},
		{auditClasses[2], "Healing Touch", 1.0}, // 3.5 / 3.5
		{auditClasses[3], "Holy Light", 2.5 / 3.5},
		{auditClasses[3], "Flash of Light", 1.5 / 3.5},
	}
	outs := map[string]Output{}
	for _, tc := range cases {
		out, ok := outs[tc.class.classFile]
		if !ok {
			out = auditHealTable(t, tc.class, nil)
			outs[tc.class.classFile] = out
		}
		rows := healRows(out, tc.spell)
		if len(rows) == 0 {
			t.Errorf("%s: no rows", tc.spell)
			continue
		}
		top := rows[len(rows)-1]
		if got := top.Bonus / 1000; math.Abs(got-tc.want) > 0.0015 {
			t.Errorf("%s rank %d: healing coefficient %.4f, want cast/3.5 = %.4f", tc.spell, top.Rank, got, tc.want)
		}
	}
}

// Over-time heals: Renew 15 s -> 1.0, Rejuvenation 12 s -> 0.8, Regrowth 0.2857
// direct + 21 s of ticks (0.5 in the Classic tooltip; Forever has 7 x 0.071).
func TestHoTCoefficientIsDurationOver15(t *testing.T) {
	check := func(c auditClass, spell string, want, tol float64) {
		t.Helper()
		out := auditHealTable(t, c, nil)
		rows := healRows(out, spell)
		if len(rows) == 0 {
			t.Fatalf("%s: no rows", spell)
		}
		top := rows[len(rows)-1]
		if got := top.Bonus / 1000; math.Abs(got-want) > tol {
			t.Errorf("%s rank %d: healing coefficient %.4f, want %.4f", spell, top.Rank, got, want)
		}
	}
	check(auditClasses[0], "Renew", 15.0/15, 0.001)
	check(auditClasses[2], "Rejuvenation", 12.0/15, 0.001)
	check(auditClasses[2], "Regrowth", 0.2857+0.5, 0.005) // data: 0.286 direct + 7 ticks * 0.071
}

// Power Word: Shield adds 10% of the healing bonus (the Classic coefficient
// 0.1), never crits, and is not outgrown.
func TestShieldAddsTenPercentOfHealing(t *testing.T) {
	out := auditHealTable(t, auditClasses[0], func(s *Stats) { s.SpellCrit = map[string]float64{"holy": 40} })
	rows := healRows(out, "Power Word: Shield")
	if len(rows) == 0 {
		t.Fatal("no shield rows")
	}
	for _, r := range rows {
		if math.Abs(r.Bonus-100) > 1e-3 || r.CritPct != 0 || r.BonusLossPct != 0 {
			t.Errorf("shield rank %d: bonus %.2f crit %.1f loss %.0f, want 100, 0, 0", r.Rank, r.Bonus, r.CritPct, r.BonusLossPct)
		}
	}
}

// A rank loses 5% of its bonus per level above 12 levels past its max level
// (learned at + 5): Flash Heal (learned at 20, 26, 32, 38, 44) at level 60 is
// 1 - 0.05 * (60 - (learned + 5) - 12): 100%, 85%, 55%, 25%, 0% lost.
func TestOutgrownRanksLoseBonus(t *testing.T) {
	out := auditHealTable(t, auditClasses[0], nil)
	rows := healRows(out, "Flash Heal")
	want := []float64{100, 85, 55, 25, 0, 0, 0}
	if len(rows) != len(want) {
		t.Fatalf("Flash Heal ranks: %d, want %d", len(rows), len(want))
	}
	for i, r := range rows {
		if r.BonusLossPct != want[i] {
			t.Errorf("Flash Heal rank %d: bonus lost %.0f%%, want %.0f%%", r.Rank, r.BonusLossPct, want[i])
		}
		kept := 1 - want[i]/100
		if got := r.Bonus / 1000; math.Abs(got-0.429*kept) > 0.0015 {
			t.Errorf("Flash Heal rank %d: coefficient %.4f, want 0.429 * %.2f", r.Rank, got, kept)
		}
	}
}

// Forever's character sheet: 6.25 + 0.125 * spirit out of combat, plus mp5/5
// that works all the time; without the five-second rule's talents (Meditation,
// Spiritual Guidance) only the mp5 works while casting. The same line holds for
// all four healer classes.
func TestManaRegenerationFormula(t *testing.T) {
	for _, c := range auditClasses {
		out := auditHealTable(t, c, nil)
		tab := out.HealTable
		if want := 6.25 + 0.125*200 + 10.0/5; math.Abs(tab.RegenIdlePS-want) > 1e-9 {
			t.Errorf("%s idle regeneration %.4f, want %.4f", c.classFile, tab.RegenIdlePS, want)
		}
		if want := 10.0 / 5; math.Abs(tab.RegenCastingPS-want) > 1e-9 {
			t.Errorf("%s regeneration while casting %.4f, want %.4f (mp5 only)", c.classFile, tab.RegenCastingPS, want)
		}
	}
}

// Forever's Mana Tide Totem is a fixed amount from its aura spell, not the
// 24% of the maximum mana of later versions: rank 4 gives its base points as
// mana every 3 s for the 12 s the totem stands (13 s in the data, "${$d-1}" in
// the text), four times whatever the mana pool. The base points are read from
// the tables: 290 up to client build 71346, 363 from 71619.
func TestManaTideIsAFixedAmount(t *testing.T) {
	const rank4Aura = 1325257
	cache, build := realCacheBuild(t)
	effects, err := db2.Load(cache, "SpellEffect", build, "")
	if err != nil {
		t.Fatal(err)
	}
	perTick := 0.0
	for i := range effects.Len() {
		if row := effects.Row(i); row.Int("SpellID") == rank4Aura {
			perTick = row.Float("EffectBasePointsF")
		}
	}
	if perTick <= 0 {
		t.Fatalf("build %s: no base points for the aura of Mana Tide Totem rank 4", build)
	}
	want := 4 * perTick
	for _, mana := range []float64{3000, 9000} {
		out := auditHealTable(t, auditClasses[1], func(s *Stats) { s.ManaMax = mana })
		found := false
		for _, sit := range out.Situations {
			for _, step := range sit.Steps {
				if step.Kind != "mana" || !strings.Contains(step.Name, "Mana Tide") {
					continue
				}
				found = true
				if math.Abs(step.ManaGain-want) > 1e-6 {
					t.Errorf("mana pool %.0f: Mana Tide gives %.1f, want 4 * %.0f = %.0f", mana, step.ManaGain, perTick, want)
				}
			}
		}
		if !found {
			t.Errorf("mana pool %.0f: no Mana Tide step in any situation", mana)
		}
	}
}
