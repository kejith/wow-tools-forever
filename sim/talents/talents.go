// Package talents turns the character's talent ranks into engine modifiers
// and says, per talent, what the model does with it.
//
// The generic path decodes the talent spell's own aura effects from the DB2:
// aura 79 (percent damage done by school), 72 (mana cost by school), 107/108
// (flat/percent spell modifiers with a class-mask filter), 134 (mana
// regeneration while casting) and a few more. The value of each effect at
// the character's rank comes from the trait tables (catalog.TalentValue):
// Forever has one spell per talent, and its SpellEffect row holds one rank
// only. Auras the character sheet already includes (hit, crit, attributes)
// are not applied again — the snapshot carries them. What the generic path
// cannot express comes from the embedded overrides file, every entry with a
// source note.
package talents

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"sync"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/data"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// Aura numbers of the client the decoder knows.
const (
	auraModThreat           = 10
	auraModDamageDone       = 13
	auraModResistance       = 22
	auraModStat             = 29
	auraModSkill            = 30
	auraModMoveSpeed        = 31
	auraModHealth           = 34
	auraModPower            = 35
	auraProcTriggerSpell    = 42
	auraModParry            = 47
	auraModDodge            = 49
	auraModBlock            = 51
	auraModCrit             = 52
	auraModHit              = 54
	auraModSpellHit         = 55
	auraModSpellCrit        = 57
	auraModCastSpeed        = 65
	auraModSpellCritSchool  = 71
	auraModCostSchoolPct    = 72
	auraModDamagePctDone    = 79
	auraModPowerRegen       = 85
	auraModDamagePctTaken   = 87
	auraModAttackPower      = 99
	auraAddFlatModifier     = 107
	auraAddPctModifier      = 108
	auraModOffhandDamagePct = 122
	auraModSpellPen         = 123
	auraModRangedAP         = 124
	auraModManaRegenCast    = 134
	auraModHealingDone      = 135
	auraModTotalStatPct     = 137
	auraModHealthRegen      = 161
	auraSpellDamageOfStat   = 174
	auraSpellHealingOfStat  = 175
	auraModRating           = 189
	auraModBlockValue       = 274
	auraModCritAll          = 290
	auraModMeleeRangedHste  = 342
	auraModAPOfStat         = 598
	auraModBonusArmor       = 674
)

// allSchoolsMask is the school mask of an aura that works on every school.
const allSchoolsMask = 127

// What the model does with a talent or a spell.
const (
	StatusUsed      = "used"      // changes the number
	StatusSheet     = "sheet"     // already part of the character sheet's numbers
	StatusIdle      = "idle"      // modeled, but its spells are not in the best rotation
	StatusUnmodeled = "unmodeled" // would matter, the model does not have it
	StatusNone      = "none"      // cannot change the metric
)

// rank orders the statuses: a talent takes the best one of its effects.
var statusRank = map[string]int{StatusUsed: 5, StatusSheet: 4, StatusIdle: 3, StatusUnmodeled: 2, StatusNone: 1, "": 0}

// Better reports whether status a says more than status b.
func Better(a, b string) bool { return statusRank[a] > statusRank[b] }

// Info is what the decoder did with one talent. Spell modifiers and rules
// that name spells are judged later against the rotation (run.go): Mods and
// Bases say which spells the talent works on.
type Info struct {
	SpellID    int
	Rank       int
	Status     string // best status of the effects that do not depend on the rotation
	Reason     string
	Unverified bool   // the value or the mechanic is an assumption, not measured in Forever
	Note       string // the override's source note
	Exact      bool   // every value came from the trait tables
	Mods       []engine.SpellMod
	Bases      map[int]bool // base ids of the spells a rule changes
	// Unmodeled is the reason of an effect the model has no number for. The
	// talent may still be used (Status), then it is only partly modeled:
	// what the model gives it is a lower bound.
	Unmodeled string
}

func (i *Info) set(status, reason string) {
	if status == StatusUnmodeled {
		i.Unmodeled = reason
	}
	if Better(status, i.Status) {
		i.Status, i.Reason = status, reason
	}
}

