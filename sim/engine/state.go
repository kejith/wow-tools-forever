// Package engine evaluates a character's rotation against a target and
// returns role metrics (Stage 1: deterministic expectations; resolve_cast
// takes an optional rng as the seam for the later Monte-Carlo stage).
//
// Numbers that are Forever server-side and unverified carry their source in
// sim/data/*.json or a comment; the hit table below comes from Forever's own
// Camelot/PaperDollFrameStats.lua (via scripts/upgrades.py).
package engine

import "math"

// School indexes the seven damage schools (mask bit = 1 << School).
type School int

const (
	Physical School = iota
	Holy
	Fire
	Nature
	Frost
	Shadow
	Arcane
	NumSchools
)

var schoolNames = [NumSchools]string{"physical", "holy", "fire", "nature", "frost", "shadow", "arcane"}

// SchoolByName maps the canonical lowercase name to the index (-1 if unknown).
func SchoolByName(name string) School {
	for i, n := range schoolNames {
		if n == name {
			return School(i)
		}
	}
	return -1
}

// Name returns the canonical lowercase school name.
func (s School) Name() string {
	if s < 0 || s >= NumSchools {
		return "unknown"
	}
	return schoolNames[s]
}

// Spell miss chance in percent against a target 0..3 levels above the
// character. Source: Forever's Camelot/PaperDollFrameStats.lua (same
// constants as scripts/upgrades.py). No miss remains once the hit covers
// it (Classic keeps 1 %): a combat log of 2026-11-20 has no miss in 557
// casts and 645 area pulses on enemies up to the character's level, with
// 5 % hit.
var SpellMiss = map[int]float64{0: 4, 1: 5, 2: 6, 3: 17}

// Forever physical miss, dodge, and parry chances in percent by target level
// delta (0..3). Source: Forever's Camelot/PaperDollFrameStats.lua lines 15-20, 460.
var (
	ForeverMeleeMiss  = map[int]float64{0: 5.0, 1: 5.2, 2: 5.4, 3: 9.0}
	ForeverEnemyDodge = map[int]float64{0: 5.0, 1: 5.5, 2: 6.0, 3: 6.5}
	ForeverEnemyParry = map[int]float64{0: 5.0, 1: 5.5, 2: 6.0, 3: 14.0}
)

const MinMiss = 0.0

// Crit bonus damage: spells +50%, melee/ranged +100% (Classic rules).
const (
	SpellCritBonus = 0.5
	WhiteCritBonus = 1.0
)

// Wand is the equipped wand as the snapshot reports it.
type Wand struct {
	DPS    float64 `json:"dps"`
	Speed  float64 `json:"speed"`
	School string  `json:"school"`
	Skill  float64 `json:"skill"` // weapon skill (Wands)
}

// LifeTap is the character's known Life Tap rank, numbers parsed from the
// spell text by the Python side: the amounts at the sheet's spirit. Spell
// power does not change them (combat log of 2026-11-20: the same mana per
// cast at 209 and at 231 spell power).
type LifeTap struct {
	HealthPerCast float64 `json:"healthPerCast"`
	ManaPerCast   float64 `json:"manaPerCast"`
}

// lifeTapPerSpirit is how much one point of spirit adds to the health a
// Life Tap takes and the mana it gives. Source: the spell's description in
// the client's Spell table, "Converts ($m1+$SPI*1) Health into ... Mana".
// The combat log of 2026-11-20 agrees: with Improved Life Tap 2/2 a cast
// gave 510 mana at 120 spirit, 538 with 23 more and 552 with 35 more.
const lifeTapPerSpirit = 1.0

// Weapon represents an equipped melee or ranged weapon.
type Weapon struct {
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	Speed     float64 `json:"speed"`
	NormSpeed float64 `json:"normSpeed,omitempty"` // 1.7 dagger, 2.4 1H, 3.3 2H, 2.8 ranged
	DPS       float64 `json:"dps"`
	Skill     float64 `json:"skill"`
	// Kind is the item's weapon subclass plus one (1 = one-handed axe,
	// 2 = two-handed axe, 16 = dagger); 0 means the type is not known.
	// Abilities and talents that need a kind of weapon check it (Backstab:
	// a dagger; Two-Handed Weapon Specialization: a two-hander).
	Kind int `json:"kind,omitempty"`
}

