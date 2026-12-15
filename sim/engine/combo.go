package engine

import "math"

// Combo points in the closed form. A finishing move (Eviscerate, Rupture,
// Rip, Ferocious Bite) spends the combo points the other energy abilities
// award, so it cannot be cast more often than they come in: five points per
// finisher, one per ability that lands, more with the talents in Mods. The
// evaluator takes a cap on the finishers per second (Fight.finisherPS) and
// reports what the rotation makes and spends at that cap; evaluateCombo
// finds the cap at which the two meet. More finishers leave less energy for
// the abilities that make the points, so the balance has one crossing.

// hasFinisher reports whether the rotation spends combo points.
func hasFinisher(actions []Action) bool {
	for _, a := range actions {
		if a.Spell != nil && a.Spell.Cost.ComboPoints && a.Spell.Cost.Energy > 0 {
			return true
		}
	}
	return false
}

// usableActions drops the abilities that need another kind of weapon than
// the one the character holds.
func usableActions(st *State, actions []Action) []Action {
	for i, a := range actions {
		if a.Spell.UsableWith(st) {
			continue
		}
		out := append([]Action(nil), actions[:i]...)
		for _, b := range actions[i+1:] {
			if b.Spell.UsableWith(st) {
				out = append(out, b)
			}
		}
		return out
	}
	return actions
}

// evaluateCombo evaluates a rotation with finishing moves at the most
// finishers per second its combo points pay for.
func evaluateCombo(st *State, fight Fight, actions []Action, metric string) Metrics {
	fight.comboBound = true
	at := func(perSec float64) (Metrics, float64) {
		fight.finisherPS = perSec
		m := Evaluate(st, fight, actions, metric)
		return m, m.comboMade - m.comboSpent
	}
	// Every finisher at its own pace: enough points for that is the answer.
	const unbounded = 1e9
	best, surplus := at(unbounded)
	if surplus >= 0 {
		return best
	}
	hi := best.comboSpent / MaxComboPoints // more than the points pay for
	hiSurplus := surplus
	// No finisher at all: every point is left over.
	best, surplus = at(0)
	lo, loSurplus := 0.0, surplus
	if loSurplus <= 0 {
		return best
	}
	for i := 0; i < 8 && hi-lo > 1e-5; i++ {
		// The balance falls nearly evenly with the finishers: aim where the
		// line between the two ends crosses zero, a hair on the safe side.
		x := lo + (hi-lo)*loSurplus/(loSurplus-hiSurplus)
		x = math.Max(lo, math.Min(hi, x*0.999))
		m, s := at(x)
		if s >= 0 {
			best, lo, loSurplus = m, x, s
			if s <= 0.01*m.comboMade {
				break
			}
		} else {
			hi, hiSurplus = x, s
		}
	}
	return best
}
