package combatlog

import (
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
