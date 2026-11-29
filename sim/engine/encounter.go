package engine

import "strings"

const (
	RaidPresetNone    = "none"
	RaidPresetDungeon = "dungeon"
	RaidPresetRaid    = "raid"
)

// ApplyRaidPreset returns a state and fight adjusted with standard party
// ("dungeon") or 40-man ("raid") buffs and target debuffs. The returned
// Fight has RaidPreset cleared so repeated calls are idempotent.
func ApplyRaidPreset(st *State, fight Fight) (*State, Fight) {
	preset := strings.ToLower(strings.TrimSpace(fight.RaidPreset))
	if preset == "" || preset == RaidPresetNone {
		return st, fight
	}

	outFight := fight
	outFight.RaidPreset = ""

	delta := map[string]float64{}
	var schoolDmg [NumSchools]float64
	var schoolCrit [NumSchools]float64
	var extraProcs []ProcEffect

	isPhysical := st.ClassFile == "WARRIOR" || st.ClassFile == "ROGUE" || st.ClassFile == "HUNTER" ||
		(st.ClassFile == "DRUID" && st.Spec == "feral") ||
		(st.ClassFile == "PALADIN" && st.Spec == "retribution") ||
		(st.ClassFile == "SHAMAN" && st.Spec == "enhancement")
	usesMana := st.ClassFile != "WARRIOR" && st.ClassFile != "ROGUE"

	switch preset {
	case RaidPresetDungeon:
		// 5-man party buffs: MotW, AI, Fortitude, BoW / Battle Shout.
		delta["str"] += 12
		delta["agi"] += 12
		delta["sta"] += 66 // MotW 12 + PW:F 54
		delta["armor"] += 285
		if usesMana {
			delta["int"] += 43 // MotW 12 + AI 31
			delta["spi"] += 12
			delta["mp5"] += 33 // Blessing of Wisdom
		}
		if isPhysical {
			delta["meleeAp"] += 232 // Battle Shout
		}
		// Standard 5-man armor debuffs: Sunder Armor (2250) + Faerie Fire (505).
		outFight.TargetArmorReduction += 2755
		// A dungeon group normally has a healer.
		outFight.HasHealer = true

	case RaidPresetRaid:
		// 40-man raid buffs: Imp MotW, AI, Imp Fort, Divine Spirit, BoW+JoW,
		// Battle Shout, Trueshot Aura, LotP/Moonkin Aura, Blessing of Kings (+10%).
		baseStr := st.Strength + 16
		baseAgi := st.Agility + 16
		baseInt := st.Intellect + 47
		baseSpi := st.Spirit + 56

		delta["str"] += 16 + baseStr*0.10
		delta["agi"] += 16 + baseAgi*0.10
		delta["sta"] += 86 // Imp MotW 16 + Imp PW:F 70 (+ BoK HP via sta approx)
		delta["armor"] += 384
		if usesMana {
			delta["int"] += 47 + baseInt*0.10 // Imp MotW 16 + AI 31 + BoK
			delta["spi"] += 56 + baseSpi*0.10 // Imp MotW 16 + Divine Spirit 40 + BoK
			delta["mp5"] += 69                // Imp BoW 39 + Judgement of Wisdom ~30 mp5
		}
		if isPhysical {
			delta["meleeAp"] += 390 // Imp Battle Shout 290 + Trueshot Aura 100
			delta["rap"] += 100     // Trueshot Aura
			delta["meleeCrit"] += 3 // Leader of the Pack
			delta["rangedCrit"] += 3
			// Windfury Totem for melee classes (20% chance on MH swing for 1 extra attack).
			if st.MainHand.Speed > 0 && st.ClassFile != "HUNTER" {
				extraProcs = append(extraProcs, ProcEffect{
					Name:        "Windfury Totem",
					SpellID:     8512,
					Trigger:     TriggerMeleeHit,
					ChancePct:   20,
					ExtraAttack: true,
				})
			}
		} else {
			delta["spellCrit"] += 3 // Moonkin Aura
		}

		// Raid target debuffs: Sunder (2250) + Faerie Fire (505) + CoR (640) = 3395.
		outFight.TargetArmorReduction += 3395
		// Curse of the Elements (+10% Fire/Frost, -75 resist) & Curse of Shadow (+10% Shadow/Arcane, -75 resist).
		schoolDmg[Fire] += 25   // CoE 10% + Imp. Scorch 15%
		schoolDmg[Frost] += 10  // CoE 10%
		schoolCrit[Frost] += 10 // Winter's Chill 10%
		schoolDmg[Shadow] += 25 // CoS 10% + Shadow Weaving 15%
		schoolDmg[Arcane] += 10 // CoS 10%
		schoolDmg[Nature] += 10 // Stormstrike avg
		for _, sc := range []School{Fire, Frost, Shadow, Arcane} {
			if outFight.TargetResistance[sc] > 0 {
				outFight.TargetResistance[sc] -= 75
				if outFight.TargetResistance[sc] < 0 {
					outFight.TargetResistance[sc] = 0
				}
			}
		}
		outFight.HasHealer = true
	default:
		return st, outFight
	}

	eff := st.ApplyDelta(delta)
	eff.Mods = st.Mods.Clone()
	for sc := School(0); sc < NumSchools; sc++ {
		eff.Mods.SchoolDamagePct[sc] += schoolDmg[sc]
		eff.Crit[sc] += schoolCrit[sc]
	}
	if len(extraProcs) > 0 {
		eff.Mods.Procs = append(eff.Mods.Procs, extraProcs...)
	}
	return eff, outFight
}
