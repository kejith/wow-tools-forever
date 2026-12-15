package enginebundle

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/internal/tables"
	"github.com/kejith/wow-tools-forever/sim/itemsets"
	"github.com/kejith/wow-tools-forever/sim/run"
)

// Tables are the DB2 tables the engine reads from the shared cache (sim/catalog and sim/itemsets).
// The three trait tables hold the exact value of every talent rank; without them the engine falls
// back to the single value in SpellEffect.
var Tables = []string{"SpellClassOptions", "SpellMisc", "SpellEffect", "SpellCastTimes", "SpellDuration",
	"SpellPower", "SpellLevels", "SpellCooldowns", "SkillLineAbility", "SpellName",
	"TraitDefinition", "TraitDefinitionEffectPoints", "CurvePoint",
	"ItemSet", "ItemSetSpell", "SpellEquippedItems"}

// ReferenceLocale is sim/catalog.ReferenceLocale: the rank chains are grouped by the English spell names.
const ReferenceLocale = "enUS"

// WandsSkillID is the skill line of wands.
const WandsSkillID = 228

// itemKeys are the ITEM_MOD stats (in stat_key form) as the engine's delta keys.
var itemKeys = map[string]string{
	"spell_power": "sp", "spell_damage_done": "spDamage",
	"spell_healing_done": "healing", "holy_damage_done": "spHoly", "fire_damage_done": "spFire",
	"nature_damage_done": "spNature", "frost_damage_done": "spFrost", "shadow_damage_done": "spShadow",
	"arcane_damage_done": "spArcane",
	"strength": "str", "agility": "agi", "stamina": "sta", "intellect": "int", "spirit": "spi",
	"attack_power": "ap", "ranged_attack_power": "rap", "feral_attack_power": "feralAp",
	"mana_regeneration": "mp5", "health_regen": "hp5",
	"defense_skill_rating": "defense", "dodge_rating": "dodge", "parry_rating": "parry",
	"block_rating": "block", "block_value": "blockValue",
	"haste_rating": "haste", "melee_haste_rating": "meleeHaste",
	"spell_penetration": "spellPen", "expertise_rating": "expertise",
}

// ItemStatKeys returns every normalized stat key (StatKey form) that NormItem reads from item stats,
// sorted deterministically. Used by tests to ensure UI summaries and rebuilt tooltips stay in sync.
func ItemStatKeys() []string {
	seen := map[string]bool{
		"damage_per_second": true,
		"hit_rating":        true,
		"crit_rating":       true,
	}
	for k := range itemKeys {
		seen[k] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// NormItem is simengine.norm_item: an item's stats as engine delta keys. Unlike the weight scale's
// NormStats this keeps healing, per-school damage and the split between "damage done" and "damage and
// healing done". Hit and crit come as percent from the tooltip (pctLine: kind -> pattern, upgrades.PctLine),
// else as rating / ratings; without ratings they are left out.
func NormItem(rec *sv.Table, ranged bool, ratings map[string]float64, pctLine map[string]*regexp.Regexp) map[string]float64 {
	n := map[string]float64{}
	stats := rec.Tab("stats")
	for _, key := range stats.Keys() {
		val, ok := sv.Num(stats.Get(key))
		if !ok {
			continue
		}
		k := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(sv.KeyString(key), "ITEM_MOD_"), "_SHORT"))
		switch {
		case itemKeys[k] != "":
			if k == "expertise_rating" {
				n[itemKeys[k]] += val / 10.0 // Forever: 10 expertise rating = 1%
			} else {
				n[itemKeys[k]] += val
			}
		case k == "damage_per_second" && ranged:
			n["wandDps"] = val
			n["rangedDps"] = val
		case k == "damage_per_second" && !ranged:
			n["weaponDps"] = val
		case (k == "hit_rating" || k == "crit_rating") && ratings != nil && pctLine != nil:
			kind := strings.TrimSuffix(k, "_rating")
			var pct []float64
			for _, line := range rec.Tab("tooltip").List() {
				text, _ := line.(string)
				if m := pctLine[kind].FindStringSubmatch(text); m != nil {
					f, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
					pct = append(pct, f)
				}
			}
			if p := pyfmt.Sum(pct...); p != 0 {
				n[kind] = p
			} else {
				n[kind] = val / ratings[kind]
			}
		}
	}
	for k, v := range n {
		if v == 0 {
			delete(n, k)
		}
	}
	return n
}

