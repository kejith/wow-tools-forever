package engine

import "math"

// SpellModOp is the client's SpellModOp for aura 107/108 talent modifiers.
// The listed ones are those the engine applies (Understood); talents with
// another op show up in the coverage report instead of being dropped
// silently.
type SpellModOp int

const (
	OpDamage     SpellModOp = 0  // direct damage and healing
	OpDuration   SpellModOp = 1  // duration of the periodic effect
	OpPoints0    SpellModOp = 3  // base points of effect 0
	OpRange      SpellModOp = 5  // no influence on the metrics
	OpCrit       SpellModOp = 7  // crit chance
	OpAllPoints  SpellModOp = 8  // base points of every effect
	OpPushback   SpellModOp = 9  // no influence: the model takes no damage
	OpCastTime   SpellModOp = 10 // cast time
	OpCooldown   SpellModOp = 11 // cooldown
	OpPoints1    SpellModOp = 12 // base points of effect 1
	OpCost       SpellModOp = 14 // mana cost
	OpCritDamage SpellModOp = 15 // crit damage bonus
	OpHit        SpellModOp = 16 // hit chance
	OpProcChance SpellModOp = 18 // chance of the effect the spell triggers (Improved Poisons)
	OpPeriodic   SpellModOp = 22 // periodic damage and healing
	OpPoints2    SpellModOp = 23 // base points of effect 2
)

// Understood reports whether the engine applies a spell modifier op.
func Understood(op SpellModOp) bool {
	switch op {
	case OpDamage, OpDuration, OpPoints0, OpCrit, OpAllPoints, OpCastTime, OpCooldown,
		OpPoints1, OpCost, OpCritDamage, OpHit, OpProcChance, OpPeriodic, OpPoints2:
		return true
	}
	return false
}

// pointsOp is the op that changes the base points of one effect index.
func pointsOp(index int) SpellModOp {
	switch index {
	case 0:
		return OpPoints0
	case 1:
		return OpPoints1
	case 2:
		return OpPoints2
	}
	return -1
}

// SpellMod is one decoded talent modifier: flat (aura 107) or percent
// (aura 108), applied to the spells whose class mask intersects Mask.
type SpellMod struct {
	Op    SpellModOp
	Pct   bool
	Value float64
	Mask  [4]uint32
}

// Matches reports whether the modifier applies to a spell.
func (m SpellMod) Matches(sp *Spell) bool { return maskMatch(sp.ClassMask, m.Mask) }

func maskMatch(spell, mod [4]uint32) bool {
	for i := range spell {
		if spell[i]&mod[i] != 0 {
			return true
		}
	}
	return false
}

// DotStack raises the damage (and the health drained) of some spells for
// every one of the caster's DoTs on the target: Soul Siphon, Power in Light.
// The model takes the DoTs the rotation maintains as active.
type DotStack struct {
	PctPerDot float64
	Max       int          // most DoTs that count
	Affects   map[int]bool // base ids of the spells that gain
	Counts    map[int]bool // base ids of the DoTs that count
}

// ChannelHaste makes the caster's DoTs tick faster while a spell is
// channeled (Wrack). The DoT keeps its duration (confirmed in the game), so
// the faster ticks are extra damage; see the note in sim/data/overrides.json.
type ChannelHaste struct {
	Channel int          // base id of the channeled spell
	Pct     float64      // how much faster the DoTs tick
	Affects map[int]bool // base ids of the DoTs
}

// KillProc is a buff the caster gains with a chance when they kill a target
// (Spirit Tap): more spirit, and more of the mana regeneration continues
// while casting. How often it is up depends on the kills the fight assumes
// (Fight.KillsPerMinute).
type KillProc struct {
	ChancePct       float64
	DurationSec     float64
	SpiritPct       float64 // percent more spirit while it is up
	CastingRegenPct float64 // percent of the regeneration that continues while casting, on top of the talents
}

