package engine

import (
	"math"
	"testing"
)

func TestApplyDeltaEnchantKeys(t *testing.T) {
	base := &State{
		ClassFile: "HUNTER",
		Level:     60,
		HealthMax: 3000,
		ManaMax:   2500,
		MainHand:  Weapon{Min: 100, Max: 150, Speed: 2.5, DPS: 50},
		OffHand:   Weapon{Min: 50, Max: 80, Speed: 1.6, DPS: 40.625},
		Ranged:    Weapon{Min: 80, Max: 140, Speed: 2.8, DPS: 39.285714},
	}

	got := base.ApplyDelta(map[string]float64{
		"weaponDmg":  5,
		"offhandDmg": 4,
		"rangedDmg":  7,
		"rangedHit":  3,
		"rangedCrit": 2,
		"health":     100,
		"mana":       150,
	})

	if got.MainHand.Min != 105 || got.MainHand.Max != 155 || math.Abs(got.MainHand.DPS-52) > 1e-9 {
		t.Fatalf("MainHand = %+v, want Min=105 Max=155 DPS=52", got.MainHand)
	}
	if got.OffHand.Min != 54 || got.OffHand.Max != 84 || math.Abs(got.OffHand.DPS-43.125) > 1e-9 {
		t.Fatalf("OffHand = %+v, want Min=54 Max=84 DPS=43.125", got.OffHand)
	}
	if got.Ranged.Min != 87 || got.Ranged.Max != 147 || math.Abs(got.Ranged.DPS-(39.285714+7.0/2.8)) > 1e-6 {
		t.Fatalf("Ranged = %+v", got.Ranged)
	}
	if got.MeleeHit != 3 || got.RangedCrit != 2 {
		t.Fatalf("ranged hit/crit = %.1f/%.1f, want 3/2", got.MeleeHit, got.RangedCrit)
	}
	if got.HealthMax != 3100 || got.ManaMax != 2650 {
		t.Fatalf("health/mana = %.0f/%.0f, want 3100/2650", got.HealthMax, got.ManaMax)
	}

	// Non-hunter classes must not gain melee hit from rangedHit.
	warr := &State{ClassFile: "WARRIOR", Level: 60}
	if w := warr.ApplyDelta(map[string]float64{"rangedHit": 3}); w.MeleeHit != 0 {
		t.Fatalf("warrior MeleeHit = %.1f, want 0", w.MeleeHit)
	}
}

func TestApplyDeltaIntConversions(t *testing.T) {
	base := &State{
		ClassFile: "SHAMAN",
		Spec:      "enhancement",
		Level:     20,
		Mods: Mods{
			IntellectPct: 10,
			APPerInt:     1.0,  // Mental Dexterity 3/3
			SPPerInt:     0.30, // Mental Quickness 2/2
			HealPerInt:   0.30,
		},
	}
	got := base.ApplyDelta(map[string]float64{"int": 10})
	if math.Abs(got.AttackPower-11.0) > 1e-9 {
		t.Fatalf("AttackPower = %.3f, want 11.0", got.AttackPower)
	}
	if math.Abs(got.SP[Nature]-3.3) > 1e-9 || math.Abs(got.Healing-3.3) > 1e-9 {
		t.Fatalf("SP[Nature]/Healing = %.3f/%.3f, want 3.3/3.3", got.SP[Nature], got.Healing)
	}
}

func TestDefaultCritPerAgiLevelScaling(t *testing.T) {
	// Level 60 (and level 0 fallback) keep exact Classic rates.
	if got := DefaultCritPerAgi("SHAMAN", 60); math.Abs(got-1.0/20.0) > 1e-9 {
		t.Fatalf("shaman lvl 60 crit/agi = %.6f, want %.6f", got, 1.0/20.0)
	}
	if got := DefaultCritPerAgi("SHAMAN", 0); math.Abs(got-1.0/20.0) > 1e-9 {
		t.Fatalf("shaman lvl 0 crit/agi = %.6f, want %.6f", got, 1.0/20.0)
	}
	if got := DefaultCritPerAgi("ROGUE", 60); math.Abs(got-1.0/29.0) > 1e-9 {
		t.Fatalf("rogue lvl 60 crit/agi = %.6f, want %.6f", got, 1.0/29.0)
	}
	if got := DefaultCritPerAgi("HUNTER", 60); math.Abs(got-1.0/53.0) > 1e-9 {
		t.Fatalf("hunter lvl 60 crit/agi = %.6f, want %.6f", got, 1.0/53.0)
	}
	// Low-level agility grants significantly more crit per point than level 60.
	lvl26 := DefaultCritPerAgi("SHAMAN", 26)
	want26 := 1.0 / (20.0 * (0.227 + 0.773*26.0/60.0))
	if math.Abs(lvl26-want26) > 1e-9 {
		t.Fatalf("shaman lvl 26 crit/agi = %.6f, want %.6f", lvl26, want26)
	}
	// ApplyDelta uses DefaultCritPerAgi when CritPerAgi is not exported.
	st := &State{ClassFile: "SHAMAN", Level: 26}
	got := st.ApplyDelta(map[string]float64{"agi": 10})
	if math.Abs(got.MeleeCrit-10*want26) > 1e-9 {
		t.Fatalf("ApplyDelta agi +10 MeleeCrit = %.6f, want %.6f", got.MeleeCrit, 10*want26)
	}
}

func TestCastRegenBonusPctAndRegenWithExtra(t *testing.T) {
	st := &State{
		Spirit:            80,
		RegenBasePS:       15,
		RegenSpiritFactor: 0.2, // full regen = 31 MP/s
		MP5:               10,  // 2 MP/s
		Mods: Mods{
			CastRegenProcs: []CastRegenProc{
				{TriggerBase: 17364, ChancePct: 50, CastingRegenPct: 50, DurationSec: 15},
			},
		},
	}
	// 1 cast every 8s -> 15/8 = 1.875 casts per 15s window -> uptime = 1 - 0.5^1.875.
	extra := st.CastRegenBonusPct(map[int]float64{17364: 1.0 / 8.0})
	wantUp := 1 - math.Pow(0.5, 15.0/8.0)
	wantExtra := wantUp * 50.0
	if math.Abs(extra-wantExtra) > 1e-9 {
		t.Fatalf("CastRegenBonusPct = %.6f, want %.6f", extra, wantExtra)
	}
	casting, idle := st.RegenWithExtra(Fight{Seconds: 60}, extra)
	wantCasting := 2.0 + 31.0*(wantExtra/100.0)
	if math.Abs(casting-wantCasting) > 1e-9 || math.Abs(idle-33.0) > 1e-9 {
		t.Fatalf("RegenWithExtra = (%.4f, %.4f), want (%.4f, 33.0)", casting, idle, wantCasting)
	}

	// At 100% chance and 15s duration over 8s cooldown, uptime saturates at 100% -> full +50%.
	st.Mods.CastRegenProcs[0].ChancePct = 100
	if extra100 := st.CastRegenBonusPct(map[int]float64{17364: 1.0 / 8.0}); math.Abs(extra100-50.0) > 1e-9 {
		t.Fatalf("100%% proc CastRegenBonusPct = %.6f, want 50.0", extra100)
	}
}