// Delta is simengine.delta: the sum of norm_item dicts, the removed ones subtracted.
func Delta(adds, removes []map[string]float64) map[string]float64 {
	d := map[string]float64{}
	for _, n := range adds {
		for k, v := range n {
			d[k] += v
		}
	}
	for _, n := range removes {
		for k, v := range n {
			d[k] -= v
		}
	}
	for k, v := range d {
		if v == 0 {
			delete(d, k)
		}
	}
	return d
}

// SheetNumbers is simengine.sheet_numbers: the character sheet's own haste and regeneration (addon 1.12)
// as the engine's stats. HasCasting tells whether the sheet's regeneration while casting is in it (the
// Python dict then has "castingRegen").
type SheetNumbers struct {
	HastePct     float64
	SpiritRegen  float64
	CastingRegen *float64
}

// HasCasting is `"castingRegen" in sheet_numbers(...)`.
func (s SheetNumbers) HasCasting() bool { return s.CastingRegen != nil }

// Sheet reads the sheet numbers from a snapshot's character.stats.
func Sheet(st *sv.Table) SheetNumbers {
	out := SheetNumbers{}
	out.HastePct, _ = st.Num("spellHaste")
	regen := st.Tab("manaRegen")
	if spirit, _ := regen.Num("spirit"); spirit != 0 {
		out.SpiritRegen = spirit
		if regen.Has("casting") {
			casting, _ := regen.Num("casting")
			out.CastingRegen = &casting
		}
	}
	return out
}

// Engine is one started engine: the bundle without evaluations, run per batch. The engine runs in this
// process (Runner); what the last run said is kept as simengine.Engine keeps it.
type Engine struct {
	Input           run.Input
	Baseline        *engine.Metrics
	Version         string
	SpellbookSource string
	Downrank        *run.Downrank
	HealOptions     []run.HealOption
	Coverage        *run.Coverage
	GroupRotations  []run.Situation    // damage rotations by group size (1..8 and 9+)
	Spells          []run.SpellNumbers // per known spell rank what one cast does, as a tooltip shows it
	Fight           engine.Fight       // as evaluated: the engine resolves automatic values
	TrinketCat      *TrinketCatalog    // cached DB2 + curated proc/on-use catalog
	PetSource       string             // where Input.Fight.PetKind came from: PetFromBuff, PetFromChoice, "" (default)
	PetBuffID       int                // the sacrifice buff that decided it, with PetFromBuff
	sess            *run.Session       // cached prepared session when using the default run.Run
}

// Runner runs one bundle; tests replace it with a stub.
var Runner = run.Run

func isDefaultRunner() bool {
	return reflect.ValueOf(Runner).Pointer() == reflect.ValueOf(run.Run).Pointer()
}

