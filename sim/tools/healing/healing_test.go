package healing

import (
	"testing"
)

func TestSupportedAndSpamOf(t *testing.T) {
	if !Supported("PRIEST") || !Supported("PALADIN") || !Supported("DRUID") || !Supported("SHAMAN") {
		t.Fatal("expected healer classes to be supported")
	}
	if Supported("WARRIOR") || Supported("ROGUE") {
		t.Fatal("expected non-healer classes not to be supported for healing")
	}
	sec, total := SpamOf(2.5, 300, 2.5, 20, 3000)
	if sec <= 0 || total <= 0 {
		t.Fatalf("expected positive spam time and casts: sec=%v total=%v", sec, total)
	}
	// Sustainable when regen >= spend/s.
	secInf, _ := SpamOf(2.5, 50, 2.5, 100, 3000)
	if secInf != 0 {
		t.Fatalf("expected sustainable spam to return 0 seconds, got %v", secInf)
	}
	if OrNil(0, 1, false) != nil {
		t.Fatal("OrNil(0) should return nil")
	}
	if OrNil(12.34, 1, false) == nil {
		t.Fatal("OrNil(12.34) should not return nil")
	}
}
