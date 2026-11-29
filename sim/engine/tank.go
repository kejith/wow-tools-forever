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
	EHP                float64 `json:"ehp"`                // Effective Health Pool vs physical boss hits
	ArmorMitigationPct float64 `json:"armorMitigationPct"` // Physical DR from armor (%)
	AvoidancePct       float64 `json:"avoidancePct"`       // Boss Miss + Dodge + Parry (%)
	BlockPct           float64 `json:"blockPct"`           // Shield Block chance (%)
	TotalTablePct      float64 `json:"totalTablePct"`      // Avoidance + Block (>= 102.4% pushes crushing blows off)
	CritablePct        float64 `json:"critablePct"`        // Boss crit chance vs tank (0% at >= 440 defense vs +3)
	CrushChancePct     float64 `json:"crushChancePct"`     // Boss crushing blow chance (0% when TotalTablePct >= 102.4)
	IncomingDTPS       float64 `json:"incomingDtps"`       // Expected incoming physical boss DPS
	TPS                float64 `json:"tps"`                // Expected Threat Per Second
}

type threatTable struct {
	StanceMultipliers map[string]struct {
		Multiplier  float64 `json:"multiplier"`
		TalentBonus float64 `json:"talentBonus"`
	} `json:"stanceMultipliers"`
	Entries []struct {
		BaseID int     `json:"baseId"`
		Name   string  `json:"name"`
		Flat   float64 `json:"flat"`
		Mult   float64 `json:"mult"`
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
	lvl := st.Level
	if lvl <= 0 {
		lvl = 60
	}
	tgt := NewTargetForFight(lvl, fight)
	attackerLevel := tgt.Level
	attackerSkill := float64(attackerLevel * 5)

	// Defense skill: default 5 * level when sheet Defense is 0.
	def := st.Defense
	if def <= 0 {
		def = float64(lvl * 5)
	}
	defDiff := def - attackerSkill // positive when defense exceeds boss weapon skill

	// Armor physical damage reduction & Effective Health Pool.
	dr := ArmorDR(st.Armor, attackerLevel)
	ehp := st.HealthMax
	if dr < 0.99 {
		ehp = st.HealthMax / (1 - dr)
	}

	// Boss attack table against the tank (Classic/Forever 0.04% per defense point).
	missPct := math.Max(0, 5.0+defDiff*0.04)
	dodgePct := math.Max(0, st.Dodge+defDiff*0.04)
	parryPct := 0.0
	if st.Parry > 0 {
		parryPct = math.Max(0, st.Parry+defDiff*0.04)
	}
	blockPct := 0.0
	if st.Block > 0 {
		blockPct = math.Max(0, st.Block+defDiff*0.04)
	}
	avoidance := missPct + dodgePct + parryPct
	totalTable := avoidance + blockPct

	// Crit immunity: base 5% boss crit reduced by 0.04% per point of defense above boss skill
	// (+3 boss skill = 315 -> 440 defense = +125 * 0.04% = -5.0% -> 0% critable).
	critable := math.Max(0, 5.0-defDiff*0.04)

	// Crushing blows: 15% chance when attacker is 3+ levels above defender, pushed off single-roll
	// table once Avoidance + Block + Miss reaches 102.4% (Classic/TBC combat table rule).
	crush := 0.0
	if tgt.LevelDelta >= 3 {
		crush = math.Max(0, math.Min(15.0, 102.4-totalTable))
	}

	// Normalized incoming boss melee swing (scaled by attacker level; ~2400 unmitigated / 2.0 s at lvl 63).
	rawSwing := 2400.0 * math.Pow(float64(attackerLevel)/63.0, 2.0)
	swingSec := 2.0
	hitAfterArmor := rawSwing * (1 - dr)
	blockedHit := math.Max(0, hitAfterArmor-st.BlockValue)

	// Expected incoming damage per swing across single-roll outcomes.
	rem := math.Max(0, 100.0-avoidance)
	effBlock := math.Min(blockPct, rem)
	rem -= effBlock
	effCrit := math.Min(critable, rem)
	rem -= effCrit
	effCrush := math.Min(crush, rem)
	rem -= effCrush
	normalHit := rem

	expectedSwing := (normalHit*hitAfterArmor +
		effBlock*blockedHit +
		effCrit*hitAfterArmor*2.0 +
		effCrush*hitAfterArmor*1.5) / 100.0
	dtps := expectedSwing / swingSec

	// Threat Per Second from class stance multiplier + baseline tank ability threat.
	tt := loadThreat()
	stanceMult := 1.0
	if sm, ok := tt.StanceMultipliers[st.ClassFile]; ok {
		stanceMult = sm.Multiplier
	}
	tps := dps * stanceMult
	// Tank abilities add baseline flat threat per second when in tank role (e.g. Sunder/Revenge).
	if st.ClassFile == "WARRIOR" && st.Spec == "protection" {
		tps += 260.0 / 3.0 // ~1 Sunder/Revenge every 3s baseline
	}

	return TankMetrics{
		EHP:                ehp,
		ArmorMitigationPct: dr * 100,
		AvoidancePct:       avoidance,
		BlockPct:           blockPct,
		TotalTablePct:      totalTable,
		CritablePct:        critable,
		CrushChancePct:     crush,
		IncomingDTPS:       dtps,
		TPS:                tps,
	}
}
