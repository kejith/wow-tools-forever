package talents

import (
	"testing"
	"time"
)

// A small tree: spec 0 has two first-row talents (a0, a1), a second-row one behind five points (a2), a
// third-row one that needs a2 maxed and seven points (a3); spec 1 has a first-row talent and a second-row
// one behind three points; node 6 is a choice node.
const (
	a0 = iota
	a1
	a2
	a3
	b0
	b1
	ch
)

func handTree() *Tree {
	return &Tree{
		SpecGroups: []int{1, 2},
		Nodes: []Node{
			a0: {ID: 10, SpellID: 100, Max: 5, Spec: 0},
			a1: {ID: 11, SpellID: 101, Max: 3, Spec: 0},
			a2: {ID: 12, SpellID: 102, Max: 2, Spec: 0, Row: 1, Gates: []Gate{{Nodes: []int{a0, a1}, Need: 5}}},
			a3: {ID: 13, SpellID: 103, Max: 1, Spec: 0, Row: 2, Required: []int{a2},
				Gates: []Gate{{Nodes: []int{a0, a1, a2}, Need: 7}}},
			b0: {ID: 20, SpellID: 200, Max: 5, Spec: 1},
			b1: {ID: 21, SpellID: 201, Max: 2, Spec: 1, Row: 1, Gates: []Gate{{Nodes: []int{b0}, Need: 3}}},
			ch: {ID: 30, SpellID: 300, Max: 1, Spec: 0, Choice: true},
		},
	}
}

func cfg(a0r, a1r, a2r, a3r, b0r, b1r int) Config { return Config{a0r, a1r, a2r, a3r, b0r, b1r, 0} }

func TestLegalAndAvailable(t *testing.T) {
	tr := handTree()
	for _, tc := range []struct {
		name string
		c    Config
		ok   bool
		why  int
	}{
		{"empty", cfg(0, 0, 0, 0, 0, 0), true, -1},
		{"gate reached", cfg(3, 2, 2, 0, 0, 0), true, -1},
		{"gate missed", cfg(2, 2, 1, 0, 0, 0), false, a2},
		{"gate does not count the node itself", cfg(3, 1, 2, 0, 0, 0), false, a2},
		{"prerequisite not maxed", cfg(5, 2, 1, 1, 0, 0), false, a3},
		{"prerequisite maxed", cfg(5, 2, 2, 1, 0, 0), true, -1},
		{"rank over the maximum", cfg(6, 0, 0, 0, 0, 0), false, a0},
		{"second spec gate", cfg(0, 0, 0, 0, 3, 2), true, -1},
		{"second spec gate missed", cfg(0, 0, 0, 0, 2, 1), false, b1},
		{"choice node holds no points", Config{0, 0, 0, 0, 0, 0, 1}, false, ch},
	} {
		ok, why := tr.Legal(tc.c)
		if ok != tc.ok || (!ok && why != tc.why) {
			t.Errorf("%s: Legal = %v, %d; want %v, %d", tc.name, ok, why, tc.ok, tc.why)
		}
	}
	total, per := tr.Spent(cfg(5, 2, 2, 1, 3, 0))
	if total != 13 || per[0] != 10 || per[1] != 3 {
		t.Errorf("Spent = %d %v", total, per)
	}
}

// weights makes a linear metric: value = sum(weight * rank). kinds default to exact.
type weights struct {
	w     []float64
	kinds map[int]Kind
	calls int
}

func (w *weights) eval(c Config) (Eval, error) {
	ev := Eval{Kinds: map[int]Kind{}, Unverified: map[int]bool{}, Reasons: map[int]string{}}
	for i, r := range c {
		ev.Value += w.w[i] * float64(r)
		k := KindExact
		if kk, ok := w.kinds[i]; ok {
			k = kk
		}
		ev.Kinds[i] = k
	}
	return ev, nil
}

func newSearcher(w *weights, free int) *Searcher {
	return &Searcher{Tree: handTree(), Eval: w.eval, Spec: 0, Free: free, Workers: 4, Deadline: time.Now().Add(5 * time.Second)}
}

func TestPointsRespectLegality(t *testing.T) {
	w := &weights{w: []float64{1, 2, 3, 4, 1, 1, 0}}
	s := newSearcher(w, 0)
	base := cfg(5, 2, 2, 1, 3, 0)
	ev, pts, err := s.Points(base)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Value != 5+4+6+4+3 {
		t.Fatalf("base = %v", ev.Value)
	}
	by := map[int]Point{}
	for _, p := range pts {
		by[p.Node] = p
	}
	if _, ok := by[ch]; ok {
		t.Error("a choice node is rated")
	}
	// a2 holds a3 (needs it maxed): taking its last point is illegal, and says why.
	if p := by[a2]; p.CanRemove || p.Why != a3 {
		t.Errorf("a2: CanRemove %v Why %d", p.CanRemove, p.Why)
	}
	// a3 is the last of the tree and can go.
	if p := by[a3]; !p.CanRemove || p.Remove != ev.Value-4 {
		t.Errorf("a3: %+v", p)
	}
	// a0 with 5 points: one less leaves 4+2=6 for a2 (needs 5) and 4+2+2=8 for a3 (needs 7): legal.
	if p := by[a0]; !p.CanRemove {
		t.Errorf("a0 should lose a point: %+v", p)
	}
	// b0 holds nothing yet (b1 has none): legal; b1 can take no point (3 in b0 are enough: legal).
	if p := by[b1]; !p.CanAdd {
		t.Errorf("b1 should take a point: %+v", p)
	}
}