func (e *Engine) exec(in run.Input) (out run.Output, err error) {
	func() {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("%s", i18n.T("The combat engine failed: {err}", "err", cut(fmt.Sprint(p), 200)))
			}
		}()
		if isDefaultRunner() && !in.Situations && !in.HealTable && !in.DamageTable {
			if e.sess == nil {
				var baseOut run.Output
				e.sess, baseOut = run.Prepare(in)
				if baseOut.Error != "" {
					out = baseOut
					return
				}
			}
			out = e.sess.Eval(in.Evaluations, in.Reoptimize)
			return
		}
		out = Runner(in)
	}()
	if err != nil {
		return out, err
	}
	if out.Error != "" {
		return out, fmt.Errorf("%s", i18n.T("The combat engine reports: {err}", "err", out.Error))
	}
	e.Baseline = out.Baseline
	e.Version = out.Engine
	e.SpellbookSource = out.SpellbookSource
	e.Downrank = out.Downrank
	e.HealOptions = out.HealOptions
	e.Coverage = out.Coverage
	if len(out.GroupRotations) > 0 {
		e.GroupRotations = out.GroupRotations
	}
	if len(out.Spells) > 0 {
		e.Spells = out.Spells
	}
	if out.Fight != nil {
		e.Fight = *out.Fight
	}
	return out, nil
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// Eval is one stat delta to rate under a key.
type Eval struct {
	Key            string
	Delta          map[string]float64
	NoMC           bool
	HasSetChange   bool
	SetBonusSpells []int
	HasProcChange  bool
	Procs          []engine.ProcEffect
	OnUse          []engine.OnUseEffect
	Weapons        *run.WeaponSwap // the weapons after a swap that touches a weapon slot (see WeaponSwapFor)
}

// Batch evaluates deltas and returns the metric gain per key. With reoptimize the engine picks the best
// rotation again for each delta instead of keeping the baseline's (for big deltas: consumables).
func (e *Engine) Batch(evals []Eval, reoptimize bool) (map[string]float64, error) {
	in := e.Input
	in.Evaluations = make([]run.Evaluation, len(evals))
	for i, ev := range evals {
		in.Evaluations[i] = run.Evaluation{
			Key: ev.Key, Delta: ev.Delta, NoMC: ev.NoMC,
			HasSetChange: ev.HasSetChange, SetBonusSpells: ev.SetBonusSpells,
			HasProcChange: ev.HasProcChange, Procs: ev.Procs, OnUse: ev.OnUse,
			Weapons: ev.Weapons,
		}
	}
	in.Reoptimize = reoptimize
	out, err := e.exec(in)
	if err != nil {
		return nil, err
	}
	gains := map[string]float64{}
	for k, r := range out.Results {
		gains[k] = r.Gain
	}
	return gains, nil
}

// Situations is the rotation guide (sim/run/situations.go): the best rotation in several kinds of fights
// for a damage metric, the cheapest spells per level of demand for a healer.
func (e *Engine) Situations() ([]run.Situation, error) {
	in := e.Input
	in.Evaluations, in.Situations = []run.Evaluation{}, true
	out, err := e.exec(in)
	return out.Situations, err
}

// HealTable is every known heal and shield rank with what one cast gives and costs (sim/run/healtable.go),
// and the rotation guide of the same run.
func (e *Engine) HealTable() (*run.HealTable, []run.Situation, error) {
	in := e.Input
	in.Evaluations, in.HealTable, in.Situations = []run.Evaluation{}, true, true
	out, err := e.exec(in)
	return out.HealTable, out.Situations, err
}

// DamageTable is every known rank of a damage spell with its numbers per cast (sim/run/damagetable.go),
// and the rotation guide of the same run. For an engine started with the metric "dps".
func (e *Engine) DamageTable() (*run.DamageTable, []run.Situation, error) {
	in := e.Input
	in.Evaluations, in.DamageTable, in.Situations = []run.Evaluation{}, true, true
	out, err := e.exec(in)
	return out.DamageTable, out.Situations, err
}

// Options are the optional arguments of simengine.start.
type Options struct {
	Method     string
	Iterations int
	Spec       string             // optional spec slug override ("" = detect from talents)
	Buffs      map[string]float64 // a stat delta in the engine's keys that every number is to include
	CacheDir   string             // default tables.CacheDir()
}

func num(t *sv.Table, k string) float64 { f, _ := t.Num(k); return f }

func orNum(t *sv.Table, k string, def float64) float64 {
	if f, ok := t.Num(k); ok && f != 0 {
		return f
	}
	return def
}

func numMap(t *sv.Table) map[string]float64 {
	m := map[string]float64{}
	for _, k := range t.Keys() {
		if f, ok := sv.Num(t.Get(k)); ok {
			m[sv.KeyString(k)] = f
		}
	}
	return m
}

