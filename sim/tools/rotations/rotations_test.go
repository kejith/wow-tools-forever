package rotations

import (
	"testing"

	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func TestClockAndFightObj(t *testing.T) {
	if got := Clock(45); got != "45 s" {
		t.Fatalf("Clock(45) = %q, want 45 s", got)
	}
	if got := Clock(144); got != "2:24 min" {
		t.Fatalf("Clock(144) = %q, want 2:24 min", got)
	}
	obj := FightObj(engine.Fight{Seconds: 90, TargetDelta: 3, KillsPerMinute: 2})
	if obj == nil {
		t.Fatal("FightObj returned nil")
	}
	raw, err := obj.MarshalJSON()
	if err != nil || len(raw) == 0 {
		t.Fatalf("FightObj MarshalJSON failed: %v", err)
	}
}

func TestLabelerAndCharHelpers(t *testing.T) {
	ch := sv.NewTable()
	ch.Set("name", "Testlock")
	ch.Set("level", int64(60))
	ch.Set("classFile", "WARLOCK")
	if Name(ch, "fallback") != "Testlock" {
		t.Fatalf("Name = %q", Name(ch, "fallback"))
	}
	if Class(ch) != "WARLOCK" {
		t.Fatalf("Class = %q", Class(ch))
	}
	if Level(ch) != int64(60) {
		t.Fatalf("Level = %v", Level(ch))
	}
	lbl := NewLabeler(nil)
	if got := lbl(0, "Fallback", 0); got != "Fallback" {
		t.Fatalf("Labeler fallback = %q", got)
	}
	if got := lbl(0, "Shadow Bolt", 10); got != "Shadow Bolt (Rank 10)" {
		t.Fatalf("Labeler with rank = %q", got)
	}
}
