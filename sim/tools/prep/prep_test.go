package prep

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func snap(t *testing.T, lua string) *sv.Table {
	t.Helper()
	f, err := sv.Parse([]byte("WoWToolsForever_Char = " + lua))
	if err != nil {
		t.Fatal(err)
	}
	return f.Tab("WoWToolsForever_Char")
}

func fromJSON[T any](t *testing.T, text string) *T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatal(err)
	}
	return &v
}

func byKey(r *Report) map[string]Check {
	out := map[string]Check{}
	for _, c := range r.Checks {
		out[c.Key] = c
	}
	return out
}

func skipped(r *Report, key string) bool {
	for _, s := range r.Skipped {
		if s.Key == key {
			return true
		}
	}
	return false
}

// Without any data nothing is checked, nothing is invented, and the percent is 0 rather than a made-up 100.
func TestNoDataSkipsEverything(t *testing.T) {
	r := Evaluate(Input{Char: snap(t, `{ character = { name = "Test", level = 60, classFile = "MAGE" } }`)})
	if len(r.Checks) != 0 || r.Percent != 0 {
		t.Fatalf("checks %v percent %d", r.Checks, r.Percent)
	}
	for _, k := range []string{"gear", "enchants", "flask", "food", "weapon", "supplies", "durability", "bags", "talents", "trainer", "professions"} {
		if !skipped(r, k) {
			t.Errorf("%s was not skipped", k)
		}
	}
}

func TestGearSlots(t *testing.T) {
	gear := func(extra string) *sv.Table {
		return snap(t, `{ character = { classFile = "MAGE" }, equipment = {
			{slot=1},{slot=2},{slot=3},{slot=5},{slot=6},{slot=7},{slot=8},{slot=9},{slot=10},{slot=11},{slot=12},
			{slot=13},{slot=14},{slot=15},`+extra+`} }`)
	}
	// A two-hander needs no off hand.
	r := Evaluate(Input{Char: gear(`{slot=16, equipLoc="INVTYPE_2HWEAPON"}`)})
	if c := byKey(r)["gear"]; c.Status != OK || c.Score != 1 {
		t.Errorf("two-hander: %+v", c)
	}
	// A one-hander does.
	r = Evaluate(Input{Char: gear(`{slot=16, equipLoc="INVTYPE_WEAPON"}`)})
	if c := byKey(r)["gear"]; c.Status != Warn || !strings.Contains(c.Detail, "1 of 16") {
		t.Errorf("one-hander: %+v", c)
	}
	// No weapon at all and a bare ring finger: three empty slots.
	r = Evaluate(Input{Char: snap(t, `{ character = { classFile = "HUNTER" }, equipment = { {slot=1} } }`)})
	if c := byKey(r)["gear"]; c.Status != Bad || !strings.Contains(c.Detail, "of 17") {
		t.Errorf("hunter: %+v", c)
	}
}

func TestEnchants(t *testing.T) {
	en := fromJSON[EnchantsIn](t, `{"baseValue": 1000, "slots": [
		{"slot":1,"slotName":"Head","current":null,"bestGain":22.3,"bestCost":null,"candidates":[{"best":true,"effect":"+35 Spell Power"}]},
		{"slot":2,"slotName":"Neck","current":null,"bestGain":3.8,"bestCost":196836,"candidates":[{"best":true,"effect":"+6 Spell Power"}]},
		{"slot":5,"slotName":"Chest","current":{"name":"Stamina"},"bestGain":6.4,"bestCost":50000,"candidates":[]},
		{"slot":15,"slotName":"Back","current":null,"bestGain":0.0,"bestCost":null,"candidates":[]},
		{"slot":9,"slotName":"Wrist","current":null,"bestGain":0.2,"bestCost":10,"candidates":[]}]}`)
	r := Evaluate(Input{Char: snap(t, `{}`), Enchants: en})
	c := byKey(r)["enchants"]
	// Head and Neck are missing; Chest has one; Back has nothing worth it; Wrist is below a twentieth of a percent.
	if c.Status != Warn && c.Status != Bad || c.Score != 1.0/3 && c.Score != 0.333 {
		t.Errorf("enchants: %+v", c)
	}
	if c.Cost == nil || *c.Cost != 196836 || c.Unpriced != 1 {
		t.Errorf("cost %v unpriced %d", c.Cost, c.Unpriced)
	}
	if !strings.Contains(c.Detail, "Head (+35 Spell Power)") || strings.Contains(c.Detail, "Back") || strings.Contains(c.Detail, "Wrist") {
		t.Errorf("detail %q", c.Detail)
	}
	if r.Cost != 196836 || r.Unpriced != 1 {
		t.Errorf("report cost %d unpriced %d", r.Cost, r.Unpriced)
	}
	// Everything enchanted: ok and free.
	en = fromJSON[EnchantsIn](t, `{"baseValue": 1000, "slots": [{"slot":1,"slotName":"Head","current":{"name":"x"},"bestGain":5,"bestCost":100,"candidates":[]}]}`)
	if c := byKey(Evaluate(Input{Char: snap(t, `{}`), Enchants: en}))["enchants"]; c.Status != OK || c.Cost != nil {
		t.Errorf("all enchanted: %+v", c)
	}
	// A failed tool is a skipped check with its reason.
	r = Evaluate(Input{Char: snap(t, `{}`), Unavailable: map[string]string{"enchants": "no engine"}})
	reason := ""
	for _, s := range r.Skipped {
		if s.Key == "enchants" {
			reason = s.Reason
		}
	}
	if reason != "no engine" {
		t.Errorf("skipped %+v", r.Skipped)
	}
}

