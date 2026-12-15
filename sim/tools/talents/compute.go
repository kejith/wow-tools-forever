package talents

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/db2"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/run"
	simtalents "github.com/kejith/wow-tools-forever/sim/talents"
	"github.com/kejith/wow-tools-forever/sim/tools/enginebundle"
	"github.com/kejith/wow-tools-forever/sim/tools/rotations"
)

// Options are what Compute takes: the character, the fight (as the damage page takes it), the metric
// (default: the spec's own) and how long the search may take.
type Options struct {
	Wow, Char      string
	FightSeconds   float64
	TargetDelta    int
	KillsPerMinute float64
	Fight          rotations.FightOpts
	Metric         string
	Budget         time.Duration // default 8 s
	MaxMoves       int           // default 5
}

// snapshotTalents is what the snapshot knows of the class talent tree.
type snapshotTalents struct {
	TreeID   int
	Groups   []int
	Names    []string // localized names of the spec trees
	Spent    int
	Unspent  int
	Ranks    map[int]int    // talent spell -> points
	NameOf   map[int]string // talent spell -> localized name
	MaxOf    map[int]int
	SpecOfSp map[int]string
}

func readTalents(c *sv.Table) (*snapshotTalents, error) {
	trees := c.Tab("talents").Tab("class").Tables()
	if len(trees) != 1 {
		return nil, errors.New(i18n.T("The snapshot has no talent tree; /reload in the game with the current WoW Tools Forever addon."))
	}
	tr := trees[0]
	out := &snapshotTalents{Ranks: map[int]int{}, NameOf: map[int]string{}, MaxOf: map[int]int{}}
	f, _ := tr.Num("treeID")
	out.TreeID = int(f)
	f, _ = tr.Num("spent")
	out.Spent = int(f)
	f, _ = tr.Num("unspent")
	out.Unspent = int(f)
	for _, g := range tr.Tab("groups").Tables() {
		id, _ := g.Num("id")
		out.Groups = append(out.Groups, int(id))
		out.Names = append(out.Names, g.Str("name"))
	}
	if len(out.Groups) == 0 {
		return nil, errors.New(i18n.T("The snapshot has no talent tree; /reload in the game with the current WoW Tools Forever addon."))
	}
	for _, t := range tr.Tab("talents").Tables() {
		id, ok := t.Num("spellID")
		if !ok || id <= 0 {
			continue
		}
		rank, _ := t.Num("rank")
		max, _ := t.Num("maxRank")
		out.Ranks[int(id)] = int(rank)
		out.NameOf[int(id)] = t.Str("name")
		out.MaxOf[int(id)] = int(max)
	}
	return out, nil
}

// Row is one talent of the answer.
type Row struct {
	SpellID int    `json:"spellId"`
	Name    string `json:"name"`
	Spec    int    `json:"spec"` // index of the spec tree, -1 for none
	Tier    int    `json:"row"`
	Rank    int    `json:"rank"`
	Max     int    `json:"maxRank"`
	Kind    Kind   `json:"kind"`
	Reason  string `json:"reason,omitempty"`
	// Remove is what the last point is worth (metric lost without it) and Add what one more would give; unit
	// of the metric, and in percent of the baseline. Absent when the talent has no such point or the engine
	// cannot value it.
	Remove          *float64 `json:"remove,omitempty"`
	RemovePct       *float64 `json:"removePct,omitempty"`
	Add             *float64 `json:"add,omitempty"`
	AddPct          *float64 `json:"addPct,omitempty"`
	CanRemove       bool     `json:"canRemove"`
	CanAdd          bool     `json:"canAdd"`
	LockedBy        string   `json:"lockedBy,omitempty"` // name of the talent that stands in the way of a move
	Unverified      bool     `json:"unverified,omitempty"`
	Utility         bool     `json:"utility,omitempty"` // worth zero because it does nothing for the metric (range, threat, regeneration ...)
	Choice          bool     `json:"choice,omitempty"`
	node            int
	hasRemoveEngine bool
}

