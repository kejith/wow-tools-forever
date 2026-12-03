package engine

import (
	"math"
	"testing"
)

// An Enhancement shaman as the tests below need one: sheet numbers and a
// two-hander, no talents.
func enhancer() *State {
	return &State{
		Level: 60, ClassFile: "SHAMAN", Spec: "enhancement",
		AttackPower: 700, MeleeCrit: 18, MeleeHit: 6, HealthMax: 3800, ManaMax: 3200, BaseMana: 1240,
		MainHand: Weapon{Min: 165, Max: 255, Speed: 3.4, NormSpeed: 3.3, DPS: 61.8},
	}
}

func windfury() *WeaponImbue {
	return &WeaponImbue{Kind: ImbueWindfury, SpellID: 16362, Name: "Windfury Weapon",
		ChancePct: 20, ICDSec: 1.5, Attacks: 2, BonusAP: 333}
}

func flametongue() *WeaponImbue {
	return &WeaponImbue{Kind: ImbueFlametongue, SpellID: 16342, Name: "Flametongue Weapon", PerSpeed: 28.1,
		Hit: &Spell{ID: 10444, School: Fire, SchoolMask: 1 << uint(Fire), Direct: &Effect{Coeff: 0.1}}}
}

func rowOf(rows []Row, spellID int) float64 {
	for _, r := range rows {
		if r.SpellID == spellID {
			return r.Value
		}
	}
	return 0
}

func TestWhiteSwingsTakePhysicalDamageTalents(t *testing.T) {
	st := enhancer()
	tgt := NewTarget(60, 2)
	plain := MeleeWhiteDPS(st, tgt)
	st.Mods.SchoolDamagePct[Physical] = 10
	almost(t, "white with +10% physical", MeleeWhiteDPS(st, tgt), plain*1.1, 1e-9)
}

func TestWindfuryFollowsTheWeapon(t *testing.T) {
	tgt := NewTarget(60, 2)
	slow := enhancer()
	slow.MainHandImbue = windfury()
	fast := enhancer()
	fast.MainHand = Weapon{Min: 99, Max: 148, Speed: 2.0, DPS: 61.75}
	fast.MainHandImbue = windfury()

	wfSlow := rowOf(imbueRows(slow, tgt, 0, 0), 16362)
	wfFast := rowOf(imbueRows(fast, tgt, 0, 0), 16362)
	if wfSlow <= 0 || wfFast <= 0 {
		t.Fatalf("Windfury deals nothing: slow %.1f fast %.1f", wfSlow, wfFast)
	}
	// The same damage per second on a slower weapon: each extra attack is
	// bigger and fewer procs are lost to the internal cooldown.
	if wfSlow <= wfFast {
		t.Errorf("Windfury on the slow weapon (%.1f) should beat the fast one (%.1f)", wfSlow, wfFast)
	}
	// The expected value by hand: hits per second, 20%, the internal
	// cooldown, two swings with 333 more attack power.
	mh, _ := meleeSwings(slow, tgt, 0)
	extra, _ := meleeSwings(slow, tgt, 333)
	procs := 1 / (1.5 + 1/(mh.land/mh.sec*0.2))
	almost(t, "windfury dps", wfSlow, procs*2*extra.dmg, 1e-9)
	// A weapon ability that connects triggers it too.
	if with := rowOf(imbueRows(slow, tgt, 0.1, 0), 16362); with <= wfSlow {
		t.Errorf("yellow hits should add procs: %.2f vs %.2f", with, wfSlow)
	}
	// No weapon, no imbue; an off-hand imbue needs an off-hand weapon.
	none := enhancer()
	none.OffHandImbue = flametongue()
	if rows := imbueRows(none, tgt, 0, 0); len(rows) != 0 {
		t.Errorf("an off-hand imbue without an off-hand weapon: %v", rows)
	}
}

