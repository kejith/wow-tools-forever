package upgrades

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func luaTable(t *testing.T, src string) *sv.Table {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.lua")
	if err := os.WriteFile(path, []byte("WoWToolsForever_Char = "+src), 0o644); err != nil {
		t.Fatal(err)
	}
	tab, err := sv.LoadTable(path, "WoWToolsForever_Char")
	if err != nil {
		t.Fatal(err)
	}
	return tab
}

func TestItemBound(t *testing.T) {
	for _, tc := range []struct {
		name string
		lua  string
		worn bool
		want bool
	}{
		{"flagged soulbound", `{ bound = true, bind = 2 }`, false, true},
		{"boe in a bag", `{ bind = 2 }`, false, false},
		{"bop that did not bind yet", `{ bind = 1 }`, false, true},
		{"never binds", `{ bind = 0 }`, false, false},
		{"bind on use in a bag", `{ bind = 3 }`, false, false},
		{"tooltip says soulbound", `{ bind = 2, tooltip = { "Soulbound" } }`, false, true},
		{"german tooltip says soulbound", `{ bind = 2, tooltip = { "Seelengebunden" } }`, false, true},
		{"tooltip says binds when picked up", `{ tooltip = { "Binds when picked up" } }`, false, true},
		{"worn boe is bound", `{ bind = 2 }`, true, true},
		{"worn bop is bound", `{ bind = 1 }`, true, true},
		{"worn item that never binds is free", `{ bind = 0 }`, true, false},
		{"worn item without bind data counts as bound", `{ }`, true, true},
	} {
		if got := ItemBound(luaTable(t, tc.lua), tc.worn); got != tc.want {
			t.Errorf("%s: ItemBound = %v, want %v", tc.name, got, tc.want)
		}
	}
}

const emptyExport = `WoWToolsForever_Items = { ["updated"] = 1700000000, ["items"] = {} }`

func gearLua(slot int, id int, name, loc string, sp int, extra string) string {
	return `{ ["slot"] = ` + itoa(int64(slot)) + `, ["id"] = ` + itoa(int64(id)) + `, ["name"] = "` + name + `", ["quality"] = 3, ["reqLevel"] = 40,
		["classID"] = 4, ["subclassID"] = 1, ["equipLoc"] = "` + loc + `", ["link"] = "|Hitem:` + itoa(int64(id)) + `|h[` + name + `]|h",
		["stats"] = { ["ITEM_MOD_SPELL_POWER_SHORT"] = ` + itoa(int64(sp)) + ` }, ` + extra + ` },`
}

func writeAlt(t *testing.T, wow, name, faction, bags, equipment string) {
	t.Helper()
	dir := filepath.Join(wow, "WTF", "Account", "TESTACC", "TestRealm", name, "SavedVariables")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lua := `WoWToolsForever_Char = {
		["updated"] = 1700000000,
		["character"] = { ["name"] = "` + name + `", ["classFile"] = "MAGE", ["class"] = "Mage", ["level"] = 60, ["faction"] = "` + faction + `" },
		["equipment"] = {` + equipment + `},
		["bags"] = { { ["id"] = 0, ["items"] = {` + bags + `} } },
		["bank"] = { ["containers"] = {} },
	}`
	if err := os.WriteFile(filepath.Join(dir, "WoWToolsForever.lua"), []byte(lua), 0o644); err != nil {
		t.Fatal(err)
	}
}

