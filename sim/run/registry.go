package run

import (
	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/classes/druid"
	"github.com/kejith/wow-tools-forever/sim/classes/hunter"
	"github.com/kejith/wow-tools-forever/sim/classes/mage"
	"github.com/kejith/wow-tools-forever/sim/classes/paladin"
	"github.com/kejith/wow-tools-forever/sim/classes/priest"
	"github.com/kejith/wow-tools-forever/sim/classes/rogue"
	"github.com/kejith/wow-tools-forever/sim/classes/shaman"
	"github.com/kejith/wow-tools-forever/sim/classes/warlock"
	"github.com/kejith/wow-tools-forever/sim/classes/warrior"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// classHandler centralizes every class-specific hook so adding or updating a
// class lives in one registry entry instead of scattered switches across sim/run.
type classHandler struct {
	defaultMetric func(spec string) string
	prepare       func(cat *catalog.Catalog)
	rotations     func(spec, metric string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action
	choices       func(spec string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices
	healSources   func(cat *catalog.Catalog, known map[int]bool, level, targets int) ([]engine.HealSource, *engine.Action)
	areaSpells    func(cat *catalog.Catalog, known map[int]bool, level int) []*engine.Spell
	selfBuffs     func(cat *catalog.Catalog, known map[int]bool, level int, st *engine.State, talentMods *engine.Mods, support map[int]string)
	cooldowns     []engine.OnUseEffect
}

var classRegistry = map[string]classHandler{
	"WARLOCK": {
		prepare:   warlock.Prepare,
		rotations: func(_, _ string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action { return warlock.Rotations(cat, known, level) },
		choices:   func(_ string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices { return warlock.Choices(cat, known, level, enemies) },
		areaSpells: warlock.AreaSpells,
		selfBuffs: func(cat *catalog.Catalog, known map[int]bool, level int, st *engine.State, _ *engine.Mods, support map[int]string) {
			hp5, armor := warlock.ArmorRegen(cat, known, level)
			st.HP5 += hp5
			if armor != nil && hp5 > 0 {
				support[armor.ID] = "buff"
			}
			if tap := cat.BestRank(warlock.LifeTap, known, level); tap != nil && st.LifeTap.ManaPerCast > 0 {
				support[tap.ID] = "regen"
			}
		},
	},
	"PRIEST": {
		defaultMetric: func(spec string) string {
			if spec != "shadow" {
				return "hps"
			}
			return "dps"
		},
		prepare:     priest.Prepare,
		rotations:   func(_, metric string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action { return priest.Rotations(metric, cat, known, level) },
		choices:     func(_ string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices { return priest.Choices(cat, known, level, enemies) },
		healSources: priest.HealSources,
		areaSpells:  priest.AreaSpells,
	},
	"MAGE": {
		prepare:    mage.Prepare,
		rotations:  func(_, _ string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action { return mage.Rotations(cat, known, level) },
		choices:    func(_ string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices { return mage.Choices(cat, known, level, enemies) },
		areaSpells: mage.AreaSpells,
		selfBuffs: func(cat *catalog.Catalog, known map[int]bool, level int, st *engine.State, talentMods *engine.Mods, support map[int]string) {
			regenPct, armor := mage.ArmorRegen(cat, known, level)
			if armor != nil && regenPct > 0 {
				st.Mods.CastingRegenPct += regenPct
				talentMods.CastingRegenPct += regenPct
				support[armor.ID] = "buff"
			}
		},
		cooldowns: []engine.OnUseEffect{
			{Name: "Arcane Power", SpellID: 12042, CooldownSec: 180, DurationSec: 15, DamagePct: 30, CostPct: 30},
		},
	},
	"DRUID": {
		defaultMetric: func(spec string) string {
			if spec == "restoration" {
				return "hps"
			}
			return "dps"
		},
		prepare:     druid.Prepare,
		rotations:   druid.RotationsForSpec,
		choices:     druid.ChoicesForSpec,
		healSources: druid.HealSources,
		areaSpells:  druid.AreaSpells,
	},
	"SHAMAN": {
		defaultMetric: func(spec string) string {
			if spec == "restoration" {
				return "hps"
			}
			return "dps"
		},
		prepare:     shaman.Prepare,
		rotations:   shaman.RotationsForSpec,
		choices:     shaman.ChoicesForSpec,
		healSources: shaman.HealSources,
		areaSpells:  shaman.AreaSpells,
		selfBuffs:   shaman.SelfBuffs,
		cooldowns: []engine.OnUseEffect{
			// The talent's spell text: attack speed +30% for 25 s, 3 min cooldown.
			{Name: "Rage of the Farseer", SpellID: shaman.RageOfTheFarseer, CooldownSec: 180, DurationSec: 25,
				StatDelta: map[string]float64{"meleeHaste": 30}},
		},
	},
	"PALADIN": {
		defaultMetric: func(spec string) string {
			if spec == "holy" {
				return "hps"
			}
			return "dps"
		},
		prepare:     paladin.Prepare,
		rotations:   paladin.RotationsForSpec,
		choices:     paladin.ChoicesForSpec,
		healSources: paladin.HealSources,
		areaSpells:  paladin.AreaSpells,
		selfBuffs: func(cat *catalog.Catalog, known map[int]bool, level int, st *engine.State, talentMods *engine.Mods, support map[int]string) {
			if seal, sp := paladin.SealProc(cat, known, level, st.MainHand, st.SP[engine.Holy]); seal != nil {
				st.Mods.Procs = append(st.Mods.Procs, *seal)
				talentMods.Procs = append(talentMods.Procs, *seal)
				support[sp.ID] = "buff"
			}
		},
		cooldowns: []engine.OnUseEffect{
			{Name: "Avenging Wrath", SpellID: 407788, CooldownSec: 180, DurationSec: 20, DamagePct: 30},
		},
	},
	"WARRIOR": {
		prepare:    warrior.Prepare,
		rotations:  warrior.RotationsForSpec,
		choices:    func(_ string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices { return warrior.Choices(cat, known, level, enemies) },
		areaSpells: warrior.AreaSpells,
		cooldowns: []engine.OnUseEffect{
			{Name: "Death Wish", SpellID: 12328, CooldownSec: 180, DurationSec: 30, DamagePct: 20},
		},
	},
	"ROGUE": {
		prepare:   rogue.Prepare,
		rotations: func(_, _ string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action { return rogue.Rotations(cat, known, level) },
		choices:   func(_ string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices { return rogue.Choices(cat, known, level, enemies) },
		selfBuffs: func(cat *catalog.Catalog, known map[int]bool, level int, st *engine.State, talentMods *engine.Mods, support map[int]string) {
			hastePct, snd := rogue.SliceAndDiceHaste(cat, known, level)
			if snd != nil && hastePct > 0 {
				st.MeleeHastePct += hastePct
				support[snd.ID] = "buff"
			}
			if poison := rogue.InstantPoisonProc(level); poison != nil {
				st.Mods.Procs = append(st.Mods.Procs, *poison)
				talentMods.Procs = append(talentMods.Procs, *poison)
			}
		},
		cooldowns: []engine.OnUseEffect{
			{Name: "Blade Flurry", SpellID: 13877, CooldownSec: 120, DurationSec: 15, HastePct: 20},
			{Name: "Adrenaline Rush", SpellID: 13750, CooldownSec: 300, DurationSec: 15, EnergyRegenX: 1.0},
		},
	},
	"HUNTER": {
		prepare:    hunter.Prepare,
		rotations:  func(_, _ string, cat *catalog.Catalog, known map[int]bool, level int) [][]engine.Action { return hunter.Rotations(cat, known, level) },
		choices:    func(_ string, cat *catalog.Catalog, known map[int]bool, level, enemies int) engine.Choices { return hunter.Choices(cat, known, level, enemies) },
		areaSpells: hunter.AreaSpells,
		cooldowns: []engine.OnUseEffect{
			{Name: "Rapid Fire", SpellID: 3045, CooldownSec: 300, DurationSec: 15, HastePct: 40},
		},
	},
}
