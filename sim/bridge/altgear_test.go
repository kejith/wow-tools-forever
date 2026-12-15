package bridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
)

// altgearFixture copies the anonymous test folder; edit rewrites the snapshot of one character first.
func altgearFixture(t *testing.T, edit map[string]func(string) string) string {
	t.Helper()
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	t.Setenv("WOW_TOOLS_CACHE", t.TempDir())
	t.Setenv("WOW_FOREVER_DIR", "")
	wow := filepath.Join(t.TempDir(), "_forever_")
	if err := copyFixture(filepath.Join(root, "scripts", "fixtures", "forever"), wow); err != nil {
		t.Fatal(err)
	}
	for char, fn := range edit {
		file := filepath.Join(wow, "WTF", "Account", "FIXTURE", "93", char, "SavedVariables", "WoWToolsForever.lua")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(fn(string(raw))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return wow
}

func altgearRows(t *testing.T, wow, char string) (*pyjson.Obj, []*pyjson.Obj) {
	t.Helper()
	res, err := Run("altgear", []string{"--wow", wow, "--char", char, "--engine", "off", "--lang", "en"})
	if err != nil {
		t.Fatal(err)
	}
	if e := res.Get("error"); e != nil {
		t.Fatalf("altgear: %v", e)
	}
	var rows []*pyjson.Obj
	for _, r := range res.Get("rows").([]any) {
		rows = append(rows, r.(*pyjson.Obj))
	}
	return res, rows
}

// The warlock's gear is soulbound but for one unbound piece (a bind-on-equip pair of slippers): the priest
// may use that one, everything else is rated and listed behind it as bound.
func TestAltgearFixtureSoulboundOnly(t *testing.T) {
	res, rows := altgearRows(t, altgearFixture(t, nil), "Ilse")
	if len(rows) < 2 {
		t.Fatalf("expected rated alt pieces for the priest, got %d", len(rows))
	}
	for i, r := range rows {
		free := i == 0
		if r.Get("transferable") != free || r.Get("from") != "Brakk" {
			t.Errorf("row %d %v: transferable=%v from=%v, want free=%v from the warlock", i, r.Get("name"), r.Get("transferable"), r.Get("from"), free)
		}
		if r.Get("price").(int64) != 0 || r.Get("gain").(float64) <= 0 {
			t.Errorf("%v: price/gain %v/%v", r.Get("name"), r.Get("price"), r.Get("gain"))
		}
	}
	if rows[0].Get("name") != "Spinnenseidenslipper" || rows[0].Get("source") != "bank" || rows[0].Get("best") != true {
		t.Errorf("first row = %v source %v best %v", rows[0].Get("name"), rows[0].Get("source"), rows[0].Get("best"))
	}
	if res.Get("free").(int) != 1 || res.Get("bound").(int) != len(rows)-1 {
		t.Errorf("free/bound = %v/%v for %d rows", res.Get("free"), res.Get("bound"), len(rows))
	}
}

// Without the soulbound marks the same gear is free, except what the warlock wears: equipping bound it.
func TestAltgearFixtureTradableWhenUnbound(t *testing.T) {
	unbind := func(s string) string {
		s = strings.ReplaceAll(s, "[\"bound\"] = true,\n", "")
		s = strings.ReplaceAll(s, "\"Seelengebunden\",", "\"Bindet beim Anlegen\",")
		return strings.ReplaceAll(s, "[\"bind\"] = 1,", "[\"bind\"] = 2,")
	}
	res, rows := altgearRows(t, altgearFixture(t, map[string]func(string) string{"Brakk-Düsterfels": unbind}), "Ilse")
	var carried, worn int
	for _, r := range rows {
		switch r.Get("source") {
		case "equipped":
			worn++
			if r.Get("transferable") != false {
				t.Errorf("%v: worn gear that binds on equip cannot be sent", r.Get("name"))
			}
		default:
			carried++
			if r.Get("transferable") != true {
				t.Errorf("%v: unbound bag/bank gear should be sendable", r.Get("name"))
			}
		}
	}
	if carried == 0 || worn == 0 {
		t.Fatalf("carried=%d worn=%d: expected both kinds in %d rows", carried, worn, len(rows))
	}
	if res.Get("free").(int) != carried {
		t.Errorf("free = %v, want %d", res.Get("free"), carried)
	}
	// Free pieces first.
	for i, r := range rows {
		if r.Get("transferable") == false && i < carried {
			t.Errorf("row %d (%v) is bound but listed before a free one", i, r.Get("name"))
		}
	}
}

func TestAltgearUnknownCharacter(t *testing.T) {
	res, err := Run("altgear", []string{"--wow", altgearFixture(t, nil), "--char", "Nobody", "--engine", "off"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Get("error") == nil {
		t.Error("an unknown character must answer an error")
	}
}
