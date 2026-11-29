package enginebundle

import (
	"testing"

	"github.com/kejith/wow-tools-forever/sim/engine"
)

func TestCuratedProcsAndSwapEffects(t *testing.T) {
	cat := &TrinketCatalog{
		OnUse:        map[int][]engine.OnUseEffect{},
		Procs:        map[int][]engine.ProcEffect{},
		EnchantProcs: map[int][]engine.ProcEffect{},
	}
	cat.applyCurated()

	// Curated trinkets: ToEP (18820), Hand of Justice (11815), Crusader enchant (20034).
	if !cat.HasEffects(18820) || len(cat.OnUse[18820]) == 0 {
		t.Fatalf("expected curated OnUse for Talisman of Ephemeral Power (18820)")
	}
	if !cat.HasEffects(11815) || len(cat.Procs[11815]) == 0 {
		t.Fatalf("expected curated Proc for Hand of Justice (11815)")
	}
	if len(cat.EnchantProcs[20034]) == 0 {
		t.Fatalf("expected curated EnchantProc for Crusader (20034)")
	}

	eq := map[int64]int64{13: 12930, 14: 11815} // Briarwood Reed (no proc) + HoJ
	// Swapping a non-proc ring should report changed=false.
	if _, _, ch := cat.SwapEffects(eq, []int64{11}, []int64{19147}); ch {
		t.Fatalf("non-proc swap should report changed=false")
	}
	// Swapping slot 13 for ToEP should keep HoJ proc and add ToEP OnUse.
	procs, onUse, ch := cat.SwapEffects(eq, []int64{13}, []int64{18820})
	if !ch || len(procs) != 1 || len(onUse) != 1 {
		t.Fatalf("expected changed=true, 1 proc (HoJ), 1 onUse (ToEP); got ch=%v procs=%d onUse=%d", ch, len(procs), len(onUse))
	}
	// Removing HoJ (slot 14) for a static trinket should clear procs.
	procs2, onUse2, ch2 := cat.SwapEffects(eq, []int64{14}, []int64{19379})
	if !ch2 || len(procs2) != 0 || len(onUse2) != 0 {
		t.Fatalf("removing HoJ should yield changed=true, 0 procs, 0 onUse; got ch=%v procs=%d onUse=%d", ch2, len(procs2), len(onUse2))
	}
}