// uptime is the share of the fight the buff is up: with n kills falling into
// one buff duration, the chance that at least one of them triggered it.
func (p KillProc) uptime(fight Fight) float64 {
	n := p.DurationSec * fight.KillsPerMinute / 60
	chance := p.ChancePct / 100
	if n <= 0 || chance <= 0 {
		return 0
	}
	if chance > 1 {
		chance = 1
	}
	if n < 1 {
		return chance * n
	}
	return 1 - math.Pow(1-chance, n)
}

// StackProc is a stacking vulnerability debuff applied with a chance per
// rank when casting spells of its schools (Shadow Weaving: 33/67/100%
// chance for +2% Shadow damage taken, stacking up to 5, 15 s duration).
type StackProc struct {
	ChancePct   float64
	PctPerStack float64
	MaxStacks   int
	DurationSec float64
	SchoolMask  uint32
	// TriggerBases: only casts of these spells (first ranks) add a stack
	// (Improved Scorch: Scorch). Empty: every cast of the schools does.
	TriggerBases map[int]bool
}

// triggeredBy reports whether a landed cast adds a stack.
func (p StackProc) triggeredBy(sp *Spell, sc School) bool {
	if len(p.TriggerBases) > 0 {
		return sp != nil && p.TriggerBases[sp.BaseID]
	}
	return p.SchoolMask&(1<<uint(sc)) != 0
}

// CritDebuff is a debuff triggered when a specific spell crits, boosting
// subsequent damage of its schools for up to Charges hits or DurationSec
// (Improved Shadow Bolt: +4..20% Shadow damage for 4 charges / 12 s).
type CritDebuff struct {
	Pct         float64
	Charges     int
	DurationSec float64
	TriggerBase int    // base id of the spell whose crit triggers it (Shadow Bolt)
	SchoolMask  uint32 // schools that gain from the debuff
	// OnHit: every hit of the trigger applies it, not only a crit (Stormstrike:
	// the next Nature spell on the target deals more).
	OnHit bool
}

// InstantProc makes a target spell instant-cast (GCD only) when a tick of
// one of the triggering spells procs (Nightfall: 2/4% on Corruption or
// Drain Life ticks -> instant Shadow Bolt within 10 s).
type InstantProc struct {
	ChancePct   float64
	DurationSec float64
	FromBases   map[int]bool // base ids whose ticks can proc it
	CastBase    int          // base id of the spell made instant
}

// CritManaRefund refunds a percentage of a spell's base mana cost on crit
// (Paladin Illumination, Mage Master of Elements).
type CritManaRefund struct {
	Pct        float64
	SchoolMask uint32
	HealOnly   bool
}

// CastRegenProc is a buff triggered by casting a specific spell that lets
// spirit mana regeneration continue while casting for a duration (Improved Stormstrike).
type CastRegenProc struct {
	TriggerBase     int     // base id of the spell whose cast can trigger the buff
	ChancePct       float64 // chance per cast (0..100)
	DurationSec     float64 // duration of the buff in seconds
	CastingRegenPct float64 // additional percent of spirit regen active while casting
}

