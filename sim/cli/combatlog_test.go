package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCombatlogGolden(t *testing.T) {
	wow := fixture(t)
	for _, c := range []struct {
		file string
		args []string
	}{
		{"combatlog-en.txt", []string{"--lang", "en"}},
		{"combatlog-de.txt", []string{"--lang", "de", "--gap", "3"}},
		{"combatlog-fight-en.txt", []string{"--lang", "en", "--fight", "1"}},
		{"combatlog-nomodel-de.txt", []string{"--lang", "de", "--no-model", "--fight", "2"}},
	} {
		out, code := runCmd(t, "combatlog", append([]string{"--wow", wow}, c.args...)...)
		if code != 0 {
			t.Fatalf("%s: exit %d", c.file, code)
		}
		golden(t, c.file, out)
	}
}

func TestCombatlogErrors(t *testing.T) {
	wow := fixture(t)
	// The header is printed before the fight is looked for, as the script did.
	out, code := runCmd(t, "combatlog", "--wow", wow, "--lang", "en", "--fight", "99")
	if code != 1 || !strings.HasPrefix(out, "WoWCombatLog-") {
		t.Errorf("--fight 99: exit %d, %q", code, out)
	}
	if out, code := runCmd(t, "combatlog", "--wow", wow, "--char", "Nobody"); code != 1 || out != "" {
		t.Errorf("unknown character: exit %d, %q", code, out)
	}
}

// The JSON is json.dumps(…, indent=1): the same value as the compact one, one item per line.
func TestCombatlogJSON(t *testing.T) {
	wow := fixture(t)
	out, code := runCmd(t, "combatlog", "--wow", wow, "--lang", "en", "--json", "--no-model")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.HasPrefix(out, "{\n \"file\": \"WoWCombatLog-112026_100000.txt\",\n \"modified\": ") {
		t.Errorf("not indented by one space: %.80q", out)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	if v["name"] != "Brakk" || v["model"] != false {
		t.Errorf("name %v, model %v", v["name"], v["model"])
	}
}

func TestCombatlogIndent(t *testing.T) {
	in := `{"a": [], "b": {}, "c": [1, {"d": "x, [y]: \"z\""}], "e": null}`
	want := "{\n \"a\": [],\n \"b\": {},\n \"c\": [\n  1,\n  {\n   \"d\": \"x, [y]: \\\"z\\\"\"\n  }\n ],\n \"e\": null\n}"
	if got := string(combatlogIndent([]byte(in), 1)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if !bytes.Equal(combatlogIndent([]byte("[]"), 1), []byte("[]")) {
		t.Error("empty list")
	}
}

// A log whose casts are of a lower level than the snapshot's character is rated at that level (the ranks it
// casts), and the report says so. The fixture's character is level 53; Corruption rank 4 (id 7648) is
// learned at 34.
func TestCombatlogLevelFromCasts(t *testing.T) {
	wow := fixture(t)
	src, err := filepath.Abs(filepath.Join("..", "..", "scripts", "fixtures", "forever"))
	if err != nil {
		t.Fatal(err)
	}
	dst, err := copyFixture(src)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(filepath.Dir(dst)) })
	logPath := filepath.Join(dst, "Logs", "WoWCombatLog-112026_100000.txt")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	old := []byte(`,172,"Corruption"`)
	if !bytes.Contains(data, old) {
		t.Fatal("the fixture log has no Corruption cast")
	}
	if err := os.WriteFile(logPath, bytes.ReplaceAll(data, old, []byte(`,7648,"Corruption"`)), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := runCmd(t, "combatlog", "--wow", dst, "--lang", "en", "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	note, _ := v["levelFromCasts"].(map[string]any)
	if note["fromCasts"] != float64(34) || note["snapshot"] != float64(53) || v["level"] != float64(34) {
		t.Errorf("level %v, note %v, want 34 from the casts and 53 in the snapshot", v["level"], v["levelFromCasts"])
	}
	text, _ := runCmd(t, "combatlog", "--wow", dst, "--lang", "en")
	if !strings.Contains(text, "show level 34 at least, the snapshot has level 53") {
		t.Errorf("the report does not name the level:\n%.400s", text)
	}
	// The unchanged fixture has only starter ranks: nothing to infer.
	plain, _ := runCmd(t, "combatlog", "--wow", wow, "--lang", "en", "--json")
	if strings.Contains(plain, `"levelFromCasts": {`) {
		t.Error("the unchanged fixture log must keep the snapshot's level")
	}
}
