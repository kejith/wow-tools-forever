package talents

import (
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// Kind says how far the engine can value a talent.
type Kind string

const (
	// KindExact: every effect of the talent is in the model.
	KindExact Kind = "exact"
	// KindPartial: some effects are in the model, others are not: the value is a lower bound.
	KindPartial Kind = "partial"
	// KindUnknown: the model has nothing for the talent (or not for what it changes): its value is unknown, not zero.
	KindUnknown Kind = "unknown"
	// KindNone: the talent cannot change the metric (range, threat, resistance, movement): worth zero here.
	KindNone Kind = "none"
)

// Eval is the engine's answer for one configuration.
type Eval struct {
	Value float64
	// Kinds says for every node with points how far the engine values it (index of the node).
	Kinds map[int]Kind
	// Unverified marks nodes whose value rests on an assumption.
	Unverified map[int]bool
	// Reasons are the engine's short codes for the nodes it could not value (or values at zero).
	Reasons map[int]string
}

// EvalFunc rates a configuration. It is called from several goroutines.
type EvalFunc func(Config) (Eval, error)

// Move shifts N points from one node to another; From is -1 for points the character has not spent yet.
type Move struct {
	From, To, N int
}

// Step is a move with what it gains on top of the moves before it.
type Step struct {
	Move
	Value float64 // the metric after the move
	Gain  float64 // the move's own gain
}

// Plan is a sequence of moves.
type Plan struct {
	Steps []Step
	Final Config
	Value float64
}

// Point is the engine's value of one more or one less point of a talent.
type Point struct {
	Node int
	Kind Kind
	// Remove is the metric without the last point (the loss is Base - Remove); valid when the node has points.
	Remove    float64
	HasRemove bool
	// Add is the metric with one more point; valid when the node has room for one.
	Add    float64
	HasAdd bool
	// CanRemove and CanAdd say whether the move is legal now (the game lets the player do it); Why is the node
	// that stands in the way.
	CanRemove, CanAdd bool
	Why               int
	Unverified        bool
	Reason            string
}

// Searcher looks for the best moves of points. A zero Workers means one goroutine per CPU.
type Searcher struct {
	Tree     *Tree
	Eval     EvalFunc
	Spec     int // index of the spec tree the character keeps: a move that makes another tree the biggest is left out
	Free     int // points the character has not spent
	Workers  int
	Deadline time.Time // zero means no limit
	MaxMoves int       // moves of a plan, default 5
	// MinGain is the smallest relative gain that is worth a move, default 0.0005 (0.05 %).
	MinGain float64
	// Candidates is how many moves per round the engine rates after the single-point values have ordered
	// them, default 96.
	Candidates int

	mu        sync.Mutex
	memo      map[string]*memoEntry
	Evals     int  // engine runs so far
	Truncated bool // the deadline cut the search short
}

type memoEntry struct {
	done chan struct{}
	ev   Eval
	err  error
}

func key(c Config) string {
	var b strings.Builder
	for _, r := range c {
		b.WriteByte(byte('0' + r))
	}
	return b.String()
}

// eval rates a configuration once, whoever asks.
func (s *Searcher) eval(c Config) (Eval, error) {
	k := key(c)
	s.mu.Lock()
	if s.memo == nil {
		s.memo = map[string]*memoEntry{}
	}
	if e, ok := s.memo[k]; ok {
		s.mu.Unlock()
		<-e.done
		return e.ev, e.err
	}
	e := &memoEntry{done: make(chan struct{})}
	s.memo[k] = e
	s.Evals++
	s.mu.Unlock()
	e.ev, e.err = s.Eval(c.Clone())
	close(e.done)
	return e.ev, e.err
}

func (s *Searcher) expired() bool {
	if !s.Deadline.IsZero() && time.Now().After(s.Deadline) {
		s.mu.Lock()
		s.Truncated = true
		s.mu.Unlock()
		return true
	}
	return false
}

// evalAll rates configurations in parallel; results keep the order, a configuration that failed or was
// skipped by the deadline has ok false.
func (s *Searcher) evalAll(cs []Config) (evs []Eval, ok []bool) {
	evs, ok = make([]Eval, len(cs)), make([]bool, len(cs))
	workers := s.Workers
	if workers <= 0 {
		workers = 16
	}
	if workers > len(cs) {
		workers = len(cs)
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if s.expired() {
					continue
				}
				if ev, err := s.eval(cs[i]); err == nil {
					evs[i], ok[i] = ev, true
				}
			}
		}()
	}
	for i := range cs {
		next <- i
	}
	close(next)
	wg.Wait()
	return evs, ok
}

