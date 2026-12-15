package upgrades

import (
	"path/filepath"
	"sort"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
)

// Alt gear: pieces the character's other characters on the same realm hold in their bags and bank, or wear,
// rated against what the character wears with the same machinery as the AH upgrades (Compute with
// Options.AltGear). They cost nothing, so they rank above everything that has a price. A piece the alt has
// already bound to itself (soulbound, see ItemBound) cannot be sent: it stays in the answer with
// transferable=false, below all pieces that can, for the player to see why it is not on the shopping list.

// altMinGain is the least gain, in the unit of the model, that makes a piece worth listing.
const altMinGain = 0.5

// altGearResult builds the answer of the alt gear command from a rated pool. row renders one candidate the
// way an upgrade row is (Compute's itemOut plus slot and what it replaces).
func altGearResult(ownFile string, level, engine any, pool []*cand, unknown []Owned, row func(*cand) *pyjson.Obj) *pyjson.Obj {
	var rated []*cand
	for _, x := range pool {
		if x.gain > altMinGain {
			rated = append(rated, x)
		}
	}
	sort.SliceStable(rated, func(a, b int) bool {
		if rated[a].bound != rated[b].bound {
			return !rated[a].bound
		}
		if rated[a].gain != rated[b].gain {
			return rated[a].gain > rated[b].gain
		}
		return rated[a].it.Str("name") < rated[b].it.Str("name")
	})
	rows := []any{}
	bestInSlot := map[int64]bool{}
	free, boundCount := 0, 0
	for _, x := range rated {
		out := row(x)
		out.Set("from", x.owner)
		out.Set("link", strOrNil(x.it.Str("link")))
		out.Set("transferable", !x.bound)
		if x.bound {
			boundCount++
		} else {
			free++
			// The slot's best piece that can be sent: the one the home page lists.
			if !bestInSlot[x.slot] {
				bestInSlot[x.slot] = true
				out.Set("best", true)
			}
		}
		rows = append(rows, out)
	}
	unk := []any{}
	for _, ow := range unknown {
		unk = append(unk, pyjson.New("id", ow.ID, "name", ow.It.Get("name"), "source", ow.Source, "owner", strOrNil(ow.Owner),
			"where", WhereText(ow.Source, ow.Owner), "transferable", !ow.Bound))
	}
	return pyjson.New("character", filepath.Base(filepath.Dir(filepath.Dir(ownFile))), "level", level, "engine", engine,
		"count", len(rows), "free", free, "bound", boundCount, "rows", rows, "unknown", unk)
}
