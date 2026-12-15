package combatlog

import (
	"github.com/kejith/wow-tools-forever/sim/run"
	"os"
	"path/filepath"
	"testing"
)

func TestFindLogsNewestFirst(t *testing.T) {
	wow := t.TempDir()
	logsDir := filepath.Join(wow, "Logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p1 := filepath.Join(logsDir, "WoWCombatLog-010126_100000.txt")
	p2 := filepath.Join(logsDir, "WoWCombatLog-010226_100000.txt")
	_ = os.WriteFile(p1, []byte(""), 0o644)
	_ = os.WriteFile(p2, []byte(""), 0o644)
	got := FindLogs(wow)
	if len(got) != 2 {
		t.Fatalf("FindLogs returned %d files, want 2", len(got))
	}
}

func TestComputeOnSyntheticCombatLog(t *testing.T) {
	wow := t.TempDir()
	logsDir := filepath.Join(wow, "Logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(logsDir, "WoWCombatLog-112926_120000.txt")
	content := "" +
		"11/29 12:00:01.000  SPELL_DAMAGE,Player-1-00000001,\"Brakk\",0x511,0x0,Creature-0-1-0-0-100-1,\"Target Dummy\",0x10a28,0x0,686,\"Shadow Bolt\",0x20,Creature-0-1-0-0-100-1,0000000000000000,10000,10000,0,0,0,-1,0,0,0,0.00,0.00,0,0.00,60,500,500,-1,32,0,0,0,nil,nil,nil\n" +
		"11/29 12:00:04.000  SPELL_DAMAGE,Player-1-00000001,\"Brakk\",0x511,0x0,Creature-0-1-0-0-100-1,\"Target Dummy\",0x10a28,0x0,686,\"Shadow Bolt\",0x20,Creature-0-1-0-0-100-1,0000000000000000,9500,10000,0,0,0,-1,0,0,0,0.00,0.00,0,0.00,60,750,750,-1,32,0,0,0,1,nil,nil\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Compute(wow, "Brakk", logPath, 15, false)
	if err != nil {
		t.Fatalf("Compute failed: %v", err)
	}
	if res == nil {
		t.Fatal("Compute returned nil result")
	}
	raw, err := res.MarshalJSON()
	if err != nil || len(raw) == 0 {
		t.Fatalf("MarshalJSON failed: %v", err)
	}
}

// The level of a log comes from the ranks it casts: the highest rank level, not counting the starter ranks,
// the pet's casts nor spells the model does not know.
func TestLevelOfCasts(t *testing.T) {
	numbers := map[int64]run.SpellNumbers{
		686:   {SpellID: 686, Level: 1},
		7648:  {SpellID: 7648, Level: 34},
		11671: {SpellID: 11671, Level: 44},
		6223:  {SpellID: 6223, Level: 24},
	}
	cast := func(id int64, pet string) *event { return &event{kind: "cast", spell: id, pet: pet} }
	for _, tc := range []struct {
		name   string
		events []*event
		want   int
	}{
		{"no casts", nil, 0},
		{"only starter ranks", []*event{cast(686, "")}, 0},
		{"highest rank wins", []*event{cast(686, ""), cast(7648, ""), cast(6223, "")}, 34},
		{"the pet's cast does not count", []*event{cast(7648, ""), cast(11671, "Imp")}, 34},
		{"an unknown spell does not count", []*event{cast(99999, ""), cast(6223, "")}, 24},
		{"damage is no cast", []*event{{kind: "damage", spell: 11671}, cast(6223, "")}, 24},
	} {
		if got := LevelOfCasts(tc.events, numbers); got != tc.want {
			t.Errorf("%s: level %d, want %d", tc.name, got, tc.want)
		}
	}
}

// castPower collects the spell power of the casts that fall into a fight, once each.
func TestCastPower(t *testing.T) {
	events := []*event{
		{t: 1, kind: "cast", hpMax: 100, power: 200},
		{t: 2, kind: "damage", hpMax: 100, power: 999},
		{t: 3, kind: "cast", hpMax: 0, power: 998},
		{t: 20, kind: "cast", hpMax: 100, power: 210}, // between the fights
		{t: 31, kind: "cast", hpMax: 100, power: 220},
	}
	got := castPower(events, []span{{0, 5}, {30, 40}})
	if len(got) != 2 || got[0] != 200 || got[1] != 220 {
		t.Errorf("castPower = %v, want [200 220]", got)
	}
}

// The app names a character by its key, "Name-Realm"; the log has the name without the realm.
func TestOpenLogTakesCharacterKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "WoWCombatLog-112926_120000.txt")
	b := corruptionFight()
	if err := os.WriteFile(path, []byte(b.text()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, char := range []string{"Brakk", "Brakk-Testrealm", "brakk-other"} {
		if _, _, me, _, err := openLog("", char, path); err != nil || me.name != "Brakk" {
			t.Errorf("char %q: %v", char, err)
		}
	}
	if _, _, _, _, err := openLog("", "Ilse-Testrealm", path); err == nil {
		t.Error("another character must not match")
	}
}
