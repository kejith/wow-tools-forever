// Package prep answers "is this character ready for the next dungeon or raid evening": a checklist that
// composes the answers of the other tools (enchants, consumables, trainer) with what the character snapshot
// holds (gear, durability, bags, talents, professions). Every check is a row with a status, a short detail and,
// where the fix has a price, its cost; the weighted share of the checks that are met is the Prep percent. The
// consumables the recommended set needs for the evening, minus what the bags and the bank hold, are the shopping
// list the app can send to the addon like the one of the consumables page.
//
// A check whose data the snapshot or a tool does not have is left out ("skipped", with the reason) and does not
// count: nothing is guessed. Not exported, hence never checked: the repair bill, the reagents of a class and
// the price of trainer spells.
package prep

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"

	"github.com/kejith/wow-tools-forever/sim/internal/game"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/snapshot"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/tools/consumables"
	"github.com/kejith/wow-tools-forever/sim/tools/enchants"
	"github.com/kejith/wow-tools-forever/sim/tools/trainer"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

// Options of Compute.
type Options struct {
	Wow, Char    string
	Spec         string
	FightSeconds float64 // the fight the consumables are rated for; default 60
	TargetDelta  int     // -1 = the tools' default
	Consumables  consumables.Set
	Evening      Evening
}

// Evening is what the supplies are counted for.
type Evening struct {
	Hours  float64 // length of the evening; default 3
	Fights int     // fights in it, for potions and runes; default 6
}

func (e Evening) withDefaults() Evening {
	if e.Hours <= 0 {
		e.Hours = DefaultEveningHours
	}
	if e.Fights <= 0 {
		e.Fights = DefaultFights
	}
	return e
}

// The evening the supplies are counted for when nobody says otherwise, and the free bag slots wanted for loot.
const (
	DefaultEveningHours = 3.0
	DefaultFights       = 6
	FreeSlotsWanted     = 8
	MaxDosesPerHour     = 2 // a timed buff is renewed at most this often an hour
)

// Input is everything Evaluate looks at. A nil tool answer means the tool did not run (the reason is in
// Unavailable) and its checks are skipped.
type Input struct {
	Char        *sv.Table
	Enchants    *EnchantsIn
	Consumables *ConsumablesIn
	Trainer     *TrainerIn
	Durations   map[int64]int64 // consumable item -> seconds its buff lasts
	Evening     Evening
	// Unavailable is why a tool gave no answer: "enchants", "consumables" or "trainer" -> reason.
	Unavailable map[string]string
}

// Compute is the bridge answer for one character: see Report.
func Compute(o Options) (*pyjson.Obj, error) {
	if o.FightSeconds <= 0 {
		o.FightSeconds = 60
	}
	files := game.FindChars(o.Wow, o.Char)
	if len(files) == 0 {
		return nil, errors.New(i18n.T("No WoW Tools Forever export found for \"{char}\".", "char", o.Char))
	}
	c, err := upgrades.LoadChar(files[0])
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errors.New(i18n.T("No WoW Tools Forever export found for \"{char}\".", "char", o.Char))
	}
	in := Input{Char: c, Evening: o.Evening, Unavailable: map[string]string{}}

	eo, err := enchants.Compute(o.Wow, o.Char, enchants.Options{Top: 1, Engine: "auto", FightSeconds: o.FightSeconds,
		TargetDelta: o.TargetDelta, KillsPerMinute: -1, Spec: o.Spec})
	if err != nil {
		in.Unavailable["enchants"] = err.Error()
	} else if in.Enchants, err = decode[EnchantsIn](eo); err != nil {
		return nil, err
	}

	set := o.Consumables
	if set.Spec == "" {
		set.Spec = o.Spec
	}
	co, err := consumables.Compute(o.Wow, o.Char, 5, false, "auto", o.FightSeconds, o.TargetDelta, nil, set)
	if err != nil {
		in.Unavailable["consumables"] = err.Error()
	} else {
		if in.Consumables, err = decode[ConsumablesIn](co); err != nil {
			return nil, err
		}
		if len(in.Consumables.Plans) == 0 {
			reason := in.Consumables.PlanNote
			if reason == "" {
				reason = i18n.T("The combat engine does not rate this class.")
			}
			in.Unavailable["consumables"] = reason
		}
		in.Durations = durations(c, o.Wow)
	}

	if to, err := trainer.Compute(c, ""); err != nil {
		in.Unavailable["trainer"] = err.Error()
	} else if in.Trainer, err = decode[TrainerIn](to); err != nil {
		return nil, err
	}

	r := Evaluate(in)
	r.Character = game.CharKey(files[0])
	return r.Obj(), nil
}

// durations are the seconds every consumable's buff lasts, from the item catalog the consumables page uses.
func durations(c *sv.Table, wow string) map[int64]int64 {
	build, locale := snapshot.ClientBuildLocale(c, wow, "")
	cat, err := consumables.LoadCatalog(build, locale)
	if err != nil || cat == nil || cat.Items == nil {
		return nil
	}
	out := map[int64]int64{}
	for _, key := range cat.Items.Keys {
		it := cat.Items.ByKey[key]
		if it == nil || it.Duration == nil || *it.Duration <= 0 {
			continue
		}
		if id, err := strconv.ParseInt(key, 10, 64); err == nil {
			out[id] = *it.Duration
		}
	}
	return out
}

// decode reads the answer of another tool through its JSON, so that only the fields the checks need are bound.
func decode[T any](o *pyjson.Obj) (*T, error) {
	b, err := pyjson.Encode(o)
	if err != nil {
		return nil, err
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func round(v float64) int { return int(math.Round(v)) }