// Gear is what the equipped items give and the snapshot's character sheet leaves out; the caller sums it
// from the items (upgrades.EquippedStats).
type Gear struct {
	MP5, HP5 float64
	// Hit is the percent of hit from the items' hit rating. The addon exports spellHit and meleeHit from
	// GetSpellHitModifier and GetHitModifier, which are the talents and auras only: the game's own sheet
	// adds GetCombatRatingBonus on top. Forever's hit rating counts for melee, ranged and spells alike.
	Hit float64
}

// Start is simengine.start: builds the bundle from a WoW Tools Forever snapshot and returns a ready Engine. lifeTap is
// parsed from the spell text by the caller; fight has negative kills for automatic (the answer has the
// fight as evaluated, Engine.Fight).
func Start(c *sv.Table, gear Gear, fight engine.Fight, metric string, lifeTap engine.LifeTap,
	opt Options) (*Engine, error) {
	gearMp5, gearHp5 := gear.MP5, gear.HP5
	ch := c.Tab("character")
	fight, petSource, petBuff := resolvePet(ch, fight)
	st := ch.Tab("stats")
	spec := ResolveSpec(c, opt.Spec)
	if metric == "" {
		metric = DefaultMetric(ch.Str("classFile"), spec)
	}
	client := c.Tab("client")
	if !sv.Truthy(client.Get("version")) || !sv.Truthy(client.Get("build")) {
		return nil, fmt.Errorf("%s", i18n.T("The snapshot does not name the client build; /wtf sync and /reload first."))
	}
	build := pyfmt.Str(client.Get("version")) + "." + pyfmt.Str(client.Get("build"))
	locale := client.Str("locale")
	if locale == "" {
		locale = "deDE"
	}
	cache := opt.CacheDir
	if cache == "" {
		cache = tables.CacheDir()
	}
	for _, t := range Tables {
		tables.Ensure(cache, t, build, locale)
	}
	if locale != ReferenceLocale {
		tables.Ensure(cache, "SpellName", build, ReferenceLocale)
	}

	intellect := num(st, "intellect")
	critPerInt := 0.0
	if cfi, ok := st.Num("critFromIntellect"); intellect != 0 && ok {
		critPerInt = cfi / intellect
	}
	skillRanks := map[int]int{}
	wandSkill := 0.0
	for _, s := range c.Tab("skills").Tab("skills").Tables() {
		if id, ok := s.Num("skillID"); ok && s.Has("skillID") {
			skillRanks[int(id)] = int(num(s, "rank"))
			if id == WandsSkillID {
				wandSkill = num(s, "rank") + num(s, "modifier")
			}
		}
	}
	var wand *sv.Table
	var equippedIDs []int64
	for _, e := range c.Tab("equipment").Tables() {
		if slot, _ := e.Num("slot"); slot == 18 {
			wand = e
		}
		if id, ok := e.Num("id"); ok && id > 0 {
			equippedIDs = append(equippedIDs, int64(id))
		}
	}
	setCat := itemsets.Load(cache, build, locale)
	activeBonuses := setCat.ActiveBonuses(equippedIDs, skillRanks)
	setBonusSpells := itemsets.AllSpellIDs(activeBonuses)
	for _, t := range TrinketTables {
		tables.Ensure(cache, t, build, locale)
	}
	trinketCat := LoadTrinkets(cache, build, locale)
	var eqProcs []engine.ProcEffect
	var eqOnUse []engine.OnUseEffect
	for _, eid := range equippedIDs {
		eqProcs = append(eqProcs, trinketCat.Procs[int(eid)]...)
		eqOnUse = append(eqOnUse, trinketCat.OnUse[int(eid)]...)
	}
	sheet := Sheet(st)
	for _, b := range activeBonuses {
		if v := b.Stats["hp5"]; v != 0 {
			gearHp5 += v
		}
		if !sheet.HasCasting() {
			if v := b.Stats["mp5"]; v != 0 {
				gearMp5 += v
			}
		}
	}
	wandDps := NormItem(wand, true, nil, nil)["wandDps"]
	wandSpeed := parseWandSpeed(wand)
	talents := map[string]int{}
	for _, tree := range c.Tab("talents").Tab("class").Tables() {
		for _, t := range tree.Tab("talents").Tables() {
			if sv.Truthy(t.Get("spellID")) {
				talents[pyfmt.Str(t.Get("spellID"))] = int(num(t, "rank"))
			}
		}
	}
	var spellbook []int
	// The game's own mana cost per spell (addon 1.12): the engine reads the
	// base mana off a spell that costs a share of it.
	spellCosts := map[string]float64{}
	book := c.Tab("spellbook").Tab("spells")
	for _, k := range book.Keys() {
		if id, err := strconv.Atoi(sv.KeyString(k)); err == nil {
			spellbook = append(spellbook, id)
			if e := book.Tab(k); e != nil && !sv.Truthy(e.Get("costType")) {
				if cost, ok := e.Num("cost"); ok && cost > 0 {
					spellCosts[strconv.Itoa(id)] = cost
				}
			}
		}
	}
	sort.Ints(spellbook)

	level := int(num(ch, "level"))
	if level == 0 {
		level = 60
	}
	classFile := ch.Str("classFile")
	mh, oh, rangedWep, petDPS := physicalWeapons(c, ch, st, classFile)
	agility := num(st, "agility")
	critPerAgi := 0.0
	if cfa, ok := st.Num("critFromAgility"); agility > 0 && ok {
		critPerAgi = cfa / agility
	}
	enchants := ch.Tab("weaponEnchants")
	in := run.Input{
		CacheDir: cache, Build: build, Locale: locale,
		Character: run.Character{
			ClassFile: classFile, Level: level, SpecOverride: spec,
			SpellCosts: spellCosts,
			WeaponEnchants: run.WeaponEnchants{
				MainHand: int(num(enchants.Tab("mainHand"), "id")),
				OffHand:  int(num(enchants.Tab("offHand"), "id")),
			},
			Stats: run.Stats{
				SpellDamage:       numMap(st.Tab("spellDamage")),
				SpellCrit:         numMap(st.Tab("spellCrit")),
				SpellHit:          num(st, "spellHit") + gear.Hit,
				Healing:           num(st, "healing"),
				Strength:          num(st, "strength"),
				Agility:           agility,
				Intellect:         intellect, Spirit: num(st, "spirit"),
				AttackPower:       num(st, "attackPower"),
				RangedAttackPower: num(st, "rangedAttackPower"),
				MeleeCrit:         num(st, "meleeCrit"),
				MeleeHit:          num(st, "meleeHit") + gear.Hit,
				OffhandHit:        num(st, "offhandHit"),
				Expertise:         num(st, "expertise"),
				OffhandExpertise:  num(st, "offhandExpertise"),
				ArmorPen:          num(st, "armorPen"),
				SpellPen:          num(st, "spellPen"),
				OverrideSPByAP:    num(st, "overrideSpByAp"),
				OverrideAPBySP:    num(st, "overrideApBySp"),
				MeleeHastePct:     num(st, "meleeHaste"),
				RangedHastePct:    num(st, "rangedHaste"),
				CritPerAgi:        critPerAgi,
				Armor:             num(st, "armor"),
				Defense:           num(st, "defense"),
				Dodge:             num(st, "dodge"),
				Parry:             num(st, "parry"),
				Block:             num(st, "block"),
				BlockValue:        num(st, "blockValue"),
				MainHand:          mh,
				OffHand:           oh,
				Ranged:            rangedWep,
				PetDPS:            petDPS,
				BaseMana:          baseMana(st, intellect),
				MP5:               gearMp5, HP5: gearHp5,
				HealthMax:         num(st, "healthMax"), ManaMax: num(st, "powerMax"),
				CritPerInt:        critPerInt,
				ManaPerInt:        orNum(st, "manaPerIntellect", 15),
				HPPerSta:          orNum(st, "hpPerStamina", 10),
				RangedCrit:        num(st, "rangedCrit"),
				Wand:              engine.Wand{DPS: wandDps, Speed: wandSpeed, Skill: wandSkill},
				LifeTap:           lifeTap,
				HastePct:          sheet.HastePct, SpiritRegen: sheet.SpiritRegen, CastingRegen: sheet.CastingRegen,
			},
			Talents: talents, Spellbook: spellbook, SetBonusSpells: setBonusSpells,
			Procs: eqProcs, OnUse: eqOnUse,
		},
		Fight: fight, Metric: metric, Method: opt.Method, Iterations: opt.Iterations,
	}
	if len(opt.Buffs) > 0 {
		in.Buffs = opt.Buffs
	}
	return &Engine{Input: in, Fight: fight, TrinketCat: trinketCat, PetSource: petSource, PetBuffID: petBuff}, nil
}

