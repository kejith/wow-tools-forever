package bridge

import (
	"reflect"
	"testing"
)

func TestParseArgsExcludeFlags(t *testing.T) {
	a, err := ParseArgs([]string{
		"--exclude-item", "12584",
		"--exclude-item", "19514,20041",
		"--exclude-category", "pvp",
	})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}
	if !reflect.DeepEqual(a.ExcludeItems, []int64{12584, 19514, 20041}) {
		t.Errorf("ExcludeItems = %v, want [12584 19514 20041]", a.ExcludeItems)
	}
	if !reflect.DeepEqual(a.ExcludeCategories, []string{"pvp"}) {
		t.Errorf("ExcludeCategories = %v, want [pvp]", a.ExcludeCategories)
	}
	f := a.ItemFilter()
	if f == nil || !f.IsExcludedID(12584) || !f.IsExcludedID(20041) || !f.ExcludesCategory("pvp") {
		t.Errorf("ItemFilter unexpected: %+v", f)
	}

	if _, err := ParseArgs([]string{"--exclude-category", "bogus"}); err == nil {
		t.Error("expected error for unknown category")
	}
	if _, err := ParseArgs([]string{"--exclude-item", "notanumber"}); err == nil {
		t.Error("expected error for invalid item ID")
	}
}

func TestParseArgsConsumableFlags(t *testing.T) {
	a, err := ParseArgs([]string{
		"--set", "custom",
		"--exclude-consumable", "13512",
		"--exclude-consumable", "20520,12662",
		"--select-consumable", "9264,20749",
		"--custom-consumables", "dps:9264,20749",
		"--custom-consumables", "hps:",
	})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}
	set := consumableSet(a)
	if !set.Custom || !set.Exclude[13512] || !set.Exclude[20520] || !set.Exclude[12662] {
		t.Errorf("unexpected Exclude/Custom: %+v", set)
	}
	if !set.Selected[9264] || !set.Selected[20749] {
		t.Errorf("unexpected Selected: %+v", set.Selected)
	}
	if !set.CustomByMetric["dps"][9264] || !set.CustomByMetric["dps"][20749] {
		t.Errorf("unexpected CustomByMetric[dps]: %+v", set.CustomByMetric["dps"])
	}
	if sel, ok := set.CustomByMetric["hps"]; !ok || len(sel) != 0 {
		t.Errorf("unexpected CustomByMetric[hps]: %v (ok=%v)", sel, ok)
	}

	if _, err := ParseArgs([]string{"--custom-consumables", "nocolon"}); err == nil {
		t.Error("expected error for missing colon in --custom-consumables")
	}
	if _, err := ParseArgs([]string{"--custom-consumables", "dps:abc"}); err == nil {
		t.Error("expected error for invalid ID in --custom-consumables")
	}
}
