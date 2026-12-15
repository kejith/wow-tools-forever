package prep

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

// ---------- What Evaluate reads of the other tools' answers ----------

// EnchantsIn is the part of the enchants answer the checks use.
type EnchantsIn struct {
	BaseValue float64 `json:"baseValue"`
	Slots     []struct {
		Slot     int64  `json:"slot"`
		SlotName string `json:"slotName"`
		Current  *struct {
			Name string `json:"name"`
		} `json:"current"`
		BestGain   float64 `json:"bestGain"`
		BestCost   *int64  `json:"bestCost"`
		Candidates []struct {
			Best   bool   `json:"best"`
			Name   string `json:"name"`
			Effect string `json:"effect"`
		} `json:"candidates"`
	} `json:"slots"`
}

// ConsRow is one consumable of a fight plan.
type ConsRow struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Quality int64  `json:"quality"`
	Kind    string `json:"kind"`
	Owned   int64  `json:"owned"`
	Active  bool   `json:"active"`
	OnYou   string `json:"onYou"`
	// Price is the cheaper of AH and vendor price in copper; nil when nobody sells it.
	Price *int64  `json:"price"`
	Gain  float64 `json:"gain"`
	Uses  *int64  `json:"uses"`
}

// ConsumablesIn is the part of the consumables answer the checks use.
type ConsumablesIn struct {
	PlanNote string `json:"planNote"`
	Plans    []struct {
		Unit   string    `json:"unit"`
		Gain   float64   `json:"gain"`
		Chosen []ConsRow `json:"chosen"`
		Kinds  []struct {
			Key   string    `json:"key"`
			Items []ConsRow `json:"items"`
		} `json:"kinds"`
	} `json:"plans"`
}

// TrainerIn is the part of the trainer answer the checks use.
type TrainerIn struct {
	Spellbook string `json:"spellbook"`
	Ranks     []struct {
		Name string `json:"name"`
		Rank int    `json:"rank"`
	} `json:"ranks"`
}

// ---------- The answer ----------

// Check statuses.
const (
	OK   = "ok"
	Warn = "warn"
	Bad  = "bad"
)

// Check is one row of the checklist.
type Check struct {
	Key    string  `json:"key"`
	Status string  `json:"status"`
	Score  float64 `json:"score"` // 0..1, how much of the check is met
	Weight int     `json:"weight"`
	Detail string  `json:"detail"`
	// Cost is what fixing the check costs in copper at the prices of the last AH scan; nil when the fix has no
	// price in the data (or there is nothing to fix). Unpriced counts the parts of the fix nobody sells.
	Cost     *int64 `json:"cost"`
	Unpriced int    `json:"unpriced,omitempty"`
}

// Skip is a check that was left out and why.
type Skip struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

// Supply is one consumable of the recommended set with what the evening needs of it.
type Supply struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Quality int64  `json:"quality"`
	Kind    string `json:"kind"`
	Need    int64  `json:"need"`
	Owned   int64  `json:"owned"`
	Missing int64  `json:"missing"`
	Price   *int64 `json:"price"`
	Cost    *int64 `json:"cost"` // of the missing ones
}

// Shopping is the list to buy: the missing supplies that somebody sells.
type Shopping struct {
	Items    map[int64]int64 `json:"items"` // item -> quantity
	Cost     int64           `json:"cost"`
	Unpriced int             `json:"unpriced"` // missing supplies nobody sells
}

// Report is the answer.
type Report struct {
	Character string    `json:"character"`
	Name      string    `json:"name"`
	Level     int       `json:"level"`
	Class     string    `json:"class"`
	Updated   any       `json:"updated"`
	Percent   int       `json:"percent"`
	Status    string    `json:"status"`
	Checks    []Check   `json:"checks"`
	Skipped   []Skip    `json:"skipped"`
	Supplies  []Supply  `json:"supplies"`
	Shopping  Shopping  `json:"shopping"`
	Cost      int64     `json:"cost"`     // of the enchants and the supplies still to buy
	Unpriced  int       `json:"unpriced"` // parts of them nobody sells
	Evening   EveningOf `json:"evening"`
}