// Fits reports whether the weapon is one of the kinds in an item subclass
// mask (SpellEquippedItems). No mask, or a weapon of unknown kind, fits.
func (w Weapon) Fits(subclassMask uint32) bool {
	if subclassMask == 0 || w.Kind <= 0 {
		return true
	}
	return subclassMask&(1<<uint(w.Kind-1)) != 0
}

// Avg returns the weapon's average base hit damage.
func (w Weapon) Avg() float64 {
	if w.Min > 0 || w.Max > 0 {
		return (w.Min + w.Max) / 2
	}
	if w.DPS > 0 && w.Speed > 0 {
		return w.DPS * w.Speed
	}
	return 0
}

// State is the character at the moment of evaluation: snapshot sheet totals
// (gear and buffs included) plus the talent modifiers that the sheet does
// not show. Copy it with ApplyDelta to rate an item swap.
type State struct {
	ClassFile  string
	Spec       string
	Level      int
	SP         [NumSchools]float64 // bonus spell damage per school (sheet totals)
	// AutoShot is the hunter's Auto Shot spell, for the talents that name
	// its class mask (Mortal Shots); nil = no such talents apply.
	AutoShot *Spell `json:"-"`
	// DamageTaken is what the target takes more from each hit of a school
	// (Judgement of the Crusader): in full on a weapon strike, by the
	// spell's coefficient on a spell.
	DamageTaken [NumSchools]float64 `json:"-"`
	Healing    float64
	Crit       [NumSchools]float64 // spell crit percent per school
	Hit        float64             // spell hit percent from gear/talents on the sheet
	Strength   float64
	Agility    float64
	Intellect  float64
	Spirit     float64
	AttackPower       float64
	RangedAttackPower float64
	FeralAP           float64
	MeleeCrit         float64
	MeleeHit          float64
	OffhandHit        float64 // extra offhand hit percent (GetOffhandHitModifier - GetHitModifier)
	Expertise         float64 // percent dodge/parry reduction (Forever GetExpertise)
	OffhandExpertise  float64 // offhand expertise percent (0 = uses Expertise)
	ArmorPen          float64 // flat armor penetration (Forever GetArmorPenetration)
	SpellPen          float64 // flat spell penetration reducing target school resistance
	MeleeHastePct     float64
	RangedHastePct    float64
	CritPerAgi        float64
	APPerStr          float64
	APPerAgi          float64
	RAPPerAgi         float64
	OverrideSPByAP    float64 // Forever GetOverrideSpellPowerByAP (e.g. Mental Quickness / Sheath of Light)
	OverrideAPBySP    float64 // Forever GetOverrideAPBySpellPower
	Armor             float64 // character's effective armor (for tank mitigation/EHP)
	Defense           float64 // character's effective defense skill (for tank metrics)
	Dodge             float64 // character's dodge percent
	Parry             float64 // character's parry percent
	Block             float64 // character's block percent
	BlockValue        float64 // character's shield block value
	MP5        float64 // mana per 5 s that works while casting (gear)
	HP5        float64
	HealthMax  float64
	ManaMax    float64
	CritPerInt float64 // spell crit percent per point of intellect
	ManaPerInt float64
	HPPerSta   float64
	HastePct   float64
	RangedCrit float64
	// Mana regeneration while not casting, per second: base + spirit * factor.
	// The per-class constants are Classic approximations (see run.buildState);
	// talents decide how much of it continues while casting (Mods.CastingRegenPct).
	RegenBasePS       float64
	RegenSpiritFactor float64
	Wand              Wand
	MainHand          Weapon
	OffHand           Weapon
	Ranged            Weapon
	PetDPS            float64
	LifeTap           LifeTap
	Mods              Mods
	// BaseMana is the class's mana at this level without intellect: what a
	// cost in percent (Cost.PctBase) is a share of. 0 = unknown, such spells
	// then cost nothing.
	BaseMana float64
	// MainHandEnchant and OffHandEnchant are the temporary weapon enchants of
	// the snapshot (SpellItemEnchantment ids; 0 = none or not exported).
	MainHandEnchant int
	OffHandEnchant  int
	// MainHandImbue and OffHandImbue are the weapon imbues the class module
	// takes as active (Windfury, Flametongue). The off-hand one counts while
	// there is a weapon in the off hand.
	MainHandImbue *WeaponImbue
	OffHandImbue  *WeaponImbue
}

