package talents

import (
	"math"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/catalog"
)

func TestSheetChange(t *testing.T) {
	cat, err := catalog.Build("../testdata", "9.9.9.9", "xxXX", "WARLOCK")
	if err != nil {
		t.Fatal(err)
	}
	delta, unsupported, err := SheetChange(cat, map[int]int{7778: 1}, map[int]int{7778: 0}, Sheet{})
	if err != nil {
		t.Fatal(err)
	}
	if len(unsupported) != 0 {
		t.Errorf("unsupported = %v", unsupported)
	}
	if got := delta["spellHit"]; math.Abs(got+1) > 1e-9 || len(delta) != 1 {
		t.Errorf("taking the hit talent away: %v", delta)
	}
	// the other way round gives the opposite
	back, _, err := SheetChange(cat, map[int]int{7778: 0}, map[int]int{7778: 1}, Sheet{})
	if err != nil {
		t.Fatal(err)
	}
	if got := back["spellHit"]; math.Abs(got-1) > 1e-9 {
		t.Errorf("giving it back: %v", back)
	}
	// no change, no delta
	same, _, err := SheetChange(cat, map[int]int{7778: 1}, map[int]int{7778: 1}, Sheet{})
	if err != nil || len(same) != 0 {
		t.Errorf("unchanged ranks: %v %v", same, err)
	}
}
