package engine

import (
	"encoding/json"
	"math"
	"sync"

	"github.com/kejith/wow-tools-forever/sim/data"
)

// TankMetrics holds survivability and threat outputs for tank specs (Warrior,
// Druid Bear, Paladin Protection).
type TankMetrics struct {
	EHP                float64 `json:"ehp"`                // Effective health against the boss's swings: health * raw swing / expected swing (armor, miss, dodge, parry, block, crit and crush)
	ArmorEHP           float64 `json:"armorEhp"`           // Health pool counting armor only: health / (1 - armor DR)
	ArmorMitigationPct float64 `json:"armorMitigationPct"` // Physical DR from armor (%)
	AvoidancePct       float64 `json:"avoidancePct"`       // Boss Miss + Dodge + Parry (%)
	BlockPct           float64 `json:"blockPct"`           // Shield Block chance (%)
	TotalTablePct      float64 `json:"totalTablePct"`      // Avoidance + Block
	CritablePct        float64 `json:"critablePct"`        // Boss crit chance vs tank (0% at >= 440 defense vs +3)
	CrushChancePct     float64 `json:"crushChancePct"`     // Boss crushing blow chance as rolled: the client's value, squeezed out by what the table leaves
	IncomingDTPS       float64 `json:"incomingDtps"`       // Expected incoming physical boss DPS
	TPS                float64 `json:"tps"`                // Expected Threat Per Second
}

type threatTable struct {
	// StanceMultipliers is the threat multiplier of the tank's stance or form
	// (Defensive Stance, Bear Form, Righteous Fury) by class; HolyMultiplier
	// is what Holy attacks get on top of it (Righteous Fury).
	StanceMultipliers map[string]struct {
		Multiplier     float64 `json:"multiplier"`
		HolyMultiplier float64 `json:"holyMultiplier"`
	} `json:"stanceMultipliers"`
	Entries []struct {
		BaseID int     `json:"baseId"`
		Name   string  `json:"name"`
		Flat   float64 `json:"flat"`
		Mult   float64 `json:"mult"`
		School string  `json:"school"` // "holy": the ability gets the class's HolyMultiplier too
	} `json:"entries"`
}

var (
	threatOnce sync.Once
	threatData threatTable
)

func loadThreat() *threatTable {
	threatOnce.Do(func() {
		_ = json.Unmarshal(data.Threat, &threatData)
	})
	return &threatData
}

const (
	// crushMinSkillDiff is the skill difference from which a boss crushes
	// (PaperDollFrameStats.lua, CRUSHING_BLOW_MIN_SKILL_DIFF).
	crushMinSkillDiff = 15.0
	// holyShieldTalent is the talent spell of Holy Shield: the block rule
	// applies only to a paladin who has it.
	holyShieldTalent = 20925
	// holyShieldBlockPct is Holy Shield's block bonus (spell 20925, aura 51);
	// holyShieldUptime the share of the time it is up with charges left: an
	// assumption (10 s duration and cooldown, charges used up by blocks).
	holyShieldBlockPct = 30.0
	holyShieldUptime   = 0.85
	// sunderArmorBase is Sunder Armor's first rank: the fallback threat of a
	// protection warrior without a rotation breakdown.
	sunderArmorBase = 7386
	// maxEHPFactor caps the effective health at this many times the health
	// pool (a table that leaves no damage would be infinite).
	maxEHPFactor = 100.0
)

func clampPct(v float64) float64 { return math.Max(0, math.Min(100, v)) }

// ArmorDR returns physical damage reduction fraction (0..0.75) of a character's
// armor against an attacker of attackerLevel (Classic/Forever formula).
func ArmorDR(armor float64, attackerLevel int) float64 {
	if armor <= 0 {
		return 0
	}
	if attackerLevel <= 0 {
		attackerLevel = 60
	}
	dr := armor / (armor + 400 + 85*float64(attackerLevel))
	if dr > 0.75 {
		dr = 0.75
	}
	return dr
}

// EvaluateTank computes EHP, avoidance, crit/crush immunity, incoming physical
// DTPS, and TPS against the encounter target.
func EvaluateTank(st *State, fight Fight, dps float64) TankMetrics {
	return EvaluateTankWithBreakdown(st, fight, Metrics{DPS: dps})
}