// specKept says whether the character's spec is still (one of) the tree(s) with the most points.
func (s *Searcher) specKept(c Config) bool {
	_, per := s.Tree.Spent(c)
	for _, p := range per {
		if p > per[s.Spec] {
			return false
		}
	}
	return true
}

// legalConfig: the game lets the player have it and it keeps the spec.
func (s *Searcher) legalConfig(c Config) (bool, int) {
	if ok, why := s.Tree.Legal(c); !ok {
		return false, why
	}
	if !s.specKept(c) {
		return false, -1
	}
	return true, -1
}

// Points rates every node: the metric without its last point and with one more. The kind of a node is what
// the engine says where the node has points (a node without points is rated with one).
func (s *Searcher) Points(base Config) (baseEval Eval, points []Point, err error) {
	baseEval, err = s.eval(base)
	if err != nil {
		return baseEval, nil, err
	}
	type job struct {
		node int
		add  bool
	}
	var jobs []job
	var cfgs []Config
	for i, n := range s.Tree.Nodes {
		if n.Choice {
			continue
		}
		if base[i] > 0 {
			c := base.Clone()
			c[i]--
			jobs, cfgs = append(jobs, job{i, false}), append(cfgs, c)
		}
		if base[i] < n.Max {
			c := base.Clone()
			c[i]++
			jobs, cfgs = append(jobs, job{i, true}), append(cfgs, c)
		}
	}
	evs, ok := s.evalAll(cfgs)
	byNode := map[int]*Point{}
	get := func(i int) *Point {
		if p := byNode[i]; p != nil {
			return p
		}
		p := &Point{Node: i, Kind: KindUnknown, Why: -1}
		byNode[i] = p
		return p
	}
	for j, jb := range jobs {
		if !ok[j] {
			continue
		}
		p := get(jb.node)
		c := cfgs[j]
		legal, why := s.legalConfig(c)
		if jb.add {
			p.Add, p.HasAdd, p.CanAdd = evs[j].Value, true, legal
			if !legal {
				p.Why = why
			}
			if base[jb.node] == 0 { // the first point shows how the engine takes the talent
				p.Kind, p.Unverified, p.Reason = evs[j].Kinds[jb.node], evs[j].Unverified[jb.node], evs[j].Reasons[jb.node]
			}
		} else {
			p.Remove, p.HasRemove, p.CanRemove = evs[j].Value, true, legal
			if !legal {
				p.Why = why
			}
		}
	}
	for i := range s.Tree.Nodes {
		if base[i] > 0 {
			p := get(i)
			p.Kind, p.Unverified, p.Reason = baseEval.Kinds[i], baseEval.Unverified[i], baseEval.Reasons[i]
		}
	}
	for _, p := range byNode {
		points = append(points, *p)
	}
	sort.Slice(points, func(a, b int) bool { return points[a].Node < points[b].Node })
	return baseEval, points, nil
}

// removable says whether points may be taken from a talent: the engine values it exactly, or it cannot
// change the metric at all. A talent the engine only knows in part may be worth more than it says.
func removable(k Kind) bool { return k == KindExact || k == KindNone }

// addable says whether points may go into a talent: a lower bound is fine, an unknown is not.
func addable(k Kind) bool { return k == KindExact || k == KindPartial }

