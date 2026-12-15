package engine

import (
	"math"
	"strings"
)

// PetKind identifies the active combat pet modeled by PetDPS.
type PetKind string

const (
	PetNone      PetKind = ""
	PetHunter    PetKind = "hunter"
	PetImp       PetKind = "imp"
	PetSuccubus  PetKind = "succubus"
	PetFelhunter PetKind = "felhunter"
	PetSacrifice PetKind = "sacrifice" // Demonic Sacrifice, school not named: +15% shadow and fire (the old default)
	// What the sacrifice buff on the player says: the pet is gone and one school gets +15%
	// (PetSacrificeShadow, PetSacrificeFire), or the pet is gone and no damage bonus
	// (PetSacrificeOther: the Felhunter's and Voidwalker's buffs give mana and stamina).
	PetSacrificeShadow PetKind = "sacrifice-shadow"
	PetSacrificeFire   PetKind = "sacrifice-fire"
	PetSacrificeOther  PetKind = "sacrifice-other"
)

// IsSacrifice reports whether a Fight.PetKind is a Demonic Sacrifice: no pet, and the damage bonus the
// kind names (SacrificeSchools).
func IsSacrifice(kind string) bool {
	switch PetKind(strings.ToLower(strings.TrimSpace(kind))) {
	case PetSacrifice, PetSacrificeShadow, PetSacrificeFire, PetSacrificeOther:
		return true
	}
	return false
}

// SacrificeSchools lists the schools a sacrifice kind raises by 15%.
func SacrificeSchools(kind string) []School {
	switch PetKind(strings.ToLower(strings.TrimSpace(kind))) {
	case PetSacrifice:
		return []School{Shadow, Fire}
	case PetSacrificeShadow:
		return []School{Shadow}
	case PetSacrificeFire:
		return []School{Fire}
	}
	return nil
}

// PetDPS computes the expected pet DPS for Hunter pets and Warlock demons,
// applying Forever's verified 100% owner hit & expertise inheritance
// (PaperDollFrameStats.lua:529-542, 647-655) plus Classic/Forever AP/SP scaling.
func PetDPS(st *State, tgt Target) float64 {
	return PetDPSForKind(st, tgt, "")
}

// PetDPSForKind computes pet DPS for an explicit pet selection (e.g. Warlock
// "imp", "succubus", "felhunter", or "sacrifice" = 0).
func PetDPSForKind(st *State, tgt Target, kind PetKind) float64 {
	lvl := st.Level
	if lvl <= 0 {
		lvl = 60
	}
	if IsSacrifice(string(kind)) {
		return 0
	}
	switch st.ClassFile {
	case "HUNTER":
		return hunterPetScaledDPS(st, tgt, lvl)
	case "WARLOCK":
		return warlockPetDPS(st, tgt, lvl, kind)
	default:
		if st.PetDPS > 0 {
			return st.PetDPS
		}
		return 0
	}
}

func whiteTableFactor(tbl AttackTable, hitBonus float64) float64 {
	miss := math.Max(0, tbl.Miss-hitBonus)
	avoid := miss + tbl.Dodge + tbl.Parry
	rest := math.Max(0, 100-avoid)
	glance := math.Min(tbl.Glancing, rest)
	rest -= glance
	crit := math.Min(tbl.Crit, rest)
	normal := math.Max(0, rest-crit)
	return (normal + glance*tbl.GlancePenalty + crit*2.0) / 100.0
}

// hunterPetScaledDPS models a Hunter combat pet (2.0 s melee auto-attack +
// focus dump Claw/Bite). Inherits 100% of owner's Hit & Expertise and 22% of
// owner's Ranged Attack Power.
func hunterPetScaledDPS(st *State, tgt Target, lvl int) float64 {
	petHit := math.Max(st.MeleeHit, st.Hit)
	petExp := st.Expertise
	petCrit := 5.0 + st.MeleeCrit*0.15
	tbl := MeleeTableForever(tgt, float64(lvl*5), petCrit, petExp, false)
	armorMult := ArmorMultiplierTarget(lvl, tgt, 0)

	baseDPS := 34.0 * math.Pow(float64(lvl)/60.0, 1.35)
	if st.PetDPS > 0 {
		baseDPS = st.PetDPS
	}
	inheritedAP := st.RangedAttackPower * 0.22
	rawDPS := baseDPS + inheritedAP/14.0

	whiteFactor := whiteTableFactor(tbl, petHit)
	miss := math.Max(0, tbl.Miss-petHit)
	yellowHit := math.Max(0, 1-(miss+tbl.Dodge+tbl.Parry)/100.0)
	yellowFactor := yellowHit * (1 + tbl.Crit/100.0)
	return rawDPS * (0.65*whiteFactor + 0.35*yellowFactor) * armorMult
}

// warlockPetDPS models a Warlock Imp (Firebolt turret), Succubus (melee +
// Lash of Pain), or Felhunter (melee + Shadow Bite). Inherits 100% of owner
// Spell Hit and ~15% of owner SP.
func warlockPetDPS(st *State, tgt Target, lvl int, kind PetKind) float64 {
	baseHit := 92.0 * math.Pow(float64(lvl)/60.0, 1.35)
	ownerSP := math.Max(st.SP[Fire], st.SP[Shadow])
	dmg := baseHit + ownerSP*0.15*(2.0/3.5)

	missPct, ok := SpellMiss[tgt.LevelDelta]
	if !ok {
		missPct = SpellMiss[3]
	}
	hit := math.Min(1.0, math.Max(0, 1-(missPct-st.Hit)/100.0))
	resist := ExpectedSpellResist(lvl, tgt.Resistance[Fire], st.SpellPen)
	impDPS := (dmg / 2.0) * hit * (1 - resist) * (1 + 0.5*0.05)

	lashBase := 105.0 * math.Pow(float64(lvl)/60.0, 1.35)
	lashDmg := (lashBase + st.SP[Shadow]*0.15*0.43) * hit * (1 - ExpectedSpellResist(lvl, tgt.Resistance[Shadow], st.SpellPen)) * 1.025
	tbl := MeleeTableForever(tgt, float64(lvl*5), 5.0, st.Expertise, false)
	meleeDPS := 24.0 * math.Pow(float64(lvl)/60.0, 1.35) * whiteTableFactor(tbl, st.Hit) * ArmorMultiplierTarget(lvl, tgt, 0)
	succubusDPS := meleeDPS + lashDmg/12.0

	// Felhunter: slightly lower melee than Succubus + Shadow Bite every 6s.
	biteBase := 75.0 * math.Pow(float64(lvl)/60.0, 1.35)
	biteDmg := (biteBase + st.SP[Shadow]*0.15*0.43) * hit * (1 - ExpectedSpellResist(lvl, tgt.Resistance[Shadow], st.SpellPen)) * 1.025
	felhunterDPS := meleeDPS*0.85 + biteDmg/6.0

	switch kind {
	case PetImp:
		return impDPS
	case PetSuccubus:
		return succubusDPS
	case PetFelhunter:
		return felhunterDPS
	}
	if succubusDPS > impDPS {
		return succubusDPS
	}
	return impDPS
}