func TestFlametongueScalesWithSpeedAndSpellPower(t *testing.T) {
	tgt := NewTarget(60, 0)
	st := enhancer()
	st.Hit = 10 // no spell misses, to read the numbers off
	st.MainHandImbue = flametongue()
	mh, _ := meleeSwings(st, tgt, 0)
	hits := mh.land / mh.sec
	almost(t, "flametongue without spell power", rowOf(imbueRows(st, tgt, 0, 0), 16342), hits*28.1*3.4, 1e-6)
	st.SP[Fire] = 100
	almost(t, "flametongue with 100 fire power", rowOf(imbueRows(st, tgt, 0, 0), 16342), hits*(28.1*3.4+10), 1e-6)
	// The speed is bounded as the spell text says: 1.3 to 4.0.
	st.SP[Fire] = 0
	st.MainHand.Speed = 5
	mh, _ = meleeSwings(st, tgt, 0)
	almost(t, "flametongue at speed 5", rowOf(imbueRows(st, tgt, 0, 0), 16342), mh.land/mh.sec*28.1*4.0, 1e-6)
}

func TestSwingBuffCountsSwingsNotSeconds(t *testing.T) {
	flurry := ProcEffect{Trigger: TriggerMeleeCrit, ChancePct: 100, Swings: 3, DurationSec: 15,
		StatDelta: map[string]float64{"meleeHaste": 30}}
	// 20% crit: on a swing when one of the three before it crit.
	up := 1 - math.Pow(0.8, 3)
	want := (1/(1-up*0.3/1.3) - 1) / 0.3
	almost(t, "weight", swingProcWeight(flurry, 1, 0.2), want, 1e-12)
	// A slow two-hander and two fast weapons swing at very different rates
	// and get the same share of hasted swings.
	almost(t, "rate does not matter", swingProcWeight(flurry, 0.3, 0.06), swingProcWeight(flurry, 1.2, 0.24), 1e-12)

	tgt := NewTarget(60, 2)
	twoHand := enhancer()
	dual := enhancer()
	dual.MainHand = Weapon{Min: 114, Max: 171, Speed: 2.6, DPS: 54.8}
	dual.OffHand = Weapon{Min: 84, Max: 126, Speed: 1.8, DPS: 58.3}
	gain := func(st *State) float64 {
		plain := PassiveMeleeFor(st, tgt, Fight{Seconds: 60}, []Action{{Kind: "autoattack"}}).White
		with := *st
		with.Mods.Procs = []ProcEffect{flurry}
		return PassiveMeleeFor(&with, tgt, Fight{Seconds: 60}, []Action{{Kind: "autoattack"}}).White / plain
	}
	almost(t, "Flurry on a two-hander and on two weapons", gain(twoHand), gain(dual), 1e-9)
	if g := gain(twoHand); g < 1.08 || g > 1.16 {
		t.Errorf("Flurry 30%% at 18%% crit should add about a tenth to the white damage, got %.3f", g)
	}

	// The closed form resolves it the same way.
	with := *twoHand
	with.Mods.Procs = []ProcEffect{flurry}
	acts := []Action{{Kind: "autoattack"}}
	closed := Evaluate(&with, Fight{Seconds: 60, TargetDelta: 2}, acts, "dps").DPS /
		Evaluate(twoHand, Fight{Seconds: 60, TargetDelta: 2}, acts, "dps").DPS
	almost(t, "closed form and passive melee", closed, gain(twoHand), 1e-9)
}

func shock(id int, name string, mana float64, damage float64, durationMs int) *Spell {
	sp := &Spell{ID: id, BaseID: id, Name: name, School: Nature, SchoolMask: 1 << uint(Nature), GCDMs: 1500,
		CooldownMs: 6000, CooldownGroup: 19, Cost: Cost{Mana: mana}, Direct: &Effect{BP: damage}}
	if durationMs > 0 {
		sp.DurationMs = durationMs
		sp.Periodic = &Effect{BP: 20, PeriodMs: 3000}
	}
	return sp
}

