package enginebundle

import (
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func TestDeltaAndItemStatKeys(t *testing.T) {
	if len(ItemStatKeys()) == 0 {
		t.Fatal("ItemStatKeys should not be empty")
	}
	adds := []map[string]float64{
		{"sp": 30, "int": 15, "crit": 1},
		{"sp": 10},
	}
	removes := []map[string]float64{
		{"sp": 15, "int": 5},
	}
	got := Delta(adds, removes)
	if got["sp"] != 25 || got["int"] != 10 || got["crit"] != 1 {
		t.Fatalf("unexpected Delta: %v", got)
	}
}

func TestSheetExtraction(t *testing.T) {
	tab := sv.NewTable()
	tab.Set("spellHaste", 4.5)
	regen := sv.NewTable()
	regen.Set("spirit", 62.0)
	regen.Set("casting", 18.5)
	tab.Set("manaRegen", regen)
	s := Sheet(tab)
	if s.HastePct != 4.5 || s.SpiritRegen != 62.0 || !s.HasCasting() || *s.CastingRegen != 18.5 {
		t.Fatalf("unexpected Sheet stats: %+v", s)
	}
}