var (
	wandSpeedRe   = regexp.MustCompile(`(?:Speed|Tempo)\s+([0-9]+[.,][0-9]+)`)
	weaponRangeRe = regexp.MustCompile(`([0-9]+)\s*[-–]\s*([0-9]+)\s*(?:Damage|Schaden)`)
)

func parseWandSpeed(wand *sv.Table) float64 {
	if wand == nil {
		return 0
	}
	for _, line := range wand.Tab("tooltip").List() {
		s, ok := line.(string)
		if !ok {
			continue
		}
		if m := wandSpeedRe.FindStringSubmatch(s); m != nil {
			if f, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64); err == nil && f > 0 {
				return f
			}
		}
	}
	return 0
}

func parseWeaponRange(wep *sv.Table) (minDmg, maxDmg float64) {
	if wep == nil {
		return 0, 0
	}
	for _, line := range wep.Tab("tooltip").List() {
		s, ok := line.(string)
		if !ok {
			continue
		}
		if m := weaponRangeRe.FindStringSubmatch(s); m != nil {
			lo, err1 := strconv.ParseFloat(m[1], 64)
			hi, err2 := strconv.ParseFloat(m[2], 64)
			if err1 == nil && err2 == nil && hi > 0 {
				return lo, hi
			}
		}
	}
	return 0, 0
}

