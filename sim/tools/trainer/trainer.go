// Package trainer answers "what could this character learn at the class trainer right now": spell ranks of the
// character's level that the exported spellbook does not have, and what each of them adds in the combat model. The
// list covers the trainable class spells the combat catalog knows (damage, healing and the self buffs it models);
// quest rewards, pet spells and profession recipes are not part of it.
package trainer

import (
	"fmt"
	"sort"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/run"
	"github.com/kejith/wow-tools-forever/sim/tools/enginebundle"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

// Compute is the bridge answer for one character export:
//
//	{level, class, metric, unit, base, total, totalPct, spellbook: "export"|"none",
//	 ranks: [{id, name, rank, knownRank, level, gain, gainPct}], others: [{id, name, rank, level}]}
//
// ranks are higher ranks of spells the character knows, best gain first; others are spells of the level the
// character has no rank of (some of them are quest rewards, so they are only listed).
func Compute(c *sv.Table, cacheDir string) (*pyjson.Obj, error) {
	ch := c.Tab("character")
	classFile := ch.Str("classFile")
	lv, _ := ch.Num("level")
	level := int(lv)
	_, totals := upgrades.EquippedStats(c, nil)
	fight := engine.Fight{Seconds: 60, TargetDelta: 3, KillsPerMinute: -1}
	eng, err := enginebundle.Start(c, totals.Gear(), fight, "", engine.LifeTap{}, enginebundle.Options{CacheDir: cacheDir})
	if err != nil {
		return nil, err
	}
	in := eng.Input
	out := pyjson.New("level", level, "class", classFile, "spellbook", "none", "ranks", []any{}, "others", []any{})
	if len(in.Character.Spellbook) == 0 { // without an exported spellbook everything would look missing
		return out, nil
	}
	out.Set("spellbook", "export")
	cat, err := catalog.Build(in.CacheDir, in.Build, in.Locale, classFile)
	if err != nil {
		return nil, err
	}
	known := map[int]bool{}
	for _, id := range in.Character.Spellbook {
		known[id] = true
	}
	// One gain per spell: all missing ranks of it, played together.
	best := map[int]catalog.TrainerSpell{}
	ids := map[int][]int{}
	var others []any
	for _, m := range cat.MissingTrainerSpells(level, known) {
		if !m.Upgrade {
			others = append(others, pyjson.New("id", m.ID, "name", cat.Name(m.ID), "rank", m.Rank, "level", m.Level))
			continue
		}
		ids[m.Base] = append(ids[m.Base], m.ID)
		if b, ok := best[m.Base]; !ok || m.Rank > b.Rank {
			best[m.Base] = m
		}
	}
	base := run.Run(in)
	if base.Error != "" || base.Baseline == nil {
		return nil, fmt.Errorf("%s", base.Error)
	}
	value := func(extra []int) float64 {
		cp := in
		cp.Character.Spellbook = append(append([]int(nil), in.Character.Spellbook...), extra...)
		o := run.Run(cp)
		if o.Error != "" || o.Baseline == nil {
			return base.Baseline.Value
		}
		return o.Baseline.Value
	}
	type row struct {
		m    catalog.TrainerSpell
		gain float64
	}
	var rows []row
	var all []int
	for b, m := range best {
		all = append(all, ids[b]...)
		rows = append(rows, row{m, value(ids[b]) - base.Baseline.Value})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].gain != rows[j].gain {
			return rows[i].gain > rows[j].gain
		}
		return rows[i].m.Level > rows[j].m.Level
	})
	pct := func(g float64) float64 {
		if base.Baseline.Value <= 0 {
			return 0
		}
		return g / base.Baseline.Value * 100
	}
	list := []any{}
	for _, r := range rows {
		list = append(list, pyjson.New("id", r.m.ID, "name", cat.Name(r.m.ID), "rank", r.m.Rank, "knownRank", r.m.KnownRank,
			"level", r.m.Level, "gain", r.gain, "gainPct", pct(r.gain)))
	}
	total := value(all) - base.Baseline.Value
	unit := "DPS"
	if base.Baseline.Metric == "hps" {
		unit = "HPS"
	}
	out.Set("ranks", list)
	if others == nil {
		others = []any{}
	}
	out.Set("others", others)
	out.Set("metric", base.Baseline.Metric)
	out.Set("unit", unit)
	out.Set("base", base.Baseline.Value)
	out.Set("total", total)
	out.Set("totalPct", pct(total))
	return out, nil
}