type override struct {
	Name          string             `json:"name"`
	Spells        []int              `json:"spells"`
	Kind          string             `json:"kind"`
	Effect        *int               `json:"effect"`  // effect index whose per-rank value the rule uses
	PerRank       float64            `json:"perRank"` // value per rank when the tables have none
	Value         float64            `json:"value"`   // fixed value, whatever the rank
	Schools       []string           `json:"schools"`
	AffectsBases  []int              `json:"affectsBases"`
	CountsBases   []int              `json:"countsBases"`
	Max           int                `json:"max"`
	DurationSec   float64            `json:"durationSec"`
	Swings        int                `json:"swings"` // kind "proc": the buff lasts for that many white swings
	Trigger       string             `json:"trigger"`
	ICDSec        float64            `json:"icdSec"`
	CostRefundPct float64            `json:"costRefundPct"`
	DamagePct     float64            `json:"damagePct"`
	StatDelta     map[string]float64 `json:"statDelta"`
	Generic       bool               `json:"generic"` // also decode the spell's auras
	// Kind "mask_damage_pct": the spells of this class mask (word 0) deal
	// value * Scale percent more direct damage. Kind "mask_points_pct": their
	// base points change by that percentage.
	Mask       []uint32 `json:"mask"`
	Scale      float64  `json:"scale"`
	Reason     string   `json:"reason"` // kind "ignore": why
	Unverified bool     `json:"unverified"`
	Source     string   `json:"source"`
}

type overridesFile struct {
	Entries []override `json:"entries"`
}

var (
	overridesOnce sync.Once
	overridesMap  map[int]override
	overridesErr  error
)

func loadOverrides() (map[int]override, error) {
	overridesOnce.Do(func() {
		var f overridesFile
		if err := json.Unmarshal(data.Overrides, &f); err != nil {
			overridesErr = fmt.Errorf("overrides.json: %w", err)
			return
		}
		byID := make(map[int]override, len(f.Entries))
		for _, e := range f.Entries {
			for _, id := range e.Spells {
				byID[id] = e
			}
		}
		overridesMap = byID
	})
	return overridesMap, overridesErr
}

