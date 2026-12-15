// Package run is the engine's JSON contract: one input bundle from the
// Python side in, one result out. The Python side keeps everything that
// needs the SavedVariables or localized tooltips (candidate filtering, slot
// logic, stat canonicalization); the engine evaluates deltas.
package run

import (
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// Version of the engine contract; printed by --version and in the output.
const Version = "0.13.0"

// Input is the bundle the Python side sends. Stats are the character
// sheet's totals (gear included) from the WoW Tools Forever snapshot; deltas are
// canonical stat changes relative to that (see engine.ApplyDelta).
type Input struct {
	CacheDir    string       `json:"cacheDir"`
	Build       string       `json:"build"` // full version, e.g. "1.60.1.70959"
	Locale      string       `json:"locale"`
	Character   Character    `json:"character"`
	Evaluations []Evaluation `json:"evaluations"`
	Fight       engine.Fight `json:"fight"`
	Metric      string       `json:"metric"`
	Method      string       `json:"method"` // "expectation" (default) or "montecarlo"
	Iterations  int          `json:"iterations"`
	Seed        int64        `json:"seed"`  // Monte-Carlo: 0 means 1; every evaluation shares it (common random numbers)
	MCTop       int          `json:"mcTop"` // Monte-Carlo: refine this many evaluations with the biggest gains (default 16)
	// Situations asks for the rotation guide: the best rotation in several
	// kinds of fights (see situations.go).
	Situations bool `json:"situations"`
	// HealTable asks for every known heal and shield rank with its numbers
	// per cast (see healtable.go).
	HealTable bool `json:"healTable"`
	// DamageTable asks for every known rank of every damage spell with its
	// numbers (see damagetable.go).
	DamageTable bool `json:"damageTable"`
	// Buffs are canonical stat deltas (see engine.ApplyDelta) that every
	// number of the answer is to include: the consumables the character
	// would use. The per-rank spell numbers stay without them, since the
	// caller compares those with the tooltips of the snapshot.
	Buffs map[string]float64 `json:"buffs"`
	// Reoptimize picks the best rotation again for every evaluation instead
	// of keeping the baseline's. Gear swaps are small and keep it; a set of
	// consumables changes the mana budget enough for another heal rank or
	// filler to win.
	Reoptimize bool `json:"reoptimize"`
}

// Character is the snapshot-derived character.
type Character struct {
	ClassFile      string               `json:"classFile"`
	Level          int                  `json:"level"`
	SpecOverride   string               `json:"specOverride"`
	Stats          Stats                `json:"stats"`
	Talents        map[string]int       `json:"talents"`                  // rank-spell id -> points
	Spellbook      []int                `json:"spellbook"`                // known spell ids; empty = assume all trainer ranks
	SetBonusSpells []int                `json:"setBonusSpells,omitempty"` // active item set bonus spell ids on equipped gear
	Procs          []engine.ProcEffect  `json:"procs,omitempty"`          // item/trinket/enchant procs
	OnUse          []engine.OnUseEffect `json:"onUse,omitempty"`          // active on-use trinkets
	// SpellCosts are the game's own mana costs of spellbook spells (spell id
	// -> mana): a spell that costs a share of the base mana tells the base
	// mana, which the snapshot does not have.
	SpellCosts map[string]float64 `json:"spellCosts,omitempty"`
	// WeaponEnchants are the temporary weapon enchants of the snapshot
	// (SpellItemEnchantment ids; 0 = none or not exported): the imbue a
	// shaman had on each weapon.
	WeaponEnchants WeaponEnchants `json:"weaponEnchants,omitempty"`
}

// WeaponEnchants are the temporary enchant ids of the two weapon slots.
type WeaponEnchants struct {
	MainHand int `json:"mainHand,omitempty"`
	OffHand  int `json:"offHand,omitempty"`
}

// WeaponSwap is the weapon side of an item swap: the weapon each hand holds
// afterwards. nil leaves a hand as it is; a zero Weapon empties it (a shield
// or a held item in the off hand, nothing in either). Speed, damage range and
// which hands hold a weapon are not stat deltas: a swap that touches a weapon
// slot names the weapons.
type WeaponSwap struct {
	MainHand *engine.Weapon `json:"mainHand,omitempty"`
	OffHand  *engine.Weapon `json:"offHand,omitempty"`
}

// Stats are the sheet totals the engine starts from.
type Stats struct {
	SpellDamage map[string]float64 `json:"spellDamage"` // school name -> bonus damage
	SpellCrit   map[string]float64 `json:"spellCrit"`   // school name -> percent
	SpellHit    float64            `json:"spellHit"`
	Healing     float64            `json:"healing"`
	Intellect   float64            `json:"intellect"`
	Spirit      float64            `json:"spirit"`
	MP5         float64            `json:"mp5"`
	HP5         float64            `json:"hp5"`
	HealthMax   float64            `json:"healthMax"`
	ManaMax     float64            `json:"manaMax"`
	CritPerInt  float64            `json:"critPerInt"`
	ManaPerInt  float64            `json:"manaPerInt"`
	HPPerSta    float64            `json:"hpPerSta"`
	HastePct    float64            `json:"hastePct"`
	RangedCrit  float64            `json:"rangedCrit"`
	// What the character sheet says about the mana regeneration, per second
	// (addon 1.12, GetManaRegenFromSpirit and GetManaRegen): from spirit
	// outside the five-second rule, and everything while casting. They
	// replace the class formula and the gear's mp5: the sheet has buffs too.
	SpiritRegen       float64        `json:"spiritRegen"`
	CastingRegen      *float64       `json:"castingRegen"`
	Wand              engine.Wand    `json:"wand"`
	LifeTap           engine.LifeTap `json:"lifeTap"`
	Strength          float64        `json:"strength,omitempty"`
	Agility           float64        `json:"agility,omitempty"`
	AttackPower       float64        `json:"attackPower,omitempty"`
	RangedAttackPower float64        `json:"rangedAttackPower,omitempty"`
	FeralAP           float64        `json:"feralAp,omitempty"`
	MeleeCrit         float64        `json:"meleeCrit,omitempty"`
	MeleeHit          float64        `json:"meleeHit,omitempty"`
	OffhandHit        float64        `json:"offhandHit,omitempty"`
	Expertise         float64        `json:"expertise,omitempty"`
	OffhandExpertise  float64        `json:"offhandExpertise,omitempty"`
	ArmorPen          float64        `json:"armorPen,omitempty"`
	SpellPen          float64        `json:"spellPen,omitempty"`
	MeleeHastePct     float64        `json:"meleeHastePct,omitempty"`
	RangedHastePct    float64        `json:"rangedHastePct,omitempty"`
	CritPerAgi        float64        `json:"critPerAgi,omitempty"`
	Armor             float64        `json:"armor,omitempty"`
	Defense           float64        `json:"defense,omitempty"`
	Dodge             float64        `json:"dodge,omitempty"`
	Parry             float64        `json:"parry,omitempty"`
	Block             float64        `json:"block,omitempty"`
	BlockValue        float64        `json:"blockValue,omitempty"`
	OverrideSPByAP    float64        `json:"overrideSpByAp,omitempty"`
	OverrideAPBySP    float64        `json:"overrideApBySp,omitempty"`
	MainHand          engine.Weapon  `json:"mainHand,omitempty"`
	OffHand           engine.Weapon  `json:"offHand,omitempty"`
	Ranged            engine.Weapon  `json:"ranged,omitempty"`
	PetDPS            float64        `json:"petDps,omitempty"`
	// BaseMana is the class's mana without intellect, as far as the caller
	// can tell (the pool minus what the intellect gives). Character.SpellCosts
	// replace it where they say it exactly.
	BaseMana float64 `json:"baseMana,omitempty"`
}

// Evaluation is one stat delta to rate (an item swap, or a package prefix).
type Evaluation struct {
	Key            string               `json:"key"`
	Delta          map[string]float64   `json:"delta"`
	NoMC           bool                 `json:"noMc,omitempty"`           // skip Monte-Carlo refinement (helper evaluations like rm:/pt:)
	HasSetChange   bool                 `json:"hasSetChange,omitempty"`   // true when active non-sheet set bonus spells differ from baseline
	SetBonusSpells []int                `json:"setBonusSpells,omitempty"` // replacement active set bonus spell ids when HasSetChange is true
	HasProcChange  bool                 `json:"hasProcChange,omitempty"`  // true when item-sourced procs/on-use effects differ from baseline
	Procs          []engine.ProcEffect  `json:"procs,omitempty"`          // replacement item procs when HasProcChange is true
	OnUse          []engine.OnUseEffect `json:"onUse,omitempty"`          // replacement item on-use effects when HasProcChange is true
	// Weapons names the weapons after a swap that touches a weapon slot. The
	// best rotation is then picked again for this evaluation, whatever
	// Input.Reoptimize says: with another weapon set another one may win
	// (Lava Lash needs an off-hand weapon).
	Weapons *WeaponSwap `json:"weapons,omitempty"`
}

// Result is the metric change of one evaluation. MC marks gains that were
// refined by the Monte-Carlo runs (the rest keep the closed-form delta).
type Result struct {
	Value   float64 `json:"value"`
	Gain    float64 `json:"gain"`
	GainPct float64 `json:"gainPct"`
	MC      bool    `json:"mc,omitempty"`
}

// HealOption is one heal-rank candidate of the healer rotation: what one
// cast gives, what it costs, and what the whole rotation sustains with it
// under the mana budget (the number the rank choice uses).
type HealOption struct {
	SpellID       int     `json:"spellId"`
	Name          string  `json:"name"`
	Rank          int     `json:"rank"`
	HealPerCast   float64 `json:"healPerCast"`
	ManaPerCast   float64 `json:"manaPerCast"`
	CastSec       float64 `json:"castSec"`
	HealPerMana   float64 `json:"healPerMana"`
	HPSThroughput float64 `json:"hpsThroughput"` // heal per cast / cast time, mana ignored
	HPSSustained  float64 `json:"hpsSustained"`  // the rotation's HPS under the mana budget
	// BonusLossPct: the rank is outgrown and heals with this much less of
	// the healing bonus (percent).
	BonusLossPct float64 `json:"bonusLossPct,omitempty"`
	Chosen       bool    `json:"chosen,omitempty"`
}

// Downrank says which spell rank the rotation should cast when a lower (or
// cheaper) rank beats the biggest heal under the mana budget.
type Downrank struct {
	SpellID     int     `json:"spellId"`
	Name        string  `json:"name"`
	Rank        int     `json:"rank"`
	InsteadID   int     `json:"insteadId"`
	InsteadName string  `json:"insteadName"`
	InsteadRank int     `json:"insteadRank"`
	GainPct     float64 `json:"gainPct"` // how much more the metric sustains vs the naive pick
}

// CoverageEntry says what the model does with one known spell or talent.
type CoverageEntry struct {
	SpellID    int     `json:"spellId"`
	Name       string  `json:"name"`
	Rank       int     `json:"rank,omitempty"` // the spell's rank, or the points in the talent
	Status     string  `json:"status"`         // used, sheet, idle, unmodeled, none (talents.Status*)
	Reason     string  `json:"reason"`         // a short code the app turns into a sentence
	Unverified bool    `json:"unverified,omitempty"`
	Note       string  `json:"note,omitempty"`  // the rule's source note (English)
	Value      float64 `json:"value,omitempty"` // idle spells: the metric of the best rotation with it
}

// Coverage lists every known spell and every talent with what the model does
// with it, so that nothing is left out silently.
type Coverage struct {
	Spells     []CoverageEntry `json:"spells"`
	Talents    []CoverageEntry `json:"talents"`
	SetBonuses []CoverageEntry `json:"setBonuses,omitempty"`
	// TalentValues is "tables" when the per-rank values came from the trait
	// tables, "basepoints" when only SpellEffect was in the cache (one rank's
	// value for every rank).
	TalentValues string `json:"talentValues"`
	Candidates   int    `json:"candidates"` // how many rotations were compared
}

// Output is the engine's answer. Errors are reported in the payload (exit
// code 0), the same convention as app_bridge.py.
type Output struct {
	Engine          string             `json:"engine"`
	Fight           *engine.Fight      `json:"fight,omitempty"` // as evaluated: defaults and automatic values resolved
	Baseline        *engine.Metrics    `json:"baseline,omitempty"`
	Spec            string             `json:"spec,omitempty"`
	SpellbookSource string             `json:"spellbookSource,omitempty"`
	Downrank        *Downrank          `json:"downrank,omitempty"`
	HealOptions     []HealOption       `json:"healOptions,omitempty"`
	Coverage        *Coverage          `json:"coverage,omitempty"`
	Situations      []Situation        `json:"situations,omitempty"`
	GroupRotations  []Situation        `json:"groupRotations,omitempty"`
	HealTable       *HealTable         `json:"healTable,omitempty"`
	DamageTable     *DamageTable       `json:"damageTable,omitempty"`
	Spells          []SpellNumbers     `json:"spells,omitempty"`
	Results         map[string]Result  `json:"results,omitempty"`
	Buffs           map[string]float64 `json:"buffs,omitempty"` // as applied (Input.Buffs)
	Error           string             `json:"error,omitempty"`
}

// SpellNumbers is what one cast of a known spell rank does in the model,
// without crits: the numbers the game's tooltip shows for the same spell,
// so the caller can lay the two side by side.
type SpellNumbers struct {
	SpellID   int     `json:"spellId"`
	BaseID    int     `json:"baseId"`
	Rank      int     `json:"rank,omitempty"`
	Level     int     `json:"level"` // level the rank is learned at
	DirectMin float64 `json:"directMin,omitempty"`
	DirectMax float64 `json:"directMax,omitempty"`
	Periodic  float64 `json:"periodic,omitempty"` // all ticks together
	Ticks     float64 `json:"ticks,omitempty"`
	Absorb    float64 `json:"absorb,omitempty"`
	Mana      float64 `json:"mana"`
	CastSec   float64 `json:"castSec"`
	// GCDSec is the global cooldown of the spell with the sheet's haste: no
	// cast occupies less time (CastSec is the longer of cast time and GCD).
	GCDSec float64 `json:"gcdSec,omitempty"`
	// Channeled says that the ticks land while the spell is cast: CastSec
	// is the whole channel, and what ends it early loses the ticks left.
	Channeled bool `json:"channeled,omitempty"`
	Heal      bool `json:"heal,omitempty"`
	// BonusLossPct is the share of the healing bonus an outgrown heal rank
	// has lost, in percent (0 = the rank heals with the full bonus).
	BonusLossPct float64 `json:"bonusLossPct,omitempty"`
}
