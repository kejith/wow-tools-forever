package enginebundle

import (
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/run"
)

// A spell shorter than the global cooldown occupies the (hasted) GCD, and the
// spellbook's own cast time is compared with that, not with the unhasted 1.5 s.
func TestTooltipCheckHastedGCD(t *testing.T) {
	entry := sv.NewTable()
	entry.Set("text", "Hurls a bolt for 100 damage.")
	entry.Set("castTime", 1300.0)
	book := sv.NewTable()
	book.Set(int64(7), entry)
	n := run.SpellNumbers{SpellID: 7, BaseID: 7, DirectMin: 100, DirectMax: 100, CastSec: 1.5 / 1.15, GCDSec: 1.5 / 1.15}
	got := TooltipCheck([]run.SpellNumbers{n}, book, nil)
	if got == nil || got.Checked != 1 || got.Matched != 1 {
		t.Fatalf("hasted 1.3 s cast should match: %+v", got)
	}
	n.CastSec = 1.5 // the engine still at the unhasted floor: the game's 1.3 s is what differs
	if got = TooltipCheck([]run.SpellNumbers{n}, book, nil); got.Matched != 0 {
		t.Fatalf("a GCD of 1.30 s against a cast of 1.50 s should differ: %+v", got)
	}
}