// EveningOf is the evening the supplies were counted for.
type EveningOf struct {
	Hours  float64 `json:"hours"`
	Fights int     `json:"fights"`
	// FreeSlots is the number of free bag slots the bag check wants.
	FreeSlots int `json:"freeSlots"`
}

// Obj is the report as the bridge answers it.
func (r *Report) Obj() *pyjson.Obj {
	checks := make([]any, len(r.Checks))
	for i, c := range r.Checks {
		checks[i] = c
	}
	skipped := make([]any, len(r.Skipped))
	for i, s := range r.Skipped {
		skipped[i] = s
	}
	supplies := make([]any, len(r.Supplies))
	for i, s := range r.Supplies {
		supplies[i] = s
	}
	items := pyjson.New()
	ids := make([]int64, 0, len(r.Shopping.Items))
	for id := range r.Shopping.Items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		items.Set(fmt.Sprint(id), r.Shopping.Items[id])
	}
	return pyjson.New("character", r.Character, "name", r.Name, "level", r.Level, "class", r.Class,
		"updated", r.Updated, "percent", r.Percent, "status", r.Status, "checks", checks, "skipped", skipped,
		"supplies", supplies, "shopping", pyjson.New("items", items, "cost", r.Shopping.Cost, "unpriced", r.Shopping.Unpriced),
		"cost", r.Cost, "unpriced", r.Unpriced, "evening", r.Evening)
}

// The weights of the checks: what each is worth in the Prep percent.
var weights = map[string]int{
	"gear": 15, "enchants": 15, "supplies": 20, "flask": 10, "food": 5, "weapon": 5, "durability": 8,
	"bags": 5, "talents": 8, "trainer": 8, "professions": 4,
}

// evaluator collects the checks.
type evaluator struct {
	in      Input
	checks  []Check
	skipped []Skip
}

func (e *evaluator) add(c Check) {
	c.Weight = weights[c.Key]
	c.Score = math.Round(math.Max(0, math.Min(1, c.Score))*1000) / 1000
	e.checks = append(e.checks, c)
}

func (e *evaluator) skip(key, reason string) { e.skipped = append(e.skipped, Skip{key, reason}) }

// unavailable skips a check of a tool that gave no answer.
func (e *evaluator) unavailable(key, tool string) {
	reason := e.in.Unavailable[tool]
	if reason == "" {
		reason = i18n.T("The data is not available.")
	}
	e.skip(key, reason)
}

// statusOf: all met is ok, at least half warn, else bad.
func statusOf(score float64, met bool) string {
	switch {
	case met:
		return OK
	case score >= 0.5:
		return Warn
	}
	return Bad
}

func ptr(v int64) *int64 { return &v }

// names joins the first few names of a list, with a count of the rest.
func names(list []string, max int) string {
	if len(list) <= max {
		return strings.Join(list, ", ")
	}
	return strings.Join(list[:max], ", ") + i18n.T(" and {n} more", "n", len(list)-max)
}

// Evaluate runs the checks on what the tools and the snapshot say.
func Evaluate(in Input) *Report {
	in.Evening = in.Evening.withDefaults()
	e := &evaluator{in: in}
	c := in.Char
	ch := c.Tab("character")

	e.gear()
	e.enchants()
	e.weapon()
	e.flask()
	e.food()
	supplies, shop := e.supplies()
	e.durability()
	e.bags()
	e.talents()
	e.trainer()
	e.professions()

	r := &Report{Name: ch.Str("name"), Updated: c.Get("updated"), Class: ch.Str("class"), Checks: e.checks,
		Skipped: e.skipped, Supplies: supplies, Shopping: shop,
		Evening: EveningOf{Hours: in.Evening.Hours, Fights: in.Evening.Fights, FreeSlots: FreeSlotsWanted}}
	if r.Checks == nil {
		r.Checks = []Check{}
	}
	if r.Skipped == nil {
		r.Skipped = []Skip{}
	}
	if r.Supplies == nil {
		r.Supplies = []Supply{}
	}
	if lv, ok := ch.Num("level"); ok {
		r.Level = int(lv)
	}
	var got, total float64
	for _, k := range r.Checks {
		got += float64(k.Weight) * k.Score
		total += float64(k.Weight)
		// The enchants and the supplies are the checks with a bill; the dose checks (flask, food, oil) are the
		// same consumables again and are not added a second time.
		if k.Key == "enchants" || k.Key == "supplies" {
			if k.Cost != nil {
				r.Cost += *k.Cost
			}
			r.Unpriced += k.Unpriced
		}
	}
	if total > 0 {
		r.Percent = round(100 * got / total)
	}
	switch {
	case r.Percent >= 90:
		r.Status = OK
	case r.Percent >= 60:
		r.Status = Warn
	default:
		r.Status = Bad
	}
	return r
}

