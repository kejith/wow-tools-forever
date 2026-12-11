// Package goldperhour is the Go side of GoldPerHour: sessions, always-on daily loot & cashflow,
// auction house sales, dungeon runs, top drops and character/account wealth history stored in
// GoldPerHourDB (account SavedVariables GoldPerHour.lua) for the desktop app.
package goldperhour

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/internal/game"
	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

// Categories are the built-in loot/gathering income categories the addon tells apart.
// Additional category keys found in GoldPerHourDB are also preserved dynamically.
var Categories = []string{
	"herb", "mining", "skinning", "fishing",
	"enchanting", "engineering", "pickpocket",
	"treasure", "dungeon", "raid", "loot",
}

// HerbGathering is the spell ID of Herb Gathering.
const HerbGathering = 2366

// MiningBase is the base spell ID of Mining.
const MiningBase = 2575

// defaults are DEFAULTS in GoldPerHour.lua, in their order.
var defaults = []struct {
	key string
	val any
}{
	{"scale", int64(1)},
	{"tooltipItems", int64(6)},
	{"priceSource", "auto"},
	{"resumeAfterReload", true},
	{"autoStart", false},
	{"deductAhCut", true},
	{"vendorFloor", true},
	{"ahMinValue", int64(0)},
	{"wealthInterval", int64(300)},
	{"minDropQuality", int64(3)},
	{"minDropValue", int64(50000)},
	{"dropAlertSound", true},
	{"dropAlertToast", true},
	{"afkAutoPause", true},
	{"idlePauseMinutes", int64(0)},
	{"announceReset", false},
	{"trackAlways", true},
	{"showHudGold", true},
	{"showHudXp", true},
	{"showHudHonor", true},
	{"showHudRep", true},
	{"hudMetric", "gold"},
	{"hudLocked", false},
	{"hudAutoHideBar", false},
	{"hudCompact", false},
	{"hudDarkTheme", false},
	{"minimapButton", false},
	{"language", "auto"},
}

var (
	link           = regexp.MustCompile(`\|Hitem:([0-9]+)[^|]*\|h\[(.*?)\]\|h`)
	color          = regexp.MustCompile(`\|c[fF]{2}([0-9a-fA-F]{6})`)
	qualityByColor = map[string]int64{"9d9d9d": 0, "ffffff": 1, "1eff00": 2, "0070dd": 3, "a335ee": 4, "ff8000": 5}
)

func values(x any) []any {
	if t, ok := x.(*sv.Table); ok {
		return t.List()
	}
	return nil
}

func keysTrue(x any) []any {
	t, ok := x.(*sv.Table)
	if !ok {
		return nil
	}
	var out []any
	if t.IsList() {
		for i, v := range t.List() {
			if sv.Truthy(v) {
				out = append(out, int64(i+1))
			}
		}
		return out
	}
	for i, k := range t.Keys() {
		if sv.Truthy(t.Values()[i]) {
			out = append(out, k)
		}
	}
	return out
}

func num(v any) float64 {
	if b, ok := v.(bool); ok {
		if b {
			return 1
		}
		return 0
	}
	f, _ := sv.Num(v)
	return f
}

func round(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return pyfmt.RoundInt(x)
	}
	return int64(num(v))
}

func or(a, b any) any {
	if sv.Truthy(a) {
		return a
	}
	return b
}

func get(t *sv.Table, k string, def any) any {
	if t.Has(k) {
		return t.Get(k)
	}
	return def
}

