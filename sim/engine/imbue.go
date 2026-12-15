package engine

import "math"

// Weapon imbues: what a shaman's temporary weapon enchant adds to the hits of
// the weapon it is on. They live on the State and are worked out against the
// weapons of the moment, so a weapon swap changes what they deal: Windfury
// swings with the new weapon, Flametongue scales with its speed.

// Imbue kinds.
const (
	ImbueWindfury    = "windfury"
	ImbueFlametongue = "flametongue"
)

// Flametongue's damage follows the weapon speed between these bounds (the
// spell text: "$m1/77" for the fastest weapon to "$m1/25" for the slowest).
const (
	flametongueMinSpeed = 1.3
	flametongueMaxSpeed = 4.0
)

// WeaponImbue is one active weapon imbue.
type WeaponImbue struct {
	Kind    string
	SpellID int    // the imbue spell the shaman casts (labels, coverage)
	Name    string // its name in the client's language
	// Windfury: each hit of the weapon has ChancePct to grant Attacks extra
	// main-hand swings with BonusAP more attack power, at most once per ICDSec.
	ChancePct float64
	ICDSec    float64
	Attacks   float64
	BonusAP   float64
	// Flametongue: each hit of the weapon casts Hit (a Fire spell with its
	// spell power coefficient) whose base damage is PerSpeed times the
	// weapon's speed.
	Hit      *Spell
	PerSpeed float64
}

// PassiveMelee is what the swing timer does next to the rotation: the white
// swings and the weapon imbues that ride on the weapon hits.
type PassiveMelee struct {
	White  float64
	Imbues []Row // kind "imbue", one row per imbue that deals damage
}

// Total is the damage per second of all of it.
func (p PassiveMelee) Total() float64 {
	sum := p.White
	for _, r := range p.Imbues {
		sum += r.Value
	}
	return sum
}

// imbueRows works out the active imbues. yellowMH and yellowOH are the weapon
// abilities of the rotation that connect per second with each hand
// (Stormstrike, Lava Lash): they trigger the imbues like a white hit.
func imbueRows(st *State, tgt Target, yellowMH, yellowOH float64) []Row {
	mhImb, ohImb := st.MainHandImbue, st.OffHandImbue
	if st.OffHand.Speed <= 0 {
		ohImb = nil
	}
	if (mhImb == nil && ohImb == nil) || st.MainHand.Speed <= 0 {
		return nil
	}
	mh, oh := meleeSwings(st, tgt, 0)
	hitsMH := yellowMH
	if mh.sec > 0 {
		hitsMH += mh.land / mh.sec
	}
	hitsOH := 0.0
	if oh.sec > 0 {
		hitsOH = yellowOH + oh.land/oh.sec
	}
	var rows []Row

	// Windfury: one proc with one internal cooldown, whichever hand triggers
	// it; the extra attacks are main-hand swings.
	var wf *WeaponImbue
	wfHits := 0.0
	if mhImb != nil && mhImb.Kind == ImbueWindfury {
		wf, wfHits = mhImb, hitsMH
	}
	if ohImb != nil && ohImb.Kind == ImbueWindfury {
		if wf == nil {
			wf = ohImb
		}
		wfHits += hitsOH
	}
	if wf != nil && wfHits > 0 && wf.ChancePct > 0 && wf.Attacks > 0 {
		chance := math.Min(1, wf.ChancePct/100)
		procs := 1 / (wf.ICDSec + 1/(wfHits*chance))
		extra, _ := meleeSwings(st, tgt, wf.BonusAP)
		if dps := procs * wf.Attacks * extra.dmg; dps > 0 {
			rows = append(rows, Row{SpellID: wf.SpellID, Label: wf.Name, Kind: "imbue", Value: dps})
		}
		// The extra swings are hits of the main hand too.
		hitsMH += procs * wf.Attacks * extra.land
	}

	flametongue := func(imb *WeaponImbue, w Weapon, hits float64) {
		if imb == nil || imb.Kind != ImbueFlametongue || imb.Hit == nil || hits <= 0 {
			return
		}
		speed := math.Max(flametongueMinSpeed, math.Min(flametongueMaxSpeed, w.Speed))
		sp := *imb.Hit
		eff := Effect{}
		if sp.Direct != nil {
			eff = *sp.Direct
		}
		eff.BP, eff.PerLevel, eff.Variance = imb.PerSpeed*speed, 0, 0
		sp.Direct = &eff
		if dps := hits * ResolveCast(&sp, st, tgt, nil).Damage; dps > 0 {
			for i := range rows { // the same imbue on both weapons is one row
				if rows[i].SpellID == imb.SpellID {
					rows[i].Value += dps
					return
				}
			}
			rows = append(rows, Row{SpellID: imb.SpellID, Label: imb.Name, Kind: "imbue", Value: dps})
		}
	}
	flametongue(mhImb, st.MainHand, hitsMH)
	flametongue(ohImb, st.OffHand, hitsOH)
	return rows
}

// weaponStrike reports whether a spell is a melee weapon ability whose hits
// trigger the imbue of the weapon it strikes with.
func weaponStrike(sp *Spell) bool {
	return sp != nil && sp.IsPhysical && !sp.IsRanged && sp.WeaponPct > 0
}

