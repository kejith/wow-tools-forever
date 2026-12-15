package upgrades

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/itemsets"
	"github.com/kejith/wow-tools-forever/sim/tools/enginebundle"
	"github.com/kejith/wow-tools-forever/sim/tools/marketsync"
)

// NewID: item IDs above this exist only in Forever.
const newID = 200000

// pairs are the slots that exist twice.
var pairs = map[int64][2]int64{11: {11, 12}, 12: {11, 12}, 13: {13, 14}, 14: {13, 14}}

// Options are the arguments of upgrades.compute besides the folder and the character.
type Options struct {
	Level          int64
	Preview        int64
	MaxPrice       float64
	Top            int
	Profile        string
	Sort           string // "gain" or "price"
	Engine         string // "off", "on", "auto"
	FightSeconds   float64
	TargetDelta    int
	KillsPerMinute float64
	Targets        int
	RaidPreset     string
	WorldBuffs     bool
	MovementPct    float64
	PetKind        string
	BossProfile    string
	CustomBuffs    []string
	AddCount       int
	AddUptimePct   float64
	HasHealer      bool
	Spec           string
	Metric         string
	Method         string
	Iterations     int
	// Consumables is the best set of consumables for the fight (consumables.fight_buffs), nil without:
	// every number is then rated on top of it.
	Consumables *Consumed
	// FightBuffs, when set, is consumables.fight_buffs: called with the metric asked for and the fight once the
	// engine is asked for and models the class, it gives the set every number is rated on top of (it replaces
	// Consumables). An error falls back to the weight scale with engine "auto", as Python's LookupError does,
	// unless it is a *Fatal.
	FightBuffs FightBuffsFunc
	// SetCatalog optionally supplies a preloaded item set catalog (for tests); when nil, LoadSetCatalog is used.
	SetCatalog *itemsets.Catalog
	// Filter optionally excludes specific item IDs and/or item categories (e.g. "pvp") before ranking and optimization.
	Filter *Filter
	// PvPClassifier optionally supplies a preloaded PvP classifier (for tests); loaded lazily when Filter excludes "pvp".
	PvPClassifier *PvPClassifier
	// AltGear rates only what the character's alts hold (see AltGear in altgear.go): no prices, no AH items, and
	// Compute answers the alt gear listing instead of the upgrade lists.
	AltGear bool
}

// FightBuffsFunc is consumables.fight_buffs for one character: the best set of consumables for a metric ("" =
// the spec's own) over a fight of seconds against enemies targetDelta levels above.
type FightBuffsFunc func(metric string, seconds float64, targetDelta int) (*Consumed, error)

// Fatal wraps an error of FightBuffs that Python raises as something else than a LookupError: upgrades
// returns it whatever the engine option says.
type Fatal struct{ Err error }

func (f *Fatal) Error() string { return f.Err.Error() }
func (f *Fatal) Unwrap() error { return f.Err }

// Consumed is what consumables.fight_buffs returns.
type Consumed struct {
	Delta map[string]float64
	Names []string
	Gain  float64
	Unit  string
	Text  string
}

// LoadPrices is writs.load_prices(writs.find_auctionator(wow)) with Python's errors, merged with community sync when active.
func LoadPrices(wow string) (*sv.Table, error) {
	p, _, err := marketsync.LoadPrices(wow)
	return p, err
}

// isDict tells whether a value read from the price database is a Python dict.
func isDict(v any) (*sv.Table, bool) {
	t, ok := v.(*sv.Table)
	if !ok || t.IsList() {
		return nil, false
	}
	return t, true
}

func intKey(k any) (int64, bool) {
	switch x := k.(type) {
	case int64:
		return x, true
	case float64:
		return int64(x), true
	case string:
		return pyfmt.ParseInt(x)
	}
	return 0, false
}

// cand is one item of the pool of candidates.
type cand struct {
	id            int64
	it            *sv.Table
	price         int64
	slot          int64
	variants      [][]int64
	norm          Stats
	extra         []string
	soon          bool
	source, owner string
	bound         bool // alt gear: cannot be sent to another character
	remove        []int64
	gain, points  float64
}

type eval struct {
	key    string
	adds   []Stats
	addIDs []int64
	rm     []int64
	noMC   bool
}

type pick struct {
	x      *cand
	remove []int64
}

// packageRounds bounds the local search over the package. A round takes the one best move, and a move
// either raises the value or lowers the cost without lowering the value, so the search ends by itself;
// the bound is for the time it may take. Two rounds, the bound until 3.16.0, stopped it early: a healer's
// package came out 5 gold dearer and 0.2 HPS weaker than the one the search reaches when it runs on.
const packageRounds = 12

type state struct {
	cost  int64
	gain  float64
	picks []pick
}

// pareto keeps the (cost, gain, ...) states where more money buys more gain.
func pareto(states []state) []state {
	s := append([]state(nil), states...)
	sort.SliceStable(s, func(i, j int) bool {
		if s[i].cost != s[j].cost {
			return s[i].cost < s[j].cost
		}
		return s[i].gain > s[j].gain
	})
	var out []state
	best := math.Inf(-1)
	for _, st := range s {
		if st.gain > best+1e-9 {
			out = append(out, st)
			best = st.gain
		}
	}
	return out
}

