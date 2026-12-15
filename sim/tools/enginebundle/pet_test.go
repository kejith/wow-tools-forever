package enginebundle

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

// snapshotWith is a made-up snapshot of a character of a class with the listed buffs active.
func snapshotWith(classFile string, buffIDs ...int) *sv.Table {
	stats := sv.NewTable()
	stats.Set("intellect", 100.0)
	ch := sv.NewTable()
	ch.Set("classFile", classFile)
	ch.Set("level", int64(60))
	ch.Set("stats", stats)
	buffs := sv.NewTable()
	for i, id := range buffIDs {
		b := sv.NewTable()
		b.Set("id", int64(id))
		b.Set("name", "Buff")
		buffs.Set(int64(i+1), b)
	}
	ch.Set("buffs", buffs)
	client := sv.NewTable()
	client.Set("version", "9.9.9")
	client.Set("build", "1")
	client.Set("locale", "enUS")
	c := sv.NewTable()
	c.Set("character", ch)
	c.Set("client", client)
	return c
}

func startPet(t *testing.T, c *sv.Table, pet string) *Engine {
	t.Helper()
	cache := filepath.Join(t.TempDir(), "cache")
	for _, name := range append(append([]string{}, Tables...), TrinketTables...) {
		writeTable(t, cache, name, "9.9.9.1", "enUS", "ID,X\n")
	}
	eng, err := Start(c, Gear{}, engine.Fight{Seconds: 60, PetKind: pet}, "dps", engine.LifeTap{}, Options{CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	return eng
}

// A warlock who sacrificed the demon is rated sacrificed, with the school of the buff, and the audit says so.
func TestSacrificeBuffIsDetected(t *testing.T) {
	for _, tc := range []struct {
		buffs []int
		want  engine.PetKind
		line  string
	}{
		{[]int{11734, 18789}, engine.PetSacrificeShadow, "pet: sacrificed (buff 18789 active), +15% shadow damage"},
		{[]int{18791}, engine.PetSacrificeFire, "pet: sacrificed (buff 18791 active), +15% fire damage"},
		{[]int{18792}, engine.PetSacrificeOther, "pet: sacrificed (buff 18792 active), no damage bonus"},
		{[]int{18792, 18789}, engine.PetSacrificeShadow, "pet: sacrificed (buff 18789 active), +15% shadow damage"},
	} {
		eng := startPet(t, snapshotWith("WARLOCK", tc.buffs...), "")
		if got := engine.PetKind(eng.Input.Fight.PetKind); got != tc.want || eng.PetSource != PetFromBuff {
			t.Errorf("buffs %v: pet %q from %q, want %q from the buff", tc.buffs, got, eng.PetSource, tc.want)
		}
		if got := eng.PetAssumption(); got != tc.line {
			t.Errorf("buffs %v: assumption %q, want %q", tc.buffs, got, tc.line)
		}
	}
}

// Without the buff nothing changes: no pet, and the audit calls it an assumption. Another class's buffs and
// a buff that only looks similar are not read.
func TestNoSacrificeBuffKeepsTheDefault(t *testing.T) {
	eng := startPet(t, snapshotWith("WARLOCK", 11734, 5784), "")
	if eng.Input.Fight.PetKind != "" || eng.PetSource != "" {
		t.Errorf("pet %q from %q without a sacrifice buff, want the default", eng.Input.Fight.PetKind, eng.PetSource)
	}
	if got := eng.PetAssumption(); got != "pet: none (assumed)" {
		t.Errorf("assumption %q", got)
	}
	if eng := startPet(t, snapshotWith("WARLOCK"), ""); eng.Input.Fight.PetKind != "" {
		t.Errorf("a snapshot without buffs got pet %q", eng.Input.Fight.PetKind)
	}
	mage := startPet(t, snapshotWith("MAGE", 18789), "")
	if mage.Input.Fight.PetKind != "" || mage.PetAssumption() != "" {
		t.Errorf("a mage with the id got pet %q, line %q", mage.Input.Fight.PetKind, mage.PetAssumption())
	}
}

// A pet the caller names wins over the buff, "none" included.
func TestChosenPetBeatsTheSacrificeBuff(t *testing.T) {
	c := snapshotWith("WARLOCK", 18789)
	for pet, want := range map[string]string{
		"imp": "imp", "succubus": "succubus", "felhunter": "felhunter", "sacrifice": "sacrifice",
		"sacrifice-fire": "sacrifice-fire", "none": "", "None": "",
	} {
		eng := startPet(t, c, pet)
		if eng.Input.Fight.PetKind != want || eng.PetSource != PetFromChoice {
			t.Errorf("pet %q: kind %q from %q, want %q from the choice", pet, eng.Input.Fight.PetKind, eng.PetSource, want)
		}
		if !strings.Contains(eng.PetAssumption(), "(chosen)") {
			t.Errorf("pet %q: assumption %q does not say it was chosen", pet, eng.PetAssumption())
		}
	}
	// "none" is no pet: the evaluated fight must not carry the marker on.
	if got := startPet(t, c, "none").Fight.PetKind; got != "" {
		t.Errorf("Engine.Fight.PetKind = %q for none", got)
	}
}

// The buff ids and their schools come from the client's tables, not from memory: aura 79 (damage done in
// percent) with the school mask of the +15% that Demonic Sacrifice gives. Skipped without the DB2 cache.
func TestSacrificeBuffsMatchDB2(t *testing.T) {
	dir := os.Getenv("WOW_TOOLS_CACHE")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "..", "..", "scripts", "cache"))
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "SpellEffect-*.csv"))
	sort.Strings(matches)
	if len(matches) == 0 {
		t.Skip("Forever DB2 cache not present")
	}
	build := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(matches[len(matches)-1]), "SpellEffect-"), ".csv")
	cat, err := catalog.Build(dir, build, "enUS", "WARLOCK")
	if err != nil {
		t.Skipf("catalog of build %s: %v", build, err)
	}
	for id, kind := range SacrificeBuffs {
		var mask int
		for _, a := range cat.Auras[id] {
			if a.Aura == 79 && a.BP == 15 {
				mask |= a.Misc0
			}
		}
		var want int
		switch kind {
		case engine.PetSacrificeShadow:
			want = 1 << engine.Shadow
		case engine.PetSacrificeFire:
			want = 1 << engine.Fire
		}
		if mask != want {
			t.Errorf("buff %d (%s) raises school mask %d by 15%%, want %d", id, cat.Name(id), mask, want)
		}
	}
}