// StepOut is one move of a plan.
type StepOut struct {
	From     *int    `json:"from,omitempty"` // spell id; absent for points not spent yet
	To       int     `json:"to"`
	FromName string  `json:"fromName,omitempty"`
	ToName   string  `json:"toName"`
	Points   int     `json:"points"`
	Gain     float64 `json:"gain"`
	GainPct  float64 `json:"gainPct"`
	Value    float64 `json:"value"`
	Utility  bool    `json:"utility,omitempty"` // the points come from a talent that does nothing for the metric
}

// PlanOut is a plan with its total.
type PlanOut struct {
	Steps   []StepOut `json:"steps"`
	Gain    float64   `json:"gain"`
	GainPct float64   `json:"gainPct"`
	Value   float64   `json:"value"`
	Points  int       `json:"points"` // points that change place
}

// Unit names the unit of a metric.
func unitOf(metric string) string {
	switch metric {
	case "hps":
		return "hps"
	case "ttoom":
		return "seconds"
	case "ehp":
		return "ehp"
	case "tps":
		return "tps"
	}
	return "dps"
}

// Result is what Compute answers.
type Result struct {
	Metric    string
	Unit      string
	Baseline  float64
	Spec      string
	SpecName  string
	Trees     []string
	Spent     []int
	Unspent   int
	Rows      []Row
	Best      *PlanOut
	Alts      []PlanOut
	Unmodeled []string // names of the talents with points the engine cannot value
	Unmapped  []string // talents of the snapshot the tree does not know (should be empty)
	Evals     int
	Truncated bool
	ElapsedMs int64
	Version   string
}

// outsideMetric says that the talent is worth nothing to the metric because it does something else
// (range, threat, regeneration, a spell the rotation never casts): moving its points costs the metric
// nothing, but may cost the character something the engine cannot weigh.
func outsideMetric(p Point) bool {
	return p.Kind == KindNone || (p.Kind == KindExact && (p.Reason == "regen" || p.Reason == "idle"))
}