const plan = `{"plans":[{"unit":"DPS","gain":100,
	"chosen":[
	  {"id":1,"name":"Flask","quality":3,"kind":"flask","owned":1,"active":false,"price":200000,"gain":80},
	  {"id":2,"name":"Elixir","quality":2,"kind":"elixir","owned":6,"active":false,"price":1000,"gain":10},
	  {"id":3,"name":"Oil","quality":1,"kind":"weapon","owned":0,"active":false,"price":3000,"gain":8},
	  {"id":4,"name":"Potion","quality":1,"kind":"potion","owned":2,"active":false,"price":3000,"gain":5,"uses":1},
	  {"id":5,"name":"Rune","quality":1,"kind":"rune","owned":0,"active":false,"price":null,"gain":3,"uses":2}],
	"kinds":[
	  {"key":"flask","items":[{"id":1,"name":"Flask","kind":"flask","owned":1,"active":false,"onYou":"","price":200000,"gain":80}]},
	  {"key":"food","items":[
	    {"id":10,"name":"Soup","kind":"food","owned":0,"onYou":"","price":400,"gain":12},
	    {"id":11,"name":"Stew","kind":"food","owned":0,"onYou":"","price":800,"gain":12},
	    {"id":12,"name":"Bread","kind":"food","owned":0,"onYou":"","price":10,"gain":0}]}]}]}`

func supplyOf(r *Report, id int64) Supply {
	for _, s := range r.Supplies {
		if s.ID == id {
			return s
		}
	}
	return Supply{}
}

func TestSuppliesAndShopping(t *testing.T) {
	d := map[int64]int64{1: 7200, 2: 3600, 3: 1800, 10: 900}
	r := Evaluate(Input{Char: snap(t, `{}`), Consumables: fromJSON[ConsumablesIn](t, plan), Durations: d, Evening: Evening{Hours: 3, Fights: 5}})
	// A flask of two hours: 2 for 3 hours, 1 owned. An hour elixir: 3, 6 owned. Oil of half an hour: 6 would be
	// 12 doses, capped at two an hour. Potions: 5 fights, 2 owned. Runes: 2 a fight, 5 fights.
	want := map[int64][3]int64{1: {2, 1, 1}, 2: {3, 6, 0}, 3: {6, 0, 6}, 4: {5, 2, 3}, 5: {10, 0, 10}, 10: {6, 0, 6}}
	for id, w := range want {
		s := supplyOf(r, id)
		if got := [3]int64{s.Need, s.Owned, s.Missing}; got != w {
			t.Errorf("item %d need/owned/missing %v, want %v", id, got, w)
		}
	}
	// The cheaper of two foods that add the same is the one to buy.
	if supplyOf(r, 11).ID != 0 || supplyOf(r, 12).ID != 0 {
		t.Error("only the best food is a supply")
	}
	// The shopping list has what is missing and sold; the rune nobody sells is counted, not listed.
	if r.Shopping.Items[1] != 1 || r.Shopping.Items[3] != 6 || r.Shopping.Items[4] != 3 || r.Shopping.Items[10] != 6 || len(r.Shopping.Items) != 4 {
		t.Errorf("shopping %v", r.Shopping.Items)
	}
	if r.Shopping.Unpriced != 1 {
		t.Errorf("unpriced %d", r.Shopping.Unpriced)
	}
	wantCost := int64(200000 + 6*3000 + 3*3000 + 6*400)
	if r.Shopping.Cost != wantCost {
		t.Errorf("cost %d, want %d", r.Shopping.Cost, wantCost)
	}
	c := byKey(r)["supplies"]
	if c.Status != Bad || c.Cost == nil || *c.Cost != wantCost || c.Unpriced != 1 {
		t.Errorf("supplies check %+v", c)
	}
	if c.Score <= 0 || c.Score >= 1 {
		t.Errorf("score %v", c.Score)
	}
	// With everything in the bags the check is met and the list is empty.
	full := strings.NewReplacer(`"owned":1`, `"owned":9`, `"owned":0`, `"owned":99`, `"owned":2`, `"owned":99`).Replace(plan)
	r = Evaluate(Input{Char: snap(t, `{}`), Consumables: fromJSON[ConsumablesIn](t, full), Durations: d})
	if c := byKey(r)["supplies"]; c.Status != OK || c.Score != 1 || len(r.Shopping.Items) != 0 || c.Cost != nil {
		t.Errorf("stocked: %+v %v", c, r.Shopping.Items)
	}
}