func weaponFromSlot(c *sv.Table, slotID int64) engine.Weapon {
	for _, e := range c.Tab("equipment").Tables() {
		if slot, _ := e.Num("slot"); int64(slot) == slotID {
			if w := WeaponOf(e); w.DPS > 0 {
				return w
			}
		}
	}
	return engine.Weapon{}
}

// Speeds the engine normalizes an instant weapon attack with, by the kind of weapon.
const (
	normSpeedTwoHand = 3.3
	normSpeedOneHand = 2.4
	normSpeedDagger  = 1.7
	daggerSubclass   = 15 // ItemSubclassWeapon
	weaponClass      = 2  // ItemClass
)

// WeaponOf reads a weapon off an item record (an equipped item of the snapshot or an item of the export):
// the damage per second from its stats, the range and the speed from its tooltip. The zero Weapon for an
// item that is none (a shield, a held item) or whose numbers are missing. Without the speed line the speed
// comes from range and damage per second, else it is the usual one of the weapon's kind.
func WeaponOf(rec *sv.Table) engine.Weapon {
	if rec == nil {
		return engine.Weapon{}
	}
	dps, _ := rec.Tab("stats").Num("ITEM_MOD_DAMAGE_PER_SECOND_SHORT")
	spd := parseWandSpeed(rec)
	lo, hi := parseWeaponRange(rec)
	if dps <= 0 && hi <= 0 {
		return engine.Weapon{}
	}
	loc := rec.Str("equipLoc")
	twoHand := loc == "INVTYPE_2HWEAPON"
	if spd <= 0 && hi > 0 && dps > 0 {
		spd = (lo + hi) / 2 / dps
	}
	if spd <= 0 {
		spd = normSpeedOneHand
		if twoHand {
			spd = normSpeedTwoHand
		}
	}
	if hi <= 0 {
		lo, hi = dps*spd*0.85, dps*spd*1.15
	}
	if dps <= 0 {
		dps = (lo + hi) / 2 / spd
	}
	w := engine.Weapon{DPS: dps, Speed: spd, Min: lo, Max: hi}
	// The kind of weapon, for abilities and talents that ask for one.
	if class, ok := rec.Num("classID"); ok && int(class) == weaponClass {
		if sub, ok := rec.Num("subclassID"); ok && sub >= 0 {
			w.Kind = int(sub) + 1
		}
	}
	switch loc {
	case "INVTYPE_2HWEAPON":
		w.NormSpeed = normSpeedTwoHand
	case "INVTYPE_WEAPON", "INVTYPE_WEAPONMAINHAND", "INVTYPE_WEAPONOFFHAND":
		w.NormSpeed = normSpeedOneHand
		if sub, ok := rec.Num("subclassID"); ok && int(sub) == daggerSubclass {
			w.NormSpeed = normSpeedDagger
		}
	}
	return w
}