// Mods are the talent effects that the character sheet does NOT already
// include. Sheet-visible auras (flat stats, flat bonus damage, spell crit,
// hit) must not land here, or they would count twice: the snapshot has them.
type Mods struct {
	SchoolDamagePct    [NumSchools]float64 // aura 79: percent damage done per school
	SchoolCostPct      [NumSchools]float64 // aura 72: percent mana cost per school (negative = cheaper)
	SchoolCritBonusPct [NumSchools]float64 // extra damage on crit as % of crit damage (e.g. Ignite)
	SpellMods          []SpellMod          // aura 107/108
	DotStacks          []DotStack
	ChannelHastes      []ChannelHaste
	KillProcs          []KillProc
	StackProcs         []StackProc
	CritDebuffs        []CritDebuff
	InstantProcs       []InstantProc
	CritManaRefunds    []CritManaRefund
	CastRegenProcs     []CastRegenProc
	Procs              []ProcEffect
	OnUse              []OnUseEffect
	// WeaponDamage is aura 79 of a talent that needs a kind of weapon
	// (Two-Handed Weapon Specialization): it counts while the main hand is
	// one of those kinds, so it follows a weapon swap.
	WeaponDamage []WeaponDamageMod
	// OffHandDamagePct is aura 122: percent more off-hand weapon damage
	// (Dual Wield Specialization).
	OffHandDamagePct float64
	// Combo points. ComboCritPointPct is the chance that a critical strike
	// of an ability that awards a combo point awards a second one (Seal
	// Fate, Blood Frenzy); FinisherPointPct the chance that a finishing move
	// awards one (Ruthlessness); FinisherEnergy the energy a five-point
	// finishing move returns on average (Relentless Strikes). ComboUpkeep is
	// what a finisher that only keeps a buff up takes per second (Slice and
	// Dice): combo points and energy.
	ComboCritPointPct    float64
	FinisherPointPct     float64
	FinisherEnergy       float64
	ComboUpkeepPointsPS  float64
	ComboUpkeepEnergyPS  float64
	// BaseDamagePct is percent more damage of single spells, by first rank
	// (a rule that names a spell: Improved Mind Flay).
	BaseDamagePct map[int]float64
	// ThreatPct is percent more of all threat generated (aura 10 with every
	// school) that talents give: Defiance. The class's stance or form
	// multiplier (threat.json) comes first, this one on top of it.
	ThreatPct float64
	// TalentRanks is the points in every talent the character has (talent
	// spell id -> rank), for rules that only need to know a talent is taken
	// (Holy Shield's block). Shared by clones: never written after Decode.
	TalentRanks map[int]int
	// Maelstrom is the shaman's Maelstrom Weapon, nil without the talent.
	Maelstrom       *MaelstromWeapon
	DotCritSchools  uint32  // school mask whose DoTs may crit (e.g. Pandemic)
	LifeTapPct      float64 // Improved Life Tap: percent more mana per tap
	HealingPct      float64 // percent more healing done
	CastingRegenPct float64 // Meditation: percent of spirit regeneration that continues while casting
	WandPct         float64 // Wand Specialization: percent more wand damage
	// Stat-to-power conversions (Spiritual Guidance, Mental Quickness, Mental Dexterity):
	// already in the character sheet for worn gear, applied to item stat changes.
	SPPerSpirit   float64
	HealPerSpirit float64
	SPPerInt      float64
	HealPerInt    float64
	APPerInt      float64
	// Percent more of an attribute (aura 137, e.g. Mental Strength): in the
	// sheet for worn gear, applied to item changes.
	IntellectPct float64
	SpiritPct    float64
	StaminaPct   float64
}

// Clone returns a copy of Mods with independent slices so per-evaluation set
// bonus changes can mutate Mods safely across concurrent workers.
func (m Mods) Clone() Mods {
	out := m
	if len(m.SpellMods) > 0 {
		out.SpellMods = append([]SpellMod(nil), m.SpellMods...)
	}
	if len(m.DotStacks) > 0 {
		out.DotStacks = append([]DotStack(nil), m.DotStacks...)
	}
	if len(m.ChannelHastes) > 0 {
		out.ChannelHastes = append([]ChannelHaste(nil), m.ChannelHastes...)
	}
	if len(m.KillProcs) > 0 {
		out.KillProcs = append([]KillProc(nil), m.KillProcs...)
	}
	if len(m.StackProcs) > 0 {
		out.StackProcs = append([]StackProc(nil), m.StackProcs...)
	}
	if len(m.CritDebuffs) > 0 {
		out.CritDebuffs = append([]CritDebuff(nil), m.CritDebuffs...)
	}
	if len(m.InstantProcs) > 0 {
		out.InstantProcs = append([]InstantProc(nil), m.InstantProcs...)
	}
	if len(m.CritManaRefunds) > 0 {
		out.CritManaRefunds = append([]CritManaRefund(nil), m.CritManaRefunds...)
	}
	if len(m.CastRegenProcs) > 0 {
		out.CastRegenProcs = append([]CastRegenProc(nil), m.CastRegenProcs...)
	}
	if len(m.Procs) > 0 {
		out.Procs = append([]ProcEffect(nil), m.Procs...)
	}
	if len(m.OnUse) > 0 {
		out.OnUse = append([]OnUseEffect(nil), m.OnUse...)
	}
	if len(m.WeaponDamage) > 0 {
		out.WeaponDamage = append([]WeaponDamageMod(nil), m.WeaponDamage...)
	}
	return out
}