func TestDoseChecks(t *testing.T) {
	co := fromJSON[ConsumablesIn](t, plan)
	r := Evaluate(Input{Char: snap(t, `{ character = {} }`), Consumables: co})
	k := byKey(r)
	// The flask and the elixir are in the bags: the dose is not active, but nothing has to be bought for it.
	if k["flask"].Status != Bad || k["flask"].Cost == nil || *k["flask"].Cost != 0 {
		t.Errorf("flask: %+v", k["flask"])
	}
	if k["weapon"].Status != Bad || k["weapon"].Cost == nil || *k["weapon"].Cost != 3000 {
		t.Errorf("weapon: %+v", k["weapon"])
	}
	// No food in the set: the one that adds most (the cheaper of two equals) is recommended.
	if k["food"].Status != Bad || !strings.Contains(k["food"].Detail, "Soup") || strings.Contains(k["food"].Detail, "Stew") {
		t.Errorf("food: %+v", k["food"])
	}
	// A temporary weapon enchant on the weapon, and a flask on the character.
	on := strings.Replace(plan, `"onYou":"","price":200000`, `"onYou":"Flask of Power","price":200000`, 1)
	r = Evaluate(Input{Char: snap(t, `{ character = { weaponEnchants = { offHand = { id = 7 } } } }`), Consumables: fromJSON[ConsumablesIn](t, on)})
	k = byKey(r)
	if k["flask"].Status != OK || !strings.Contains(k["flask"].Detail, "Flask of Power") {
		t.Errorf("flask on you: %+v", k["flask"])
	}
	if k["weapon"].Status != OK {
		t.Errorf("weapon enchant on you: %+v", k["weapon"])
	}
	// Nothing recommended and nothing on you: left out.
	r = Evaluate(Input{Char: snap(t, `{}`), Consumables: fromJSON[ConsumablesIn](t, `{"plans":[{"chosen":[],"kinds":[]}]}`)})
	if !skipped(r, "flask") || !skipped(r, "food") || !skipped(r, "weapon") || !skipped(r, "supplies") {
		t.Errorf("skipped %+v", r.Skipped)
	}
}

func TestSnapshotChecks(t *testing.T) {
	c := snap(t, `{ character = { level = 40 },
		equipment = { {slot=1, durability={100,100}}, {slot=2, durability={10,100}}, {slot=3} },
		bags = { {free=2,size=16}, {free=3,size=12} },
		talents = { class = { {unspent=2} }, legacy = { {unspent=1} } },
		skills = { professions = { {skillLine=171,rank=300,max=300,name="Alchemy"}, {skillLine=185,rank=1,max=75,name="Cooking"} } } }`)
	tr := fromJSON[TrainerIn](t, `{"spellbook":"export","ranks":[{"name":"Fireball","rank":4},{"name":"Frostbolt","rank":3}]}`)
	k := byKey(Evaluate(Input{Char: c, Trainer: tr}))
	if d := k["durability"]; d.Status != Bad || d.Score != 0.55 || !strings.Contains(d.Detail, "10%") {
		t.Errorf("durability %+v", d)
	}
	if b := k["bags"]; b.Status != Warn || b.Score != 5.0/FreeSlotsWanted && b.Score != 0.625 {
		t.Errorf("bags %+v", b)
	}
	if k["talents"].Status != Bad || !strings.Contains(k["talents"].Detail, "2") || !strings.Contains(k["talents"].Detail, "legacy") {
		t.Errorf("talents %+v", k["talents"])
	}
	if x := k["trainer"]; x.Status != Warn || x.Score != 0.75 || !strings.Contains(x.Detail, "Fireball rank 4") {
		t.Errorf("trainer %+v", x)
	}
	// Cooking is no primary profession: one of two slots.
	if p := k["professions"]; p.Status != Warn || p.Score != 0.5 {
		t.Errorf("professions %+v", p)
	}
	// A broken piece is bad whatever the average, and a spellbook that was not exported skips the trainer.
	c = snap(t, `{ equipment = { {slot=1, durability={0,100}}, {slot=2, durability={100,100}}, {slot=3, durability={100,100}} } }`)
	r := Evaluate(Input{Char: c, Trainer: &TrainerIn{Spellbook: "none"}})
	if d := byKey(r)["durability"]; d.Status != Bad || !strings.Contains(d.Detail, "Broken items: 1") {
		t.Errorf("broken %+v", d)
	}
	if !skipped(r, "trainer") {
		t.Error("trainer without a spellbook must be skipped")
	}
}