func TestShocksShareOneCooldown(t *testing.T) {
	st := enhancer()
	st.Hit = 10
	st.ManaMax = 100000 // mana is not the limit here
	flame := shock(8050, "Flame Shock", 100, 300, 12000)
	earth := shock(8042, "Earth Shock", 100, 600, 0)
	fight := Fight{Seconds: 60}
	acts := []Action{{Kind: "dot", Spell: flame}, {Kind: "cooldown", Spell: earth}, {Kind: "autoattack"}}

	m := Evaluate(st, fight, acts, "dps")
	var casts float64
	for _, r := range m.Breakdown {
		if r.Kind == "dot" || r.Kind == "cooldown" {
			casts += r.SharePct / 100 / 1.5
		}
	}
	// One shock per 6 s: Flame Shock every 12 s takes half, Earth Shock gets the rest.
	almost(t, "shocks per second", casts, 1.0/6, 1e-9)
	alone := Evaluate(st, fight, []Action{{Kind: "cooldown", Spell: earth}, {Kind: "autoattack"}}, "dps")
	almost(t, "Earth Shock next to Flame Shock is cast half as often", rowOf(m.Breakdown, 8042), rowOf(alone.Breakdown, 8042)/2, 1e-9)

	// The played fight obeys it too: never two shocks within 6 s.
	pb := Play(st, fight, acts, "dps")
	last, n := -10.0, 0
	for _, e := range pb.Events {
		if e.SpellID != 8050 && e.SpellID != 8042 {
			continue
		}
		if e.T-last < 6-1e-9 {
			t.Fatalf("shock at %.1fs, %.1fs after the one before", e.T, e.T-last)
		}
		last = e.T
		n++
	}
	if n != 10 {
		t.Errorf("shocks in 60 s = %d, want 10", n)
	}
}

func TestOutOfManaPaysTheBestSpellFirst(t *testing.T) {
	st := enhancer()
	st.Hit = 10
	st.ManaMax = 600
	strike := &Spell{ID: 17364, BaseID: 17364, Name: "Stormstrike", School: Physical, SchoolMask: 1, IsPhysical: true,
		WeaponPct: 100, Normalized: true, CooldownMs: 8000, Direct: &Effect{}} // costs nothing
	cheap := shock(1, "Cheap", 60, 600, 0)
	cheap.CooldownGroup = 0
	dear := shock(2, "Dear", 300, 600, 0)
	dear.CooldownGroup = 0
	fight := Fight{Seconds: 60}
	acts := []Action{{Kind: "cooldown", Spell: strike}, {Kind: "cooldown", Spell: dear}, {Kind: "cooldown", Spell: cheap}, {Kind: "autoattack"}}
	m := Evaluate(st, fight, acts, "dps")

	// 600 mana over 60 s is 10 a second: the cheap shock costs exactly that,
	// the dear one 50. What costs nothing is cast in full, the cheap shock
	// takes the mana, the dear one is left out.
	free := Evaluate(st, fight, []Action{{Kind: "cooldown", Spell: strike}, {Kind: "autoattack"}}, "dps")
	almost(t, "the strike that costs nothing is not cut", rowOf(m.Breakdown, 17364), rowOf(free.Breakdown, 17364), 1e-9)
	rich := *st
	rich.ManaMax = 100000
	full := Evaluate(&rich, fight, acts, "dps")
	almost(t, "the cheap shock is cast in full", rowOf(m.Breakdown, 1), rowOf(full.Breakdown, 1), 1e-6)
	if v := rowOf(m.Breakdown, 2); v != 0 {
		t.Errorf("the dear shock should get no mana, got %.1f DPS", v)
	}
}

func TestCostInPercentOfBaseMana(t *testing.T) {
	st := enhancer()
	sp := &Spell{ID: 17364, BaseID: 17364, School: Physical, IsPhysical: true, WeaponPct: 100, Cost: Cost{PctBase: 8}, Direct: &Effect{}}
	almost(t, "8% of 1240", Shape(sp, st, NewTarget(60, 0)).ManaCost, 99.2, 1e-9)
	st.BaseMana = 0
	almost(t, "unknown base mana", Shape(sp, st, NewTarget(60, 0)).ManaCost, 0, 1e-9)
}