// moves lists the moves worth rating from a configuration, best first by what the single points say:
// the gain of one more point of the target less the loss of the last point of the source. points are the
// single-point values of that configuration; free is what is left to spend.
func (s *Searcher) moves(cfg Config, points []Point, baseValue float64, free int) []Move {
	byNode := map[int]Point{}
	for _, p := range points {
		byNode[p.Node] = p
	}
	type cand struct {
		m   Move
		est float64
	}
	var cands []cand
	var toList []int
	for i, n := range s.Tree.Nodes {
		p, has := byNode[i]
		if !has || n.Choice || cfg[i] >= n.Max || !p.HasAdd || !addable(p.Kind) {
			continue
		}
		toList = append(toList, i)
	}
	for _, b := range toList {
		pb := byNode[b]
		gainB := pb.Add - baseValue
		room := s.Tree.Nodes[b].Max - cfg[b]
		if free > 0 {
			n := free
			if n > room {
				n = room
			}
			cands = append(cands, cand{Move{-1, b, 1}, gainB})
			if n > 1 {
				cands = append(cands, cand{Move{-1, b, n}, gainB * float64(n)})
			}
		}
		for a := range s.Tree.Nodes {
			pa, has := byNode[a]
			if !has || a == b || cfg[a] == 0 || !pa.HasRemove || !removable(pa.Kind) {
				continue
			}
			lossA := baseValue - pa.Remove
			maxN := cfg[a]
			if room < maxN {
				maxN = room
			}
			cands = append(cands, cand{Move{a, b, 1}, gainB - lossA})
			if maxN > 1 {
				// The value of several points is not the sum of single ones, but it orders the moves.
				cands = append(cands, cand{Move{a, b, maxN}, (gainB - lossA) * float64(maxN)})
			}
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].est > cands[j].est })
	limit := s.Candidates
	if limit <= 0 {
		limit = 96
	}
	var out []Move
	for _, c := range cands {
		if len(out) >= limit {
			break
		}
		out = append(out, c.m)
	}
	return out
}

func apply(c Config, m Move) Config {
	out := c.Clone()
	if m.From >= 0 {
		out[m.From] -= m.N
	}
	out[m.To] += m.N
	return out
}

// Search plays the best move again and again (a hill climb over the legal moves of points): every round
// rates the moves the single-point values rank highest, plays the best one and stops when none gains
// MinGain or the plan has MaxMoves moves. alternatives are the best first moves of the first round, each a
// plan of one move.
func (s *Searcher) Search(base Config) (plan Plan, alternatives []Plan, err error) {
	maxMoves := s.MaxMoves
	if maxMoves <= 0 {
		maxMoves = 5
	}
	minGain := s.MinGain
	if minGain <= 0 {
		minGain = 0.0005
	}
	cfg, free := base.Clone(), s.Free
	ev, err := s.eval(cfg)
	if err != nil {
		return plan, nil, err
	}
	plan = Plan{Final: cfg, Value: ev.Value}
	for round := 0; round < maxMoves; round++ {
		if s.expired() {
			break
		}
		_, points, err := s.Points(cfg)
		if err != nil {
			return plan, alternatives, err
		}
		cur := plan.Value
		moves := s.moves(cfg, points, cur, free)
		var cfgs []Config
		var kept []Move
		for _, m := range moves {
			c := apply(cfg, m)
			if ok, _ := s.legalConfig(c); ok {
				cfgs, kept = append(cfgs, c), append(kept, m)
			}
		}
		evs, ok := s.evalAll(cfgs)
		type rated struct {
			m     Move
			value float64
			ev    Eval
		}
		var rs []rated
		for i, m := range kept {
			if !ok[i] {
				continue
			}
			// The target must still be a talent the engine can value with the points it has now, and the
			// source too: a move may not strand points the engine cannot value.
			if k := evs[i].Kinds[m.To]; !addable(k) {
				continue
			}
			if m.From >= 0 && cfg[m.From]-m.N > 0 && !removable(evs[i].Kinds[m.From]) {
				continue
			}
			rs = append(rs, rated{m, evs[i].Value, evs[i]})
		}
		sort.SliceStable(rs, func(i, j int) bool { return rs[i].value > rs[j].value })
		if len(rs) == 0 || rs[0].value-cur < minGain*math.Abs(cur) || rs[0].value <= cur {
			break
		}
		if round == 0 {
			for _, r := range rs {
				if len(alternatives) >= 5 || r.value-cur < minGain*math.Abs(cur) {
					break
				}
				alternatives = append(alternatives, Plan{
					Steps: []Step{{Move: r.m, Value: r.value, Gain: r.value - cur}},
					Final: apply(cfg, r.m), Value: r.value,
				})
			}
		}
		best := rs[0]
		plan.Steps = append(plan.Steps, Step{Move: best.m, Value: best.value, Gain: best.value - cur})
		cfg = apply(cfg, best.m)
		if best.m.From < 0 {
			free -= best.m.N
		}
		plan.Final, plan.Value = cfg, best.value
	}
	return plan, alternatives, nil
}
