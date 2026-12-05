package enginebundle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/internal/tables"
)

// writeTable puts a made-up table of a made-up build into a cache folder.
func writeTable(t *testing.T, cache, name, build, locale, csv string) {
	t.Helper()
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tables.Path(cache, name, build, locale), []byte(csv), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The addon exports spellHit and meleeHit without the gear's hit rating (GetSpellHitModifier and
// GetHitModifier), so the engine's character gets it from the items' sum. Until 3.16.0 it did not: a
// character with 5% from talents and 2% on the gear was rated with 5%, and hit beyond the cap kept its
// value.
func TestStartAddsGearHit(t *testing.T) {
	const version, build, locale = "9.9.9", "1", "enUS"
	cache := filepath.Join(t.TempDir(), "cache")
	// Empty tables, so that Start does not go and fetch them; it does not read them itself.
	for _, name := range append(append([]string{}, Tables...), TrinketTables...) {
		writeTable(t, cache, name, version+"."+build, locale, "ID,X\n")
	}
	stats := sv.NewTable()
	stats.Set("spellHit", 5.0)
	stats.Set("meleeHit", 1.0)
	stats.Set("intellect", 100.0)
	ch := sv.NewTable()
	ch.Set("classFile", "MAGE")
	ch.Set("level", int64(60))
	ch.Set("stats", stats)
	client := sv.NewTable()
	client.Set("version", version)
	client.Set("build", build)
	client.Set("locale", locale)
	c := sv.NewTable()
	c.Set("character", ch)
	c.Set("client", client)

	eng, err := Start(c, Gear{MP5: 4, HP5: 3, Hit: 2}, engine.Fight{Seconds: 60}, "dps", engine.LifeTap{},
		Options{CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	got := eng.Input.Character.Stats
	if got.SpellHit != 7 || got.MeleeHit != 3 {
		t.Errorf("hit with the gear = %g spell, %g melee, want 7 and 3", got.SpellHit, got.MeleeHit)
	}
	if got.MP5 != 4 || got.HP5 != 3 {
		t.Errorf("regeneration of the gear = %g mp5, %g hp5, want 4 and 3", got.MP5, got.HP5)
	}
}

// An equippable item that carries a drink (a tankard: the spell is the drink of its level, with a
// cooldown on the item) is no trinket with mana regeneration. The drink is known by the cooldown
// category of the spell or of the item effect, as tools/consumables knows it.
func TestDrinksAreNoTrinkets(t *testing.T) {
	const build, locale = "9.9.9.2", "enUS"
	fill := func(cache string, categories bool) {
		writeTable(t, cache, "ItemXItemEffect", build, locale,
			"ID,ItemID,ItemEffectID\n1,900001,1\n2,900002,2\n3,900003,3\n4,900004,4\n")
		writeTable(t, cache, "ItemEffect", build, locale,
			"ID,TriggerType,CoolDownMSec,CategoryCoolDownMSec,SpellCategoryID,SpellID\n"+
				"1,0,600000,-1,0,9001\n"+ // the tankard: the category is on the spell only
				"2,0,300000,-1,0,9002\n"+ // a trinket with mana regeneration
				"3,0,300000,-1,59,9003\n"+ // a drink by the item effect's category
				"4,0,120000,-1,0,9004\n") // a trinket with spell damage
		writeTable(t, cache, "SpellEffect", build, locale,
			"ID,SpellID,Effect,EffectAura,EffectBasePointsF,EffectMiscValue_0,EffectTriggerSpell\n"+
				"1,9001,6,85,311,0,0\n2,9002,6,85,30,0,0\n3,9003,6,85,218,0,0\n4,9004,6,13,100,126,0\n")
		writeTable(t, cache, "SpellMisc", build, locale,
			"ID,SpellID,DurationIndex\n1,9001,1\n2,9002,1\n3,9003,1\n4,9004,1\n")
		writeTable(t, cache, "SpellDuration", build, locale, "ID,Duration\n1,20000\n")
		if categories {
			writeTable(t, cache, "SpellCategories", build, locale, "ID,SpellID,Category\n1,9001,59\n2,9004,1141\n")
		}
	}

	cache := filepath.Join(t.TempDir(), "with")
	fill(cache, true)
	cat := LoadTrinkets(cache, build, locale)
	for _, id := range []int{900001, 900003} {
		if len(cat.OnUse[id]) != 0 {
			t.Errorf("item %d is a drink, got the on-use effect %+v", id, cat.OnUse[id])
		}
	}
	if u := cat.OnUse[900002]; len(u) != 1 || u[0].StatDelta["mp5"] != 30 {
		t.Errorf("the trinket with mana regeneration: got %+v, want 30 mp5", u)
	}
	if u := cat.OnUse[900004]; len(u) != 1 || u[0].StatDelta["spDamage"] != 100 {
		t.Errorf("the trinket with spell damage: got %+v, want 100 spell damage", u)
	}

	// Without the categories nothing tells the tankard from the trinket: no regeneration from either.
	cache = filepath.Join(t.TempDir(), "without")
	fill(cache, false)
	cat = LoadTrinkets(cache, build, locale)
	for _, id := range []int{900001, 900002} {
		if len(cat.OnUse[id]) != 0 {
			t.Errorf("item %d without the categories: got %+v, want no on-use effect", id, cat.OnUse[id])
		}
	}
	if u := cat.OnUse[900004]; len(u) != 1 || u[0].StatDelta["spDamage"] != 100 {
		t.Errorf("the trinket with spell damage without the categories: got %+v", u)
	}
}