// ---------- gear ----------

// slots a character should have something in; the off hand only when the main hand is one-handed, the ranged
// slot only for a hunter (other classes carry a wand or nothing there).
func expectedSlots(equipped map[int64]*sv.Table, classFile string) []int64 {
	slots := []int64{1, 2, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	if main := equipped[16]; main == nil || main.Str("equipLoc") != "INVTYPE_2HWEAPON" && main.Str("equipLoc") != "INVTYPE_RANGED" &&
		main.Str("equipLoc") != "INVTYPE_RANGEDRIGHT" {
		slots = append(slots, 17)
	}
	if classFile == "HUNTER" {
		slots = append(slots, 18)
	}
	return slots
}

func equippedBySlot(c *sv.Table) map[int64]*sv.Table {
	out := map[int64]*sv.Table{}
	for _, it := range c.Tab("equipment").Tables() {
		if s, ok := it.Num("slot"); ok {
			out[int64(s)] = it
		}
	}
	return out
}

func (e *evaluator) gear() {
	eq := equippedBySlot(e.in.Char)
	if len(eq) == 0 {
		e.skip("gear", i18n.T("The snapshot has no equipment."))
		return
	}
	want := expectedSlots(eq, e.in.Char.Tab("character").Str("classFile"))
	var empty []string
	for _, s := range want {
		if eq[s] == nil {
			empty = append(empty, upgrades.SlotLabel(s))
		}
	}
	score := float64(len(want)-len(empty)) / float64(len(want))
	detail := i18n.T("All {n} slots are filled.", "n", len(want))
	if len(empty) > 0 {
		detail = i18n.T("Empty slots ({n} of {total}): {slots}", "n", len(empty), "total", len(want), "slots", names(empty, 5))
	}
	status := OK
	if len(empty) > 2 {
		status = Bad
	} else if len(empty) > 0 {
		status = Warn
	}
	e.add(Check{Key: "gear", Status: status, Score: score, Detail: detail})
}

// ---------- enchants ----------

func (e *evaluator) enchants() {
	en := e.in.Enchants
	if en == nil {
		e.unavailable("enchants", "enchants")
		return
	}
	minGain := en.BaseValue * 0.0005 // what the model does not see: a twentieth of a percent
	var missing []string
	var cost, unpriced int64
	considered := 0
	for _, s := range en.Slots {
		switch {
		case s.Current != nil:
			considered++
		case s.BestGain > 0 && s.BestGain >= minGain:
			considered++
			label := s.SlotName
			for _, cand := range s.Candidates {
				if cand.Best && cand.Effect != "" {
					label += " (" + cand.Effect + ")"
					break
				}
			}
			missing = append(missing, label)
			if s.BestCost != nil {
				cost += *s.BestCost
			} else {
				unpriced++
			}
		}
	}
	if considered == 0 {
		e.skip("enchants", i18n.T("No enchant is worth it on this gear."))
		return
	}
	score := float64(considered-len(missing)) / float64(considered)
	c := Check{Key: "enchants", Status: statusOf(score, len(missing) == 0), Score: score,
		Detail: i18n.T("All {n} enchantable slots carry an enchant.", "n", considered)}
	if len(missing) > 0 {
		c.Detail = i18n.T("Slots without an enchant the model values ({n} of {total}): {slots}", "n", len(missing), "total", considered,
			"slots", names(missing, 4))
		c.Cost, c.Unpriced = ptr(cost), int(unpriced)
	}
	e.add(c)
}

// ---------- consumables on you and in the bags ----------

// plan is the first plan of the consumables answer (the main metric of the class).
func (e *evaluator) plan() (chosen []ConsRow, kinds map[string][]ConsRow, ok bool) {
	co := e.in.Consumables
	if co == nil || len(co.Plans) == 0 {
		return nil, nil, false
	}
	p := co.Plans[0]
	kinds = map[string][]ConsRow{}
	for _, k := range p.Kinds {
		kinds[k.Key] = k.Items
	}
	return p.Chosen, kinds, true
}

// onYou is the first row of the kinds that has its buff on the character, "" when none has.
func onYou(kinds map[string][]ConsRow, keys ...string) string {
	for _, k := range keys {
		for _, r := range kinds[k] {
			if r.Active || r.OnYou != "" {
				if r.OnYou != "" {
					return r.OnYou
				}
				return r.Name
			}
		}
	}
	return ""
}

// doseCost is what one dose of each wanted row costs when the bags hold none.
func doseCost(rows []ConsRow) (cost int64, unpriced int) {
	for _, r := range rows {
		if r.Owned > 0 {
			continue
		}
		if r.Price == nil {
			unpriced++
			continue
		}
		cost += *r.Price
	}
	return
}

func rowNames(rows []ConsRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name
	}
	return out
}

