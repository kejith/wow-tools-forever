package main

import (
	"reflect"
	"testing"
)

func TestConsumablePrefsPersistence(t *testing.T) {
	a := testAppWithTempData(t)

	// Set custom selection for dps and hps, including an empty hps selection (all turned off).
	p := a.SetConsumableSelection("Realm-Char", "dps", []int{20749, 9264, 9264})
	if !reflect.DeepEqual(p.Selections["Realm-Char"]["dps"], []int{9264, 20749}) {
		t.Fatalf("dps selection = %v, want [9264 20749]", p.Selections["Realm-Char"]["dps"])
	}
	p = a.SetConsumableSelection("Realm-Char", "hps", []int{})
	if ids, ok := p.Selections["Realm-Char"]["hps"]; !ok || len(ids) != 0 {
		t.Fatalf("hps empty selection = %v (ok=%v), want empty slice with ok=true", ids, ok)
	}

	// Exclude an item that is currently selected: must both exclude and drop from selection.
	p = a.ExcludeConsumable(9264)
	if !reflect.DeepEqual(p.ExcludedIDs, []int{9264}) {
		t.Fatalf("ExcludedIDs = %v, want [9264]", p.ExcludedIDs)
	}
	if !reflect.DeepEqual(p.Selections["Realm-Char"]["dps"], []int{20749}) {
		t.Fatalf("dps selection after exclude = %v, want [20749]", p.Selections["Realm-Char"]["dps"])
	}

	// Reload from settings.json on a fresh App instance (simulating restart).
	b := &App{userData: a.userData, root: a.root}
	b.loadSettings()
	reloaded := b.GetConsumablePrefs()
	if !reflect.DeepEqual(reloaded.ExcludedIDs, []int{9264}) {
		t.Fatalf("reloaded ExcludedIDs = %v, want [9264]", reloaded.ExcludedIDs)
	}
	if !reflect.DeepEqual(reloaded.Selections["Realm-Char"]["dps"], []int{20749}) {
		t.Fatalf("reloaded dps selection = %v, want [20749]", reloaded.Selections["Realm-Char"]["dps"])
	}
	if ids, ok := reloaded.Selections["Realm-Char"]["hps"]; !ok || len(ids) != 0 {
		t.Fatalf("reloaded hps empty selection = %v (ok=%v), want empty with ok=true", ids, ok)
	}

	// Include and reset excluded consumables.
	p = a.ExcludeConsumable(13512)
	p = a.IncludeConsumable(9264)
	if !reflect.DeepEqual(p.ExcludedIDs, []int{13512}) {
		t.Fatalf("after IncludeConsumable: %v, want [13512]", p.ExcludedIDs)
	}
	p = a.ResetExcludedConsumables()
	if len(p.ExcludedIDs) != 0 || len(p.ExcludedItems) != 0 {
		t.Fatalf("after ResetExcludedConsumables: %+v", p)
	}

	// Clear single metric vs clear all metrics for a character.
	p = a.ClearConsumableSelection("Realm-Char", "dps")
	if _, ok := p.Selections["Realm-Char"]["dps"]; ok {
		t.Fatalf("dps selection should be cleared: %+v", p.Selections)
	}
	if _, ok := p.Selections["Realm-Char"]["hps"]; !ok {
		t.Fatalf("hps selection should remain: %+v", p.Selections)
	}
	p = a.ClearConsumableSelection("Realm-Char", "")
	if len(p.Selections) != 0 {
		t.Fatalf("all selections for char should be cleared: %+v", p.Selections)
	}
}

func TestBridgeArgsIncludesConsumableFlags(t *testing.T) {
	args := bridgeArgs("consumables", map[string]any{
		"char":               "Realm-Char",
		"excludeConsumables": []int{13512, 9264},
		"customConsumables": map[string][]int{
			"hps": {},
			"dps": {20749, 18254},
		},
	}, "/wow", "en", false)
	want := []string{
		"bridge", "consumables", "--wow", "/wow", "--lang", "en",
		"--char", "Realm-Char",
		"--exclude-consumable", "9264",
		"--exclude-consumable", "13512",
		"--custom-consumables", "dps:18254,20749",
		"--custom-consumables", "hps:",
	}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("bridgeArgs = %v\nwant:        %v", args, want)
	}
}
