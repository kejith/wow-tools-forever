package bridge

import (
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/tools/combatlog"
	"github.com/kejith/wow-tools-forever/sim/tools/damage"
	"github.com/kejith/wow-tools-forever/sim/tools/healing"
	"github.com/kejith/wow-tools-forever/sim/tools/rotations"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

// rotationsCmd is app_bridge's rotations: the rotation guide. With --consumables every fight is played with
// the best set of consumables for the guide's metric.
func rotationsCmd(a *Args) (*pyjson.Obj, error) {
	var buffs upgrades.FightBuffsFunc
	if a.Consumables {
		buffs = fightBuffs(a)
	}
	return rotations.ComputeWithOpts(a.Wow, a.Char, a.FightSeconds, a.TargetDelta, a.KillsPerMinute, buffs,
		rotations.FightOpts{Spec: a.Spec, RaidPreset: a.RaidBuffs, WorldBuffs: a.WorldBuffs, MovementPct: a.Movement,
			PetKind: petOf(a.Pet), BossProfile: a.BossProfile, CustomBuffs: a.CustomBuffs,
			AddCount: a.Adds, AddUptimePct: a.AddUptime, HasHealer: a.Healer, Targets: a.Targets})
}

// petOf is the pet option as the engine takes it: "none" stays, because it is a choice (no pet, whatever buffs
// the snapshot shows), where "" lets an active Demonic Sacrifice buff decide (enginebundle.resolvePet).
func petOf(p string) string { return p }

// healingCmd is app_bridge's healing: every heal and shield rank with its numbers, which rank to use when,
// the regeneration and the stat weights.
func healingCmd(a *Args) (*pyjson.Obj, error) {
	return healing.Compute(a.Wow, a.Char, a.FightSeconds, a.TargetDelta)
}

// damageCmd is app_bridge's damage: every known damage spell with its numbers, the rotations to use and the
// stat weights.
func damageCmd(a *Args) (*pyjson.Obj, error) {
	return damage.ComputeWithOpts(a.Wow, a.Char, a.FightSeconds, a.TargetDelta, a.KillsPerMinute,
		rotations.FightOpts{Spec: a.Spec, RaidPreset: a.RaidBuffs, WorldBuffs: a.WorldBuffs, MovementPct: a.Movement,
			PetKind: petOf(a.Pet), BossProfile: a.BossProfile, CustomBuffs: a.CustomBuffs,
			AddCount: a.Adds, AddUptimePct: a.AddUptime, HasHealer: a.Healer, Targets: a.Targets})
}

// combatlogCmd is app_bridge's combatlog: what the character really did in the newest combat log (or
// --file), next to the combat model's numbers.
func combatlogCmd(a *Args) (*pyjson.Obj, error) {
	return combatlog.Compute(a.Wow, a.Char, a.File, combatlog.Gap, true)
}

// combatcoachCmd is the fight coach of the combat log page: for the whole newest log (or --file) and for each
// of its fights, what the character could do better, ranked by what it costs.
func combatcoachCmd(a *Args) (*pyjson.Obj, error) {
	return combatlog.CoachCompute(a.Wow, a.Char, a.File, combatlog.Gap, true)
}
