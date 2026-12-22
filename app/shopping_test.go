package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestShoppingListsPersistenceAndSync(t *testing.T) {
	a := testAppWithTempData(t)
	syncCount := 0
	a.onFilterSync = func(write bool) {
		if write {
			syncCount++
		}
	}

	// 1. Set custom consumables shopping list (with clamping & invalid entries ignored).
	st := a.SetShoppingList("Tester", "consumables", map[string]any{
		"3928":  float64(10),
		"9179":  float64(2),
		"13454": float64(5000), // clamped to maxShoppingQty (999)
		"0":     float64(5),    // ignored
		"118":   float64(0),    // ignored
	})
	cons := st.Lists["Tester"]["consumables"]
	if cons.Mode != "custom" || cons.Updated <= 0 {
		t.Fatalf("unexpected consumables config: %+v", cons)
	}
	wantCons := map[int]int{3928: 10, 9179: 2, 13454: maxShoppingQty}
	if !reflect.DeepEqual(cons.Items, wantCons) {
		t.Fatalf("consumables items = %v, want %v", cons.Items, wantCons)
	}
	if syncCount != 1 {
		t.Fatalf("expected sync trigger on SetShoppingList, got %d", syncCount)
	}

	// 2. Set custom upgrades shopping list (quantities always normalized to 1).
	st = a.SetShoppingList("Tester", "upgrades", map[string]any{
		"9001": float64(5),
		"9003": float64(1),
	})
	upg := st.Lists["Tester"]["upgrades"]
	wantUpg := map[int]int{9001: 1, 9003: 1}
	if upg.Mode != "custom" || !reflect.DeepEqual(upg.Items, wantUpg) {
		t.Fatalf("upgrades config = %+v, want items %v", upg, wantUpg)
	}

	// 3. Reload from settings.json on a fresh App instance.
	b := &App{userData: a.userData, root: a.root}
	b.loadSettings()
	reloaded := b.GetShoppingLists()
	if !reflect.DeepEqual(reloaded.Lists["Tester"]["consumables"].Items, wantCons) {
		t.Fatalf("reloaded consumables = %+v", reloaded.Lists["Tester"]["consumables"])
	}
	if !reflect.DeepEqual(reloaded.Lists["Tester"]["upgrades"].Items, wantUpg) {
		t.Fatalf("reloaded upgrades = %+v", reloaded.Lists["Tester"]["upgrades"])
	}

	// 4. Reset upgrades back to auto (keeps monotonic Updated timestamp so addon adopts reset).
	prevUpd := reloaded.Lists["Tester"]["upgrades"].Updated
	st = a.ResetShoppingList("Tester", "upgrades")
	resetUpg := st.Lists["Tester"]["upgrades"]
	if resetUpg.Mode != "auto" || len(resetUpg.Items) != 0 || resetUpg.Updated <= prevUpd {
		t.Fatalf("reset upgrades = %+v, want mode=auto and updated > %d", resetUpg, prevUpd)
	}
}

func TestSetShoppingListsToSendStoresBothLists(t *testing.T) {
	a := testAppWithTempData(t)
	before := a.SetShoppingList("Tester", "upgrades", map[string]any{"9001": float64(1)}).Lists["Tester"]["upgrades"]
	a.setShoppingListsToSend("Tester", map[string]any{
		"upgrades":    map[string]any{"mode": "auto", "items": map[string]any{"9001": float64(1)}},
		"consumables": map[string]any{"mode": "custom", "items": map[string]any{"3928": float64(4)}},
		"unknown":     map[string]any{"mode": "custom", "items": map[string]any{"1": float64(1)}},
	})
	got := a.shoppingLists()["Tester"]
	if len(got) != 2 {
		t.Fatalf("lists = %+v, want upgrades and consumables only", got)
	}
	if up := got["upgrades"]; up.Mode != "auto" || len(up.Items) != 0 || up.Updated <= before.Updated {
		t.Fatalf("upgrades = %+v, want mode=auto, no items and updated > %d", up, before.Updated)
	}
	if cons := got["consumables"]; cons.Mode != "custom" || !reflect.DeepEqual(cons.Items, map[int]int{3928: 4}) {
		t.Fatalf("consumables = %+v", cons)
	}
}