func TestSearchMovesToTheBestTalent(t *testing.T) {
	// a1 is worth far more than a0; a0 can lose points without stranding anything.
	w := &weights{w: []float64{1, 10, 1, 1, 1, 1, 0}}
	s := newSearcher(w, 0)
	base := cfg(5, 1, 0, 0, 0, 0)
	plan, alts, err := s.Search(base)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) == 0 {
		t.Fatal("no move found")
	}
	first := plan.Steps[0]
	if first.From != a0 || first.To != a1 {
		t.Errorf("first move %+v, want a0 -> a1", first.Move)
	}
	if first.N != 2 {
		t.Errorf("the whole transfer should be played: %+v value %v", first, plan.Value)
	}
	if ok, why := handTree().Legal(plan.Final); !ok {
		t.Errorf("the plan ends in an illegal configuration (node %d): %v", why, plan.Final)
	}
	if plan.Final[a1] != 3 {
		t.Errorf("a1 should be maxed: %v", plan.Final)
	}
	if len(alts) == 0 {
		t.Error("no alternatives")
	}
	// the gains add up
	sum := 0.0
	for _, st := range plan.Steps {
		sum += st.Gain
	}
	if base0, _ := w.eval(base); abs(plan.Value-base0.Value-sum) > 1e-9 {
		t.Errorf("gains %v do not add up to %v", sum, plan.Value-base0.Value)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func TestSearchLeavesUnknownTalentsAlone(t *testing.T) {
	// a1 would be worth a lot, but is unknown: no point goes there. a0 is unknown: no point leaves it.
	w := &weights{w: []float64{1, 100, 1, 1, 5, 1, 0}, kinds: map[int]Kind{a1: KindUnknown, a0: KindUnknown}}
	s := newSearcher(w, 0)
	plan, alts, err := s.Search(cfg(5, 1, 0, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	moved := func(st Step) bool { return st.From == a0 || st.To == a0 || st.From == a1 || st.To == a1 }
	for _, st := range plan.Steps {
		if moved(st) {
			t.Errorf("an unknown talent is moved: %+v", st.Move)
		}
	}
	for _, p := range alts {
		for _, st := range p.Steps {
			if moved(st) {
				t.Errorf("an unknown talent is moved (alternative): %+v", st.Move)
			}
		}
	}
}

func TestSearchPartialOnlyReceives(t *testing.T) {
	// b0 is partial and cheap to leave, a1 is partial and valuable: points may go into a1, never out of it.
	w := &weights{w: []float64{1, 5, 1, 1, 1, 1, 0}, kinds: map[int]Kind{a1: KindPartial}}
	s := newSearcher(w, 0)
	plan, _, err := s.Search(cfg(5, 1, 0, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) == 0 || plan.Steps[0].To != a1 {
		t.Fatalf("a partial talent should receive points: %+v", plan.Steps)
	}
	w2 := &weights{w: []float64{50, 1, 1, 1, 1, 1, 0}, kinds: map[int]Kind{a1: KindPartial}}
	s2 := newSearcher(w2, 0)
	plan2, _, err := s2.Search(cfg(1, 3, 0, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range plan2.Steps {
		if st.From == a1 {
			t.Errorf("points leave a partial talent: %+v", st.Move)
		}
	}
}

func TestSearchKeepsTheSpec(t *testing.T) {
	// Spec 1 talents are worth the most, but moving points there makes it the biggest tree.
	w := &weights{w: []float64{1, 1, 1, 1, 50, 50, 0}}
	s := newSearcher(w, 0)
	base := cfg(2, 0, 0, 0, 2, 0) // 2 against 2: the spec is a tie, not lost
	plan, alts, err := s.Search(base)
	if err != nil {
		t.Fatal(err)
	}
	check := func(c Config) {
		if _, per := handTree().Spent(c); per[1] > per[0] {
			t.Errorf("the plan flips the spec: %v", c)
		}
	}
	check(plan.Final)
	for _, p := range alts {
		check(p.Final)
	}
}

func TestSearchSpendsFreePoints(t *testing.T) {
	w := &weights{w: []float64{1, 10, 1, 1, 1, 1, 0}}
	s := newSearcher(w, 2)
	plan, _, err := s.Search(cfg(5, 0, 0, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	used := 0
	for _, st := range plan.Steps {
		if st.From == -1 {
			used += st.N
		}
	}
	if used != 2 {
		t.Fatalf("both free points should be spent: %+v", plan.Steps)
	}
	if plan.Final[a1] != 3 || plan.Value != 34 { // a1 maxed (30), the other four points in a0
		t.Errorf("final %v value %v", plan.Final, plan.Value)
	}
	spent := 0
	for _, r := range plan.Final {
		spent += r
	}
	if spent > 5+2 {
		t.Errorf("more points than the character has: %d", spent)
	}
}

func TestSearchNothingToGain(t *testing.T) {
	w := &weights{w: []float64{3, 2, 1, 1, 1, 1, 0}}
	s := newSearcher(w, 0)
	plan, alts, err := s.Search(cfg(5, 3, 0, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 0 || len(alts) != 0 {
		t.Errorf("a best build has no better move: %+v", plan.Steps)
	}
}

func TestSearchStopsAtTheDeadline(t *testing.T) {
	w := &weights{w: []float64{1, 10, 1, 1, 1, 1, 0}}
	s := newSearcher(w, 0)
	s.Deadline = time.Now().Add(-time.Second)
	plan, _, err := s.Search(cfg(5, 1, 0, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 0 || !s.Truncated {
		t.Errorf("an expired budget should end the search: %+v truncated=%v", plan.Steps, s.Truncated)
	}
}
