package bridge

import (
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/tools/consumables"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

// consumables is app_bridge.py's "consumables": every buff group (the window hides the ones that do not help
// the class) and, with the combat engine, the consumables for a fight rated by what they add ("plans"). With
// --set value the set of a plan is the one by value: the most gain per gold an hour of fighting costs, up to
// --budget gold an hour.
func consumableSet(a *Args) consumables.Set {
	set := consumables.Set{
		Value:  a.Set == "value",
		Budget: a.Budget,
		Custom: a.Set == "custom",
		Spec:   a.Spec,
	}
	if len(a.ExcludeConsumables) > 0 {
		set.Exclude = make(map[int64]bool, len(a.ExcludeConsumables))
		for _, id := range a.ExcludeConsumables {
			set.Exclude[id] = true
		}
	}
	if len(a.SelectConsumables) > 0 {
		set.Selected = make(map[int64]bool, len(a.SelectConsumables))
		for _, id := range a.SelectConsumables {
			set.Selected[id] = true
		}
	}
	if len(a.CustomConsumables) > 0 {
		set.CustomByMetric = make(map[string]map[int64]bool, len(a.CustomConsumables))
		for metric, ids := range a.CustomConsumables {
			m := make(map[int64]bool, len(ids))
			for _, id := range ids {
				m[id] = true
			}
			set.CustomByMetric[metric] = m
		}
	}
	return set
}

func init() {
	register("consumables", func(a *Args) (*pyjson.Obj, error) {
		return consumables.Compute(a.Wow, a.Char, a.Top, true, a.Engine, a.FightSeconds, a.TargetDelta, nil, consumableSet(a))
	})
}

// fightBuffs is consumables.fight_buffs for the character of a call, as upgrades and rotations take it with
// --consumables. An error Python does not raise as a LookupError is marked upgrades.Fatal, so that upgrades
// returns it whatever --engine says.
func fightBuffs(a *Args) upgrades.FightBuffsFunc {
	set := consumableSet(a)
	return func(metric string, seconds float64, targetDelta int) (*upgrades.Consumed, error) {
		c, err := consumables.FightBuffsWithSet(a.Wow, a.Char, metric, seconds, targetDelta, set)
		if err != nil && !consumables.IsLookup(err) {
			return nil, &upgrades.Fatal{Err: err}
		}
		return c, err
	}
}
