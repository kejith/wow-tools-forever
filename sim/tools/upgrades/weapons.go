package upgrades

import (
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/run"
	"github.com/kejith/wow-tools-forever/sim/tools/enginebundle"
)

// engineWeapons names the weapons after a swap for the combat engine (enginebundle.WeaponSwapFor) and
// takes the weapons' damage per second out of the stat delta, which must not carry it a second time. A
// weapon is more than that number: its speed decides what Windfury and an instant strike do with it, and
// an off-hand weapon is a second swing timer, not more damage on the first.
//
// nil (and the delta as it is) when the swap touches no weapon slot, for a class whose weapons the engine
// does not get, and when an added item's record is unknown (an evaluation that only adds stats).
func engineWeapons(classFile string, equipped map[int64]*sv.Table, rm, addIDs []int64,
	recByID map[int64]*sv.Table, delta map[string]float64) *run.WeaponSwap {
	if !enginebundle.ModelsWeapons(classFile) {
		return nil
	}
	added := make([]*sv.Table, len(addIDs))
	for i, id := range addIDs {
		rec := recByID[id]
		if rec == nil {
			return nil
		}
		added[i] = rec
	}
	ws := enginebundle.WeaponSwapFor(equipped[16], equipped[17], rm, added)
	if ws != nil {
		delete(delta, "weaponDps")
	}
	return ws
}
