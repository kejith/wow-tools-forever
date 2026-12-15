package catalog

import "sort"

// TrainerSpell is a spell the class trainer teaches at the character's level that the spellbook does not have.
type TrainerSpell struct {
	ID    int
	Level int // the level the trainer teaches it at
	Rank  int // 1 = first rank
	Base  int // first rank of its chain: all ranks of a spell share it
	// Upgrade is true when the spell is known and this rank is higher than every known rank of it: the spell is
	// outgrown. A missing rank below a known one is not a gap (Forever has several versions of some ranks).
	Upgrade bool
	// KnownRank is the highest rank of the chain the character has (0 = none). Rank and KnownRank count the trained
	// ranks of the chain one by one, like the game's "Rank N".
	KnownRank int
}

// MissingTrainerSpells lists the trainable class spells of the character's level that are not in the known set,
// best first: the ranks of spells the character already has, then new spells, each by level (highest first).
// Spells with level 0 are talent ranks, not trainer spells. Talent casts and the spells nobody trains (alternative versions of a rank) are not trainable and left out.
func (c *Catalog) MissingTrainerSpells(level int, known map[int]bool) []TrainerSpell {
	var out []TrainerSpell
	for id, req := range c.skillSpells {
		if req <= 0 || req > level || c.granted[id] || c.talentSpells[id] || known[id] {
			continue
		}
		base := c.BaseOf[id]
		if base == 0 {
			base = id
		}
		// A rank is a gap unless the character has this spell or a better trained one of its chain. Better means a
		// higher level, or the same level and a higher spell id: Forever has two ranks at level 60 (Shadow Bolt
		// 11661 and 25307), which share the rank number.
		better := func(a, b int) bool { // a is a higher rank than b
			if la, lb := c.learnedAt(a), c.learnedAt(b); la != lb {
				return la > lb
			}
			return a > b
		}
		knownRank, hasBetter := 0, false
		for _, other := range c.Chains[base] {
			if !known[other] || c.granted[other] {
				continue
			}
			if o := c.ordinal(other); o > knownRank {
				knownRank = o
			}
			if !better(id, other) {
				hasBetter = true
			}
		}
		if hasBetter {
			continue // the character has this rank or a better one
		}
		out = append(out, TrainerSpell{ID: id, Level: req, Rank: c.ordinal(id), Base: base, Upgrade: knownRank > 0, KnownRank: knownRank})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Upgrade != b.Upgrade {
			return a.Upgrade
		}
		if a.Level != b.Level {
			return a.Level > b.Level
		}
		return a.ID < b.ID
	})
	return out
}

// learnedAt is the level a spell is learned at: its own level, else the level of its rank.
func (c *Catalog) learnedAt(id int) int {
	lv := c.Spells[id].Levels
	if lv.Spell > 0 {
		return lv.Spell
	}
	return lv.Base
}

// ordinal is the position of a spell among the trained ranks of its chain, ordered by level and then spell id
// (1 = first rank). Unlike rankOf it tells the two ranks apart that Forever teaches at the same level.
func (c *Catalog) ordinal(id int) int {
	n := 0
	for _, other := range c.Chains[c.BaseOf[id]] {
		if c.granted[other] {
			continue
		}
		if lo, li := c.learnedAt(other), c.learnedAt(id); lo < li || (lo == li && other <= id) {
			n++
		}
	}
	if n == 0 {
		return 1
	}
	return n
}