// Compute is the bridge command talents: for a character, the value of every talent point on its gear and
// the best moves of points.
func Compute(opts Options) (*pyjson.Obj, error) {
	start := time.Now()
	if opts.Budget <= 0 {
		opts.Budget = 8 * time.Second
	}
	if opts.FightSeconds <= 0 {
		opts.FightSeconds = 60
	}
	setup, err := rotations.Character(opts.Wow, opts.Char, opts.FightSeconds, opts.TargetDelta, opts.KillsPerMinute, nil)
	if err != nil {
		return nil, err
	}
	opts.Fight.Apply(&setup.Fight)
	c := setup.C
	ch := c.Tab("character")
	classFile := ch.Str("classFile")
	spec := enginebundle.SpecOf(c)
	if spec == "" {
		return nil, errors.New(i18n.T("This character has not spent a talent point."))
	}
	metric := opts.Metric
	if metric == "" {
		metric = enginebundle.DefaultMetric(classFile, spec)
	}
	if !enginebundle.HasMetric(classFile, metric) {
		return nil, fmt.Errorf("%s", i18n.T("The combat engine does not model {metric} for this class.", "metric", metric))
	}
	snap, err := readTalents(c)
	if err != nil {
		return nil, err
	}
	eng, err := setup.Start(metric, 0, nil)
	if err != nil {
		return nil, err
	}
	in := eng.Input
	in.Character.SpecOverride = spec
	Ensure(in.CacheDir, in.Build)
	tree, err := LoadTree(in.CacheDir, in.Build, snap.TreeID, snap.Groups)
	if err != nil {
		return nil, err
	}
	cat, err := catalog.Build(in.CacheDir, in.Build, in.Locale, classFile)
	if err != nil {
		return nil, err
	}

	// The snapshot's points as a configuration. A talent the tree does not know stays as it is.
	base := make(Config, len(tree.Nodes))
	var unmapped []string
	fixed := map[int]int{}
	for id, rank := range snap.Ranks {
		if rank <= 0 {
			continue
		}
		if i, ok := tree.BySpell[id]; ok {
			base[i] = rank
		} else {
			fixed[id] = rank
			unmapped = append(unmapped, snap.NameOf[id])
		}
	}
	sort.Strings(unmapped)
	specIdx := -1
	for i, n := range enginebundle.Trees[classFile] {
		if n == spec {
			specIdx = i
		}
	}
	if specIdx < 0 || specIdx >= len(tree.SpecGroups) {
		return nil, fmt.Errorf("%s", i18n.T("The talent tree of this class has no spec {spec}.", "spec", spec))
	}
	if ok, why := tree.Legal(base); !ok {
		// The snapshot's own points break the rules the tables give: the tables are not the client's.
		return nil, fmt.Errorf("%s", i18n.T("The talent tables do not fit this snapshot ({talent}); update the game data.",
			"talent", tree.Nodes[why].SpellID))
	}

	ev := &evaluator{in: in, cat: cat, tree: tree, fixed: fixed, spec: spec,
		baseRanks: ranksOf(tree, base, fixed), classFile: classFile, metric: metric,
		sheet: simtalents.Sheet{
			Strength: in.Character.Stats.Strength, Agility: in.Character.Stats.Agility,
			Intellect: in.Character.Stats.Intellect, Spirit: in.Character.Stats.Spirit,
			Tank: metric == "ehp" || metric == "tps",
		}}
	s := &Searcher{Tree: tree, Eval: ev.eval, Spec: specIdx, Free: snap.Unspent, Workers: 0,
		MaxMoves: opts.MaxMoves, Deadline: start.Add(opts.Budget)}
	baseEval, points, err := s.Points(base)
	if err != nil {
		return nil, err
	}
	if baseEval.Value <= 0 {
		return nil, errors.New(i18n.T("The combat engine finds nothing to rate for this character."))
	}
	plan, alts, err := s.Search(base)
	if err != nil {
		return nil, err
	}

	res := &Result{Metric: metric, Unit: unitOf(metric), Baseline: baseEval.Value, Spec: spec, SpecName: "",
		Trees: snap.Names, Unspent: snap.Unspent, Unmapped: unmapped, Version: run.Version}
	_, res.Spent = tree.Spent(base)
	if specIdx < len(snap.Names) {
		res.SpecName = snap.Names[specIdx]
	}
	spellNames := localNames(in.CacheDir, in.Build, in.Locale)
	name := func(id int) string {
		if n := snap.NameOf[id]; n != "" {
			return n
		}
		if n := spellNames[id]; n != "" {
			return n
		}
		return cat.Name(id)
	}
	pct := func(v float64) *float64 { x := round(v/baseEval.Value*100, 2); return &x }
	val := func(v float64) *float64 { x := round(v, 2); return &x }
	byNode := map[int]Point{}
	for _, p := range points {
		byNode[p.Node] = p
	}
	for i, n := range tree.Nodes {
		if n.Choice {
			continue
		}
		p := byNode[i]
		r := Row{SpellID: n.SpellID, Name: name(n.SpellID), Spec: n.Spec, Tier: n.Row, Rank: base[i], Max: n.Max,
			Kind: p.Kind, Reason: p.Reason, CanRemove: p.CanRemove && removable(p.Kind) && base[i] > 0,
			CanAdd:     p.CanAdd && addable(p.Kind) && (snap.Unspent > 0 || base[i] < n.Max),
			Unverified: p.Unverified, node: i}
		r.Utility = outsideMetric(p)
		if p.Why >= 0 && (!p.CanRemove || !p.CanAdd) {
			r.LockedBy = name(tree.Nodes[p.Why].SpellID)
		}
		known := p.Kind == KindExact || p.Kind == KindPartial || p.Kind == KindNone
		if known && p.HasRemove {
			r.Remove, r.RemovePct = val(baseEval.Value-p.Remove), pct(baseEval.Value-p.Remove)
		}
		if known && p.HasAdd {
			r.Add, r.AddPct = val(p.Add-baseEval.Value), pct(p.Add-baseEval.Value)
		}
		if base[i] > 0 && !known {
			res.Unmodeled = append(res.Unmodeled, r.Name)
		}
		res.Rows = append(res.Rows, r)
	}
	toOut := func(pl Plan) *PlanOut {
		out := &PlanOut{Value: round(pl.Value, 2)}
		prev := baseEval.Value
		for _, st := range pl.Steps {
			so := StepOut{To: tree.Nodes[st.To].SpellID, ToName: name(tree.Nodes[st.To].SpellID), Points: st.N,
				Gain: round(st.Value-prev, 2), GainPct: round((st.Value-prev)/baseEval.Value*100, 2), Value: round(st.Value, 2)}
			if st.From >= 0 {
				id := tree.Nodes[st.From].SpellID
				so.From, so.FromName = &id, name(id)
				so.Utility = outsideMetric(byNode[st.From])
			}
			prev = st.Value
			out.Steps = append(out.Steps, so)
		}
		out.Gain = round(pl.Value-baseEval.Value, 2)
		out.GainPct = round((pl.Value-baseEval.Value)/baseEval.Value*100, 2)
		for i := range pl.Final {
			if d := base[i] - pl.Final[i]; d > 0 {
				out.Points += d
			}
		}
		return out
	}
	if len(plan.Steps) > 0 {
		res.Best = toOut(plan)
	}
	for _, a := range alts {
		res.Alts = append(res.Alts, *toOut(a))
	}
	res.Evals, res.Truncated = s.Evals, s.Truncated
	res.ElapsedMs = time.Since(start).Milliseconds()
	return res.Obj(ch.Str("name")), nil
}

