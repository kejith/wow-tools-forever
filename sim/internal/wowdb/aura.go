// Package wowdb holds shared WoW DB2 effect, aura, and combat-rating constants
// together with stat-aura decoding and weight-scale conversion shared across
// sim/enchants, sim/itemsets, and sim/talents.
package wowdb

// Rating-to-percent conversion factors for Aura 189 (MOD_RATING) at level 60.
const (
	HitRatingPerPct  = 10.0
	CritRatingPerPct = 14.0
)

// SpellEffect.Effect IDs.
const (
	EffApplyAura          = 6
	EffApplyAreaAuraParty = 35
	EffEnchantItem        = 53
)

// SpellEffect.EffectAura IDs.
const (
	AuraModDamageDone      = 13
	AuraModResistance      = 22
	AuraPeriodicTrigger    = 23
	AuraModStat            = 29
	AuraModSkill           = 30
	AuraModMoveSpeed       = 31
	AuraModHealth          = 34
	AuraModPower           = 35
	AuraProcTriggerSpell   = 42
	AuraProcTriggerDamage  = 43
	AuraModParry           = 47
	AuraModDodge           = 49
	AuraModBlock           = 51
	AuraModCrit            = 52
	AuraModHit             = 54
	AuraModSpellHit        = 55
	AuraModSpellCrit       = 57
	AuraModCastSpeed       = 65
	AuraModSpellCritSchool = 71
	AuraModCostSchoolPct   = 72
	AuraModDamagePctDone   = 79
	AuraModPowerRegen      = 85
	AuraModDamagePctTaken  = 87
	AuraModAttackPower     = 99
	AuraAddFlatModifier    = 107
	AuraAddPctModifier     = 108
	AuraModSpellPen        = 123
	AuraModRangedAP        = 124
	AuraModManaRegenCast   = 134
	AuraModHealingDone     = 135
	AuraModTotalStatPct    = 137
	AuraModHealthRegen     = 161
	AuraSpellDamageOfStat  = 174
	AuraModRating          = 189
	AuraPeriodicDummy      = 226
	AuraModBlockValue      = 274
	AuraModCritAll         = 290
	AuraModMeleeRangedHste = 342
	AuraModBonusArmor      = 674
)

// Skill IDs.
const (
	SkillDefense    = 95
	SkillEnchanting = 333
)

// Rating bitmasks for Aura 189 (MOD_RATING).
const (
	CRHitMelee   = 1 << 5
	CRHitRanged  = 1 << 6
	CRHitSpell   = 1 << 7
	CRCritMelee  = 1 << 8
	CRCritRanged = 1 << 9
	CRCritSpell  = 1 << 10
)

// DecodeStatAura decodes one passive SpellEffect aura into canonical engine stat delta keys.
// Optional flags isProc, hasNonSheet, and hasUnmodeled are set when applicable (nil pointers are ignored).
func DecodeStatAura(stats map[string]float64, isProc, hasNonSheet, hasUnmodeled *bool, aura int, bp float64, m0 int) {
	mark := func(p *bool) {
		if p != nil {
			*p = true
		}
	}
	switch aura {
	case AuraModDamageDone:
		if m0 == 126 {
			stats["spDamage"] += bp
		} else {
			if m0&(1<<1) != 0 {
				stats["spHoly"] += bp
			}
			if m0&(1<<2) != 0 {
				stats["spFire"] += bp
			}
			if m0&(1<<3) != 0 {
				stats["spNature"] += bp
			}
			if m0&(1<<4) != 0 {
				stats["spFrost"] += bp
			}
			if m0&(1<<5) != 0 {
				stats["spShadow"] += bp
			}
			if m0&(1<<6) != 0 {
				stats["spArcane"] += bp
			}
		}
	case AuraModHealingDone:
		stats["healing"] += bp
	case AuraModStat:
		switch m0 {
		case 0:
			stats["str"] += bp
		case 1:
			stats["agi"] += bp
		case 2:
			stats["sta"] += bp
		case 3:
			stats["int"] += bp
		case 4:
			stats["spi"] += bp
		case -1:
			stats["str"] += bp
			stats["agi"] += bp
			stats["sta"] += bp
			stats["int"] += bp
			stats["spi"] += bp
		}
	case AuraModHealth:
		stats["health"] += bp
	case AuraModPower:
		if m0 == 0 {
			stats["mana"] += bp
		}
	case AuraModAttackPower:
		stats["meleeAp"] += bp
	case AuraModRangedAP:
		stats["rap"] += bp
	case AuraModHit:
		stats["meleeHit"] += bp
	case AuraModSpellHit:
		stats["spellHit"] += bp
	case AuraModCrit:
		stats["meleeCrit"] += bp
	case AuraModSpellCrit, AuraModSpellCritSchool:
		if m0 == 0 || m0 == 126 {
			stats["spellCrit"] += bp
		} else {
			if m0&(1<<1) != 0 {
				stats["spellCritHoly"] += bp
			}
			if m0&(1<<2) != 0 {
				stats["spellCritFire"] += bp
			}
			if m0&(1<<3) != 0 {
				stats["spellCritNature"] += bp
			}
			if m0&(1<<4) != 0 {
				stats["spellCritFrost"] += bp
			}
			if m0&(1<<5) != 0 {
				stats["spellCritShadow"] += bp
			}
			if m0&(1<<6) != 0 {
				stats["spellCritArcane"] += bp
			}
		}
	case AuraModCritAll:
		stats["crit"] += bp
	case AuraModRating:
		handled := false
		if m0&(CRHitMelee|CRHitRanged) != 0 {
			stats["meleeHit"] += bp / HitRatingPerPct
			handled = true
		}
		if m0&CRHitSpell != 0 {
			stats["spellHit"] += bp / HitRatingPerPct
			handled = true
		}
		if m0&(CRCritMelee|CRCritRanged) != 0 {
			stats["meleeCrit"] += bp / CritRatingPerPct
			handled = true
		}
		if m0&CRCritSpell != 0 {
			stats["spellCrit"] += bp / CritRatingPerPct
			handled = true
		}
		if !handled {
			mark(hasUnmodeled)
		}
	case AuraModCastSpeed:
		stats["haste"] += bp
	case AuraModMeleeRangedHste:
		stats["meleeHaste"] += bp
	case AuraModPowerRegen:
		if m0 == 0 {
			stats["mp5"] += bp
		}
	case AuraModHealthRegen:
		stats["hp5"] += bp
	case AuraModBonusArmor:
		stats["armor"] += bp
	case AuraModResistance:
		if m0 == 1 {
			stats["armor"] += bp
		}
	case AuraModSkill:
		if m0 == SkillDefense {
			stats["defense"] += bp
		}
	case AuraModDodge:
		stats["dodge"] += bp
	case AuraModParry:
		stats["parry"] += bp
	case AuraModBlock:
		stats["block"] += bp
	case AuraModBlockValue:
		stats["blockValue"] += bp
	case AuraProcTriggerSpell, AuraProcTriggerDamage:
		if isProc != nil {
			*isProc = true
		} else {
			mark(hasUnmodeled)
		}
	case AuraModCostSchoolPct, AuraModDamagePctDone, AuraAddFlatModifier, AuraAddPctModifier, AuraModManaRegenCast:
		mark(hasNonSheet)
	default:
		switch aura {
		case 4, 10, 14, 15, 31, 58, 77, 123, 129, 130, 154, 232:
			// utility (speed, mount speed, threat, stealth, disarm immunity, resistances)
		default:
			mark(hasUnmodeled)
		}
	}
}