// altFixture: a level 60 warlock wearing +20 SP head, legs and ring; and alts that hold better pieces.
func altFixture(t *testing.T) string {
	t.Helper()
	equipped := gearLua(1, 5001, "Plain Hood", "INVTYPE_HEAD", 20, "") +
		gearLua(7, 5002, "Plain Pants", "INVTYPE_LEGS", 20, "") +
		gearLua(3, 5003, "Plain Mantle", "INVTYPE_SHOULDER", 20, "") +
		gearLua(5, 5004, "Plain Robe", "INVTYPE_ROBE", 20, "")
	wow := writeUpgradeFixture(t, equipped, emptyExport, "")
	own := filepath.Join(wow, "WTF", "Account", "TESTACC", "TestRealm", "Testlock", "SavedVariables", "WoWToolsForever.lua")
	raw, err := os.ReadFile(own)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte(strings.Replace(string(raw), `["classFile"] = "WARLOCK",`, `["classFile"] = "WARLOCK", ["faction"] = "Horde",`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	bags := gearLua(1, 9001, "Free Hood", "INVTYPE_HEAD", 50, `["bind"] = 2`) + // BoE, never worn: free, +30
		gearLua(2, 9002, "Bound Hood", "INVTYPE_HEAD", 80, `["bind"] = 1, ["bound"] = true`) + // soulbound: better but stuck
		gearLua(3, 9003, "Plate Chestguard", "INVTYPE_CHEST", 90, `["bind"] = 2`) + // wrong armor type for a warlock
		gearLua(4, 9004, "Weak Cloak", "INVTYPE_CLOAK", 0, `["bind"] = 2`) // no gain
	bags = strings.Replace(bags, `["subclassID"] = 1, ["equipLoc"] = "INVTYPE_CHEST"`, `["subclassID"] = 4, ["equipLoc"] = "INVTYPE_CHEST"`, 1)
	worn := gearLua(7, 9101, "Worn Boe Pants", "INVTYPE_LEGS", 70, `["bind"] = 2, ["tooltip"] = { "Soulbound" }`) +
		gearLua(3, 9102, "Worn Free Mantle", "INVTYPE_SHOULDER", 60, `["bind"] = 0`) // never binds: still sendable
	writeAlt(t, wow, "Altmage", "Horde", bags, worn)
	// A second alt with a bound copy of Free Hood and a free copy of the same Bound Hood name/ID: the free one wins.
	bags2 := gearLua(1, 9001, "Free Hood", "INVTYPE_HEAD", 50, `["bind"] = 2, ["bound"] = true`) +
		gearLua(2, 9005, "Bank Robe", "INVTYPE_ROBE", 55, `["bind"] = 2`)
	writeAlt(t, wow, "Altpriest", "Horde", bags2, "")
	// An alt of the other faction cannot mail anything.
	writeAlt(t, wow, "Altally", "Alliance", gearLua(1, 9009, "Alliance Hood", "INVTYPE_HEAD", 200, `["bind"] = 2`), "")
	return wow
}

func altRows(t *testing.T, wow string) (*pyjson.Obj, map[string]*pyjson.Obj) {
	t.Helper()
	res, err := Compute(wow, "Testlock", nil, Options{Engine: "off", Profile: "dungeon", SetCatalog: buildTestSetCatalog(t), AltGear: true})
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	byName := map[string]*pyjson.Obj{}
	for _, r := range res.Get("rows").([]any) {
		o := r.(*pyjson.Obj)
		byName[o.Get("name").(string)] = o
	}
	return res, byName
}

func TestAltGearRatesFreeAndBoundPieces(t *testing.T) {
	res, rows := altRows(t, altFixture(t))

	free := rows["Free Hood"]
	if free == nil {
		t.Fatalf("Free Hood missing: %v", rows)
	}
	if free.Get("transferable") != true || free.Get("from") != "Altmage" {
		t.Errorf("Free Hood = transferable %v from %v, want a free piece of Altmage (the bound copy on Altpriest must lose)", free.Get("transferable"), free.Get("from"))
	}
	if g := free.Get("gain").(float64); g != 30 {
		t.Errorf("Free Hood gain = %g, want 30 (+50 SP over the +20 SP hood)", g)
	}
	if free.Get("price").(int64) != 0 || free.Get("source") != "bags" {
		t.Errorf("Free Hood price/source = %v/%v", free.Get("price"), free.Get("source"))
	}
	if r := free.Get("replaces").([]any); len(r) != 1 || r[0] != "Plain Hood" {
		t.Errorf("Free Hood replaces %v, want Plain Hood", r)
	}
	if free.Get("slotName") != "Head" || free.Get("best") != true {
		t.Errorf("Free Hood slot/best = %v/%v", free.Get("slotName"), free.Get("best"))
	}
	if link, _ := free.Get("link").(string); !strings.Contains(link, "Free Hood") {
		t.Errorf("link = %v", free.Get("link"))
	}

	// Soulbound: rated, but listed as unsendable and never the best of its slot.
	bound := rows["Bound Hood"]
	if bound == nil || bound.Get("transferable") != false || bound.Get("best") != nil {
		t.Fatalf("Bound Hood = %v, want a non-transferable row", bound)
	}
	if bound.Get("gain").(float64) <= free.Get("gain").(float64) {
		t.Error("the soulbound hood should rate higher than the free one: that is what makes the split matter")
	}

	// Worn gear: a BoE piece is bound the moment the alt wears it, a piece that never binds is free.
	if p := rows["Worn Boe Pants"]; p == nil || p.Get("transferable") != false || p.Get("source") != "equipped" {
		t.Errorf("Worn Boe Pants = %v, want a bound worn piece", p)
	}
	if m := rows["Worn Free Mantle"]; m == nil || m.Get("transferable") != true || m.Get("where") != "worn by Altmage" {
		t.Errorf("Worn Free Mantle = %v, want a free worn piece", m)
	}
	// A robe of an alt competes for the chest slot.
	if r := rows["Bank Robe"]; r == nil || r.Get("transferable") != true || r.Get("slotName") != "Chest" {
		t.Errorf("Bank Robe = %v", r)
	}

	for _, name := range []string{"Plate Chestguard", "Weak Cloak", "Alliance Hood"} {
		if rows[name] != nil {
			t.Errorf("%s must not be listed (wrong armor type, no gain, other faction)", name)
		}
	}

	// Every piece that can be sent comes before every piece that cannot, each group by gain.
	seenBound := false
	prev := 1e9
	for _, r := range res.Get("rows").([]any) {
		o := r.(*pyjson.Obj)
		if o.Get("transferable") == false {
			if !seenBound {
				prev = 1e9
			}
			seenBound = true
		} else if seenBound {
			t.Fatalf("%v is sendable but listed after a bound piece", o.Get("name"))
		}
		if g := o.Get("gain").(float64); g > prev {
			t.Errorf("rows not sorted by gain at %v", o.Get("name"))
		} else {
			prev = g
		}
	}
	if res.Get("free").(int) != 3 || res.Get("bound").(int) != 2 || res.Get("count").(int) != 5 {
		t.Errorf("free/bound/count = %v/%v/%v, want 3/2/5", res.Get("free"), res.Get("bound"), res.Get("count"))
	}
}

func TestAltGearNeedsNoPricesAndSkipsOwnGear(t *testing.T) {
	wow := altFixture(t)
	// The character already carries Free Hood itself: nothing to send, the alt's copy is shadowed.
	path := filepath.Join(wow, "WTF", "Account", "TESTACC", "TestRealm", "Testlock", "SavedVariables", "WoWToolsForever.lua")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	own := `["bags"] = { { ["id"] = 0, ["items"] = {` + gearLua(1, 9001, "Free Hood", "INVTYPE_HEAD", 50, `["bind"] = 2`) + `} } },`
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), `["bags"] = {},`, own, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wow, "WTF", "Account", "TESTACC", "SavedVariables", "Auctionator.lua")); err != nil {
		t.Fatal(err)
	}
	_, rows := altRows(t, wow)
	if rows["Free Hood"] != nil {
		t.Error("an item the character holds itself is not alt gear")
	}
	if rows["Bound Hood"] == nil {
		t.Error("the rest must stay")
	}
}

func TestAltOwnedGearLeavesUpgradeListsAlone(t *testing.T) {
	wow := altFixture(t)
	file := filepath.Join(wow, "WTF", "Account", "TESTACC", "TestRealm", "Testlock", "SavedVariables", "WoWToolsForever.lua")
	char, err := LoadChar(file)
	if err != nil {
		t.Fatal(err)
	}
	found, _ := OwnedGear(file, char, nil)
	names := map[string]bool{}
	for _, ow := range found {
		names[ow.It.Str("name")] = true
		if ow.Bound {
			t.Errorf("%s: OwnedGear must not return bound pieces", ow.It.Str("name"))
		}
	}
	if names["Bound Hood"] || names["Worn Boe Pants"] || names["Worn Free Mantle"] {
		t.Errorf("the AH upgrades must not see worn or soulbound alt gear: %v", names)
	}
	if !names["Free Hood"] {
		t.Errorf("unbound bag gear of an alt stays in the AH upgrades: %v", names)
	}
}