func TestPercentIsWeighted(t *testing.T) {
	// Talents (weight 8) are met, the trainer (weight 8) is half met: 12 of 16.
	c := snap(t, `{ talents = { class = { {unspent=0} } } }`)
	tr := &TrainerIn{Spellbook: "export", Ranks: make([]struct {
		Name string `json:"name"`
		Rank int    `json:"rank"`
	}, 4)}
	r := Evaluate(Input{Char: c, Trainer: tr})
	if r.Percent != 75 || r.Status != Warn {
		t.Errorf("percent %d status %s: %+v", r.Percent, r.Status, r.Checks)
	}
	if len(r.Checks) != 2 {
		t.Errorf("checks %d", len(r.Checks))
	}
}

func TestObjIsJSON(t *testing.T) {
	r := Evaluate(Input{Char: snap(t, `{ character = { name = "Test" } }`), Consumables: fromJSON[ConsumablesIn](t, plan)})
	b, err := pyjson.Encode(r.Obj())
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Name     string `json:"name"`
		Checks   []any  `json:"checks"`
		Shopping struct {
			Items map[string]int64 `json:"items"`
		} `json:"shopping"`
	}
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Name != "Test" || len(back.Checks) == 0 || back.Shopping.Items["3"] != 1 {
		t.Errorf("%s", b)
	}
}

// TestComputeFixture runs the whole command on the characters of the test folder.
func TestComputeFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	if os.Getenv("WOW_TOOLS_CACHE") == "" {
		t.Setenv("WOW_TOOLS_CACHE", filepath.Join(root, "scripts", "cache"))
	}
	t.Setenv("WOW_FOREVER_DIR", "")
	t.Setenv("WOW_TOOLS_LANG", "")
	wow := filepath.Join(t.TempDir(), "_forever_")
	if err := os.CopyFS(wow, os.DirFS(filepath.Join(root, "scripts", "fixtures", "forever"))); err != nil {
		t.Fatal(err)
	}
	for _, char := range []string{"Brakk", "Ilse"} {
		t.Run(char, func(t *testing.T) {
			obj, err := Compute(Options{Wow: wow, Char: char, FightSeconds: 60, TargetDelta: -1})
			if err != nil {
				t.Fatal(err)
			}
			b, _ := pyjson.Encode(obj)
			var r Report
			if err := json.Unmarshal(b, &r); err != nil {
				t.Fatal(err)
			}
			k := byKey(&r)
			for _, key := range []string{"gear", "enchants", "supplies", "durability", "bags", "talents", "trainer", "professions"} {
				if _, ok := k[key]; !ok {
					t.Errorf("no %s check (skipped: %+v)", key, r.Skipped)
				}
			}
			if r.Percent <= 0 || r.Percent >= 100 || r.Name != char {
				t.Errorf("percent %d name %q", r.Percent, r.Name)
			}
			// The shopping list is the missing supplies that have a price, and costs what they cost.
			var cost int64
			for _, s := range r.Supplies {
				if s.Missing != s.Need-min(s.Need, s.Owned) {
					t.Errorf("%s: missing %d of need %d owned %d", s.Name, s.Missing, s.Need, s.Owned)
				}
				if s.Missing > 0 && s.Price != nil {
					cost += s.Missing * *s.Price
					if r.Shopping.Items[s.ID] != s.Missing {
						t.Errorf("%s not on the list", s.Name)
					}
				}
			}
			if cost != r.Shopping.Cost {
				t.Errorf("shopping cost %d, supplies %d", r.Shopping.Cost, cost)
			}
		})
	}
	if _, err := Compute(Options{Wow: wow, Char: "Nobody"}); err == nil {
		t.Error("an unknown character must be an error")
	}
}