// Unarmed is what swings when the main hand holds nothing: the fists.
var Unarmed = engine.Weapon{Min: 1, Max: 2, Speed: 2.0, DPS: 0.75, NormSpeed: normSpeedOneHand}

// slotOfWeapon says which hands an item's equipLoc takes: main hand, off hand, both (a two-hander), or
// neither (not an item of the weapon slots). either is a one-hander that goes where there is room.
func slotOfWeapon(loc string) (main, off, either bool) {
	switch loc {
	case "INVTYPE_2HWEAPON":
		return true, true, false
	case "INVTYPE_WEAPONMAINHAND":
		return true, false, false
	case "INVTYPE_WEAPONOFFHAND", "INVTYPE_SHIELD", "INVTYPE_HOLDABLE":
		return false, true, false
	case "INVTYPE_WEAPON":
		return false, false, true
	}
	return false, false, false
}

// WeaponSwapFor names the weapons after an item swap, for the engine: a swap that touches a weapon slot
// changes the speed, the damage range and which hands hold a weapon, and none of that is a stat delta.
// mainHand and offHand are the items in slots 16 and 17 now (nil = empty), removed the slots the swap
// empties, added the items it puts on, in their order. nil when no weapon slot is touched. A hand the swap
// leaves alone stays nil in the answer, so the engine keeps what it has.
func WeaponSwapFor(mainHand, offHand *sv.Table, removed []int64, added []*sv.Table) *run.WeaponSwap {
	mh, oh := mainHand, offHand
	rmMain, rmOff := false, false
	for _, s := range removed {
		switch s {
		case 16:
			mh, rmMain = nil, true
		case 17:
			oh, rmOff = nil, true
		}
	}
	touched := rmMain || rmOff
	filledMain, filledOff := false, false
	for _, rec := range added {
		if rec == nil {
			continue
		}
		main, off, either := slotOfWeapon(rec.Str("equipLoc"))
		switch {
		case main && off: // a two-hander takes both hands
			mh, oh, filledMain, filledOff = rec, nil, true, true
		case main:
			mh, filledMain = rec, true
		case off:
			oh, filledOff = rec, true
			if mh != nil && mh.Str("equipLoc") == "INVTYPE_2HWEAPON" {
				mh = nil // an off-hand item means giving up the two-hander
			}
		case either:
			// A one-hander goes into the hand the swap emptied: the main hand first.
			if (rmMain || mh == nil) && !filledMain {
				mh, filledMain = rec, true
			} else if !filledOff {
				oh, filledOff = rec, true
				if mh != nil && mh.Str("equipLoc") == "INVTYPE_2HWEAPON" {
					mh = nil
				}
			} else {
				continue
			}
		default:
			continue
		}
		touched = true
	}
	if !touched {
		return nil
	}
	out := &run.WeaponSwap{}
	if mh != mainHand {
		w := WeaponOf(mh)
		if w.Speed <= 0 {
			w = Unarmed
		}
		out.MainHand = &w
	}
	if oh != offHand {
		w := WeaponOf(oh)
		out.OffHand = &w
	}
	if out.MainHand == nil && out.OffHand == nil {
		return nil
	}
	return out
}