// EvaluateTankWithBreakdown computes tank metrics using ability-level threat
// bonuses from sim/data/threat.json when a rotation breakdown is available.
func EvaluateTankWithBreakdown(st *State, fight Fight, m Metrics) TankMetrics {
	dps := m.DPS
	lvl := st.Level
	if lvl <= 0 {
		lvl = 60
	}
	tgt := NewTargetForFight(lvl, fight)
	attackerLevel := tgt.Level
	attackerSkill := float64(attackerLevel * 5)

	// Defense skill: 5 * level when the sheet has none.
	def := st.DefenseSkill()
	// Skill difference as the client's PaperDollFrameStats.lua computes it:
	// the boss's weapon skill minus the tank's defense. Miss and crit move by
	// 0.04% per point of it.
	skillDiff := attackerSkill - def
	maxDef := float64(lvl * 5)

	// Armor physical damage reduction and the armor-only health pool.
	dr := ArmorDR(st.Armor, attackerLevel)
	armorEHP := st.HealthMax
	if dr < 0.99 {
		armorEHP = st.HealthMax / (1 - dr)
	}

	// Boss attack table against the tank. Miss follows the client's formula
	// (5% - 0.04% per point the boss's skill is above defense). Dodge, parry
	// and block come off the character sheet, which already counts the
	// defense above the level's maximum (the client's tooltip says so); a boss
	// with more weapon skill than the level's maximum takes 0.04% per point
	// off each.
	skillPenalty := math.Max(0, attackerSkill-maxDef) * defenseTablePerPoint
	missPct := clampPct(5.0 - skillDiff*defenseTablePerPoint)
	dodgePct := math.Max(0, st.Dodge-skillPenalty)
	parryPct := 0.0
	if st.Parry > 0 {
		parryPct = math.Max(0, st.Parry-skillPenalty)
	}
	blockPct := 0.0
	if st.Block > 0 {
		blockPct = math.Max(0, st.Block-skillPenalty)
		// Paladin Protection Holy Shield: +30% block (spell 20925, aura 51,
		// base 30) for the share of the time it is up and has charges.
		if st.ClassFile == "PALADIN" && st.Spec == "protection" && st.Mods.TalentRanks[holyShieldTalent] > 0 {
			blockPct += holyShieldBlockPct * holyShieldUptime
		}
	}
	avoidance := missPct + dodgePct + parryPct
	totalTable := avoidance + blockPct

	// Crit: 5% + 0.04% per point of skill difference (0% at 440 defense
	// against a +3 boss).
	critable := clampPct(5.0 + skillDiff*defenseTablePerPoint)

	// Crushing blow, as the client computes it: from a skill difference of 15
	// on (a +3 boss), 2% per point minus 15, with the defense counted only
	// up to the level's maximum: defense above it does not lower it. Only
	// the single roll squeezes it out (below).
	crushRaw := 0.0
	if crushSkillDiff := attackerSkill - math.Min(def, maxDef); crushSkillDiff >= crushMinSkillDiff {
		crushRaw = clampPct(crushSkillDiff*2.0 - 15.0)
	}

	// Boss damage profile (scaled by attacker level^2 relative to lvl 63 raid boss).
	scale := math.Pow(float64(attackerLevel)/63.0, 2.0)
	rawSwing := 2400.0 * scale
	swingSec := 2.0
	magicDTPS := 0.0
	switch fight.BossProfile {
	case "heavy": // slow, hard-hitting boss (Patchwerk / Broodlord style)
		rawSwing = 4200.0 * scale
		swingSec = 2.5
	case "fast": // fast dual-wield / rapid-hit boss (shield block value shines)
		rawSwing = 1400.0 * scale
		swingSec = 1.2
	case "magic": // mixed physical + magic boss damage (health/EHP vs magic shines)
		rawSwing = 1400.0 * scale
		swingSec = 2.0
		magicDTPS = 320.0 * scale
	}

	hitAfterArmor := rawSwing * (1 - dr)
	blockedHit := math.Max(0, hitAfterArmor-st.BlockValue)

	// Expected incoming damage per swing across the single-roll outcomes:
	// the table is rolled once, in the order miss/dodge/parry, block, crit,
	// crush, normal hit.
	rem := math.Max(0, 100.0-avoidance)
	effBlock := math.Min(blockPct, rem)
	rem -= effBlock
	effCrit := math.Min(critable, rem)
	rem -= effCrit
	effCrush := math.Min(crushRaw, rem)
	rem -= effCrush
	normalHit := rem

	expectedSwing := (normalHit*hitAfterArmor +
		effBlock*blockedHit +
		effCrit*hitAfterArmor*2.0 +
		effCrush*hitAfterArmor*1.5) / 100.0
	dtps := expectedSwing/swingSec + magicDTPS
	rawDTPS := rawSwing/swingSec + magicDTPS
	if magicDTPS > 0 && dtps > 0 {
		// Magic-heavy boss reduces the share of damage mitigated by armor in the armor-only pool.
		physShare := (expectedSwing / swingSec) / dtps
		effDR := dr * physShare
		if effDR < 0.99 {
			armorEHP = st.HealthMax / (1 - effDR)
		}
	}

	// Effective health: how much more raw boss damage the tank lasts than the
	// health pool says, with everything that cuts it (armor, the table, block
	// value). The magic part of a hybrid boss is not cut at all.
	ehp := st.HealthMax * maxEHPFactor
	if dtps > rawDTPS/maxEHPFactor {
		ehp = st.HealthMax * rawDTPS / dtps
	}

	// Threat per second: the stance or form multiplier (threat.json, from the
	// client's aura 10), Defiance on top of it (a shield is needed), and the
	// abilities' own threat. Multipliers multiply, as the client's tooltip of
	// Defensive Stance does with Defiance.
	tt := loadThreat()
	stanceMult, holyMult := 1.0, 1.0
	if sm, ok := tt.StanceMultipliers[st.ClassFile]; ok {
		stanceMult = sm.Multiplier
		if sm.HolyMultiplier > 1 {
			holyMult = sm.HolyMultiplier
		}
	}
	if st.Mods.ThreatPct != 0 && (st.ClassFile != "WARRIOR" || st.Block > 0) {
		stanceMult *= 1 + st.Mods.ThreatPct/100
	}
	type threatMod struct {
		flat, mult float64
		holy       bool
	}
	threatByID := map[int]threatMod{}
	threatByName := map[string]threatMod{}
	sunderFlat := 0.0
	for _, e := range tt.Entries {
		tm := threatMod{e.Flat, e.Mult, e.School == "holy"}
		if e.BaseID > 0 {
			threatByID[e.BaseID] = tm
		}
		if e.Name != "" {
			threatByName[e.Name] = tm
		}
		if e.BaseID == sunderArmorBase {
			sunderFlat = e.Flat
		}
	}
	bonusThreatPS := 0.0
	matchedAbility := false
	for _, row := range m.Breakdown {
		te, ok := threatByID[row.BaseID]
		if !ok {
			te, ok = threatByID[row.SpellID]
		}
		if !ok {
			te, ok = threatByName[row.Label]
		}
		if ok {
			matchedAbility = true
			if te.mult > 1 {
				bonusThreatPS += row.Value * (te.mult - 1)
			}
			if te.holy && holyMult > 1 {
				// Holy attacks get the Righteous Fury bonus on top: the extra
				// share of their damage, with the ability's own multiplier in it.
				bonusThreatPS += row.Value * math.Max(1, te.mult) * (holyMult - 1)
			}
			if te.flat > 0 {
				castsPS := row.PerMin / 60.0
				if castsPS <= 0 && row.SharePct > 0 {
					castsPS = (row.SharePct / 100.0) / 1.5
				}
				bonusThreatPS += castsPS * te.flat
			}
		}
	}
	if !matchedAbility && st.ClassFile == "WARRIOR" && st.Spec == "protection" {
		bonusThreatPS = sunderFlat / 3.0 // fallback when called without breakdown: a Sunder Armor every 3 s
	}
	tps := (dps + bonusThreatPS) * stanceMult

	return TankMetrics{
		EHP:                ehp,
		ArmorEHP:           armorEHP,
		ArmorMitigationPct: dr * 100,
		AvoidancePct:       avoidance,
		BlockPct:           blockPct,
		TotalTablePct:      totalTable,
		CritablePct:        critable,
		CrushChancePct:     effCrush,
		IncomingDTPS:       dtps,
		TPS:                tps,
	}
}