// RegenPS is the full mana regeneration per second outside the five-second rule.
func (st *State) RegenPS() float64 {
	return st.RegenBasePS + st.Spirit*st.RegenSpiritFactor
}

// Regen is the mana regeneration per second over a fight: while casting
// (gear mp5 plus the share of the spirit regeneration the talents let
// through) and while idle (outside the five-second rule). Buffs from kills
// (Spirit Tap) count for the share of the fight they are up.
func (st *State) Regen(fight Fight) (casting, idle float64) {
	return st.RegenWithExtra(fight, 0)
}

// RegenWithExtra is Regen with extraCastingPct additional in-combat spirit
// regeneration percentage (e.g. from cast-triggered procs like Improved Stormstrike).
func (st *State) RegenWithExtra(fight Fight, extraCastingPct float64) (casting, idle float64) {
	full := st.RegenPS()
	share := math.Min(100, st.Mods.CastingRegenPct+extraCastingPct) / 100
	casting, idle = full*share, full
	for _, p := range st.Mods.KillProcs {
		up := p.uptime(fight)
		if up <= 0 {
			continue
		}
		boosted := st.RegenBasePS + st.Spirit*(1+p.SpiritPct/100)*st.RegenSpiritFactor
		boostedShare := math.Min(100, st.Mods.CastingRegenPct+extraCastingPct+p.CastingRegenPct) / 100
		casting += up * (boosted*boostedShare - full*share)
		idle += up * (boosted - full)
	}
	return st.MP5/5 + casting, st.MP5/5 + idle
}

// CastRegenBonusPct returns the expected extra in-combat spirit regeneration
// percent from Mods.CastRegenProcs given each base spell's cast rate (casts/sec).
func (st *State) CastRegenBonusPct(rateByBase map[int]float64) float64 {
	var extra float64
	for _, p := range st.Mods.CastRegenProcs {
		rate := rateByBase[p.TriggerBase]
		if rate <= 0 || p.ChancePct <= 0 || p.DurationSec <= 0 || p.CastingRegenPct <= 0 {
			continue
		}
		chance := math.Min(1, p.ChancePct/100)
		// Expected uptime over a periodic cast cadence: 1 - (1 - p)^(rate * dur).
		var up float64
		if chance >= 1 {
			up = math.Min(1, rate*p.DurationSec)
		} else {
			up = 1 - math.Pow(1-chance, rate*p.DurationSec)
		}
		extra += up * p.CastingRegenPct
	}
	return extra
}

// KillProcUptime is the share of the fight (0..1) the character's kill buff
// is up; 0 without such a talent or without kills.
func (st *State) KillProcUptime(fight Fight) float64 {
	up := 0.0
	for _, p := range st.Mods.KillProcs {
		up = math.Max(up, p.uptime(fight))
	}
	return up
}

// defenseTablePerPoint is the percent of dodge, parry, block and miss (and the
// fewer crits taken) one point of defense skill is worth: the client's
// STAT_PER_DEFENSE (PaperDollFrameStats.lua).
const defenseTablePerPoint = 0.04

// DefenseSkill is the character's defense skill: the sheet's value, or 5 per
// level when the snapshot has none (the addon had no export of it before it
// read UnitDefenseSkill).
func (s *State) DefenseSkill() float64 {
	if s.Defense > 0 {
		return s.Defense
	}
	return s.maxDefense()
}

// maxDefense is the defense skill a character of the level has without gear.
func (s *State) maxDefense() float64 {
	lvl := s.Level
	if lvl <= 0 {
		lvl = 60
	}
	return float64(lvl * 5)
}

// defenseAboveMax is the defense skill beyond the level's maximum.
func (s *State) defenseAboveMax(def float64) float64 {
	return math.Max(0, def-s.maxDefense())
}

// Target is the enemy the rotation runs against.
type Target struct {
	LevelDelta     int                 // levels above the character (0..3)
	Level          int                 // absolute level (character level + delta)
	Defense        float64
	Armor          float64             // base armor (0 = lookup by level in targets.json)
	ArmorReduction float64             // flat armor removed by raid debuffs (Sunder, Faerie Fire, CoR)
	Resistance     [NumSchools]float64 // per-school magic resistance (0 = none)
	FromFront      bool                // true when attacking from the front (enables enemy parry & block)
}

