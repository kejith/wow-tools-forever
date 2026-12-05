package upgrades

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
)

// The package's buying order: always the purchase that adds the most per gold on top of the rows above
// it. A main hand and an off hand that replace a two-hander stay together, the main hand first. Until
// 3.16.0 the rows were sorted by the gain of each single swap per gold, which put the two halves of such
// a pair apart and the off hand in front (alone, either half is worse than the staff).
func TestPackageBuyingOrder(t *testing.T) {
	wow := t.TempDir()
	accSV := filepath.Join(wow, "WTF", "Account", "TEST", "SavedVariables")
	charSV := filepath.Join(wow, "WTF", "Account", "TEST", "Realm", "Tester", "SavedVariables")
	for _, dir := range []string{accSV, charSV} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	charLua := `WoWToolsForever_Char = {
  client = { locale = "enUS", build = "" },
  character = { name = "Tester", class = "Warlock", classFile = "WARLOCK", level = 60, faction = "Horde", money = 500000 },
  equipment = {
    { slot = 1, id = 1001, name = "Starter Hat", quality = 2, equipLoc = "INVTYPE_HEAD", classID = 4, subclassID = 1,
      stats = { ITEM_MOD_SPELL_POWER_SHORT = 1 }, tooltip = { "Starter Hat", "Head", "+1 Spell Power" } },
    { slot = 5, id = 1000, name = "Starter Robe", quality = 2, equipLoc = "INVTYPE_CHEST", classID = 4, subclassID = 1,
      stats = { ITEM_MOD_SPELL_POWER_SHORT = 5 }, tooltip = { "Starter Robe", "Chest", "+5 Spell Power" } },
    { slot = 16, id = 1002, name = "Starter Staff", quality = 2, equipLoc = "INVTYPE_2HWEAPON", classID = 2, subclassID = 10,
      stats = { ITEM_MOD_SPELL_POWER_SHORT = 20 }, tooltip = { "Starter Staff", "Two-Hand", "+20 Spell Power" } },
  },
  skills = { skills = {} },
}
`
	itemsLua := `WoWToolsForever_Items = {
  updated = 1700000000,
  items = {
    [92001] = { id = 92001, name = "Robe of Winter Night", quality = 3, reqLevel = 52, equipLoc = "INVTYPE_CHEST",
      classID = 4, subclassID = 1,
      stats = { ITEM_MOD_SPELL_POWER_SHORT = 20 },
      tooltip = { "Robe of Winter Night", "Binds when equipped", "+20 Spell Power" } },
    [92002] = { id = 92002, name = "Spire Dagger", quality = 3, reqLevel = 52, equipLoc = "INVTYPE_WEAPONMAINHAND",
      classID = 2, subclassID = 15,
      stats = { ITEM_MOD_SPELL_POWER_SHORT = 14 },
      tooltip = { "Spire Dagger", "Binds when equipped", "Main Hand", "+14 Spell Power" } },
    [92003] = { id = 92003, name = "Orb of the Spire", quality = 3, reqLevel = 52, equipLoc = "INVTYPE_HOLDABLE",
      classID = 4, subclassID = 0,
      stats = { ITEM_MOD_SPELL_POWER_SHORT = 16 },
      tooltip = { "Orb of the Spire", "Binds when equipped", "Held In Off-hand", "+16 Spell Power" } },
    [92004] = { id = 92004, name = "Hat of the Spire", quality = 3, reqLevel = 52, equipLoc = "INVTYPE_HEAD",
      classID = 4, subclassID = 1,
      stats = { ITEM_MOD_SPELL_POWER_SHORT = 6 },
      tooltip = { "Hat of the Spire", "Binds when equipped", "+6 Spell Power" } },
  },
}
`
	if err := os.WriteFile(filepath.Join(charSV, "WoWToolsForever.lua"), []byte(charLua), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accSV, "WoWToolsForever.lua"), []byte(itemsLua), 0o644); err != nil {
		t.Fatal(err)
	}
	// The robe adds 15 for 4 gold (3.75 per gold), dagger and orb together 10 for 4 gold (2.5), the hat
	// 5 for 10 gold (0.5). Alone the dagger is 6 below the staff and the orb 4.
	prices := makeTestPrices(map[string]int64{"92001": 40000, "92002": 20000, "92003": 20000, "92004": 100000})
	res, err := Compute(wow, "Tester", prices, Options{
		Top: 3, Engine: "off", Profile: "dungeon", Sort: "gain", PvPClassifier: NewPvPClassifier(nil, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	pkg, _ := res.Get("package").(*pyjson.Obj)
	if pkg == nil {
		t.Fatal("no package")
	}
	items, _ := pkg.Get("items").([]any)
	type row struct {
		id        int64
		gain, cum float64
	}
	var got []row
	for _, it := range items {
		o := it.(*pyjson.Obj)
		id, _ := o.Get("id").(int64)
		gain, _ := o.Get("gain").(float64)
		cum, _ := o.Get("cumGain").(float64)
		got = append(got, row{id, gain, cum})
	}
	want := []row{{92001, 15, 15}, {92002, -6, 9}, {92003, 16, 25}, {92004, 5, 30}}
	if len(got) != len(want) {
		t.Fatalf("package rows = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v (all rows: %+v)", i, got[i], want[i], got)
		}
	}
}
