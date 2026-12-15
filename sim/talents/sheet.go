package talents

import (
	"sort"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// Sheet holds the totals of the character sheet that percent talents work
// on: the sheet already includes the talents the character has, so a talent
// that is taken away or added has to be applied to the sheet as a delta.
type Sheet struct {
	Strength, Agility, Intellect, Spirit float64
	// Tank says that the health and the armor count for the metric: a
	// talent that adds stamina by percent cannot be valued without the
	// sheet's stamina, which the snapshot does not carry.
	Tank bool
}

// SheetChange turns a change of talent ranks (talent spell id -> points,
// before and after) into the engine's canonical stat delta (engine.State.
// ApplyDelta) for what the character sheet shows: hit, crit, attributes
// and what feeds on them. The engine's own talent mods (Decode) are rebuilt
// for the new ranks by the caller; this is the part Decode leaves to the
// sheet. unsupported lists the talents that change an effect of the sheet
// this function has no delta for: their value is unknown.
func SheetChange(cat *catalog.Catalog, from, to map[int]int, sheet Sheet) (delta map[string]float64, unsupported []int, err error) {
	over, err := loadOverrides()
	if err != nil {
		return nil, nil, err
	}
	delta = map[string]float64{}
	add := func(key string, v float64) {
		if v != 0 {
			delta[key] += v
		}
	}
	// Percent of a stat and the shares of a stat that feed another number,
	// before (index 0) and after (index 1).
	type sums struct {
		pct                            [5]float64 // strength, agility, stamina, intellect, spirit
		spPerInt, spPerSpi, healPerInt float64
		healPerSpi, apPerInt           float64
	}
	var side [2]sums
	ids := map[int]bool{}
	for id, r := range from {
		ids[id] = ids[id] || r != to[id]
	}
	for id, r := range to {
		ids[id] = ids[id] || r != from[id]
	}
	changed := make([]int, 0, len(ids))
	for id, ok := range ids {
		if ok {
			changed = append(changed, id)
		}
	}
	sort.Ints(changed)
	statKeys := [5]string{"str", "agi", "sta", "int", "spi"}
	for _, id := range changed {
		o, hasRule := over[id]
		if hasRule && !o.Generic {
			continue
		}
		if !hasRule && cat.TimedAbility(id) {
			continue
		}
		bad := false
		for _, a := range cat.Auras[id] {
			value := func(rank int) float64 {
				if rank <= 0 {
					return 0
				}
				v, _ := cat.TalentValue(id, a.Index, rank, a.BP)
				return v
			}
			vFrom, vTo := value(from[id]), value(to[id])
			dv := vTo - vFrom
			switch a.Aura {
			case auraModHit:
				add("meleeHit", dv)
			case auraModSpellHit:
				add("spellHit", dv)
			case auraModCrit:
				add("meleeCrit", dv)
			case auraModSpellCrit:
				add("spellCrit", dv)
			case auraModSpellCritSchool:
				for s := engine.Holy; s < engine.NumSchools; s++ {
					if a.Misc0&(1<<uint(s)) != 0 {
						add("spellCrit"+schoolKey(s), dv)
					}
				}
			case auraModCritAll:
				add("crit", dv)
			case auraModMeleeRangedHste:
				add("meleeHaste", dv)
			case auraModStat:
				if a.Misc0 < -1 || a.Misc0 > 4 {
					bad = true
					break
				}
				for i, key := range statKeys {
					if a.Misc0 == -1 || a.Misc0 == i {
						add(key, dv)
					}
				}
			case auraModTotalStatPct:
				for i := range statKeys {
					if a.Misc1&(1<<uint(i)) == 0 {
						continue
					}
					if i == 2 && sheet.Tank && vFrom != vTo {
						bad = true // health from stamina needs the sheet's stamina
					}
					side[0].pct[i] += vFrom
					side[1].pct[i] += vTo
				}
			case auraSpellDamageOfStat:
				switch a.Misc1 {
				case 3:
					side[0].spPerInt, side[1].spPerInt = side[0].spPerInt+vFrom/100, side[1].spPerInt+vTo/100
				case 4:
					side[0].spPerSpi, side[1].spPerSpi = side[0].spPerSpi+vFrom/100, side[1].spPerSpi+vTo/100
				default:
					bad = true
				}
			case auraSpellHealingOfStat:
				switch a.Misc0 {
				case 3:
					side[0].healPerInt, side[1].healPerInt = side[0].healPerInt+vFrom/100, side[1].healPerInt+vTo/100
				case 4:
					side[0].healPerSpi, side[1].healPerSpi = side[0].healPerSpi+vFrom/100, side[1].healPerSpi+vTo/100
				default:
					bad = true
				}
			case auraModAPOfStat:
				if a.Misc0 == 3 {
					side[0].apPerInt, side[1].apPerInt = side[0].apPerInt+vFrom/100, side[1].apPerInt+vTo/100
				} else {
					bad = true
				}
			case auraModAttackPower:
				add("meleeAp", dv)
			case auraModRangedAP:
				add("rap", dv)
			case auraModDodge:
				add("dodge", dv)
			case auraModParry:
				add("parry", dv)
			case auraModBlock:
				add("block", dv)
			case auraModBlockValue:
				add("blockValue", dv)
			case auraModBonusArmor:
				add("armor", dv)
			case auraModHealingDone:
				add("healing", dv)
			case auraModHealth:
				add("health", dv)
			case auraModPower:
				if a.Misc0 == 0 { // mana; rage and energy pools are not in the metric
					add("mana", dv)
				} else {
					bad = true
				}
			case auraModDamageDone:
				if a.Misc0&1 != 0 { // physical: weapon damage, not spell power
					bad = true
					break
				}
				for s := engine.Holy; s < engine.NumSchools; s++ {
					if a.Misc0&(1<<uint(s)) != 0 {
						add("sp"+schoolKey(s), dv)
					}
				}
			case auraModSkill:
				if a.Misc0 == 95 { // Defense skill: the engine's defense is the sheet's number, not the skill
					bad = true
				}
			case auraModRating:
				if a.Misc0&(0xE0|0x700) != 0 { // hit / crit ratings: the conversion to percent is not here
					bad = true
				}
			case auraModCastSpeed, auraModPowerRegen, auraModHealthRegen:
				bad = true
			}
		}
		if bad {
			unsupported = append(unsupported, id)
		}
	}

	// Percent of a stat: the sheet's total includes the old percent. The
	// engine's "int" and "spi" deltas are multiplied by the new percent on
	// the way in (State.ApplyDelta), "str" and "agi" are not.
	if side[0].pct != side[1].pct {
		totals := [5]float64{sheet.Strength, sheet.Agility, 0, sheet.Intellect, sheet.Spirit}
		for i, key := range statKeys {
			oldP, newP := side[0].pct[i], side[1].pct[i]
			if oldP == newP {
				continue
			}
			switch key {
			case "sta":
			case "int", "spi":
				add(key, totals[i]*(1/(1+oldP/100)-1/(1+newP/100)))
			default:
				add(key, totals[i]*((1+newP/100)/(1+oldP/100)-1))
			}
		}
	}
	// Spell power, healing and attack power from a stat: the delta of the
	// stat itself runs through ApplyDelta with the new shares; what is left
	// is the change of the shares at the sheet's stat.
	add("spDamage", sheet.Intellect*(side[1].spPerInt-side[0].spPerInt)+sheet.Spirit*(side[1].spPerSpi-side[0].spPerSpi))
	add("healing", sheet.Intellect*(side[1].healPerInt-side[0].healPerInt)+sheet.Spirit*(side[1].healPerSpi-side[0].healPerSpi))
	add("meleeAp", sheet.Intellect*(side[1].apPerInt-side[0].apPerInt))
	if len(unsupported) > 0 {
		sort.Ints(unsupported)
		out := unsupported[:0]
		for i, id := range unsupported {
			if i == 0 || id != unsupported[i-1] {
				out = append(out, id)
			}
		}
		unsupported = out
	}
	return delta, unsupported, nil
}

// schoolKey is the school's suffix of the engine's "sp" and "spellCrit" keys.
func schoolKey(s engine.School) string {
	switch s {
	case engine.Holy:
		return "Holy"
	case engine.Fire:
		return "Fire"
	case engine.Nature:
		return "Nature"
	case engine.Frost:
		return "Frost"
	case engine.Shadow:
		return "Shadow"
	case engine.Arcane:
		return "Arcane"
	}
	return ""
}