func tab(v any) *sv.Table {
	if t, ok := v.(*sv.Table); ok {
		return t
	}
	return sv.NewTable()
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// PerHour is copper per hour, nil under a minute.
func PerHour(copper, elapsed float64) any {
	if elapsed != 0 && elapsed >= 60 {
		return copper / elapsed * 3600
	}
	return nil
}

// ItemEntry is an item of a session, its ID, name and quality from the link if the entry lacks them (a 0.2 file).
func ItemEntry(e *sv.Table) *pyjson.Obj {
	l, _ := or(e.Get("link"), "").(string)
	m := link.FindStringSubmatch(l)
	c := color.FindStringSubmatch(l)
	q := e.Get("quality")
	if q == nil && c != nil {
		if v, ok := qualityByColor[strings.ToLower(c[1])]; ok {
			q = v
		}
	}
	var id, name any = e.Get("id"), e.Get("name")
	if !sv.Truthy(id) {
		id = nil
		if m != nil {
			id, _ = pyfmt.ParseInt(m[1])
		}
	}
	if !sv.Truthy(name) {
		name = "?"
		if m != nil {
			name = m[2]
		}
	}
	vv := e.Get("vendorValue")
	if vv == nil {
		vv = e.Get("vendor")
	}
	return pyjson.New(
		"id", id, "name", name, "quality", q,
		"count", or(e.Get("count"), int64(0)),
		"value", round(or(e.Get("value"), int64(0))),
		"vendorValue", round(or(vv, int64(0))),
		"source", e.Get("source"),
	)
}

func zoneList(zones any) []any {
	t, ok := zones.(*sv.Table)
	if !ok || t.IsList() {
		return []any{}
	}
	out := make([]any, 0, t.Len())
	for i, z := range t.Keys() {
		out = append(out, pyjson.New("zone", z, "value", round(t.Values()[i])))
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].(*pyjson.Obj).Get("value").(int64) > out[j].(*pyjson.Obj).Get("value").(int64)
	})
	return out
}

