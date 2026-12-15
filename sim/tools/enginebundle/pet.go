package enginebundle

import (
	"strconv"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

// SacrificeBuffs are the auras Demonic Sacrifice puts on the warlock, by spell id, and the Fight.PetKind each
// one stands for. The DB2 effects (checked by TestSacrificeBuffsMatchDB2 where the cache is present):
// 18789 Burning Shadow, +15% shadow damage; 18791 Touch of Fire, +15% fire damage; 18790 Fel Stamina and
// 18792 Fel Energy give stamina and mana regeneration, no damage. The pet is gone with any of them.
var SacrificeBuffs = map[int]engine.PetKind{
	18789: engine.PetSacrificeShadow,
	18791: engine.PetSacrificeFire,
	18790: engine.PetSacrificeOther,
	18792: engine.PetSacrificeOther,
}

// Where the pet of a bundle came from (Engine.PetSource).
const (
	PetFromBuff   = "buff"   // the snapshot's active buffs say the pet was sacrificed
	PetFromChoice = "choice" // the caller named the pet (CLI or app option), "none" included
)

// PetNone is the explicit "no pet" of a caller: Start keeps it and does not look at the buffs, where an
// empty Fight.PetKind means "not chosen" and lets the active sacrifice buff decide.
const PetNone = "none"

// activeSacrifice returns the sacrifice kind of the buffs the snapshot lists as active on the player, and
// the buff's spell id. A school's buff wins over a stamina or mana one if both are listed.
func activeSacrifice(ch *sv.Table) (kind engine.PetKind, spellID int) {
	for _, b := range ch.Tab("buffs").Iter() {
		t, ok := b.(*sv.Table)
		if !ok {
			continue
		}
		f, ok := sv.Num(t.Get("id"))
		if !ok {
			continue
		}
		k, known := SacrificeBuffs[int(f)]
		if !known {
			continue
		}
		if kind == "" || (kind == engine.PetSacrificeOther && k != engine.PetSacrificeOther) {
			kind, spellID = k, int(f)
		}
	}
	return kind, spellID
}

// resolvePet decides the pet of the fight. A pet the caller named wins (PetNone included; a bare
// "sacrifice" stays what it was: both schools). Without a choice a warlock whose snapshot shows a sacrifice
// buff is rated sacrificed with the buff's school, and everyone else keeps the default (no pet).
func resolvePet(ch *sv.Table, fight engine.Fight) (engine.Fight, string, int) {
	choice := strings.ToLower(strings.TrimSpace(fight.PetKind))
	switch {
	case choice == PetNone:
		fight.PetKind = ""
		return fight, PetFromChoice, 0
	case choice != "":
		return fight, PetFromChoice, 0
	case ch.Str("classFile") != "WARLOCK":
		return fight, "", 0
	}
	if kind, id := activeSacrifice(ch); kind != "" {
		fight.PetKind = string(kind)
		return fight, PetFromBuff, id
	}
	return fight, "", 0
}

// PetAssumption is the audit's line about the pet of a warlock, "" for every other class: what the numbers
// assume and why ("pet: sacrificed (buff 18789 active), +15% shadow damage").
func (e *Engine) PetAssumption() string {
	if e.Input.Character.ClassFile != "WARLOCK" {
		return ""
	}
	kind := e.Input.Fight.PetKind
	name, detail := kind, ""
	switch engine.PetKind(kind) {
	case engine.PetSacrificeShadow:
		name, detail = "sacrificed", ", +15% shadow damage"
	case engine.PetSacrificeFire:
		name, detail = "sacrificed", ", +15% fire damage"
	case engine.PetSacrificeOther:
		name, detail = "sacrificed", ", no damage bonus"
	case engine.PetSacrifice:
		name, detail = "sacrificed", ", +15% shadow and fire damage"
	case engine.PetNone:
		name = "none"
	}
	why := "assumed"
	switch e.PetSource {
	case PetFromBuff:
		why = "buff " + strconv.Itoa(e.PetBuffID) + " active"
	case PetFromChoice:
		why = "chosen"
	}
	return "pet: " + name + " (" + why + ")" + detail
}