// PassiveMeleeFor is the swing timer's damage for a rotation that is not
// played swing by swing: the white swings with the haste its swing buffs and
// cooldowns give on average (Flurry, Rage of the Farseer), and the imbues
// with the rotation's weapon abilities cast as often as their cooldowns allow.
// A rotation on rage keeps the plain white swings: its swings are played one
// by one.
func PassiveMeleeFor(st *State, tgt Target, fight Fight, actions []Action) PassiveMelee {
	if rage, _ := usesNonMana(actions); rage {
		return PassiveMelee{White: MeleeWhiteDPS(st, tgt)}
	}
	st = withSwingHaste(st, fight)
	out := PassiveMelee{White: MeleeWhiteDPS(st, tgt)}
	if st.MainHandImbue == nil && st.OffHandImbue == nil {
		return out
	}
	var yellowMH, yellowOH float64
	for _, a := range actions {
		if !weaponStrike(a.Spell) || (a.Kind != "cooldown" && a.Kind != "dot" && a.Kind != "filler") {
			continue
		}
		sh := Shape(a.Spell, st, tgt)
		every := math.Max(math.Max(sh.CooldownSec, a.CycleSec), sh.ExecuteSec)
		if every <= 0 || sh.DirectAvg <= 0 {
			continue
		}
		if a.Spell.OffHand {
			yellowOH += sh.HitChance / every
		} else {
			yellowMH += sh.HitChance / every
		}
	}
	out.Imbues = imbueRows(st, tgt, yellowMH, yellowOH)
	return out
}

// withSwingHaste returns the state with the melee haste that the character's
// swing buffs (procs counted in swings: Flurry) and haste cooldowns give on
// average over the fight. The state itself when there are none.
func withSwingHaste(st *State, fight Fight) *State {
	if len(st.Mods.Procs) == 0 && len(st.Mods.OnUse) == 0 {
		return st
	}
	haste := 0.0
	for _, u := range st.Mods.OnUse {
		if h := u.HastePct + u.StatDelta["meleeHaste"]; h != 0 {
			haste += h * OnUseUptime(u.CooldownSec, u.DurationSec, fight.Seconds, 0)
		}
	}
	rate, critRate := meleeEventRates(st)
	for _, p := range st.Mods.Procs {
		if p.Swings <= 0 {
			continue
		}
		if h := p.StatDelta["meleeHaste"]; h != 0 {
			haste += h * swingProcWeight(p, rate, critRate)
		}
	}
	if haste == 0 {
		return st
	}
	return st.ApplyDelta(map[string]float64{"meleeHaste": haste})
}

// meleeEventRates are the white swings and the white crits per second.
func meleeEventRates(st *State) (rate, critRate float64) {
	haste := 1 + st.MeleeHastePct/100
	if st.MainHand.Speed > 0 {
		rate = haste / st.MainHand.Speed
		if st.OffHand.Speed > 0 {
			rate += haste / st.OffHand.Speed
		}
	} else if st.ClassFile == "DRUID" && st.Spec == "feral" {
		rate = haste
	}
	return rate, rate * (st.MeleeCrit / 100)
}

// swingProcWeight is how much of a swing buff's stats count on average: a
// buff that lasts for the next Swings swings (Flurry) is on a swing when one
// of the Swings swings before it triggered it. For melee haste the weight is
// what the buff does to the swing rate: hasted swings are shorter, so they
// take less of the fight than their share of the swings.
func swingProcWeight(p ProcEffect, meleeRatePS, meleeCritRatePS float64) float64 {
	if p.Swings <= 0 || meleeRatePS <= 0 {
		return 0
	}
	chance := math.Min(1, p.ChancePct/100)
	if p.Trigger == TriggerMeleeCrit {
		chance *= meleeCritRatePS / meleeRatePS
	} else if p.Trigger != TriggerMeleeHit {
		return 0
	}
	if chance <= 0 {
		return 0
	}
	up := 1 - math.Pow(1-math.Min(1, chance), float64(p.Swings))
	if h := p.StatDelta["meleeHaste"] / 100; h > 0 {
		return (1/(1-up*h/(1+h)) - 1) / h
	}
	return up
}

// MaelstromWeapon is the shaman talent: a landed main-hand hit may add a
// charge; each charge makes the next Lightning Bolt cast faster, cheaper and
// stronger, and at Stacks charges it is instant and free. The model casts
// one bolt per full set of charges.
type MaelstromWeapon struct {
	// PPM: charges per minute of swinging. The talent text says the chance
	// depends on the weapon's speed; that its number is a rate per minute is
	// an assumption (the table that would say so is not in the cache).
	PPM         float64
	PctPerStack float64 // percent more damage per charge
	Stacks      int     // charges for an instant, free bolt
	Spell       *Spell  // the Lightning Bolt rank cast (the class module sets it)
}

// maelstromRow is the damage of the Lightning Bolts Maelstrom Weapon pays
// for: the landed main-hand hits (white swings and the weapon strikes of
// the rotation, yellowMH per second) make the charges.
func maelstromRow(st *State, tgt Target, yellowMH float64) (Row, bool) {
	mw := st.Mods.Maelstrom
	if mw == nil || mw.Spell == nil || mw.Stacks <= 0 || mw.PPM <= 0 || st.MainHand.Speed <= 0 {
		return Row{}, false
	}
	mh, _ := meleeSwings(st, tgt, 0)
	hits := yellowMH
	if mh.sec > 0 {
		hits += mh.land / mh.sec
	}
	chance := math.Min(1, mw.PPM*st.MainHand.Speed/60)
	bolts := hits * chance / float64(mw.Stacks)
	// The bolt is a cast like any other, without its cast time and cost.
	dmg := ResolveCast(mw.Spell, st, tgt, nil).Damage * (1 + float64(mw.Stacks)*mw.PctPerStack/100)
	if dps := bolts * dmg; dps > 0 {
		return Row{SpellID: mw.Spell.ID, BaseID: mw.Spell.BaseID, Label: mw.Spell.Name, Kind: "imbue", Value: dps}, true
	}
	return Row{}, false
}