// allCategories returns Categories plus any extra string category keys present in the given tables.
func allCategories(tables ...*sv.Table) []string {
	out := append([]string{}, Categories...)
	seen := make(map[string]bool, len(out))
	for _, c := range out {
		seen[c] = true
	}
	var extra []string
	for _, t := range tables {
		if t == nil || t.IsList() {
			continue
		}
		for _, k := range t.Keys() {
			if s, ok := k.(string); ok && s != "" && !seen[s] {
				seen[s] = true
				extra = append(extra, s)
			}
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

// samples normalizes the gold curve into {t, total, cats: {cat: copper, ...}}.
// Supports both the dynamic v0.6 format ({t = sec, c = {cat = copper}}) and the legacy
// array format ({t, herb, loot [, gather [, dungeon]]}).
func samples(raw any) []any {
	out := []any{}
	for _, s := range values(raw) {
		st, ok := s.(*sv.Table)
		if !ok {
			continue
		}
		if !st.IsList() && st.Has("t") {
			cTab := tab(st.Get("c"))
			cats := pyjson.New()
			var total int64
			if !cTab.IsList() {
				keys := make([]string, 0, cTab.Len())
				vals := make(map[string]int64, cTab.Len())
				for i, k := range cTab.Keys() {
					ks := fmt.Sprint(k)
					v := round(cTab.Values()[i])
					if v > 0 {
						keys = append(keys, ks)
						vals[ks] = v
						total += v
					}
				}
				sort.Strings(keys)
				for _, k := range keys {
					cats.Set(k, vals[k])
				}
			}
			if total == 0 && st.Has("g") {
				total = round(st.Get("g"))
			}
			pt := pyjson.New(
				"t", st.Get("t"),
				"total", total,
				"cats", cats,
				"xp", round(or(st.Get("xp"), int64(0))),
				"honor", round(or(st.Get("h"), int64(0))),
				"rep", round(or(st.Get("r"), int64(0))),
			)
			if st.Has("ts") {
				pt.Set("ts", round(st.Get("ts")))
			}
			out = append(out, pt)
			continue
		}
		v := values(st)
		if len(v) >= 3 {
			cats := pyjson.New()
			var total int64
			legacy := []struct {
				idx int
				key string
			}{
				{1, "herb"},
				{2, "loot"},
				{3, "gather"},
				{4, "dungeon"},
			}
			for _, l := range legacy {
				if l.idx < len(v) {
					val := round(v[l.idx])
					if val > 0 {
						cats.Set(l.key, val)
						total += val
					}
				}
			}
			out = append(out, pyjson.New("t", v[0], "total", total, "cats", cats))
		}
	}
	return out
}

func sortedKeys(keys []any) []any {
	out := append([]any{}, keys...)
	sort.SliceStable(out, func(i, j int) bool {
		a, aText := out[i].(string)
		b, bText := out[j].(string)
		if aText && bText {
			return a < b
		}
		if !aText && !bText {
			return num(out[i]) < num(out[j])
		}
		return false
	})
	return out
}

func sessionSummary(gold, coin, items *sv.Table, elapsed any, meta *sv.Table) *pyjson.Obj {
	catKeys := allCategories(gold, coin, items)
	var parts []any
	for _, c := range catKeys {
		parts = append(parts, get(gold, c, int64(0)))
	}
	total := pyfmt.SumAny(parts...)
	cats := pyjson.New()
	var vendorTotal int64
	for _, c := range catKeys {
		var lst []any
		for _, e := range values(items.Get(c)) {
			it := ItemEntry(tab(e))
			vendorTotal += it.Get("vendorValue").(int64)
			lst = append(lst, it)
		}
		sort.SliceStable(lst, func(i, j int) bool {
			a, b := lst[i].(*pyjson.Obj), lst[j].(*pyjson.Obj)
			va, vb := a.Get("value").(int64), b.Get("value").(int64)
			if va != vb {
				return va > vb
			}
			return num(or(a.Get("id"), int64(0))) < num(or(b.Get("id"), int64(0)))
		})
		counts := make([]any, len(lst))
		for i, e := range lst {
			counts[i] = e.(*pyjson.Obj).Get("count")
		}
		if lst == nil {
			lst = []any{}
		}
		g := get(gold, c, int64(0))
		cn := round(get(coin, c, int64(0)))
		vendorTotal += cn
		cats.Set(c, pyjson.New("gold", round(g), "coin", cn,
			"perHour", PerHour(num(g), num(elapsed)), "items", lst, "itemCount", pyfmt.SumAny(counts...)))
	}
	chars := sortedKeys(keysTrue(meta.Get("chars")))
	if chars == nil {
		chars = []any{}
	}
	elapsedF := num(elapsed)
	totalInt := round(total)
	expenses := round(or(meta.Get("expenses"), int64(0)))
	netTotal := totalInt - expenses
	xp := round(or(meta.Get("xp"), int64(0)))
	honor := round(or(meta.Get("honor"), int64(0)))
	hk := round(or(meta.Get("hk"), int64(0)))
	rep := round(or(meta.Get("rep"), int64(0)))
	return pyjson.New(
		"id", meta.Get("id"), "name", str(meta.Get("name")), "category", str(meta.Get("category")),
		"elapsed", round(elapsed), "total", totalInt, "expenses", expenses, "net", netTotal, "vendorTotal", vendorTotal,
		"perHour", PerHour(num(total), elapsedF),
		"netPerHour", PerHour(float64(netTotal), elapsedF),
		"categories", cats, "started", meta.Get("started"), "ended", or(meta.Get("ended"), meta.Get("lastActive")),
		"zones", zoneList(meta.Get("zones")), "chars", chars, "samples", samples(meta.Get("samples")),
		"xp", xp, "xpPerHour", PerHour(float64(xp), elapsedF),
		"xpSources", intMapFromTable(meta.Get("xpSources")),
		"levels", round(or(meta.Get("levels"), int64(0))),
		"honor", honor, "honorPerHour", PerHour(float64(honor), elapsedF),
		"honorSources", intMapFromTable(meta.Get("honorSources")),
		"hk", hk,
		"rep", rep, "repPerHour", PerHour(float64(rep), elapsedF),
		"repFactions", parseRepFactions(meta.Get("repFactions"), elapsedF),
	)
}

func parseSpellSet(raw any) ([]int64, error) {
	var spells []int64
	for _, k := range keysTrue(raw) {
		switch x := k.(type) {
		case int64:
			spells = append(spells, x)
		case string:
			n, ok := pyfmt.ParseInt(x)
			if !ok {
				return nil, fmt.Errorf("invalid literal for int() with base 10: '%s'", x)
			}
			spells = append(spells, n)
		default:
			spells = append(spells, int64(num(x)))
		}
	}
	sort.Slice(spells, func(i, j int) bool { return spells[i] < spells[j] })
	if spells == nil {
		spells = []int64{}
	}
	return spells, nil
}

func settingsOf(db *sv.Table) (*pyjson.Obj, error) {
	s := pyjson.New()
	known := map[string]bool{}
	for _, d := range defaults {
		s.Set(d.key, d.val)
		known[d.key] = true
	}
	settings := tab(or(db.Get("settings"), nil))
	for i, k := range settings.Keys() {
		if key, ok := k.(string); ok && known[key] {
			s.Set(key, settings.Values()[i])
		}
	}
	s.Set("shown", !sv.Truthy(db.Get("hidden")))
	herbSpells, err := parseSpellSet(db.Get("herbSpells"))
	if err != nil {
		return nil, err
	}
	miningSpells, err := parseSpellSet(db.Get("miningSpells"))
	if err != nil {
		return nil, err
	}
	s.Set("herbSpells", herbSpells)
	s.Set("miningSpells", miningSpells)
	return s, nil
}

// ---------- Wealth ----------

func FromDB(db *sv.Table) (*pyjson.Obj, error) {
	meta := tab(db.Get("session"))
	current := sessionSummary(tab(db.Get("gold")), tab(db.Get("coin")), tab(db.Get("items")),
		or(db.Get("elapsed"), int64(0)), meta)
	current.Set("runningAtSave", sv.Truthy(db.Get("resume")))
	history := []any{}
	keys := []float64{}
	for _, v := range values(db.Get("history")) {
		h := tab(v)
		s := sessionSummary(tab(h.Get("gold")), tab(h.Get("coin")), tab(h.Get("items")),
			or(h.Get("elapsed"), int64(0)), h)
		s.Set("archived", h.Get("archived"))
		history = append(history, s)
		keys = append(keys, -num(or(or(s.Get("started"), s.Get("archived")), int64(0))))
	}
	order := make([]int, len(history))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return keys[order[i]] < keys[order[j]] })
	sorted := make([]any, len(history))
	for i, k := range order {
		sorted[i] = history[k]
	}
	history = sorted

	var totalTime, totalGold int64
	var best any
	bestRate, rated := 0.0, false
	for _, v := range history {
		s := v.(*pyjson.Obj)
		totalTime += s.Get("elapsed").(int64)
		totalGold += s.Get("total").(int64)
		if r, ok := s.Get("perHour").(float64); ok && (!rated || r > bestRate) {
			best, bestRate, rated = s.Get("started"), r, true
		}
	}
	settings, err := settingsOf(db)
	if err != nil {
		return nil, err
	}

	refTs := round(or(db.Get("updated"), int64(0)))
	wealth := wealthSummary(db, refTs)
	daily, periods := dailySummary(db, refTs)
	ah, ledger := ledgerAndAH(db, periods)
	runs, runStats := runsSummary(db)
	drops := dropsSummary(db)
	global := globalSummary(db)

	return pyjson.New(
		"found", true, "version", db.Get("version"), "updated", db.Get("updated"),
		"current", current, "global", global, "history", history, "settings", settings,
		"lastRequest", db.Get("lastRequest"), "legacy", !db.Has("settings"),
		"summary", pyjson.New("sessions", len(history), "elapsed", totalTime, "total", totalGold,
			"perHour", PerHour(float64(totalGold), float64(totalTime)), "best", best),
		"herbGathering", HerbGathering,
		"miningBase", MiningBase,
		"wealth", wealth,
		"daily", daily,
		"periods", periods,
		"auctionHouse", ah,
		"ledger", ledger,
		"runs", runs,
		"runStats", runStats,
		"drops", drops,
	), nil
}

// FindFile returns the most recently written GoldPerHour.lua of the accounts, "" without one.
func FindFile(wow string) string {
	best, bestTime := "", 0.0
	for _, p := range game.AccountFiles(wow, "GoldPerHour.lua") {
		t, _ := game.Mtime(p)
		if best == "" || t > bestTime {
			best, bestTime = p, t
		}
	}
	return best
}

// Compute returns the sessions & analytics of the newest GoldPerHour.lua, or {found: false} without one.
func Compute(wow string) (*pyjson.Obj, error) {
	path := FindFile(wow)
	if path == "" {
		settings, _ := settingsOf(sv.NewTable())
		return pyjson.New("found", false, "settings", settings, "herbGathering", HerbGathering, "miningBase", MiningBase), nil
	}
	db, err := sv.LoadTable(path, "GoldPerHourDB")
	if err != nil {
		return nil, err
	}
	out, err := FromDB(db)
	if err != nil {
		return nil, err
	}
	modified, _ := game.Mtime(path)
	out.Set("file", path)
	out.Set("modified", modified)
	return out, nil
}
