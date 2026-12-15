// Package talents answers which talent points are worth the most for a character on its gear and which
// re-spec gains the most: it rates every talent point with the combat engine and searches the legal moves
// of points (sim/talents decodes the talents, sim/run plays the fights).
//
// The tree comes from the client's trait tables, the same ones the talent values come from: Forever's
// talent windows are trait trees. Their structure is the legal space of the moves:
//
//   - TraitNode / TraitNodeXTraitNodeEntry / TraitNodeEntry / TraitDefinition: a node is a talent, its
//     entry has the talent spell (the id the snapshot exports) and the ranks;
//   - TraitNodeGroupXTraitNode / TraitNodeGroupXTraitCond / TraitCond: a node is only available when the
//     points spent in a group of nodes reach a number (the rows above it: Classic's five points per tier);
//   - TraitEdge: a talent that needs another one maxed (Classic's prerequisites).
package talents

import (
	"fmt"
	"sort"

	"github.com/kejith/wow-tools-forever/sim/db2"
	"github.com/kejith/wow-tools-forever/sim/internal/tables"
)

// TreeTables are the trait tables the structure of a tree comes from, next to the ones the engine reads.
var TreeTables = []string{"TraitNode", "TraitNodeEntry", "TraitNodeXTraitNodeEntry", "TraitEdge",
	"TraitNodeGroupXTraitNode", "TraitNodeGroupXTraitCond", "TraitCond", "TraitDefinition"}

// Edge types of TraitEdge that make a node depend on another one (the others only draw a line).
const (
	edgeSufficient = 2 // the node is available when any one of these nodes is taken
	edgeRequired   = 3 // the node is available when all of these are taken
)

// Gate says that a node needs points spent in a group of nodes: Need points in Nodes (the points of the node
// itself do not count, as the points in the tree before it are what Classic asks for).
type Gate struct {
	Nodes []int // node indexes
	Need  int
}

// Node is a talent of the tree.
type Node struct {
	ID      int
	SpellID int // the talent spell of the snapshot
	Max     int // ranks
	Spec    int // index of the spec tree, -1 if the node is in none
	Row     int // 0 for the first row, 1 for the second, ...
	X, Y    int
	// Choice nodes (several talents on one node) are no talents of a plain tree: they cannot be moved.
	Choice bool
	// Needs are the nodes that make this one available: all of Required, and one of Any if it has some.
	Required []int
	Any      []int
	Gates    []Gate
}

// Tree is the talent tree of a class: its nodes and the three spec trees.
type Tree struct {
	ID      int
	Nodes   []Node
	BySpell map[int]int // talent spell -> node index
	// SpecGroups are the group ids of the spec trees in the snapshot's order.
	SpecGroups []int
}

// Config holds the points of every node, indexed like Tree.Nodes.
type Config []int

// Clone copies a configuration.
func (c Config) Clone() Config { return append(Config(nil), c...) }

// Spent counts the points of a configuration, in total and per spec tree.
func (t *Tree) Spent(c Config) (total int, perSpec []int) {
	perSpec = make([]int, len(t.SpecGroups))
	for i, n := range t.Nodes {
		total += c[i]
		if n.Spec >= 0 {
			perSpec[n.Spec] += c[i]
		}
	}
	return total, perSpec
}

// Available says whether the node may hold a point in the configuration: the points before it and the
// talents it needs. The rank of the node itself does not matter.
func (t *Tree) Available(c Config, i int) bool {
	n := &t.Nodes[i]
	for _, g := range n.Gates {
		spent := 0
		for _, j := range g.Nodes {
			if j != i {
				spent += c[j]
			}
		}
		if spent < g.Need {
			return false
		}
	}
	for _, j := range n.Required {
		if c[j] < t.Nodes[j].Max {
			return false
		}
	}
	if len(n.Any) > 0 {
		ok := false
		for _, j := range n.Any {
			ok = ok || c[j] >= t.Nodes[j].Max
		}
		if !ok {
			return false
		}
	}
	return true
}

