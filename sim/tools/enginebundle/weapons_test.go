package enginebundle

import (
	"math"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

// item is an item record as the snapshot and the item export have it.
func item(loc string, dps float64, tip string, subclass int) *sv.Table {
	rec := sv.NewTable()
	rec.Set("equipLoc", loc)
	rec.Set("subclassID", float64(subclass))
	stats := sv.NewTable()
	if dps > 0 {
		stats.Set("ITEM_MOD_DAMAGE_PER_SECOND_SHORT", dps)
	}
	rec.Set("stats", stats)
	lines := sv.NewTable()
	if tip != "" {
		lines.Set(int64(1), tip)
	}
	rec.Set("tooltip", lines)
	return rec
}

func TestWeaponOf(t *testing.T) {
	// The German client writes the speed with a comma.
	w := WeaponOf(item("INVTYPE_2HWEAPON", 61.8, "165 - 255 Schaden | Tempo 3,40", 5))
	if w.Min != 165 || w.Max != 255 || w.Speed != 3.4 || w.NormSpeed != 3.3 || w.DPS != 61.8 {
		t.Errorf("two-hander = %+v", w)
	}
	if w := WeaponOf(item("INVTYPE_WEAPON", 40, "60 - 100 Damage | Speed 2.00", 15)); w.NormSpeed != 1.7 {
		t.Errorf("a dagger normalizes at 1.7, got %+v", w)
	}
	if w := WeaponOf(item("INVTYPE_WEAPONMAINHAND", 40, "60 - 100 Damage | Speed 2.00", 4)); w.NormSpeed != 2.4 {
		t.Errorf("a one-handed mace normalizes at 2.4, got %+v", w)
	}
	// Without the speed in the tooltip it follows from the range and the damage per second.
	if w := WeaponOf(item("INVTYPE_2HWEAPON", 50, "150 - 250 Damage", 1)); math.Abs(w.Speed-4.0) > 1e-9 {
		t.Errorf("speed from range and dps = %v, want 4.0", w.Speed)
	}
	// With neither, the usual speed of the weapon's kind.
	if w := WeaponOf(item("INVTYPE_2HWEAPON", 50, "", 1)); w.Speed != 3.3 || w.Avg() <= 0 {
		t.Errorf("two-hander without a tooltip = %+v", w)
	}
	if w := WeaponOf(item("INVTYPE_WEAPON", 50, "", 0)); w.Speed != 2.4 {
		t.Errorf("one-hander without a tooltip = %+v", w)
	}
	// A shield is no weapon.
	if w := WeaponOf(item("INVTYPE_SHIELD", 0, "", 6)); w.Speed != 0 || w.DPS != 0 {
		t.Errorf("shield = %+v", w)
	}
	if w := WeaponOf(nil); w.Speed != 0 {
		t.Errorf("nil = %+v", w)
	}
}

func TestWeaponSwapFor(t *testing.T) {
	oneHand := item("INVTYPE_WEAPON", 54.8, "114 - 171 Damage | Speed 2.60", 0)
	other := item("INVTYPE_WEAPON", 58.3, "84 - 126 Damage | Speed 1.80", 4)
	shield := item("INVTYPE_SHIELD", 0, "", 6)
	twoHand := item("INVTYPE_2HWEAPON", 61.8, "165 - 255 Damage | Speed 3.40", 1)
	held := item("INVTYPE_HOLDABLE", 0, "", 0)
	ring := item("INVTYPE_FINGER", 0, "", 0)

	// A swap that touches no weapon slot names no weapons.
	if ws := WeaponSwapFor(oneHand, shield, []int64{11}, []*sv.Table{ring}); ws != nil {
		t.Fatalf("a ring swap = %+v", ws)
	}
	// A new main hand: only that hand.
	ws := WeaponSwapFor(oneHand, shield, []int64{16}, []*sv.Table{other})
	if ws == nil || ws.MainHand == nil || ws.OffHand != nil || ws.MainHand.Speed != 1.8 {
		t.Fatalf("main hand swap = %+v", ws)
	}
	// The same one-hander instead of the shield: an off-hand weapon, the main hand as it was.
	ws = WeaponSwapFor(oneHand, shield, []int64{17}, []*sv.Table{other})
	if ws == nil || ws.MainHand != nil || ws.OffHand == nil || ws.OffHand.Speed != 1.8 {
		t.Fatalf("shield to off-hand weapon = %+v", ws)
	}
	// A two-hander instead of both: the off hand is empty afterwards.
	ws = WeaponSwapFor(oneHand, other, []int64{16, 17}, []*sv.Table{twoHand})
	if ws == nil || ws.MainHand == nil || ws.MainHand.Speed != 3.4 || ws.OffHand == nil || ws.OffHand.Speed != 0 {
		t.Fatalf("two weapons to a two-hander = %+v", ws)
	}
	// A pair for both hands, in the order main hand, off hand.
	ws = WeaponSwapFor(twoHand, nil, []int64{16, 17}, []*sv.Table{oneHand, other})
	if ws == nil || ws.MainHand.Speed != 2.6 || ws.OffHand == nil || ws.OffHand.Speed != 1.8 {
		t.Fatalf("two-hander to a pair = %+v", ws)
	}
	// An off-hand item with a two-hander equipped means giving the two-hander up: the fists.
	ws = WeaponSwapFor(twoHand, nil, []int64{16}, []*sv.Table{held})
	if ws == nil || ws.MainHand == nil || *ws.MainHand != Unarmed {
		t.Fatalf("held item for a two-hander = %+v", ws)
	}
	// Taking the weapon off (what an item is worth): the fists, not nothing.
	ws = WeaponSwapFor(oneHand, shield, []int64{16}, nil)
	if ws == nil || ws.MainHand == nil || *ws.MainHand != Unarmed || ws.OffHand != nil {
		t.Fatalf("main hand removed = %+v", ws)
	}
	// Taking the shield off changes no weapon.
	if ws := WeaponSwapFor(oneHand, shield, []int64{17}, nil); ws == nil || ws.OffHand == nil || ws.OffHand.Speed != 0 || ws.MainHand != nil {
		t.Fatalf("shield removed = %+v", ws)
	}
}

func TestBaseManaEstimate(t *testing.T) {
	st := sv.NewTable()
	st.Set("powerMax", 3200.0)
	st.Set("powerType", "MANA")
	st.Set("manaPerIntellect", 15.0)
	// 140 intellect: 20 + 120 * 15 = 1820 of the pool.
	if got := baseMana(st, 140); got != 1380 {
		t.Errorf("base mana = %v, want 1380", got)
	}
	st.Set("powerType", "ENERGY")
	if got := baseMana(st, 140); got != 0 {
		t.Errorf("a druid in cat form has no mana pool to read: %v", got)
	}
}