// bestPackage is upgrades.best_package: a multiple-choice knapsack, at most one option per group, the highest
// total gain within the budget.
func bestPackage(groups [][]state, budget int64) state {
	frontier := []state{{}}
	for _, options := range groups {
		var keep []state
		for _, o := range options {
			if o.gain > 0 && o.cost <= budget {
				keep = append(keep, o)
			}
		}
		options = pareto(keep)
		states := append([]state(nil), frontier...)
		for _, f := range frontier {
			for _, o := range options {
				if f.cost+o.cost <= budget {
					picks := append(append([]pick(nil), f.picks...), o.picks...)
					states = append(states, state{f.cost + o.cost, f.gain + o.gain, picks})
				}
			}
		}
		frontier = pareto(states)
		if len(frontier) > 4000 { // thin out: best state per price bucket
			step := budget / 4000
			if step < 1 {
				step = 1
			}
			var order []int64
			bucket := map[int64]state{}
			for _, st := range frontier {
				k := floorDiv(st.cost, step)
				if _, ok := bucket[k]; !ok {
					order = append(order, k)
				}
				bucket[k] = st
			}
			thin := make([]state, len(order))
			for i, k := range order {
				thin[i] = bucket[k]
			}
			frontier = pareto(thin)
		}
	}
	return frontier[len(frontier)-1]
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func groupOf(slot int64) string {
	if p, ok := pairs[slot]; ok {
		return itoa(p[0]) + "," + itoa(p[1])
	}
	if slot == 16 || slot == 17 {
		return "weapon"
	}
	return itoa(slot)
}

func joinSlots(rm []int64) string {
	parts := make([]string, len(rm))
	for i, s := range rm {
		parts[i] = itoa(s)
	}
	return strings.Join(parts, "+")
}

func strOrNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func orZero(t *sv.Table, k string) any {
	if v := t.Get(k); sv.Truthy(v) {
		return v
	}
	return int64(0)
}

func sliceTop[T any](xs []T, top int) []T {
	if top < 0 {
		top += len(xs)
		if top < 0 {
			top = 0
		}
	}
	if top < len(xs) {
		return xs[:top]
	}
	return xs
}

func pctLines() map[string]*regexp.Regexp {
	m := map[string]*regexp.Regexp{}
	for _, pl := range PctLine {
		m[pl.Kind] = pl.Re
	}
	return m
}

func bestSwapVal(values map[string]float64, idx int, x *cand) float64 {
	best := math.Inf(-1)
	for j := range x.variants {
		if v := values[fmt.Sprintf("sw:%d:%d", idx, j)]; v > best {
			best = v
		}
	}
	return best
}

func containsSlot(xs []int64, s int64) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// lessSlots orders slot tuples as Python orders tuples.
func lessSlots(a, b []int64) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// startEngine is the engine part of upgrades.compute: the bundle from the snapshot, with the fight asked for.
// The second result is the set of consumables (Options.FightBuffs) when one was asked for and found.
func startEngine(c *sv.Table, classFile string, totals Stats, scale *Scale, o Options) (*enginebundle.Engine,
	*Consumed, error) {
	if !enginebundle.Supported(classFile) {
		cls := classFile
		if cls == "" {
			cls = "?"
		}
		return nil, nil, errors.New(i18n.T("The combat engine does not model this class yet ({cls}).", "cls", cls))
	}
	st := c.Tab("character").Tab("stats")
	lifeTap := engine.LifeTap{}
	if m := LifeTapText.FindStringSubmatch(st.Tab("lifeTap").Str("text")); m != nil && Number(m[1]) > 0 {
		lifeTap = engine.LifeTap{HealthPerCast: Number(m[1]), ManaPerCast: Number(m[2])}
	}
	// Kills per minute feed buffs from killing blows (Spirit Tap); negative = the engine decides.
	fight := engine.Fight{
		Seconds:        o.FightSeconds,
		TargetDelta:    o.TargetDelta,
		KillsPerMinute: -1,
		Targets:        o.Targets,
		RaidPreset:     o.RaidPreset,
		WorldBuffs:     o.WorldBuffs,
		MovementPct:    o.MovementPct,
		PetKind:        o.PetKind,
		BossProfile:    o.BossProfile,
		CustomBuffs:    strings.Join(o.CustomBuffs, ","),
		AddCount:       o.AddCount,
		AddUptimePct:   o.AddUptimePct,
		HasHealer:      o.HasHealer,
	}
	if o.TargetDelta < 0 || o.TargetDelta > 3 {
		fight.TargetDelta = Profiles[scale.Profile].Target
	}
	if o.KillsPerMinute >= 0 {
		fight.KillsPerMinute = o.KillsPerMinute
	}
	consumed := o.Consumables
	if o.FightBuffs != nil {
		var err error
		if consumed, err = o.FightBuffs(o.Metric, fight.Seconds, fight.TargetDelta); err != nil {
			return nil, nil, err
		}
	}
	var buffs map[string]float64
	if consumed != nil {
		buffs = consumed.Delta
	}
	eng, err := enginebundle.Start(c, totals.Gear(), fight, o.Metric, lifeTap,
		enginebundle.Options{Method: o.Method, Iterations: o.Iterations, Spec: o.Spec, Buffs: buffs})
	return eng, consumed, err
}