// CleanStats removes zero entries and returns nil if no non-zero entries remain.
func CleanStats(m map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for k, v := range m {
		if v != 0 {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// AddScaleStats converts canonical engine stat delta keys into weight-scale stat keys and adds them into out.
func AddScaleStats(out, stats map[string]float64, physical bool, topSchool string, emptyMatchesHoly bool) {
	for k, v := range stats {
		switch k {
		case "sp":
			out["sp"] += v
			out["sp_all"] += v
			out["healing"] += v
			out["sp_holy"] += v
			out["sp_fire"] += v
			out["sp_nature"] += v
			out["sp_frost"] += v
			out["sp_shadow"] += v
			out["sp_arcane"] += v
		case "spDamage":
			out["sp"] += v
			out["sp_all"] += v
			out["sp_holy"] += v
			out["sp_fire"] += v
			out["sp_nature"] += v
			out["sp_frost"] += v
			out["sp_shadow"] += v
			out["sp_arcane"] += v
		case "healing":
			out["healing"] += v
		case "spHoly":
			out["sp_holy"] += v
		case "spFire":
			out["sp_fire"] += v
		case "spNature":
			out["sp_nature"] += v
		case "spFrost":
			out["sp_frost"] += v
		case "spShadow":
			out["sp"] += v
			out["sp_shadow"] += v
		case "spArcane":
			out["sp_arcane"] += v
		case "str":
			out["strength"] += v
		case "agi":
			out["agility"] += v
		case "sta":
			out["stamina"] += v
		case "int":
			out["intellect"] += v
		case "spi":
			out["spirit"] += v
		case "ap", "meleeAp":
			out["ap"] += v
		case "rap":
			out["rap"] += v
		case "mp5":
			out["mp5"] += v
		case "hp5":
			out["hp5"] += v
		case "health":
			out["stamina"] += v / 10.0
		case "mana":
			out["intellect"] += v / 15.0
		case "armor":
			out["armor"] += v
		case "defense":
			out["defense"] += v
		case "dodge":
			out["dodge"] += v
		case "parry":
			out["parry"] += v
		case "block":
			out["block"] += v
		case "blockValue":
			out["block_value"] += v
		case "weaponDmg":
			out["weapon_dps"] += v / 2.5
		case "rangedDmg":
			out["ranged_dps"] += v / 2.8
		case "hit":
			out["hit"] += v
		case "meleeHit", "rangedHit":
			if physical {
				out["hit"] += v
			}
		case "spellHit":
			if !physical {
				out["hit"] += v
			}
		case "crit":
			out["crit"] += v
		case "meleeCrit", "rangedCrit":
			if physical {
				out["crit"] += v
			}
		case "spellCrit":
			if !physical {
				out["crit"] += v
			}
		case "spellCritHoly":
			if !physical && (topSchool == "holy" || (emptyMatchesHoly && topSchool == "")) {
				out["crit"] += v
			}
		case "spellCritFire":
			if !physical && topSchool == "fire" {
				out["crit"] += v
			}
		case "spellCritNature":
			if !physical && topSchool == "nature" {
				out["crit"] += v
			}
		case "spellCritFrost":
			if !physical && topSchool == "frost" {
				out["crit"] += v
			}
		case "spellCritShadow":
			if !physical && topSchool == "shadow" {
				out["crit"] += v
			}
		case "spellCritArcane":
			if !physical && topSchool == "arcane" {
				out["crit"] += v
			}
		}
	}
}