func ofKinds(rows []ConsRow, keys ...string) []ConsRow {
	var out []ConsRow
	for _, r := range rows {
		for _, k := range keys {
			if r.Kind == k {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// dose is the check of one buff group: present on the character or a recommendation to take it.
func (e *evaluator) dose(key string, wanted []ConsRow, present string, none string) {
	switch {
	case present != "":
		e.add(Check{Key: key, Status: OK, Score: 1, Detail: i18n.T("Active: {name}", "name", present)})
	case len(wanted) == 0:
		e.skip(key, none)
	default:
		cost, unpriced := doseCost(wanted)
		c := Check{Key: key, Status: Bad, Score: 0, Detail: i18n.T("Not active. The model recommends {names}.", "names", names(rowNames(wanted), 3))}
		if cost > 0 || unpriced == 0 {
			c.Cost = ptr(cost)
		}
		c.Unpriced = unpriced
		e.add(c)
	}
}

func (e *evaluator) flask() {
	chosen, kinds, ok := e.plan()
	if !ok {
		e.unavailable("flask", "consumables")
		return
	}
	e.dose("flask", ofKinds(chosen, "flask", "elixir"), onYou(kinds, "flask", "elixir"), i18n.T("No flask or elixir adds anything."))
}

func (e *evaluator) food() {
	chosen, kinds, ok := e.plan()
	if !ok {
		e.unavailable("food", "consumables")
		return
	}
	e.dose("food", wantedFood(chosen, kinds), onYou(kinds, "food"), i18n.T("No buff food adds anything."))
}

// wantedFood is the food of the set; without one in the set the food that adds most.
func wantedFood(chosen []ConsRow, kinds map[string][]ConsRow) []ConsRow {
	if f := ofKinds(chosen, "food"); len(f) > 0 {
		return f
	}
	var best *ConsRow
	for i, r := range kinds["food"] {
		if r.Gain <= 0 {
			continue
		}
		if best == nil || r.Gain > best.Gain || r.Gain == best.Gain && r.price() < best.price() {
			best = &kinds["food"][i]
		}
	}
	if best == nil {
		return nil
	}
	return []ConsRow{*best}
}

func (r ConsRow) price() int64 {
	if r.Price == nil {
		return math.MaxInt64
	}
	return *r.Price
}

func (e *evaluator) weapon() {
	chosen, kinds, ok := e.plan()
	if !ok {
		e.unavailable("weapon", "consumables")
		return
	}
	present := onYou(kinds, "weapon")
	if we := e.in.Char.Tab("character").Tab("weaponEnchants"); present == "" && we != nil {
		for _, hand := range []string{"mainHand", "offHand"} {
			if id, ok := we.Tab(hand).Num("id"); ok && id > 0 {
				present = i18n.T("a temporary weapon enchant")
				break
			}
		}
	}
	e.dose("weapon", ofKinds(chosen, "weapon"), present, i18n.T("No weapon oil or stone adds anything."))
}

// ---------- supplies ----------

// need is how many of a consumable the evening takes: a potion or rune is used in every fight, a timed buff is
// renewed when it runs out.
func need(r ConsRow, ev Evening, durations map[int64]int64) int64 {
	if r.Kind == "potion" || r.Kind == "rune" {
		uses := int64(1)
		if r.Uses != nil && *r.Uses > 0 {
			uses = *r.Uses
		}
		return uses * int64(ev.Fights)
	}
	d := durations[r.ID]
	if d <= 0 {
		return 1
	}
	doses := math.Ceil(ev.Hours * 3600 / float64(d))
	// Food of a quarter hour is not eaten four times an hour.
	return int64(math.Max(1, math.Min(doses, math.Ceil(ev.Hours*MaxDosesPerHour))))
}

func (e *evaluator) supplies() ([]Supply, Shopping) {
	shop := Shopping{Items: map[int64]int64{}}
	chosen, kinds, ok := e.plan()
	if !ok {
		e.unavailable("supplies", "consumables")
		return nil, shop
	}
	rows := append([]ConsRow(nil), chosen...)
	if len(ofKinds(rows, "food")) == 0 {
		rows = append(rows, wantedFood(chosen, kinds)...)
	}
	seen := map[int64]bool{}
	var out []Supply
	var covered float64
	var cost int64
	var missingNames []string
	for _, r := range rows {
		if seen[r.ID] || r.ID <= 0 {
			continue
		}
		seen[r.ID] = true
		n := need(r, e.in.Evening, e.in.Durations)
		s := Supply{ID: r.ID, Name: r.Name, Quality: r.Quality, Kind: r.Kind, Need: n, Owned: r.Owned, Price: r.Price}
		s.Missing = n - r.Owned
		if s.Missing < 0 {
			s.Missing = 0
		}
		covered += float64(n-s.Missing) / float64(n)
		if s.Missing > 0 {
			missingNames = append(missingNames, fmt.Sprintf("%d× %s", s.Missing, r.Name))
			if r.Price != nil {
				s.Cost = ptr(s.Missing * *r.Price)
				cost += *s.Cost
				shop.Items[r.ID] = s.Missing
				shop.Cost += *s.Cost
			} else {
				shop.Unpriced++
			}
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		e.skip("supplies", i18n.T("No consumable adds anything."))
		return nil, shop
	}
	score := covered / float64(len(out))
	c := Check{Key: "supplies", Status: statusOf(score, len(missingNames) == 0), Score: score,
		Detail: i18n.T("The bags and the bank hold everything the set needs.")}
	if len(missingNames) > 0 {
		c.Detail = i18n.T("Missing for the evening: {items}", "items", names(missingNames, 4))
		c.Cost, c.Unpriced = ptr(cost), shop.Unpriced
	}
	e.add(c)
	return out, shop
}

// ---------- durability, bags, talents, trainer, professions ----------

func (e *evaluator) durability() {
	type worn struct {
		slot int64
		frac float64
	}
	var items []worn
	for slot, it := range equippedBySlot(e.in.Char) {
		d := it.Tab("durability").List()
		if len(d) != 2 {
			continue
		}
		cur, ok1 := sv.Num(d[0])
		max, ok2 := sv.Num(d[1])
		if !ok1 || !ok2 || max <= 0 {
			continue
		}
		items = append(items, worn{slot, cur / max})
	}
	if len(items) == 0 {
		e.skip("durability", i18n.T("The snapshot has no durability."))
		return
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].frac < items[j].frac || items[i].frac == items[j].frac && items[i].slot < items[j].slot
	})
	var sum float64
	broken, low := 0, 0
	for _, w := range items {
		sum += w.frac
		if w.frac <= 0 {
			broken++
		}
		if w.frac < 0.5 {
			low++
		}
	}
	avg := sum / float64(len(items))
	lowest := items[0]
	detail := i18n.T("Lowest {pct}% ({slot}), average {avg}%.", "pct", round(lowest.frac*100), "slot", upgrades.SlotLabel(lowest.slot), "avg", round(avg*100))
	status := OK
	switch {
	case broken > 0 || lowest.frac < 0.2:
		status = Bad
	case lowest.frac < 0.5:
		status = Warn
	}
	if broken > 0 {
		detail = i18n.T("Broken items: {n}. ", "n", broken) + detail
	}
	e.add(Check{Key: "durability", Status: status, Score: avg, Detail: detail})
}

func (e *evaluator) bags() {
	var free, size float64
	n := 0
	for _, b := range e.in.Char.Tab("bags").Tables() {
		f, ok1 := b.Num("free")
		s, ok2 := b.Num("size")
		if !ok1 || !ok2 {
			continue
		}
		free, size = free+f, size+s
		n++
	}
	if n == 0 {
		e.skip("bags", i18n.T("The snapshot has no bag slots."))
		return
	}
	score := math.Min(1, free/FreeSlotsWanted)
	status := OK
	switch {
	case free < FreeSlotsWanted/2:
		status = Bad
	case free < FreeSlotsWanted:
		status = Warn
	}
	e.add(Check{Key: "bags", Status: status, Score: score,
		Detail: i18n.T("{free} of {size} bag slots are free ({want} wanted for loot).", "free", int(free), "size", int(size), "want", FreeSlotsWanted)})
}

func (e *evaluator) talents() {
	tal := e.in.Char.Tab("talents")
	trees := tal.Tab("class").Tables()
	if len(trees) == 0 {
		e.skip("talents", i18n.T("The snapshot has no talent tree."))
		return
	}
	unspent := 0
	for _, t := range trees {
		if v, ok := t.Num("unspent"); ok {
			unspent += int(v)
		}
	}
	legacy := 0
	for _, t := range tal.Tab("legacy").Tables() {
		if v, ok := t.Num("unspent"); ok {
			legacy += int(v)
		}
	}
	c := Check{Key: "talents", Status: OK, Score: 1, Detail: i18n.T("All talent points are spent.")}
	if unspent > 0 {
		c.Status, c.Score, c.Detail = Bad, 0, i18n.T("Unspent talent points: {n}.", "n", unspent)
	}
	if legacy > 0 { // information only: legacy points are not part of the class build
		c.Detail += " " + i18n.T("Unspent legacy points: {n}.", "n", legacy)
	}
	e.add(c)
}

func (e *evaluator) trainer() {
	tr := e.in.Trainer
	if tr == nil {
		e.unavailable("trainer", "trainer")
		return
	}
	if tr.Spellbook != "export" {
		e.skip("trainer", i18n.T("The snapshot has no spellbook."))
		return
	}
	n := len(tr.Ranks)
	c := Check{Key: "trainer", Status: OK, Score: 1, Detail: i18n.T("Every spell rank of the level is learned.")}
	if n > 0 {
		list := make([]string, len(tr.Ranks))
		for i, r := range tr.Ranks {
			list[i] = i18n.T("{name} rank {rank}", "name", r.Name, "rank", r.Rank)
		}
		c.Score = 1 - math.Min(float64(n), 8)/8 // eight missing ranks or more score nothing
		c.Status = Warn
		if n > 3 {
			c.Status = Bad
		}
		c.Detail = i18n.T("Spell ranks to learn at the trainer ({n}): {list}", "n", n, "list", names(list, 3))
	}
	e.add(c)
}

// primaryProfessions are the skill lines of the crafting and gathering professions that take one of the two
// profession slots (not first aid, cooking and fishing).
var primaryProfessions = map[int64]bool{164: true, 165: true, 171: true, 182: true, 186: true, 197: true, 202: true, 333: true, 393: true}

func (e *evaluator) professions() {
	list := e.in.Char.Tab("skills").Tab("professions").Tables()
	if e.in.Char.Tab("skills").Tab("professions") == nil {
		e.skip("professions", i18n.T("The snapshot has no professions."))
		return
	}
	var primary, all []string
	for _, p := range list {
		line, _ := p.Num("skillLine")
		rank, _ := p.Num("rank")
		max, _ := p.Num("max")
		text := fmt.Sprintf("%s %d/%d", p.Str("name"), int(rank), int(max))
		all = append(all, text)
		if primaryProfessions[int64(line)] {
			primary = append(primary, text)
		}
	}
	score := math.Min(2, float64(len(primary))) / 2
	c := Check{Key: "professions", Status: OK, Score: score}
	if len(primary) >= 2 {
		c.Detail = names(all, 5)
	} else {
		c.Status = Warn
		c.Detail = i18n.T("Profession slots in use: {n} of 2.", "n", len(primary))
		if len(all) > 0 {
			c.Detail += " " + names(all, 5)
		}
	}
	e.add(c)
}