// Legal says whether a configuration is one the game lets the player have: ranks within the node, and every
// node with points is available. why is the first node (index) that is not, -1 when legal.
func (t *Tree) Legal(c Config) (ok bool, why int) {
	for i, n := range t.Nodes {
		if c[i] < 0 || c[i] > n.Max || (c[i] > 0 && n.Choice) {
			return false, i
		}
	}
	for i := range t.Nodes {
		if c[i] > 0 && !t.Available(c, i) {
			return false, i
		}
	}
	return true, -1
}

// Ensure downloads the trait tables of a build that the cache does not have.
func Ensure(cache, build string) {
	for _, name := range TreeTables {
		tables.Ensure(cache, name, build, "")
	}
}

// LoadTree reads the tree with the given spec groups (the group ids the snapshot exports for the three
// trees, in its order) from the cache. treeID is the snapshot's tree id; it may be 0 when the groups find it.
func LoadTree(cache, build string, treeID int, specGroups []int) (*Tree, error) {
	load := func(name string) (*db2.Table, error) {
		t, err := db2.Load(cache, name, build, "")
		if err != nil {
			return nil, fmt.Errorf("talent tree: %w", err)
		}
		return t, nil
	}
	var (
		nodeT, entryT, nxeT, edgeT, gxnT, gxcT, condT, defT *db2.Table
		err                                                 error
	)
	for _, p := range []struct {
		dst  **db2.Table
		name string
		cols []string
	}{
		{&nodeT, "TraitNode", []string{"ID", "TraitTreeID", "PosX", "PosY"}},
		{&entryT, "TraitNodeEntry", []string{"ID", "TraitDefinitionID", "MaxRanks"}},
		{&nxeT, "TraitNodeXTraitNodeEntry", []string{"TraitNodeID", "TraitNodeEntryID"}},
		{&edgeT, "TraitEdge", []string{"LeftTraitNodeID", "RightTraitNodeID", "Type"}},
		{&gxnT, "TraitNodeGroupXTraitNode", []string{"TraitNodeGroupID", "TraitNodeID"}},
		{&gxcT, "TraitNodeGroupXTraitCond", []string{"TraitCondID", "TraitNodeGroupID"}},
		{&condT, "TraitCond", []string{"ID", "CondType", "TraitNodeGroupID", "SpentAmountRequired"}},
		{&defT, "TraitDefinition", []string{"ID", "SpellID"}},
	} {
		if *p.dst, err = load(p.name); err != nil {
			return nil, err
		}
		if err = (*p.dst).RequireCols(p.cols...); err != nil {
			return nil, err
		}
	}

	groupNodes := map[int][]int{} // group -> node ids
	nodeGroups := map[int][]int{} // node id -> groups
	for i := 0; i < gxnT.Len(); i++ {
		r := gxnT.Row(i)
		g, n := r.Int("TraitNodeGroupID"), r.Int("TraitNodeID")
		groupNodes[g] = append(groupNodes[g], n)
		nodeGroups[n] = append(nodeGroups[n], g)
	}
	if treeID == 0 { // the nodes of a spec group tell the tree
		treeOf := map[int]int{}
		for i := 0; i < nodeT.Len(); i++ {
			treeOf[nodeT.Row(i).Int("ID")] = nodeT.Row(i).Int("TraitTreeID")
		}
		for _, g := range specGroups {
			for _, n := range groupNodes[g] {
				if t := treeOf[n]; t != 0 {
					treeID = t
				}
			}
		}
	}
	if treeID == 0 {
		return nil, fmt.Errorf("talent tree: no tree for the groups %v", specGroups)
	}

	defSpell := map[int]int{}
	for i := 0; i < defT.Len(); i++ {
		defSpell[defT.Row(i).Int("ID")] = defT.Row(i).Int("SpellID")
	}
	type entry struct{ spell, max int }
	entries := map[int]entry{}
	for i := 0; i < entryT.Len(); i++ {
		r := entryT.Row(i)
		entries[r.Int("ID")] = entry{defSpell[r.Int("TraitDefinitionID")], r.Int("MaxRanks")}
	}
	nodeEntries := map[int][]entry{}
	for i := 0; i < nxeT.Len(); i++ {
		r := nxeT.Row(i)
		if e, ok := entries[r.Int("TraitNodeEntryID")]; ok {
			nodeEntries[r.Int("TraitNodeID")] = append(nodeEntries[r.Int("TraitNodeID")], e)
		}
	}

	t := &Tree{ID: treeID, BySpell: map[int]int{}, SpecGroups: append([]int(nil), specGroups...)}
	index := map[int]int{} // node id -> index
	for i := 0; i < nodeT.Len(); i++ {
		r := nodeT.Row(i)
		if r.Int("TraitTreeID") != treeID {
			continue
		}
		id := r.Int("ID")
		es := nodeEntries[id]
		if len(es) == 0 {
			continue // a node without a talent (a plain connector)
		}
		n := Node{ID: id, SpellID: es[0].spell, Max: es[0].max, Spec: -1, X: r.Int("PosX"), Y: r.Int("PosY"),
			Choice: len(es) > 1}
		for s, g := range specGroups {
			for _, m := range groupNodes[g] {
				if m == id {
					n.Spec = s
				}
			}
		}
		index[id] = len(t.Nodes)
		t.Nodes = append(t.Nodes, n)
	}
	if len(t.Nodes) == 0 {
		return nil, fmt.Errorf("talent tree %d has no talents in the cache", treeID)
	}
	sort.Slice(t.Nodes, func(a, b int) bool {
		na, nb := t.Nodes[a], t.Nodes[b]
		if na.Y != nb.Y {
			return na.Y < nb.Y
		}
		return na.X < nb.X
	})
	for i := range t.Nodes {
		index[t.Nodes[i].ID] = i
		if !t.Nodes[i].Choice {
			t.BySpell[t.Nodes[i].SpellID] = i
		}
	}
	// Rows: nodes whose heights lie within 100 units are one row (the client lays them out with offsets of
	// a few units).
	row, last := -1, 0
	for i := range t.Nodes {
		if row < 0 || t.Nodes[i].Y-last > 100 {
			row++
			last = t.Nodes[i].Y
		}
		t.Nodes[i].Row = row
	}

	// Gates: the conditions of the groups a node is in.
	condNeed := map[int]Gate{} // cond id -> gate (nodes filled below)
	condGroup := map[int]int{}
	for i := 0; i < condT.Len(); i++ {
		r := condT.Row(i)
		if r.Int("CondType") != 0 || r.Int("SpentAmountRequired") <= 0 || r.Int("TraitNodeGroupID") == 0 {
			continue
		}
		var nodes []int
		for _, id := range groupNodes[r.Int("TraitNodeGroupID")] {
			if j, ok := index[id]; ok {
				nodes = append(nodes, j)
			}
		}
		condNeed[r.Int("ID")] = Gate{Nodes: nodes, Need: r.Int("SpentAmountRequired")}
		condGroup[r.Int("ID")] = r.Int("TraitNodeGroupID")
	}
	for i := 0; i < gxcT.Len(); i++ {
		r := gxcT.Row(i)
		g, ok := condNeed[r.Int("TraitCondID")]
		if !ok {
			continue
		}
		for _, id := range groupNodes[r.Int("TraitNodeGroupID")] {
			if j, ok := index[id]; ok {
				t.Nodes[j].Gates = append(t.Nodes[j].Gates, g)
			}
		}
	}

	// Prerequisites. The client has some edges twice, once in each direction: the node higher in the tree
	// is the one that is needed; on one height the edge reads from left to right.
	for i := 0; i < edgeT.Len(); i++ {
		r := edgeT.Row(i)
		typ := r.Int("Type")
		if typ != edgeSufficient && typ != edgeRequired {
			continue
		}
		a, okA := index[r.Int("LeftTraitNodeID")]
		b, okB := index[r.Int("RightTraitNodeID")]
		if !okA || !okB || a == b {
			continue
		}
		if t.Nodes[a].Y > t.Nodes[b].Y {
			a, b = b, a
		}
		if t.Nodes[a].Y == t.Nodes[b].Y && t.Nodes[a].X > t.Nodes[b].X {
			a, b = b, a
		}
		n := &t.Nodes[b]
		list := &n.Any
		if typ == edgeRequired {
			list = &n.Required
		}
		dup := false
		for _, j := range *list {
			dup = dup || j == a
		}
		if !dup {
			*list = append(*list, a)
		}
	}
	return t, nil
}
