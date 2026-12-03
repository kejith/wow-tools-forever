package ingame

import (
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
)

func TestUpgradeListCustomShopping(t *testing.T) {
	english(t)
	tips := newIntDict()
	cfg := &ShoppingListConfig{
		Mode:    "custom",
		Updated: 1763400100,
		Items: map[int64]int{
			9003: 1, // from Head slot (not in package)
			9004: 1, // from review section
			9999: 1, // extra item not in computed results
		},
	}
	lookup := func(id int64) (itemMeta, bool) {
		if id == 9999 {
			return itemMeta{Name: "Custom Ring", Quality: 3, Price: int64(25000)}, true
		}
		return itemMeta{}, false
	}
	one := upgradeListWithShop(decode(t, upgradesJSON), tips, cfg, lookup)
	s := sectionsOf(one)
	// Package item 9001 is no longer shopped in custom mode.
	pkgRows := rowsOf(s["Best package for the budget"])
	if pkgRows[0].Get("shop") != nil {
		t.Fatalf("expected package item 9001 not shopped in custom mode, got %v", pkgRows[0].Get("shop"))
	}
	// Slot candidate 9003 and review item 9004 are shopped.
	headRows := rowsOf(s["Head"])
	eq(t, "head shop", headRows[0].Get("shop"), true)
	revRows := rowsOf(s["With a special effect"])
	eq(t, "review shop", revRows[0].Get("shop"), true)
	// Extra item 9999 gets its own section.
	extraRows := rowsOf(s["Selected for shopping list"])
	eq(t, "extra count", len(extraRows), 1)
	eq(t, "extra item", plain(t, extraRows[0]), `{"id": 9999, "name": "Custom Ring", "q": 3, "price": 25000, "shop": true}`)
	// shopConfig is emitted on the list.
	sc, ok := one.Get("shopConfig").(*pyjson.Obj)
	if !ok || sc == nil {
		t.Fatal("missing shopConfig on upgrade list")
	}
	eq(t, "shopConfig mode", sc.Get("mode"), "custom")
	eq(t, "shopConfig updated", sc.Get("updated"), int64(1763400100))
	itemsDict, ok := sc.Get("items").(*intDict)
	if !ok || len(itemsDict.keys) != 3 {
		t.Fatalf("unexpected shopConfig.items: %#v", sc.Get("items"))
	}
}

func TestConsumableListFightSetAndCustomShopping(t *testing.T) {
	english(t)
	withPlans := decode(t, consumablesJSON).(map[string]any)
	withPlans["plans"] = decode(t, `[{
		"metric": "dps", "unit": "DPS", "title": "Damage", "gain": 14.2,
		"chosen": [
			{"id": 13454, "name": "Greater Arcane Elixir", "quality": 1, "effect": "+35 spell power",
			 "duration": "1 h", "price": 45000, "source": "ah", "owned": 0, "active": false}
		],
		"kinds": [{
			"key": "elixir", "label": "Elixirs",
			"items": [
				{"id": 13454, "name": "Greater Arcane Elixir", "quality": 1, "effect": "+35 spell power",
				 "duration": "1 h", "price": 45000, "source": "ah", "owned": 0},
				{"id": 13457, "name": "Greater Fire Protection Potion", "quality": 1, "effect": "absorbs fire",
				 "duration": "1 h", "price": 12000, "source": "ah", "owned": 1}
			]
		}]
	}]`)

	// Auto mode with fight plans: fight set chosen + best restoring items are shopped; generic buffs are not.
	auto := consumableListWithShop(withPlans, newIntDict(), nil, nil)
	s := sectionsOf(auto)
	fightRows := rowsOf(s["Fight set"])
	eq(t, "fight set row count", len(fightRows), 1)
	eq(t, "fight set shop", fightRows[0].Get("shop"), true)
	eq(t, "fight set note", s["Fight set"].Get("note"), "+14.2 DPS")
	potions := rowsOf(s["Healing potions"])
	eq(t, "healing potion shop", potions[0].Get("shop"), true)
	// Generic buff group should not be auto-shopped when fight plans exist.
	if rowsOf(s["Intellect"])[0].Get("shop") != nil {
		t.Error("expected generic buff not auto-shopped when fight plans exist")
	}

	// Custom mode with quantities: overrides auto shop flags and passes n > 1, plus resolves plan kind item.
	cfg := &ShoppingListConfig{
		Mode:    "custom",
		Updated: 1763400200,
		Items: map[int64]int{
			3928:  10, // Superior Healing Potion
			13454: 2,  // Greater Arcane Elixir (from fight set)
			13457: 5,  // Greater Fire Protection Potion (from plan kinds, not in sections yet)
		},
	}
	custom := consumableListWithShop(withPlans, newIntDict(), cfg, nil)
	cs := sectionsOf(custom)
	eq(t, "custom elixir", []any{rowsOf(cs["Fight set"])[0].Get("shop"), rowsOf(cs["Fight set"])[0].Get("n")},
		[]any{true, int64(2)})
	eq(t, "custom potion", []any{rowsOf(cs["Healing potions"])[0].Get("shop"), rowsOf(cs["Healing potions"])[0].Get("n")},
		[]any{true, int64(10)})
	extra := rowsOf(cs["Selected for shopping list"])
	eq(t, "extra consumable count", len(extra), 1)
	eq(t, "extra consumable id/n/shop", []any{extra[0].Get("id"), extra[0].Get("n"), extra[0].Get("shop")},
		[]any{int64(13457), int64(5), true})

	// Ensure Lua serialization produces valid syntax for shopConfig with int keys.
	p := &Payload{Generated: 100, Locale: "enUS", Names: []string{"Tester"}, Chars: map[string]*Char{
		"Tester": {Level: int64(46), Lists: []*pyjson.Obj{custom}, Tips: newIntDict(), Vendor: newIntDict()}}}
	p.Hash = Digest(p)
	luaText, err := ToLua(p)
	if err != nil {
		t.Fatalf("ToLua: %v", err)
	}
	if !strings.Contains(luaText, "shopConfig =") || !strings.Contains(luaText, "[3928] = 10") {
		t.Fatalf("unexpected Lua output:\n%s", luaText)
	}
}