// WeaponDamageMod is percent damage done (aura 79) that needs a kind of
// weapon in the main hand.
type WeaponDamageMod struct {
	SubclassMask uint32  // item subclasses of the weapons it works with
	SchoolMask   uint32  // bit = 1 << School
	Pct          float64
}

// schoolDamagePct is the percent damage done in a school: the talents' aura
// 79, with the ones that need a kind of weapon counted while the main hand
// is one.
func (st *State) schoolDamagePct(sc School) float64 {
	v := st.Mods.SchoolDamagePct[sc]
	for _, w := range st.Mods.WeaponDamage {
		if w.SchoolMask&(1<<uint(sc)) != 0 && st.MainHand.Fits(w.SubclassMask) {
			v += w.Pct
		}
	}
	return v
}

// MaxComboPoints is what a finishing move spends at most; the model spends
// finishers at that.
const MaxComboPoints = 5

// FlatFor is the sum of the talents' flat modifiers of an op for a spell,
// for the class modules.
func (m *Mods) FlatFor(op SpellModOp, sp *Spell) float64 { return m.flat(op, sp) }

// flat sums the flat modifiers of an op for a spell.
func (m *Mods) flat(op SpellModOp, sp *Spell) float64 {
	var v float64
	for _, mod := range m.SpellMods {
		if mod.Op == op && !mod.Pct && maskMatch(sp.ClassMask, mod.Mask) {
			v += mod.Value
		}
	}
	return v
}

// pct multiplies the percent modifiers of an op for a spell (1.0 = none).
func (m *Mods) pct(op SpellModOp, sp *Spell) float64 {
	v := 1.0
	for _, mod := range m.SpellMods {
		if mod.Op == op && mod.Pct && maskMatch(sp.ClassMask, mod.Mask) {
			v *= 1 + mod.Value/100
		}
	}
	return v
}

// points applies the base-point modifiers of one effect: the client changes
// the effect's base value, the spell power bonus comes on top afterwards.
func (m *Mods) points(base float64, e *Effect, sp *Spell) float64 {
	op := pointsOp(e.Index)
	base += m.flat(OpAllPoints, sp)
	base *= m.pct(OpAllPoints, sp)
	if op >= 0 {
		base += m.flat(op, sp)
		base *= m.pct(op, sp)
	}
	return base
}

// dotMayCrit reports whether periodic damage of a school crits.
func (m *Mods) dotMayCrit(school School) bool {
	return m.DotCritSchools&(1<<uint(school)) != 0
}

// dotStackPct is the damage factor a spell gains from the DoTs the rotation
// keeps up (1.0 = none). dots are the base ids of those DoTs.
func (m *Mods) dotStackPct(sp *Spell, dots map[int]bool) float64 {
	v := 1.0
	for _, ds := range m.DotStacks {
		if !ds.Affects[sp.BaseID] {
			continue
		}
		n := 0
		for base := range dots {
			if ds.Counts[base] {
				n++
			}
		}
		if ds.Max > 0 && n > ds.Max {
			n = ds.Max
		}
		v *= 1 + ds.PctPerDot*float64(n)/100
	}
	return v
}

// channelHaste is how much faster a DoT ticks while `channel` is channeled
// (0 = not at all).
func (m *Mods) channelHaste(channel, dot *Spell) float64 {
	if channel == nil || dot == nil {
		return 0
	}
	var v float64
	for _, ch := range m.ChannelHastes {
		if ch.Channel == channel.BaseID && ch.Affects[dot.BaseID] {
			v += ch.Pct
		}
	}
	return v
}