// Obj is the bridge answer.
func (r *Result) Obj(char string) *pyjson.Obj {
	rows := make([]any, len(r.Rows))
	for i := range r.Rows {
		rows[i] = r.Rows[i]
	}
	alts := make([]any, len(r.Alts))
	for i := range r.Alts {
		alts[i] = r.Alts[i]
	}
	trees := make([]any, len(r.Trees))
	for i, t := range r.Trees {
		trees[i] = pyjson.New("name", t, "spent", r.Spent[i])
	}
	out := pyjson.New("character", char, "metric", r.Metric, "unit", r.Unit, "baseline", round(r.Baseline, 2),
		"spec", r.Spec, "specName", r.SpecName, "trees", trees, "unspent", r.Unspent,
		"talents", rows, "alternatives", alts, "unmodeled", strs(r.Unmodeled), "unmapped", strs(r.Unmapped),
		"evaluations", r.Evals, "truncated", r.Truncated, "elapsedMs", r.ElapsedMs, "engine", r.Version)
	if r.Best != nil {
		out.Set("best", *r.Best)
	} else {
		out.Set("best", nil)
	}
	return out
}

func strs(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

func round(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

// ranksOf is a configuration as talent spell -> points, with the talents of the snapshot the tree does
// not know.
func ranksOf(t *Tree, c Config, fixed map[int]int) map[int]int {
	m := make(map[int]int, len(c)+len(fixed))
	for i, r := range c {
		if r > 0 {
			m[t.Nodes[i].SpellID] = r
		}
	}
	for id, r := range fixed {
		m[id] = r
	}
	return m
}

// localNames reads the talent names in the client's language.
func localNames(cache, build, locale string) map[int]string {
	out := map[int]string{}
	for _, loc := range []string{"enUS", locale} { // the client's language wins
		t, err := db2.Load(cache, "SpellName", build, loc)
		if err != nil {
			continue
		}
		cID, cName := t.Col("ID"), t.Col("Name_lang")
		if cID < 0 || cName < 0 {
			continue
		}
		for i := 0; i < t.Len(); i++ {
			r := t.Row(i)
			if n := r.StrAt(cName); n != "" {
				out[r.IntAt(cID)] = n
			}
		}
	}
	return out
}

// evaluator rates a configuration with the combat engine: the talents decode again for the new points, the
// spells the points teach are added to or taken from the spellbook, and what the character sheet includes
// of the talents (hit, crit, attributes) moves with a stat delta.
type evaluator struct {
	in        run.Input
	cat       *catalog.Catalog
	tree      *Tree
	fixed     map[int]int
	spec      string
	baseRanks map[int]int
	classFile string
	metric    string
	sheet     simtalents.Sheet
}

func (e *evaluator) eval(c Config) (Eval, error) {
	ranks := ranksOf(e.tree, c, e.fixed)
	in := e.in
	in.Character.Talents = make(map[string]int, len(ranks))
	for id, r := range ranks {
		in.Character.Talents[strconv.Itoa(id)] = r
	}
	if len(e.in.Character.Spellbook) > 0 { // the talents' own spells follow their points
		book := make([]int, 0, len(e.in.Character.Spellbook))
		for _, id := range e.in.Character.Spellbook {
			if i, ok := e.tree.BySpell[id]; ok && c[i] == 0 {
				continue
			}
			book = append(book, id)
		}
		in.Character.Spellbook = book
	}
	sess, out := run.Prepare(in)
	if out.Error != "" || sess == nil || out.Baseline == nil {
		if out.Error == "" {
			out.Error = "no result"
		}
		return Eval{}, errors.New(out.Error)
	}
	value := out.Baseline.Value
	delta, unsupported, err := simtalents.SheetChange(e.cat, e.baseRanks, ranks, e.sheet)
	if err != nil {
		return Eval{}, err
	}
	if len(delta) > 0 {
		r := sess.Eval([]run.Evaluation{{Key: "sheet", Delta: delta, NoMC: true}}, true)
		if got, ok := r.Results["sheet"]; ok {
			value = got.Value
		}
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return Eval{}, errors.New("no number")
	}
	bad := map[int]bool{}
	for _, id := range unsupported {
		bad[id] = true
	}
	_, infos, err := simtalents.Decode(e.cat, ranks)
	if err != nil {
		return Eval{}, err
	}
	info := map[int]simtalents.Info{}
	for _, in := range infos {
		info[in.SpellID] = in
	}
	cov := map[int]run.CoverageEntry{}
	if out.Coverage != nil {
		for _, t := range out.Coverage.Talents {
			cov[t.SpellID] = t
		}
	}
	ev := Eval{Value: value, Kinds: map[int]Kind{}, Unverified: map[int]bool{}, Reasons: map[int]string{}}
	for i, n := range e.tree.Nodes {
		if c[i] == 0 {
			continue
		}
		entry, ok := cov[n.SpellID]
		kind := KindUnknown
		switch {
		case !ok:
		case bad[n.SpellID]:
			ev.Reasons[i] = "sheet"
		case entry.Status == simtalents.StatusNone && entry.Reason == "nospell":
			// It changes spells the character does not have: nothing to value.
			kind = KindNone
		case entry.Status == simtalents.StatusNone:
			kind = KindNone
		case entry.Status == simtalents.StatusUnmodeled:
		default: // used, sheet, idle
			kind = KindExact
			if info[n.SpellID].Unmodeled != "" {
				kind = KindPartial
			}
		}
		if ok {
			ev.Reasons[i] = entry.Reason
			ev.Unverified[i] = entry.Unverified && (kind == KindExact || kind == KindPartial)
		}
		if bad[n.SpellID] {
			ev.Reasons[i] = "sheet"
		}
		ev.Kinds[i] = kind
	}
	return ev, nil
}
