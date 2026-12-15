package run

import (
	"fmt"
	"math"
	"sort"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/talents"
)

// bonusLossPct is how much of the healing bonus a heal rank has lost at
// this level, in percent.
func bonusLossPct(level int, sp *engine.Spell) float64 {
	return math.Round((1-engine.RankBonusShare(level, sp.Levels))*1000) / 10
}

// spellNumbers lists every known rank of every spell with an amount.
func spellNumbers(cat *catalog.Catalog, known map[int]bool, st *engine.State, tgt engine.Target) []SpellNumbers {
	var out []SpellNumbers
	for id := range known {
		sp := cat.Spells[id]
		if sp == nil || sp.Passive || (sp.Direct == nil && sp.Periodic == nil && sp.Absorb == nil) {
			continue
		}
		sh := engine.Shape(sp, st, tgt)
		n := SpellNumbers{SpellID: id, BaseID: sp.BaseID, Rank: cat.RankNumber(id), Level: sp.Levels.Spell,
			Mana: sh.ManaCost, CastSec: sh.ExecuteSec, GCDSec: sh.GCDSec, Channeled: sp.Channeled, Heal: sp.IsHeal, Periodic: sh.Ticks * sh.TickBase}
		if n.Periodic != 0 {
			n.Ticks = sh.Ticks
		}
		if sp.IsHeal {
			n.BonusLossPct = bonusLossPct(st.Level, sp)
		}
		if sp.Absorb != nil && sp.Direct == nil {
			n.Absorb = sh.DirectAvg
		} else {
			n.DirectMin = sh.DirectAvg * (1 - sh.DirectVariance/2)
			n.DirectMax = sh.DirectAvg * (1 + sh.DirectVariance/2)
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].BaseID != out[j].BaseID {
			return out[i].BaseID < out[j].BaseID
		}
		return out[i].Level < out[j].Level
	})
	return out
}

// Metrics lists what each modeled class can optimize for; the first entry
// is the default for a damage spec (enginebundle.Metrics mirrors this list).
var Metrics = map[string][]string{
	"WARLOCK": {"dps"},
	"PRIEST":  {"hps", "ttoom", "dps"},
	"MAGE":    {"dps"},
	"DRUID":   {"hps", "ttoom", "dps", "ehp", "tps"},
	"SHAMAN":  {"hps", "ttoom", "dps"},
	"PALADIN": {"hps", "ttoom", "dps", "ehp", "tps"},
	"WARRIOR": {"dps", "ehp", "tps"},
	"ROGUE":   {"dps"},
	"HUNTER":  {"dps"},
}

// regen is the mana regeneration while not casting, per second:
// base + spirit * factor, used as it is for a snapshot without the sheet's
// regeneration (Stats.SpiritRegen). Forever's character sheet reports
// 6.25 + 0.125 * spirit for every class snapshot checked (priest 110 spirit ->
// 20.0, warlock 191 -> 30.125, shaman 89 -> 17.375), so one line serves all.
var regen = map[string][2]float64{
	"WARLOCK": {6.25, 0.125},
	"PRIEST":  {6.25, 0.125},
	"MAGE":    {6.25, 0.125},
	"DRUID":   {6.25, 0.125},
	"SHAMAN":  {6.25, 0.125},
	"PALADIN": {6.25, 0.125},
	"HUNTER":  {6.25, 0.125},
}

// Supported reports whether the engine models a class yet.
func Supported(classFile string) bool {
	_, ok := Metrics[classFile]
	return ok
}

// DefaultMetric is the metric a class and spec optimize for by default.
func DefaultMetric(classFile, spec string) string {
	if h, ok := classRegistry[classFile]; ok && h.defaultMetric != nil {
		return h.defaultMetric(spec)
	}
	return "dps"
}

func metricAllowed(classFile, metric string) bool {
	for _, m := range Metrics[classFile] {
		if m == metric {
			return true
		}
	}
	return false
}

