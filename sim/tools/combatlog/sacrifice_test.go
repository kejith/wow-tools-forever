package combatlog

import "testing"

// A Demonic Sacrifice buff counts when it is up for more than half of the time in fights, and it names
// the school it raises. Synthetic buffs.
func TestSacrificeSchool(t *testing.T) {
	rows := func(id int64, up float64) *omap[int64, *buffRow] {
		o := newOmap[int64, *buffRow]()
		o.setdefault(id, &buffRow{on: &event{spell: id}, cover: []span{{0, up}}})
		return o
	}
	for _, c := range []struct {
		id     int64
		up     float64
		school int64
	}{{18789, 60, 32}, {18791, 60, 4}, {18789, 40, 0}, {1234, 100, 0}} {
		if got := sacrificeSchool(rows(c.id, c.up), 100); got != c.school {
			t.Errorf("buff %d up %.0f of 100 s: school %d, want %d", c.id, c.up, got, c.school)
		}
	}
}
