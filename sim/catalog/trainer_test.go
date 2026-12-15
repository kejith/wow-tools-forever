package catalog

import (
	"testing"

	"github.com/kejith/wow-tools-forever/sim/engine"
)

// chain registers a hand-made rank chain: ids[i] is learned at levels[i].
func chain(c *Catalog, ids, levels []int) {
	for i, id := range ids {
		c.Spells[id] = &engine.Spell{ID: id, BaseID: ids[0], Levels: engine.Levels{Base: levels[i], Spell: levels[i]}}
		c.BaseOf[id] = ids[0]
		c.skillSpells[id] = levels[i]
	}
	c.Chains[ids[0]] = ids
}

func TestMissingTrainerSpells(t *testing.T) {
	c := &Catalog{
		Spells:       map[int]*engine.Spell{},
		BaseOf:       map[int]int{},
		Chains:       map[int][]int{},
		skillSpells:  map[int]int{},
		granted:      map[int]bool{},
		talentSpells: map[int]bool{},
	}
	chain(c, []int{100, 101, 102}, []int{1, 10, 20}) // known rank 1, rank 2 and 3 missing
	chain(c, []int{200, 201}, []int{10, 10})         // two ranks at the same level
	chain(c, []int{300}, []int{8})                   // brand-new spell
	chain(c, []int{400, 401}, []int{1, 30})          // rank 2 above the character's level
	chain(c, []int{500, 501}, []int{1, 10})          // rank 2 known, rank 1 missing: not a gap
	chain(c, []int{600}, []int{0})                   // talent rank, never trained

	known := map[int]bool{100: true, 200: true, 400: true, 501: true}
	got := c.MissingTrainerSpells(20, known)

	byID := map[int]TrainerSpell{}
	for _, s := range got {
		byID[s.ID] = s
	}
	for _, id := range []int{101, 102, 201, 300} {
		if _, ok := byID[id]; !ok {
			t.Errorf("spell %d should be missing: %+v", id, got)
		}
	}
	for _, id := range []int{100, 200, 401, 500, 600} {
		if _, ok := byID[id]; ok {
			t.Errorf("spell %d should not be listed: %+v", id, got)
		}
	}
	if s := byID[102]; !s.Upgrade || s.Rank != 3 || s.KnownRank != 1 {
		t.Errorf("rank 3 of the first chain = %+v", s)
	}
	if s := byID[201]; !s.Upgrade || s.Rank != 2 {
		t.Errorf("same-level rank = %+v", s)
	}
	if s := byID[300]; s.Upgrade || s.KnownRank != 0 {
		t.Errorf("new spell = %+v", s)
	}
	if got[len(got)-1].ID != 300 {
		t.Errorf("new spells should come last: %+v", got)
	}
}
