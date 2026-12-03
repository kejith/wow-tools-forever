package run

import (
	"math"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/classes/shaman"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// The Enhancement shaman against the game's own tables (skipped without the
// DB2 cache): the weapon imbues, the shocks' shared cooldown, Lava Lash, what
// a spell costs, and a weapon swap as the engine gets it from the upgrades.

func enhancementStats() Stats {
	return Stats{
		Strength: 220, Agility: 140, Intellect: 140, Spirit: 110, AttackPower: 700, MeleeCrit: 18, MeleeHit: 6,
		SpellDamage: map[string]float64{"nature": 80, "fire": 80, "frost": 80},
		SpellCrit:   map[string]float64{"nature": 10, "fire": 10, "frost": 10},
		HealthMax:   3800, ManaMax: 3200, BaseMana: 1240, ManaPerInt: 15, HPPerSta: 10,
		MainHand: engine.Weapon{Min: 165, Max: 255, Speed: 3.4, NormSpeed: 3.3, DPS: 61.8},
	}
}

func enhancementInput(cache, build string, stats Stats, book []int) Input {
	return Input{
		CacheDir: cache, Build: build, Locale: "enUS",
		Character: Character{ClassFile: "SHAMAN", Level: 60, SpecOverride: "enhancement", Stats: stats,
			Talents: map[string]int{"17364": 1}, Spellbook: book},
		Fight:  engine.Fight{Seconds: 60, TargetDelta: 2},
		Metric: "dps",
	}
}

func breakdownRow(m *engine.Metrics, kind string, base int) *engine.Row {
	for i, r := range m.Breakdown {
		if r.Kind == kind && (base == 0 || r.BaseID == base || r.SpellID == base) {
			return &m.Breakdown[i]
		}
	}
	return nil
}

func TestEnhancementImbuesAndShocks(t *testing.T) {
	cache, build := realCacheBuild(t)
	stats := enhancementStats()
	stats.ManaMax = 20000 // mana is not the limit: every spell is cast as often as it can be
	out := Run(enhancementInput(cache, build, stats, nil))
	if out.Error != "" {
		t.Fatal(out.Error)
	}
	b := out.Baseline
	white := breakdownRow(b, "autoattack", 0)
	wf := breakdownRow(b, "imbue", 16362)
	if white == nil || wf == nil {
		t.Fatalf("no white swings or no Windfury Weapon row: %+v", b.Breakdown)
	}
	// Rank 4 at level 60: 20%% per hit for two swings with 333 more attack
	// power is somewhere around half of the white damage of a two-hander.
	if share := wf.Value / white.Value; share < 0.35 || share > 0.8 {
		t.Errorf("Windfury is %.0f%% of the white damage, expected roughly half", share*100)
	}
	// One shock per 6 s between Flame Shock and Earth Shock.
	fs, es := breakdownRow(b, "dot", shaman.FlameShock), breakdownRow(b, "cooldown", shaman.EarthShock)
	if fs == nil || es == nil {
		t.Fatalf("both shocks should be cast with mana to spare: %+v", b.Breakdown)
	}
	if casts := (fs.SharePct + es.SharePct) / 100 / 1.5; math.Abs(casts-1.0/6) > 1e-6 {
		t.Errorf("shocks per second = %.4f, want one per 6 s", casts)
	}
	// Stormstrike costs 8%% of the base mana.
	strike := breakdownRow(b, "cooldown", shaman.Stormstrike)
	if strike == nil {
		t.Fatal("no Stormstrike row")
	}
	without := enhancementInput(cache, build, stats, nil)
	without.Character.Talents = nil
	plain := Run(without)
	if breakdownRow(plain.Baseline, "cooldown", shaman.Stormstrike) != nil {
		t.Error("Stormstrike is a talent: not known without the point")
	}
	if got, want := b.ManaSpentPS-plain.Baseline.ManaSpentPS, 0.08*1240/8; math.Abs(got-want) > 0.01 {
		t.Errorf("Stormstrike costs %.2f mana per second, want %.2f", got, want)
	}
	// Coverage says the imbue is counted.
	found := false
	for _, e := range out.Coverage.Spells {
		if e.Name == "Windfury Weapon" {
			found = e.Status == "used"
		}
	}
	if !found {
		t.Error("coverage should list Windfury Weapon as used")
	}
}

func TestEnhancementSnapshotImbue(t *testing.T) {
	cache, build := realCacheBuild(t)
	in := enhancementInput(cache, build, enhancementStats(), nil)
	// Rockbiter on the weapon at the snapshot: its attack power is in the
	// sheet, no imbue is added on top.
	in.Character.WeaponEnchants = WeaponEnchants{MainHand: 1664}
	out := Run(in)
	if out.Error != "" {
		t.Fatal(out.Error)
	}
	if breakdownRow(out.Baseline, "imbue", 0) != nil {
		t.Errorf("Rockbiter is no modeled imbue: %+v", out.Baseline.Breakdown)
	}
	// Flametongue rank 6 on it: that is what counts.
	in.Character.WeaponEnchants = WeaponEnchants{MainHand: 1666}
	out = Run(in)
	if r := breakdownRow(out.Baseline, "imbue", 16342); r == nil || r.Value <= 0 || r.Label == "" {
		t.Errorf("Flametongue on the snapshot's weapon: %+v", out.Baseline.Breakdown)
	}
}

func TestEnhancementWeaponSwap(t *testing.T) {
	cache, build := realCacheBuild(t)
	oneHand := engine.Weapon{Min: 114, Max: 171, Speed: 2.6, NormSpeed: 2.4, DPS: 54.8}
	offHand := engine.Weapon{Min: 84, Max: 126, Speed: 1.8, NormSpeed: 2.4, DPS: 58.3}
	twoHand := enhancementStats().MainHand
	book := []int{17364, 408507, 29228, 10414, 10438, 16362, 16342}

	value := func(mh, oh engine.Weapon) float64 {
		stats := enhancementStats()
		stats.MainHand, stats.OffHand = mh, oh
		out := Run(enhancementInput(cache, build, stats, book))
		if out.Error != "" {
			t.Fatal(out.Error)
		}
		return out.Baseline.Value
	}
	// From a one-hander and a shield: the swaps the upgrades send.
	stats := enhancementStats()
	stats.MainHand = oneHand
	in := enhancementInput(cache, build, stats, book)
	none := engine.Weapon{}
	in.Evaluations = []Evaluation{
		{Key: "offhand", Weapons: &WeaponSwap{OffHand: &offHand}},
		{Key: "twohand", Weapons: &WeaponSwap{MainHand: &twoHand, OffHand: &none}},
		{Key: "same", Weapons: &WeaponSwap{MainHand: &oneHand}},
	}
	out := Run(in)
	if out.Error != "" {
		t.Fatal(out.Error)
	}
	base := out.Baseline.Value
	for key, want := range map[string]float64{
		"offhand": value(oneHand, offHand) - base,
		"twohand": value(twoHand, none) - base,
		"same":    0,
	} {
		if got := out.Results[key].Gain; math.Abs(got-want) > 1e-6 {
			t.Errorf("%s: the swap rates %+.3f, the character with those weapons %+.3f", key, got, want)
		}
	}
	if out.Results["offhand"].Gain <= 0 {
		t.Errorf("a second weapon instead of a shield should add damage: %+.2f", out.Results["offhand"].Gain)
	}

	// With a weapon in the off hand Lava Lash is in the rotation, without one it is not.
	stats.OffHand = offHand
	dual := Run(enhancementInput(cache, build, stats, book))
	lash := breakdownRow(dual.Baseline, "cooldown", shaman.LavaLash)
	if lash == nil || lash.Value <= 0 {
		t.Fatalf("no Lava Lash with two weapons: %+v", dual.Baseline.Breakdown)
	}
	if breakdownRow(dual.Baseline, "imbue", 16342) == nil {
		t.Errorf("Flametongue is taken as the off-hand imbue: %+v", dual.Baseline.Breakdown)
	}
	if row := breakdownRow(out.Baseline, "cooldown", shaman.LavaLash); row != nil && row.Value > 0 {
		t.Errorf("Lava Lash without an off-hand weapon deals %.1f", row.Value)
	}
}