// NewTarget builds the target for a character level and delta. Defense of a
// normal mob is five times its level (Classic rule, unverified for Forever).
func NewTarget(charLevel, delta int) Target {
	lvl := charLevel + delta
	return Target{LevelDelta: delta, Level: lvl, Defense: float64(lvl * 5)}
}

// NewTargetForFight builds the target for a character level and fight config,
// applying any configured target armor, debuffs, resistances, and positioning.
func NewTargetForFight(charLevel int, fight Fight) Target {
	t := NewTarget(charLevel, fight.TargetDelta)
	t.Armor = fight.TargetArmor
	t.ArmorReduction = fight.TargetArmorReduction
	t.Resistance = fight.TargetResistance
	t.FromFront = fight.FromFront
	return t
}

// Fight is the encounter the metric is computed for.
type Fight struct {
	// comboBound and finisherPS are the evaluator's own (combo.go): the
	// finishing moves per second the combo points pay for.
	comboBound bool
	finisherPS float64

	Seconds     float64 `json:"seconds"`
	TargetDelta int     `json:"targetDelta"`
	// KillsPerMinute is how often the character lands a killing blow, which
	// is what buffs like Spirit Tap need. Negative means automatic (run.go:
	// one kill per fight for a damage dealer, none for a healer).
	KillsPerMinute float64 `json:"killsPerMinute"`
	// Targets is how many enemies the fight has at once (0 or 1: one). A
	// damage rotation keeps its DoTs and debuffs on each of them, casts its
	// other spells at one, and its area spells hit them all. All of them
	// live for the whole fight; the metric is the damage on all together.
	Targets int `json:"targets,omitempty"`
	// TargetArmor overrides the default level-based armor from targets.json (> 0).
	TargetArmor float64 `json:"targetArmor,omitempty"`
	// TargetArmorReduction is flat armor stripped by raid debuffs (Sunder, FF, CoR).
	TargetArmorReduction float64 `json:"targetArmorReduction,omitempty"`
	// TargetResistance sets per-school target resistance (e.g. raid boss resists).
	TargetResistance [NumSchools]float64 `json:"targetResistance,omitempty"`
	// FromFront enables enemy parry and block on melee swings (tank/solo front).
	FromFront bool `json:"fromFront,omitempty"`
	// ExecuteShare is the fraction of the fight (0..1) spent in the execute phase
	// (e.g. 0.20 for sub-20% boss HP).
	ExecuteShare float64 `json:"executeShare,omitempty"`
	// HasHealer assumes a group healer keeps the caster's health topped during AoE
	// burns (Hellfire does not abort at 40% HP).
	HasHealer bool `json:"hasHealer,omitempty"`
	// RaidPreset applies standard party/raid buffs and target debuffs ("", "none", "dungeon", "raid").
	RaidPreset string `json:"raidPreset,omitempty"`
	// WorldBuffs applies Classic/Forever world buffs (Onyxia/Nefarian, Zandalar, Songflower, DMT).
	WorldBuffs bool `json:"worldBuffs,omitempty"`
	// MovementPct is the share of the fight spent moving (0..50%), pausing casted/channeled spells
	// while instants and active DoTs keep dealing damage.
	MovementPct float64 `json:"movementPct,omitempty"`
	// PetKind selects the active pet/sacrifice mode for Warlocks ("", "imp", "succubus", "felhunter", "sacrifice").
	PetKind string `json:"petKind,omitempty"`
	// BossProfile selects incoming boss damage profile for tank metrics ("", "standard", "heavy", "fast", "magic").
	BossProfile string `json:"bossProfile,omitempty"`
	// CustomBuffs is a comma-separated list of individual raid/world buffs and target debuffs (e.g. "bloodlust,pi,coe").
	CustomBuffs string `json:"customBuffs,omitempty"`
	// AddCount and AddUptimePct model dynamic add phases (e.g. 3 adds alive for 30% of a boss fight).
	AddCount     int     `json:"addCount,omitempty"`
	AddUptimePct float64 `json:"addUptimePct,omitempty"`
}

// MaxTargets caps the enemies of a fight.
const MaxTargets = 10

// Enemies is the number of enemies the fight has at once.
func (f Fight) Enemies() int {
	switch {
	case f.Targets < 1:
		return 1
	case f.Targets > MaxTargets:
		return MaxTargets
	}
	return f.Targets
}