// Decode builds the engine modifiers from the talent ranks the addon
// exported (talent spell id -> points in it) and reports per talent what
// became of it, ordered by spell id.
func Decode(cat *catalog.Catalog, ranks map[int]int) (engine.Mods, []Info, error) {
	var mods engine.Mods
	over, err := loadOverrides()
	if err != nil {
		return mods, nil, err
	}
	ids := make([]int, 0, len(ranks))
	for id, rank := range ranks {
		if rank > 0 {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	if len(ids) > 0 {
		mods.TalentRanks = make(map[int]int, len(ids))
		for _, id := range ids {
			mods.TalentRanks[id] = ranks[id]
		}
	}
	var infos []Info
	for _, id := range ids {
		rank := ranks[id]
		info := Info{SpellID: id, Rank: rank, Exact: true}
		o, hasRule := over[id]
		if hasRule {
			applyRule(cat, &mods, &info, o)
		}
		switch {
		case !hasRule && cat.TimedAbility(id):
			// The talent is an ability the player uses for a while (Death
			// Wish, Bestial Wrath, Presence of Mind, Ice Barrier): its auras
			// last for its duration, not all the time, and some sit on the
			// pet. A class module that models it registers it as a cooldown.
			info.set(StatusUnmodeled, "active")
		case !hasRule || o.Generic:
			weapons := cat.WeaponMask(id)
			for _, a := range cat.Auras[id] {
				v, exact := cat.TalentValue(id, a.Index, rank, a.BP)
				if !exact {
					info.Exact = false
				}
				if a.Aura == auraModDamagePctDone && weapons != 0 {
					// The talent needs a kind of weapon (Two-Handed Weapon
					// Specialization): the engine counts it while the main
					// hand is one, so it follows a weapon swap.
					mods.WeaponDamage = append(mods.WeaponDamage, engine.WeaponDamageMod{
						SubclassMask: weapons, SchoolMask: uint32(a.Misc0), Pct: v,
					})
					info.set(StatusUsed, "weapon")
					continue
				}
				decodeAura(&mods, &info, a, v)
			}
		}
		if info.Status == "" && len(info.Mods) == 0 && len(info.Bases) == 0 {
			info.set(StatusUnmodeled, "unknown")
		}
		infos = append(infos, info)
	}
	return mods, infos, nil
}

// decodeAura applies one aura effect of a talent with its value at the rank.
func decodeAura(mods *engine.Mods, info *Info, a catalog.Aura, v float64) {
	switch a.Aura {
	case auraModDamagePctDone:
		for s := engine.Physical; s < engine.NumSchools; s++ {
			if a.Misc0&(1<<uint(s)) != 0 {
				mods.SchoolDamagePct[s] += v
			}
		}
		info.set(StatusUsed, "school")
	case auraModCostSchoolPct:
		for s := engine.Physical; s < engine.NumSchools; s++ {
			if a.Misc0&(1<<uint(s)) != 0 {
				mods.SchoolCostPct[s] += v
			}
		}
		info.set(StatusUsed, "cost")
	case auraAddFlatModifier, auraAddPctModifier:
		op := engine.SpellModOp(a.Misc0)
		switch {
		case engine.Understood(op):
			m := engine.SpellMod{Op: op, Pct: a.Aura == auraAddPctModifier, Value: v, Mask: a.Mask}
			mods.SpellMods = append(mods.SpellMods, m)
			info.Mods = append(info.Mods, m)
		case op == engine.OpRange || op == engine.OpPushback:
			info.set(StatusNone, "utility")
		default:
			info.set(StatusUnmodeled, "unknown")
		}
	case auraModManaRegenCast:
		mods.CastingRegenPct += v
		info.set(StatusUsed, "regen")
	case auraModOffhandDamagePct:
		mods.OffHandDamagePct += v
		info.set(StatusUsed, "offhand")
	case auraModTotalStatPct:
		// MiscValue_1 is the attribute mask: bit 2 stamina, 3 intellect, 4 spirit.
		if a.Misc1&(1<<2) != 0 {
			mods.StaminaPct += v
		}
		if a.Misc1&(1<<3) != 0 {
			mods.IntellectPct += v
		}
		if a.Misc1&(1<<4) != 0 {
			mods.SpiritPct += v
		}
		info.set(StatusSheet, "sheet")
	case auraSpellDamageOfStat:
		if a.Misc1 == 3 { // intellect (e.g. Mental Quickness)
			mods.SPPerInt += v / 100
		} else if a.Misc1 == 4 { // spirit (e.g. Spiritual Guidance)
			mods.SPPerSpirit += v / 100
		}
		info.set(StatusSheet, "sheet")
	case auraSpellHealingOfStat:
		if a.Misc0 == 3 { // intellect
			mods.HealPerInt += v / 100
		} else if a.Misc0 == 4 { // spirit
			mods.HealPerSpirit += v / 100
		}
		info.set(StatusSheet, "sheet")
	case auraModAPOfStat:
		if a.Misc0 == 3 { // intellect (e.g. Mental Dexterity)
			mods.APPerInt += v / 100
		}
		info.set(StatusSheet, "sheet")
	case auraModDamageDone, auraModStat, auraModHealth, auraModPower, auraModCrit, auraModSpellHit, auraModHit,
		auraModSpellCrit, auraModSpellCritSchool, auraModPowerRegen, auraModHealingDone,
		auraModAttackPower, auraModRangedAP, auraModCastSpeed, auraModMeleeRangedHste, auraModCritAll,
		auraModHealthRegen, auraModBonusArmor, auraModParry, auraModDodge, auraModBlock, auraModBlockValue:
		info.set(StatusSheet, "sheet")
	case auraModSkill:
		if a.Misc0 == 95 { // Defense skill
			info.set(StatusSheet, "sheet")
		} else {
			info.set(StatusUnmodeled, "unknown")
		}
	case auraModRating:
		if a.Misc0&(0xE0|0x700) != 0 { // Hit / Crit ratings
			info.set(StatusSheet, "sheet")
		} else {
			info.set(StatusUnmodeled, "unknown")
		}
	case auraModThreat, auraModResistance, auraModDamagePctTaken, auraModMoveSpeed, auraModSpellPen:
		if a.Aura == auraModThreat && a.Misc0&allSchoolsMask == allSchoolsMask {
			mods.ThreatPct += v // Defiance: the tank metrics apply it
		}
		info.set(StatusNone, "utility")
	case auraProcTriggerSpell:
		info.set(StatusUnmodeled, "situational")
	default:
		info.set(StatusUnmodeled, "unknown")
	}
}

// DecodeSetBonuses applies the non-sheet aura effects of active item set bonus
// spells onto mods and returns per-spell coverage info (ordered by spell id).
// Sheet-visible auras (flat stats, SP, AP, hit, crit, etc.) are already in the
// character sheet for baseline gear and are reported as StatusSheet; swaps apply
// their stat delta separately.
func DecodeSetBonuses(cat *catalog.Catalog, spellIDs []int, mods *engine.Mods) []Info {
	if len(spellIDs) == 0 {
		return nil
	}
	ids := make([]int, 0, len(spellIDs))
	seen := make(map[int]bool, len(spellIDs))
	for _, id := range spellIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	infos := make([]Info, 0, len(ids))
	for _, id := range ids {
		info := Info{SpellID: id, Rank: 1, Exact: true}
		matchesClass := cat.MatchesClassSet(id)
		for _, a := range cat.Auras[id] {
			if (a.Aura == auraAddFlatModifier || a.Aura == auraAddPctModifier) && !matchesClass {
				continue
			}
			decodeAura(mods, &info, a, a.BP)
		}
		if info.Status == "" && len(info.Mods) == 0 && len(info.Bases) == 0 {
			info.set(StatusUnmodeled, "unknown")
		}
		infos = append(infos, info)
	}
	return infos
}

// applyRule applies a hand-written rule from overrides.json.
func applyRule(cat *catalog.Catalog, mods *engine.Mods, info *Info, o override) {
	info.Note, info.Unverified = o.Source, o.Unverified
	v := o.PerRank * float64(info.Rank)
	switch {
	case o.Effect != nil:
		bp := v
		if o.PerRank == 0 {
			for _, a := range cat.Auras[info.SpellID] {
				if a.Index == *o.Effect {
					bp = a.BP
				}
			}
		}
		var exact bool
		if v, exact = cat.TalentValue(info.SpellID, *o.Effect, info.Rank, bp); !exact && o.PerRank != 0 {
			info.Exact = false
		}
	case o.Value != 0:
		v = o.Value
	}
	schools := func(apply func(engine.School)) {
		for _, name := range o.Schools {
			if s := engine.SchoolByName(name); s >= 0 {
				apply(s)
			}
		}
	}
	bases := func(ids []int) map[int]bool {
		m := map[int]bool{}
		for _, id := range ids {
			m[id] = true
		}
		return m
	}
	switch o.Kind {
	case "life_tap_pct":
		mods.LifeTapPct += v
		info.set(StatusUsed, "rule")
	case "mask_damage_pct":
		// A share of the rule's value as direct damage of the spells in a
		// class mask (Lightning Overload: a second bolt for half the damage
		// at the talent's chance).
		scale := o.Scale
		if scale == 0 {
			scale = 1
		}
		m := engine.SpellMod{Op: engine.OpDamage, Pct: true, Value: v * scale}
		copy(m.Mask[:], o.Mask)
		mods.SpellMods = append(mods.SpellMods, m)
		info.Mods = append(info.Mods, m)
	case "mask_points_pct":
		// The talent's value as a percent change of the base points of every
		// effect of the spells in a class mask other than the one its own
		// modifier names (Improved Inner Fire on Power Word: Shield).
		scale := o.Scale
		if scale == 0 {
			scale = 1
		}
		m := engine.SpellMod{Op: engine.OpAllPoints, Pct: true, Value: v * scale}
		copy(m.Mask[:], o.Mask)
		mods.SpellMods = append(mods.SpellMods, m)
		info.Mods = append(info.Mods, m)
	case "maelstrom_weapon":
		// v is the rate (effect 1); effect 4 the damage per charge, effect 2
		// the charges. The shaman module adds the Lightning Bolt it casts.
		value := func(index int, fallback float64) float64 {
			bp := fallback
			for _, a := range cat.Auras[info.SpellID] {
				if a.Index == index {
					bp = a.BP
				}
			}
			x, _ := cat.TalentValue(info.SpellID, index, info.Rank, bp)
			return x
		}
		stacks := int(value(2, 5))
		if stacks <= 0 {
			stacks = 5
		}
		mods.Maelstrom = &engine.MaelstromWeapon{PPM: v, PctPerStack: value(4, 3*float64(info.Rank)), Stacks: stacks}
		info.set(StatusUsed, "rule")
	case "tick_growth":
		// Every tick of a channel deals v percent more than the one before
		// (Improved Mind Flay), over o.Max ticks: the average tick gains
		// the mean of that growth.
		ticks := o.Max
		if ticks <= 0 {
			ticks = 3
		}
		sum, tick := 0.0, 1.0
		for i := 0; i < ticks; i++ {
			sum += tick
			tick *= 1 + v/100
		}
		if mods.BaseDamagePct == nil {
			mods.BaseDamagePct = map[int]float64{}
		}
		info.Bases = bases(o.AffectsBases)
		for base := range info.Bases {
			mods.BaseDamagePct[base] += (sum/float64(ticks) - 1) * 100
		}
	case "combo_crit_point":
		// A critical strike of an ability that awards a combo point awards
		// a second one, at this chance (Seal Fate, Blood Frenzy).
		mods.ComboCritPointPct += v
		info.set(StatusUsed, "rule")
	case "finisher_point":
		// A finishing move awards a combo point at this chance (Ruthlessness).
		mods.FinisherPointPct += v
		info.set(StatusUsed, "rule")
	case "finisher_energy":
		// A finishing move returns o.Max energy at this chance per combo
		// point (Relentless Strikes: 25 energy, 4% to 20% per point).
		mods.FinisherEnergy += float64(o.Max) * math.Min(1, v*engine.MaxComboPoints/100)
		info.set(StatusUsed, "rule")
	case "dot_crit":
		schools(func(s engine.School) { mods.DotCritSchools |= 1 << uint(s) })
		info.set(StatusUsed, "rule")
	case "healing_pct":
		mods.HealingPct += v
		info.set(StatusUsed, "rule")
	case "school_damage_pct":
		schools(func(s engine.School) { mods.SchoolDamagePct[s] += v })
		info.set(StatusUsed, "rule")
	case "school_crit_bonus_pct":
		schools(func(s engine.School) { mods.SchoolCritBonusPct[s] += v })
		info.set(StatusUsed, "rule")
	case "crit_mana_refund":
		var mask uint32
		schools(func(s engine.School) { mask |= 1 << uint(s) })
		mods.CritManaRefunds = append(mods.CritManaRefunds, engine.CritManaRefund{
			Pct: v, SchoolMask: mask, HealOnly: o.Reason == "heal",
		})
		info.set(StatusUsed, "rule")
	case "wand_pct":
		mods.WandPct += v
		info.set(StatusUsed, "wand")
	case "stack_proc":
		var mask uint32
		schools(func(s engine.School) { mask |= 1 << uint(s) })
		pctPerStack := o.Value
		if pctPerStack == 0 {
			pctPerStack = 2
		}
		maxStacks := o.Max
		if maxStacks <= 0 {
			maxStacks = 5
		}
		dur := o.DurationSec
		if dur <= 0 {
			dur = 15
		}
		proc := engine.StackProc{
			ChancePct: v, PctPerStack: pctPerStack, MaxStacks: maxStacks, DurationSec: dur, SchoolMask: mask,
		}
		if len(o.AffectsBases) > 0 {
			// Only these spells add a stack (Improved Scorch: Scorch).
			proc.TriggerBases = bases(o.AffectsBases)
			info.Bases = proc.TriggerBases
		} else {
			info.set(StatusUsed, "rule")
		}
		mods.StackProcs = append(mods.StackProcs, proc)
	case "crit_debuff":
		var mask uint32
		schools(func(s engine.School) { mask |= 1 << uint(s) })
		charges := o.Max
		if charges <= 0 {
			charges = 4
		}
		dur := o.DurationSec
		if dur <= 0 {
			dur = 12
		}
		info.Bases = bases(o.AffectsBases)
		for _, trig := range o.AffectsBases {
			mods.CritDebuffs = append(mods.CritDebuffs, engine.CritDebuff{
				Pct: v, Charges: charges, DurationSec: dur, TriggerBase: trig, SchoolMask: mask,
			})
		}
	case "instant_proc":
		dur := o.DurationSec
		if dur <= 0 {
			dur = 10
		}
		from := bases(o.CountsBases)
		info.Bases = from
		for _, castBase := range o.AffectsBases {
			mods.InstantProcs = append(mods.InstantProcs, engine.InstantProc{
				ChancePct: v, DurationSec: dur, FromBases: from, CastBase: castBase,
			})
		}
	case "dot_stack":
		info.Bases = bases(o.AffectsBases)
		mods.DotStacks = append(mods.DotStacks, engine.DotStack{
			PctPerDot: v, Max: o.Max, Affects: info.Bases, Counts: bases(o.CountsBases),
		})
	case "channel_dot_haste":
		channel := info.SpellID
		if base, ok := cat.BaseOf[channel]; ok {
			channel = base
		}
		info.Bases = map[int]bool{channel: true}
		mods.ChannelHastes = append(mods.ChannelHastes, engine.ChannelHaste{
			Channel: channel, Pct: v, Affects: bases(o.AffectsBases),
		})
	case "cast_regen_proc":
		dur := o.DurationSec
		if dur <= 0 {
			dur = 15
		}
		regenPct := o.Value
		if regenPct <= 0 {
			regenPct = 50
		}
		info.Bases = bases(o.AffectsBases)
		for _, trig := range o.AffectsBases {
			mods.CastRegenProcs = append(mods.CastRegenProcs, engine.CastRegenProc{
				TriggerBase:     trig,
				ChancePct:       v,
				DurationSec:     dur,
				CastingRegenPct: regenPct,
			})
		}
	case "kill_proc":
		// The talent's value is the chance; the buff it triggers says what it
		// gives and for how long. Whether it counts depends on the kills the
		// fight assumes, which run.go knows.
		proc := engine.KillProc{ChancePct: v}
		for _, a := range cat.Auras[info.SpellID] {
			if a.Aura != auraProcTriggerSpell || (o.Effect != nil && a.Index != *o.Effect) {
				continue
			}
			proc.DurationSec = float64(cat.DurationMs[a.Trigger]) / 1000
			for _, b := range cat.Auras[a.Trigger] {
				switch {
				case b.Aura == auraModTotalStatPct && b.Misc1&(1<<4) != 0:
					proc.SpiritPct += b.BP
				case b.Aura == auraModManaRegenCast:
					proc.CastingRegenPct += b.BP
				}
			}
		}
		if proc.DurationSec > 0 && (proc.SpiritPct != 0 || proc.CastingRegenPct != 0) {
			mods.KillProcs = append(mods.KillProcs, proc)
			info.set(StatusUsed, "kills")
		} else {
			info.set(StatusUnmodeled, "situational")
		}
	case "proc":
		var mask uint32
		schools(func(s engine.School) { mask |= 1 << uint(s) })
		p := engine.ProcEffect{
			Name:          o.Name,
			SpellID:       info.SpellID,
			Trigger:       engine.ProcTrigger(o.Trigger),
			ChancePct:     v,
			ICDSec:        o.ICDSec,
			DurationSec:   o.DurationSec,
			Swings:        o.Swings,
			MaxStacks:     o.Max,
			SchoolMask:    mask,
			CostRefundPct: o.CostRefundPct,
			DamagePct:     o.DamagePct,
		}
		if len(o.StatDelta) > 0 {
			p.StatDelta = map[string]float64{}
			for k, sv := range o.StatDelta {
				if sv == 0 {
					// 0 sentinel in overrides.json means "scale with the talent's rank value v".
					p.StatDelta[k] = v
					p.ChancePct = 100
				} else {
					p.StatDelta[k] = sv
				}
			}
		}
		if o.DamagePct == -1 {
			// -1 sentinel means DamagePct scales with rank value v (e.g. Vengeance 3/6/9/12/15% on crit).
			p.DamagePct = v
			p.ChancePct = 100
		}
		mods.Procs = append(mods.Procs, p)
		info.set(StatusUsed, "rule")
	case "generic":
		// Only the flags of the entry count; the auras are decoded.
	case "ignore":
		reason := o.Reason
		if reason == "" {
			reason = "situational"
		}
		info.set(StatusUnmodeled, reason)
	}
}
