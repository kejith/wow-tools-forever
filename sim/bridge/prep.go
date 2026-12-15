package bridge

import (
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/tools/prep"
)

func init() { register("prep", prepCmd) }

// prepCmd is the readiness checklist for the next dungeon or raid evening (sim/tools/prep). The consumables
// of the evening follow the consumables page: its exclusions and its fight.
func prepCmd(a *Args) (*pyjson.Obj, error) {
	return prep.Compute(prep.Options{Wow: a.Wow, Char: a.Char, Spec: a.Spec, FightSeconds: a.FightSeconds,
		TargetDelta: a.TargetDelta, Consumables: consumableSet(a)})
}