// DefaultCritPerAgi returns melee/ranged crit percent per point of agility when
// the snapshot does not export critFromAgility directly. Classic/Forever scales
// agility-per-crit linearly with level up to level 60 (20 for most classes, 29
// for Rogue, 53 for Hunter; verified against Forever snapshots at levels 20 & 26).
func DefaultCritPerAgi(classFile string, level int) float64 {
	at60 := 20.0
	switch classFile {
	case "ROGUE":
		at60 = 29.0
	case "HUNTER":
		at60 = 53.0
	}
	if level <= 0 || level >= 60 {
		return 1.0 / at60
	}
	scale := 0.227 + 0.773*float64(level)/60.0
	return 1.0 / (at60 * scale)
}

// magicSchools are all schools that spell power and spell crit apply to.
var magicSchools = []School{Holy, Fire, Nature, Frost, Shadow, Arcane}

// ApplyDelta returns a copy of the state with canonical stat deltas applied,
// including the derived chains (intellect to mana and crit, stamina to
// health). Unknown keys are ignored: stats the metric cannot see (armor,
// resistances) simply do not move it.
func (st *State) ApplyDelta(delta map[string]float64) *State {
	s := *st
	for key, v := range delta {
		if v == 0 {
			continue
		}
		switch key {
		case "sp": // "damage and healing by all spells"
			for _, sc := range magicSchools {
				s.SP[sc] += v
			}
			s.Healing += v
		case "spDamage": // "damage by all spells", no healing
			for _, sc := range magicSchools {
				s.SP[sc] += v
			}
		case "spHoly":
			s.SP[Holy] += v
		case "spFire":
			s.SP[Fire] += v
		case "spNature":
			s.SP[Nature] += v
		case "spFrost":
			s.SP[Frost] += v
		case "spShadow":
			s.SP[Shadow] += v
		case "spArcane":
			s.SP[Arcane] += v
		case "healing":
			s.Healing += v
		case "hit":
			s.Hit += v
			s.MeleeHit += v
		case "spellHit":
			s.Hit += v
		case "meleeHit":
			s.MeleeHit += v
		case "rangedHit":
			if s.ClassFile == "HUNTER" {
				s.MeleeHit += v
			}
		case "crit":
			for _, sc := range magicSchools {
				s.Crit[sc] += v
			}
			s.MeleeCrit += v
			if s.ClassFile == "HUNTER" {
				s.RangedCrit += v
			}
		case "spellCrit":
			for _, sc := range magicSchools {
				s.Crit[sc] += v
			}
		case "spellCritHoly":
			s.Crit[Holy] += v
		case "spellCritFire":
			s.Crit[Fire] += v
		case "spellCritNature":
			s.Crit[Nature] += v
		case "spellCritFrost":
			s.Crit[Frost] += v
		case "spellCritShadow":
			s.Crit[Shadow] += v
		case "spellCritArcane":
			s.Crit[Arcane] += v
		case "str":
			s.Strength += v
			apPer := s.APPerStr
			if apPer == 0 {
				if s.ClassFile == "ROGUE" || s.ClassFile == "HUNTER" {
					apPer = 1
				} else {
					apPer = 2
				}
			}
			s.AttackPower += v * apPer
		case "agi":
			s.Agility += v
			s.AttackPower += v * s.APPerAgi
			s.RangedAttackPower += v * s.RAPPerAgi
			cpa := s.CritPerAgi
			if cpa == 0 {
				cpa = DefaultCritPerAgi(s.ClassFile, s.Level)
			}
			s.MeleeCrit += v * cpa
			if s.ClassFile == "HUNTER" {
				s.RangedCrit += v * cpa
			}
		case "ap":
			s.AttackPower += v
			s.RangedAttackPower += v
		case "meleeAp":
			s.AttackPower += v
		case "rap":
			s.RangedAttackPower += v
		case "feralAp":
			s.FeralAP += v
		case "meleeHaste":
			s.MeleeHastePct += v
			s.RangedHastePct += v
		case "meleeCrit":
			s.MeleeCrit += v
			if s.ClassFile == "HUNTER" {
				s.RangedCrit += v
			}
		case "rangedCrit":
			s.RangedCrit += v
		case "weaponDps":
			if s.MainHand.Speed > 0 {
				s.MainHand.DPS += v
				deltaHit := v * s.MainHand.Speed
				s.MainHand.Min += deltaHit
				s.MainHand.Max += deltaHit
			}
		case "weaponDmg":
			if s.MainHand.Speed > 0 {
				s.MainHand.Min += v
				s.MainHand.Max += v
				s.MainHand.DPS += v / s.MainHand.Speed
			}
		case "offhandDmg":
			if s.OffHand.Speed > 0 {
				s.OffHand.Min += v
				s.OffHand.Max += v
				s.OffHand.DPS += v / s.OffHand.Speed
			}
		case "rangedDps":
			if s.Ranged.Speed > 0 {
				s.Ranged.DPS += v
				deltaHit := v * s.Ranged.Speed
				s.Ranged.Min += deltaHit
				s.Ranged.Max += deltaHit
			}
		case "rangedDmg":
			if s.Ranged.Speed > 0 {
				s.Ranged.Min += v
				s.Ranged.Max += v
				s.Ranged.DPS += v / s.Ranged.Speed
			}
		case "health":
			s.HealthMax += v
		case "mana":
			s.ManaMax += v
		case "int":
			v *= 1 + s.Mods.IntellectPct/100
			s.Intellect += v
			s.ManaMax += v * s.ManaPerInt
			for _, sc := range magicSchools {
				s.Crit[sc] += v * s.CritPerInt
			}
			if p := s.Mods.SPPerInt; p > 0 { // Mental Quickness: intellect feeds spell damage
				for _, sc := range magicSchools {
					s.SP[sc] += v * p
				}
			}
			if p := s.Mods.HealPerInt; p > 0 {
				s.Healing += v * p
			}
			if p := s.Mods.APPerInt; p > 0 { // Mental Dexterity: intellect feeds attack power
				s.AttackPower += v * p
			}
		case "sta":
			s.HealthMax += v * (1 + s.Mods.StaminaPct/100) * s.HPPerSta
		case "spi":
			v *= 1 + s.Mods.SpiritPct/100
			s.Spirit += v
			if p := s.Mods.SPPerSpirit; p > 0 { // Spiritual Guidance: spirit feeds spell damage
				for _, sc := range magicSchools {
					s.SP[sc] += v * p
				}
			}
			s.Healing += v * s.Mods.HealPerSpirit
			if s.LifeTap.ManaPerCast > 0 { // spirit raises what a Life Tap converts
				s.LifeTap.HealthPerCast += v * lifeTapPerSpirit
				s.LifeTap.ManaPerCast += v * lifeTapPerSpirit
			}
		case "mp5":
			s.MP5 += v
		case "hp5":
			s.HP5 += v
		case "wandDps":
			s.Wand.DPS += v
		case "haste":
			s.HastePct += v
		case "expertise":
			s.Expertise += v
			if s.OffhandExpertise > 0 {
				s.OffhandExpertise += v
			}
		case "offhandHit":
			s.OffhandHit += v
		case "armorPen":
			s.ArmorPen += v
		case "spellPen":
			s.SpellPen += v
		case "armor":
			s.Armor += v
		case "defense":
			// An unknown sheet value (0) is the 5 per level every character has:
			// the delta goes on top of that, not on top of zero.
			from := s.DefenseSkill()
			s.Defense = from + v
			// Dodge, parry and block rise by 0.04% per point of defense above
			// the level's maximum (the character sheet counts them in; the
			// delta has to add them).
			gain := s.defenseAboveMax(s.Defense) - s.defenseAboveMax(from)
			s.Dodge += gain * defenseTablePerPoint
			if s.Parry > 0 {
				s.Parry += gain * defenseTablePerPoint
			}
			if s.Block > 0 {
				s.Block += gain * defenseTablePerPoint
			}
		case "dodge":
			s.Dodge += v
		case "parry":
			s.Parry += v
		case "block":
			s.Block += v
		case "blockValue":
			s.BlockValue += v
		}
	}
	// Apply Forever AP<->SP overrides on the stat delta when active.
	if s.OverrideSPByAP > 0 && s.AttackPower != st.AttackPower {
		dSP := (s.AttackPower - st.AttackPower) * s.OverrideSPByAP
		for _, sc := range magicSchools {
			s.SP[sc] += dSP
		}
	}
	if s.OverrideAPBySP > 0 && s.SP[Holy] != st.SP[Holy] {
		s.AttackPower += (s.SP[Holy] - st.SP[Holy]) * s.OverrideAPBySP
	}
	return &s
}
