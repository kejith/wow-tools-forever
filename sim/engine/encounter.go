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
	hasPreset := preset != "" && preset != RaidPresetNone
	hasWB := fight.WorldBuffs
	hasSac := st.ClassFile == "WARLOCK" && IsSacrifice(fight.PetKind)
	hasCustom := len(fight.CustomBuffs) > 0
	if !hasPreset && !hasWB && !hasSac && !hasCustom {
		return st, fight
	}

	outFight := fight
	outFight.RaidPreset = ""
	outFight.WorldBuffs = false
	outFight.CustomBuffs = ""
	if hasSac {
		outFight.PetKind = ""
	}

	delta := map[string]float64{}
	var schoolDmg [NumSchools]float64
	var schoolCrit [NumSchools]float64
	var extraProcs []ProcEffect
	var extraOnUse []OnUseEffect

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
	}

	if hasWB {
		// Classic/Forever World Buffs:
		// - Rallying Cry of the Dragonslayer: +140 AP, +5% melee/ranged crit, +10% spell crit
		// - Spirit of Zandalar: +15% all primary stats
		// - Songflower Serenade: +15 all stats, +5% crit
		// - Dire Maul Tribute: +200 AP (Fengus), +3% spell crit (Slip'kik), +15% stamina (Mol'dar)
		delta["str"] += 15 + (st.Strength+delta["str"]+15)*0.15
		delta["agi"] += 15 + (st.Agility+delta["agi"]+15)*0.15
		delta["sta"] += 15 + 60 // Songflower + Mol'dar/Zandalar approx stamina gain
		if usesMana {
			delta["int"] += 15 + (st.Intellect+delta["int"]+15)*0.15
			delta["spi"] += 15 + (st.Spirit+delta["spi"]+15)*0.15
		}
		delta["meleeAp"] += 340 // Onyxia 140 + Fengus 200
		delta["rap"] += 340
		delta["meleeCrit"] += 10  // Onyxia 5% + Songflower 5%
		delta["rangedCrit"] += 10 // Onyxia 5% + Songflower 5%
		delta["spellCrit"] += 18  // Onyxia 10% + Songflower 5% + Slip'kik 3%
	}

	if hasSac {
		// Demonic Sacrifice: +15% damage of one school (the sacrifice buff names it), no active pet. A plain
		// "sacrifice" without a buff takes the school the spec uses: the Imp's fire for Destruction, the
		// Succubus' shadow for everyone else (a combat log of an Affliction warlock showed the shadow buff alone).
		schools := SacrificeSchools(fight.PetKind)
		if PetKind(strings.ToLower(strings.TrimSpace(fight.PetKind))) == PetSacrifice {
			schools = []School{Shadow}
			if st.Spec == "destruction" {
				schools = []School{Fire}
			}
		}
		for _, sc := range schools {
			schoolDmg[sc] += 15
		}
	}

	// Individual granular buff/debuff toggles (can be combined freely with presets).
	seenCustom := map[string]bool{}
	for _, raw := range strings.Split(fight.CustomBuffs, ",") {
		k := strings.ToLower(strings.TrimSpace(raw))
		if k == "" || seenCustom[k] {
			continue
		}
		seenCustom[k] = true
		switch k {
		case "bloodlust", "heroism":
			extraOnUse = append(extraOnUse, OnUseEffect{
				Name: "Bloodlust", SpellID: 2825, CooldownSec: 600, DurationSec: 40, HastePct: 30,
			})
		case "pi", "power_infusion":
			extraOnUse = append(extraOnUse, OnUseEffect{
				Name: "Power Infusion", SpellID: 10060, CooldownSec: 180, DurationSec: 15, DamagePct: 20, CostPct: -20,
			})
		case "onyxia":
			if !hasWB {
				delta["meleeAp"] += 140
				delta["rap"] += 140
				delta["meleeCrit"] += 5
				delta["rangedCrit"] += 5
				delta["spellCrit"] += 10
			}
		case "zg":
			if !hasWB {
				delta["str"] += (st.Strength + delta["str"]) * 0.15
				delta["agi"] += (st.Agility + delta["agi"]) * 0.15
				delta["sta"] += 35
				if usesMana {
					delta["int"] += (st.Intellect + delta["int"]) * 0.15
					delta["spi"] += (st.Spirit + delta["spi"]) * 0.15
				}
			}
		case "songflower":
			if !hasWB {
				delta["str"] += 15
				delta["agi"] += 15
				delta["sta"] += 15
				if usesMana {
					delta["int"] += 15
					delta["spi"] += 15
				}
				delta["meleeCrit"] += 5
				delta["rangedCrit"] += 5
				delta["spellCrit"] += 5
			}
		case "dmt":
			if !hasWB {
				delta["meleeAp"] += 200
				delta["rap"] += 200
				delta["spellCrit"] += 3
				delta["sta"] += 30
			}
		case "windfury":
			if preset != RaidPresetRaid && st.MainHand.Speed > 0 && st.ClassFile != "HUNTER" {
				extraProcs = append(extraProcs, ProcEffect{
					Name: "Windfury Totem", SpellID: 8512, Trigger: TriggerMeleeHit, ChancePct: 20, ExtraAttack: true,
				})
			}
		case "moonkin":
			if preset != RaidPresetRaid {
				delta["spellCrit"] += 3
			}
		case "lotp":
			if preset != RaidPresetRaid {
				delta["meleeCrit"] += 3
				delta["rangedCrit"] += 3
			}
		case "sunder":
			if preset == "" || preset == RaidPresetNone {
				outFight.TargetArmorReduction += 2250
			}
		case "ff":
			if preset == "" || preset == RaidPresetNone {
				outFight.TargetArmorReduction += 505
			}
		case "cor":
			if preset != RaidPresetRaid {
				outFight.TargetArmorReduction += 640
			}
		case "coe":
			if preset != RaidPresetRaid {
				schoolDmg[Fire] += 10
				schoolDmg[Frost] += 10
			}
		case "cos":
			if preset != RaidPresetRaid {
				schoolDmg[Shadow] += 10
				schoolDmg[Arcane] += 10
			}
		}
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
	if len(extraOnUse) > 0 {
		eff.Mods.OnUse = append(eff.Mods.OnUse, extraOnUse...)
	}
	return eff, outFight
}