func TestImportAddonShoppingListsBidirectional(t *testing.T) {
	a := testAppWithTempData(t)
	wow := t.TempDir()
	accDir := filepath.Join(wow, "WTF", "Account", "ACC1", "SavedVariables")
	if err := os.MkdirAll(accDir, 0o755); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.settings["wowDir"] = wow
	a.settings["shoppingLists"] = map[string]map[string]ShoppingListConfig{
		"Tester": {
			"consumables": {Mode: "custom", Items: map[int]int{3928: 5}, Updated: 2000},
			"upgrades":    {Mode: "custom", Items: map[int]int{9001: 1}, Updated: 2000},
		},
	}
	a.saveSettingsLocked()
	a.mu.Unlock()

	// Addon SavedVariables: consumables has NEWER timestamp (2500 -> should overwrite App);
	// upgrades has OLDER timestamp (1500 -> should NOT overwrite App);
	// Alt has brand new entry (1800 -> should be imported).
	svLua := `WoWToolsForever_Account = {
  shopping = {
    ["Tester"] = {
      ["consumables"] = {
        ["mode"] = "custom",
        ["updated"] = 2500,
        ["items"] = {
          [3928] = 20,
          [13454] = 3,
        },
      },
      ["upgrades"] = {
        ["mode"] = "custom",
        ["updated"] = 1500,
        ["items"] = {
          [9999] = 1,
        },
      },
    },
    ["Alt"] = {
      ["upgrades"] = {
        ["mode"] = "custom",
        ["updated"] = 1800,
        ["items"] = {
          [7777] = 4,
        },
      },
    },
  },
}
`
	if err := os.WriteFile(filepath.Join(accDir, "WoWToolsForever.lua"), []byte(svLua), 0o644); err != nil {
		t.Fatal(err)
	}

	st := a.GetShoppingLists()
	// Tester consumables updated from addon.
	gotCons := st.Lists["Tester"]["consumables"]
	if gotCons.Updated != 2500 || !reflect.DeepEqual(gotCons.Items, map[int]int{3928: 20, 13454: 3}) {
		t.Fatalf("Tester consumables after import = %+v", gotCons)
	}
	// Tester upgrades kept App's newer state.
	gotUpg := st.Lists["Tester"]["upgrades"]
	if gotUpg.Updated != 2000 || !reflect.DeepEqual(gotUpg.Items, map[int]int{9001: 1}) {
		t.Fatalf("Tester upgrades should keep app version = %+v", gotUpg)
	}
	// Alt upgrades imported (quantity clamped to 1 for upgrades).
	gotAlt := st.Lists["Alt"]["upgrades"]
	if gotAlt.Updated != 1800 || !reflect.DeepEqual(gotAlt.Items, map[int]int{7777: 1}) {
		t.Fatalf("Alt upgrades after import = %+v", gotAlt)
	}

	// Addon resets Tester consumables back to auto with newer timestamp (3000).
	svReset := `WoWToolsForever_Account = {
  shopping = {
    ["Tester"] = {
      ["consumables"] = {
        ["mode"] = "auto",
        ["updated"] = 3000,
      },
    },
  },
}
`
	if err := os.WriteFile(filepath.Join(accDir, "WoWToolsForever.lua"), []byte(svReset), 0o644); err != nil {
		t.Fatal(err)
	}
	st = a.GetShoppingLists()
	if st.Lists["Tester"]["consumables"].Mode != "auto" || st.Lists["Tester"]["consumables"].Updated != 3000 {
		t.Fatalf("expected addon reset to auto, got %+v", st.Lists["Tester"]["consumables"])
	}
}

func TestBridgeArgsIncludesShoppingListsAndConsumableSelections(t *testing.T) {
	args := bridgeArgs("ingame", map[string]any{
		"write": true,
		"consumableSelections": map[string]map[string][]int{
			"Tester": {"dps": {13454}},
		},
		"shoppingLists": map[string]map[string]ShoppingListConfig{
			"Tester": {
				"consumables": {Mode: "custom", Items: map[int]int{3928: 10}, Updated: 1700},
			},
		},
	}, "/wow", "en", false)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--consumable-selections") || !strings.Contains(joined, "13454") {
		t.Fatalf("missing --consumable-selections in %v", args)
	}
	if !strings.Contains(joined, "--shopping-lists") || !strings.Contains(joined, "3928") {
		t.Fatalf("missing --shopping-lists in %v", args)
	}
}