// rotations returns the rotation candidates of a class for a spec and metric.
func rotations(classFile, spec, metric string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action {
	if h, ok := classRegistry[classFile]; ok && h.rotations != nil {
		return h.rotations(spec, metric, cat, known, level)
	}
	return nil
}

func prepareClass(classFile string, cat *catalog.Catalog) {
	if h, ok := classRegistry[classFile]; ok && h.prepare != nil {
		h.prepare(cat)
	}
}

func classHealSources(classFile string, cat *catalog.Catalog, known map[int]bool, level, targets int) ([]engine.HealSource, *engine.Action) {
	if h, ok := classRegistry[classFile]; ok && h.healSources != nil {
		return h.healSources(cat, known, level, targets)
	}
	return nil, nil
}

func classAreaSpells(classFile string, cat *catalog.Catalog, known map[int]bool, level int) []*engine.Spell {
	if h, ok := classRegistry[classFile]; ok && h.areaSpells != nil {
		return h.areaSpells(cat, known, level)
	}
	return nil
}

// baseManaFromCosts reads the base mana off the game's own cost of a spell
// that costs a share of it and that no talent makes cheaper: the one with
// the biggest share, where the game's rounding matters least. 0 = no such
// spell in the export.
func baseManaFromCosts(cat *catalog.Catalog, st *engine.State, costs map[string]float64) float64 {
	best, bestPct := 0.0, 0.0
	for key, cost := range costs {
		var id int
		if _, err := fmt.Sscanf(key, "%d", &id); err != nil || cost <= 0 {
			continue
		}
		sp := cat.Spells[id]
		if sp == nil || sp.Cost.PctBase <= 0 || sp.Cost.Mana != 0 || engine.CostModified(sp, st) {
			continue
		}
		if sp.Cost.PctBase > bestPct || (sp.Cost.PctBase == bestPct && cost/(sp.Cost.PctBase/100) > best) {
			best, bestPct = cost/(sp.Cost.PctBase/100), sp.Cost.PctBase
		}
	}
	return best
}

func buildState(ch Character, mods engine.Mods) *engine.State {
	apPerStr, apPerAgi, rapPerAgi := 2.0, 0.0, 0.0
	switch ch.ClassFile {
	case "ROGUE":
		apPerStr, apPerAgi = 1.0, 1.0
	case "HUNTER":
		apPerStr, apPerAgi, rapPerAgi = 1.0, 1.0, 2.0
	case "DRUID":
		if ch.SpecOverride == "feral" {
			apPerStr, apPerAgi = 2.0, 1.0
		}
	}
	st := &engine.State{
		ClassFile:         ch.ClassFile,
		Spec:              ch.SpecOverride,
		Level:             ch.Level,
		Healing:           ch.Stats.Healing,
		Hit:               ch.Stats.SpellHit,
		Strength:          ch.Stats.Strength,
		Agility:           ch.Stats.Agility,
		Intellect:         ch.Stats.Intellect,
		Spirit:            ch.Stats.Spirit,
		AttackPower:       ch.Stats.AttackPower,
		RangedAttackPower: ch.Stats.RangedAttackPower,
		FeralAP:           ch.Stats.FeralAP,
		MeleeCrit:         ch.Stats.MeleeCrit,
		MeleeHit:          ch.Stats.MeleeHit,
		OffhandHit:        ch.Stats.OffhandHit,
		Expertise:         ch.Stats.Expertise,
		OffhandExpertise:  ch.Stats.OffhandExpertise,
		ArmorPen:          ch.Stats.ArmorPen,
		SpellPen:          ch.Stats.SpellPen,
		MeleeHastePct:     ch.Stats.MeleeHastePct,
		RangedHastePct:    ch.Stats.RangedHastePct,
		CritPerAgi:        ch.Stats.CritPerAgi,
		Armor:             ch.Stats.Armor,
		Defense:           ch.Stats.Defense,
		Dodge:             ch.Stats.Dodge,
		Parry:             ch.Stats.Parry,
		Block:             ch.Stats.Block,
		BlockValue:        ch.Stats.BlockValue,
		OverrideSPByAP:    ch.Stats.OverrideSPByAP,
		OverrideAPBySP:    ch.Stats.OverrideAPBySP,
		APPerStr:          apPerStr,
		APPerAgi:          apPerAgi,
		RAPPerAgi:         rapPerAgi,
		MP5:               ch.Stats.MP5,
		HP5:               ch.Stats.HP5,
		HealthMax:         ch.Stats.HealthMax,
		ManaMax:           ch.Stats.ManaMax,
		CritPerInt:        ch.Stats.CritPerInt,
		ManaPerInt:        ch.Stats.ManaPerInt,
		HPPerSta:          ch.Stats.HPPerSta,
		HastePct:          ch.Stats.HastePct,
		RangedCrit:        ch.Stats.RangedCrit,
		Wand:              ch.Stats.Wand,
		MainHand:          ch.Stats.MainHand,
		OffHand:           ch.Stats.OffHand,
		Ranged:            ch.Stats.Ranged,
		PetDPS:            ch.Stats.PetDPS,
		LifeTap:           ch.Stats.LifeTap,
		Mods:              mods,
		BaseMana:          ch.Stats.BaseMana,
		MainHandEnchant:   ch.WeaponEnchants.MainHand,
		OffHandEnchant:    ch.WeaponEnchants.OffHand,
	}
	if r, ok := regen[ch.ClassFile]; ok {
		st.RegenBasePS, st.RegenSpiritFactor = r[0], r[1]
	}
	// The sheet's own numbers win. The spirit regeneration is the sheet's at
	// the sheet's spirit (the formula keeps the slope for item deltas), and
	// the mana per 5 s is what the sheet regenerates while casting beyond the
	// share of the spirit regeneration the talents let through: gear and
	// buffs, so that the model's regeneration while casting is the sheet's.
	if ch.Stats.SpiritRegen > 0 {
		st.RegenBasePS = ch.Stats.SpiritRegen - st.Spirit*st.RegenSpiritFactor
		if c := ch.Stats.CastingRegen; c != nil {
			share := math.Min(100, mods.CastingRegenPct) / 100
			st.MP5 = math.Max(0, *c-ch.Stats.SpiritRegen*share) * 5
		}
	}
	for name, v := range ch.Stats.SpellDamage {
		if s := engine.SchoolByName(name); s >= 0 {
			st.SP[s] = v
		}
	}
	for name, v := range ch.Stats.SpellCrit {
		if s := engine.SchoolByName(name); s >= 0 {
			st.Crit[s] = v
		}
	}
	return st
}

// demonicSacrificeTalent is the Warlock talent (and ability) that sacrifices the demon.
const demonicSacrificeTalent = 18788

// relevant reports whether a spell could move the metric at all: damage for
// dps, healing and shields for the healer metrics, mana for every metric.
func relevant(sp *engine.Spell, metric string) (bool, string) {
	switch {
	case sp.IsHeal:
		return metric != "dps", "heal"
	case sp.Direct != nil || sp.Periodic != nil:
		return metric == "dps", "damage"
	case sp.Absorb != nil:
		return metric != "dps", "absorb"
	case sp.GivesMana:
		return true, "mana"
	}
	return false, ""
}

// coverage classifies every known spell (one entry per rank chain) and every
// talent: cast in the chosen rotation, tried in a weaker candidate, not
// modeled, or without influence on the metric.
func coverage(cat *catalog.Catalog, known map[int]bool, level int, metric string, actions []engine.Action,
	tried map[int]float64, support, unused map[int]string, ranks map[int]int, infos, setInfos []talents.Info,
	killBuffPct float64) *Coverage {
	cov := &Coverage{TalentValues: "basepoints"}
	if cat.HasTraits {
		cov.TalentValues = "tables"
	}
	bestScore := 0.0
	for _, score := range tried {
		bestScore = math.Max(bestScore, score)
	}
	inRotation := map[int]bool{}
	var rotation []*engine.Spell
	for _, a := range actions {
		if a.Spell != nil && a.Kind != "mana" && a.Kind != "proc_cast" { // mana & proc_cast are conditional
			inRotation[a.Spell.ID] = true
			rotation = append(rotation, a.Spell)
		}
	}
	castable := func(sp *engine.Spell) bool {
		return sp != nil && !sp.Passive && (sp.Direct != nil || sp.Periodic != nil || sp.Absorb != nil)
	}

	// Spells, one entry per chain: the rank the rotation casts, else the
	// best rank a candidate tried, else the highest known rank.
	chainStatus := map[int]CoverageEntry{} // chain base -> its entry
	bases := make([]int, 0, len(cat.Chains))
	for base := range cat.Chains {
		bases = append(bases, base)
	}
	sort.Ints(bases)
	for _, base := range bases {
		knownRanks := cat.KnownRanks(base, known, level)
		if len(knownRanks) == 0 {
			continue
		}
		top := knownRanks[len(knownRanks)-1]
		if top.Passive || (ranks[top.ID] > 0 && !castable(top)) {
			continue // passives and passive talents are not spells one casts
		}
		entry := func(sp *engine.Spell, status, reason string) CoverageEntry {
			return CoverageEntry{SpellID: sp.ID, Name: sp.Name, Rank: cat.RankNumber(sp.ID), Status: status, Reason: reason}
		}
		var e CoverageEntry
		found := false
		for _, sp := range knownRanks { // cast in the rotation, or supporting it
			if inRotation[sp.ID] {
				e, found = entry(sp, talents.StatusUsed, "rotation"), true
			} else if reason, ok := support[sp.ID]; ok && !found {
				e, found = entry(sp, talents.StatusUsed, reason), true
			}
		}
		if !found { // modeled, and the rotation did not need it
			for _, sp := range knownRanks {
				if reason, ok := unused[sp.ID]; ok {
					e, found = entry(sp, talents.StatusIdle, reason), true
				}
			}
		}
		if !found { // tried in a candidate that lost
			for _, sp := range knownRanks {
				if score, ok := tried[sp.ID]; ok && (!found || score > e.Value) {
					e, found = entry(sp, talents.StatusIdle, "weaker"), true
					e.Value = score
				}
			}
			// A candidate that scores what the best one does only has the
			// spell standing by (Drain Life in a fight the health lasts for).
			if found && e.Value >= bestScore*(1-1e-9) {
				e.Reason = "nogain"
			}
		}
		if !found {
			if ok, what := relevant(top, metric); ok {
				e = entry(top, talents.StatusUnmodeled, what)
			} else {
				e = entry(top, talents.StatusNone, "other")
			}
		}
		chainStatus[base] = e
		cov.Spells = append(cov.Spells, e)
	}

	// Talents. A talent that is a spell one casts (Siphon Life, Wrack)
	// follows that spell; one that changes spells is judged by whether the
	// rotation casts any of them.
	matches := func(info talents.Info, sp *engine.Spell) bool {
		if info.Bases[sp.BaseID] {
			return true
		}
		for _, m := range info.Mods {
			if m.Op == engine.OpHit && sp.IsHeal {
				continue // heals never miss
			}
			if m.Matches(sp) {
				return true
			}
		}
		return false
	}
	classifyInfo := func(info talents.Info) CoverageEntry {
		name := cat.Name(info.SpellID)
		e := CoverageEntry{SpellID: info.SpellID, Name: name, Rank: info.Rank,
			Status: info.Status, Reason: info.Reason, Unverified: info.Unverified, Note: info.Note}
		if sp := cat.Spells[info.SpellID]; castable(sp) {
			if ce, ok := chainStatus[cat.BaseOf[sp.ID]]; ok {
				e.Status, e.Reason, e.Value = ce.Status, ce.Reason, ce.Value
			}
		} else if reason, ok := support[info.SpellID]; ok {
			// A talent that is an ability a class module plays (Death Wish,
			// Arcane Power, Rage of the Farseer).
			e.Status, e.Reason = talents.StatusUsed, reason
		} else if len(info.Mods) > 0 || len(info.Bases) > 0 {
			status, reason := talents.StatusNone, "nospell"
			for _, sp := range rotation {
				if matches(info, sp) {
					status, reason = talents.StatusUsed, "mods"
					break
				}
			}
			if status != talents.StatusUsed {
				for id := range tried {
					if matches(info, cat.Spells[id]) {
						status, reason = talents.StatusIdle, "idle"
						break
					}
				}
			}
			if status == talents.StatusNone {
				for id := range known {
					sp := cat.Spells[id]
					if sp == nil || sp.Passive || !matches(info, sp) {
						continue
					}
					if ok, _ := relevant(sp, metric); ok {
						status, reason = talents.StatusUnmodeled, "notcast"
						break
					}
					reason = "othermetric"
				}
			}
			if talents.Better(status, e.Status) {
				e.Status, e.Reason = status, reason
			}
		}
		if e.Reason == "wand" && metric != "dps" {
			e.Status, e.Reason = talents.StatusNone, "othermetric"
		}
		if e.Reason == "kills" { // a buff from kills counts for the kills the fight assumes
			if e.Value = killBuffPct; killBuffPct <= 0 {
				e.Status, e.Reason = talents.StatusNone, "nokills"
			}
		}
		if e.Status != talents.StatusUsed && e.Status != talents.StatusIdle {
			e.Unverified = false // an assumption only matters where it is applied
		}
		return e
	}
	for _, info := range infos {
		cov.Talents = append(cov.Talents, classifyInfo(info))
	}
	for _, info := range setInfos {
		cov.SetBonuses = append(cov.SetBonuses, classifyInfo(info))
	}
	return cov
}