// baseMana estimates the class's mana without intellect from the sheet: the pool minus what the intellect
// gives (the Classic rule: 1 mana for each of the first 20 points, then manaPerIntellect each; unverified
// for Forever). 0 for a character whose power is not mana at the snapshot (a druid in a form). The engine
// replaces it by the exact value where the spellbook export has the cost of a spell that names it.
func baseMana(st *sv.Table, intellect float64) float64 {
	if token := st.Str("powerType"); token != "" && token != "MANA" {
		return 0
	}
	fromInt := math.Min(intellect, 20) + math.Max(0, intellect-20)*orNum(st, "manaPerIntellect", 15)
	return math.Max(0, num(st, "powerMax")-fromInt)
}

// fallbackSheetWeapon derives base (unhasted, pre-AP) weapon stats from character sheet
// UnitDamage / UnitAttackSpeed when the equipped item stats are unavailable.
func fallbackSheetWeapon(st *sv.Table, spdKey, dmgKey string, ap, hastePct, ohMult float64) engine.Weapon {
	spd := num(st, spdKey)
	dmg := st.Tab(dmgKey)
	if spd <= 0 || dmg == nil || num(dmg, "max") <= 0 {
		return engine.Weapon{}
	}
	haste := 1 + hastePct/100
	if haste <= 0 {
		haste = 1
	}
	baseSpd := spd * haste
	apBonus := ap / 14.0 * baseSpd * ohMult
	lo := num(dmg, "min") - apBonus
	hi := num(dmg, "max") - apBonus
	if lo < 1 {
		lo = 1
	}
	if hi < lo {
		hi = lo
	}
	return engine.Weapon{Min: lo, Max: hi, Speed: baseSpd, DPS: (lo + hi) / 2 / baseSpd}
}

// ModelsWeapons tells whether the engine gets the class's melee and ranged weapons: not for the cloth
// casters, whose bundles and deltas stay as they were.
func ModelsWeapons(classFile string) bool {
	return classFile != "WARLOCK" && classFile != "PRIEST" && classFile != "MAGE"
}

func physicalWeapons(c, ch, st *sv.Table, classFile string) (mh, oh, ranged engine.Weapon, petDPS float64) {
	if !ModelsWeapons(classFile) {
		return mh, oh, ranged, 0
	}
	meleeAP := num(st, "attackPower")
	meleeHaste := num(st, "meleeHaste")
	mh = weaponFromSlot(c, 16)
	if mh.DPS <= 0 {
		mh = fallbackSheetWeapon(st, "meleeSpeed", "meleeDamage", meleeAP, meleeHaste, 1.0)
	}
	oh = weaponFromSlot(c, 17)
	if oh.DPS <= 0 && num(st, "offhandSpeed") > 0 {
		oh = fallbackSheetWeapon(st, "offhandSpeed", "offhandDamage", meleeAP, meleeHaste, 0.5)
	}
	ranged = weaponFromSlot(c, 18)
	if ranged.DPS <= 0 && classFile == "HUNTER" {
		ranged = fallbackSheetWeapon(st, "rangedSpeed", "rangedDamage", num(st, "rangedAttackPower"), num(st, "rangedHaste"), 1.0)
	}
	if pet := ch.Tab("pet"); pet != nil {
		spd := num(pet, "speed")
		dmg := pet.Tab("damage")
		if spd > 0 && dmg != nil && num(dmg, "max") > 0 {
			petDPS = (num(dmg, "min") + num(dmg, "max")) / 2 / spd
		}
	}
	return mh, oh, ranged, petDPS
}