func TestOffHandStrike(t *testing.T) {
	tgt := NewTarget(60, 0)
	lash := &Spell{ID: 408507, BaseID: 408507, Name: "Lava Lash", School: Fire, SchoolMask: 1 << uint(Fire), IsPhysical: true,
		WeaponPct: 100, OffHand: true, ImbueBonusKind: ImbueFlametongue, ImbueBonusPct: 100, CooldownMs: 6000, Direct: &Effect{}}
	st := enhancer()
	if sh := Shape(lash, st, tgt); sh.DirectAvg != 0 {
		t.Fatalf("an off-hand strike without an off-hand weapon hits for %.1f", sh.DirectAvg)
	}
	st.MainHand = Weapon{Min: 114, Max: 171, Speed: 2.6, DPS: 54.8}
	st.OffHand = Weapon{Min: 84, Max: 126, Speed: 1.8, DPS: 58.3}
	plain := Shape(lash, st, tgt).DirectAvg
	// Half of the off-hand weapon's hit, as Fire: no armor.
	almost(t, "off-hand strike", plain, (105+700.0/14*1.8)*0.5, 1e-9)
	st.OffHandImbue = flametongue()
	almost(t, "with Flametongue on the off hand", Shape(lash, st, tgt).DirectAvg, plain*2, 1e-9)
	st.OffHandImbue = windfury()
	almost(t, "another imbue adds nothing", Shape(lash, st, tgt).DirectAvg, plain, 1e-9)
}

func TestHitDebuffRaisesTheNextSpell(t *testing.T) {
	st := enhancer()
	st.Hit = 10
	st.MeleeHit = 20
	st.Expertise = 20 // every strike connects
	st.ManaMax = 100000
	strike := &Spell{ID: 17364, BaseID: 17364, Name: "Stormstrike", School: Physical, SchoolMask: 1, IsPhysical: true,
		WeaponPct: 100, Normalized: true, CooldownMs: 8000, DurationMs: 12000, Direct: &Effect{}}
	earth := shock(8042, "Earth Shock", 100, 600, 0)
	earth.CooldownMs = 12000
	fight := Fight{Seconds: 120}
	acts := []Action{{Kind: "cooldown", Spell: strike}, {Kind: "cooldown", Spell: earth}, {Kind: "autoattack"}}
	plain := rowOf(Evaluate(st, fight, acts, "dps").Breakdown, 8042)
	with := *st
	with.Mods.CritDebuffs = []CritDebuff{{Pct: 20, Charges: 1, DurationSec: 12, TriggerBase: 17364, SchoolMask: 1 << uint(Nature), OnHit: true}}
	// A strike every 8 s, a shock every 12 s: every shock finds the debuff.
	almost(t, "closed form", rowOf(Evaluate(&with, fight, acts, "dps").Breakdown, 8042), plain*1.2, 1e-9)
	pbPlain := Play(st, fight, acts, "dps")
	pbWith := Play(&with, fight, acts, "dps")
	if got := pbWith.BySpell[8042] / pbPlain.BySpell[8042]; got < 1.15 || got > 1.2+1e-9 {
		t.Errorf("played: Earth Shock under the debuff = %.3f times, want about 1.2", got)
	}
	// The strike itself is not Nature: it gains nothing.
	almost(t, "the strike", pbWith.BySpell[17364], pbPlain.BySpell[17364], 1e-9)
}

func TestPlayedFightCountsImbuesAndSwingHaste(t *testing.T) {
	st := enhancer()
	fight := Fight{Seconds: 60, TargetDelta: 2}
	acts := []Action{{Kind: "autoattack"}}
	plain := Play(st, fight, acts, "dps").PerSec
	with := *st
	with.MainHandImbue = windfury()
	with.Mods.OnUse = []OnUseEffect{{Name: "Rage of the Farseer", CooldownSec: 180, DurationSec: 25, StatDelta: map[string]float64{"meleeHaste": 30}}}
	got := Play(&with, fight, acts, "dps").PerSec
	tgt := NewTargetForFight(60, fight)
	want := PassiveMeleeFor(&with, tgt, fight, acts).Total()
	almost(t, "played passive melee", got, want, 1e-9)
	if got <= plain*1.3 {
		t.Errorf("Windfury and a haste cooldown should add well over 30%%: %.1f vs %.1f", got, plain)
	}
	// The closed form agrees with the played fight on a rotation of swings only.
	almost(t, "closed form", Evaluate(&with, fight, acts, "dps").DPS, got, 1e-6)
}
