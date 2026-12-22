package upgrades

import (
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

// compareName are the stats of the comparison table under their full names, in the order of the table.
var compareName = []struct{ key, alias, name string }{
	{"damage_per_second", "", i18n.Mark("Weapon DPS")},
	{"spell_power", "", i18n.Mark("Spell power")},
	{"spell_damage_done", "", i18n.Mark("Spell damage")},
	{"spell_healing_done", "", i18n.Mark("Healing")},
	{"shadow_damage_done", "", i18n.Mark("Shadow damage")},
	{"fire_damage_done", "", i18n.Mark("Fire damage")},
	{"frost_damage_done", "", i18n.Mark("Frost damage")},
	{"arcane_damage_done", "", i18n.Mark("Arcane damage")},
	{"nature_damage_done", "", i18n.Mark("Nature damage")},
	{"holy_damage_done", "", i18n.Mark("Holy damage")},
	{"attack_power", "", i18n.Mark("Attack power")},
	{"ranged_attack_power", "", i18n.Mark("Ranged attack power")},
	{"feral_attack_power", "", i18n.Mark("Feral attack power")},
	{"strength", "", i18n.Mark("Strength")},
	{"agility", "", i18n.Mark("Agility")},
	{"stamina", "", i18n.Mark("Stamina")},
	{"intellect", "", i18n.Mark("Intellect")},
	{"spirit", "", i18n.Mark("Spirit")},
	{"hit_rating", "", i18n.Mark("Hit rating")},
	{"crit_rating", "", i18n.Mark("Crit rating")},
	{"haste_rating", "", i18n.Mark("Haste rating")},
	{"melee_haste_rating", "", i18n.Mark("Melee haste")},
	{"expertise_rating", "", i18n.Mark("Expertise")},
	{"spell_penetration", "", i18n.Mark("Spell penetration")},
	{"mana_regeneration", "", i18n.Mark("Mana per 5 sec.")},
	{"health_regen", "", i18n.Mark("Health per 5 sec.")},
	{"armor", "", i18n.Mark("Armor")},
	{"defense_skill_rating", "", i18n.Mark("Defense")},
	{"dodge_rating", "", i18n.Mark("Dodge")},
	{"parry_rating", "", i18n.Mark("Parry")},
	{"block_rating", "", i18n.Mark("Block")},
	{"block_value", "", i18n.Mark("Block value")},
	{"fire_resistance", "resistance2_name", i18n.Mark("Fire Resistance")},
	{"nature_resistance", "resistance3_name", i18n.Mark("Nature Resistance")},
	{"frost_resistance", "resistance4_name", i18n.Mark("Frost Resistance")},
	{"shadow_resistance", "resistance5_name", i18n.Mark("Shadow Resistance")},
	{"arcane_resistance", "resistance6_name", i18n.Mark("Arcane Resistance")},
	{"spell_resistance_all_schools", "", i18n.Mark("All Resistances")},
}

// compareStats lists every stat the new item or the items it replaces have, with the sum of what is worn and
// the value of the new item.
func compareStats(item *sv.Table, worn []*sv.Table) []any {
	fresh := statValues(item)
	old := make([]map[string]any, len(worn))
	for i, w := range worn {
		old[i] = statValues(w)
	}
	value := func(stats map[string]any, key, alias string) float64 {
		if v, ok := sv.Num(stats[key]); ok {
			return v
		}
		v, _ := sv.Num(stats[alias])
		return v
	}
	var rows []any
	for _, n := range compareName {
		before := 0.0
		for _, o := range old {
			before += value(o, n.key, n.alias)
		}
		after := value(fresh, n.key, n.alias)
		if before == 0 && after == 0 {
			continue
		}
		rows = append(rows, pyjson.New("stat", i18n.T(n.name), "old", pyfmt.Round(before, 1), "new", pyfmt.Round(after, 1)))
	}
	return rows
}
