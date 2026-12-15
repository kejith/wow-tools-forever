package bridge

import (
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

func init() { register("altgear", altgearCmd) }

// altgearCmd lists the gear of the character's alts that beats what the character wears, rated like the AH
// upgrades (same fight options), free pieces first. The pieces an alt has bound to itself come last, marked.
func altgearCmd(a *Args) (*pyjson.Obj, error) {
	o := upgrades.Options{Preview: int64(a.Preview), Profile: a.Profile, Engine: a.Engine, FightSeconds: a.FightSeconds,
		TargetDelta: a.TargetDelta, KillsPerMinute: a.KillsPerMinute, Targets: a.Targets,
		RaidPreset: a.RaidBuffs, WorldBuffs: a.WorldBuffs, MovementPct: a.Movement, PetKind: petOf(a.Pet),
		BossProfile: a.BossProfile, CustomBuffs: a.CustomBuffs, AddCount: a.Adds, AddUptimePct: a.AddUptime,
		HasHealer: a.Healer, Spec: a.Spec, Metric: a.Metric, Method: a.Method,
		Iterations: a.Iterations, Filter: a.ItemFilter(), AltGear: true}
	return upgrades.Compute(a.Wow, a.Char, nil, o)
}
