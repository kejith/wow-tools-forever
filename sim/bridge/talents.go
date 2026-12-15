package bridge

import (
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/tools/rotations"
	"github.com/kejith/wow-tools-forever/sim/tools/talents"
)

func init() { register("talents", talentsCmd) }

// talentsCmd rates every talent point of the character on its gear and searches the moves of points that
// gain the most (sim/tools/talents). The fight options are the damage page's.
func talentsCmd(a *Args) (*pyjson.Obj, error) {
	return talents.Compute(talents.Options{
		Wow: a.Wow, Char: a.Char, FightSeconds: a.FightSeconds, TargetDelta: a.TargetDelta,
		KillsPerMinute: a.KillsPerMinute, Metric: a.Metric,
		Fight: rotations.FightOpts{Spec: a.Spec, RaidPreset: a.RaidBuffs, WorldBuffs: a.WorldBuffs,
			MovementPct: a.Movement, PetKind: petOf(a.Pet), BossProfile: a.BossProfile, CustomBuffs: a.CustomBuffs,
			AddCount: a.Adds, AddUptimePct: a.AddUptime, HasHealer: a.Healer, Targets: a.Targets},
	})
}
