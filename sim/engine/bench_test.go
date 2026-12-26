package engine

import "testing"

// BenchmarkEvaluate rates a caster rotation with a DoT, a cooldown, a filler, a proc spell and a standby
// spell: the call every item, talent and consumable comparison makes thousands of times.
func BenchmarkEvaluate(b *testing.B) {
	st := testState()
	st.ManaMax = 2000
	blast := bolt()
	blast.ID, blast.BaseID, blast.CastMs, blast.CooldownMs = 8092, 8092, 1500, 8000
	channel := corruption()
	channel.ID, channel.BaseID, channel.Channeled, channel.DurationMs = 689, 689, true, 5000
	actions := []Action{
		{Kind: "dot", Spell: corruption()},
		{Kind: "cooldown", Spell: blast},
		{Kind: "proc_cast", Spell: bolt()},
		{Kind: "recover", Spell: channel},
		{Kind: "filler", Spell: bolt()},
	}
	fight := Fight{Seconds: 60, TargetDelta: 2}
	if m := Evaluate(st, fight, actions, "dps"); m.DPS <= 0 {
		b.Fatalf("the rotation deals no damage: %+v", m)
	}
	b.ReportAllocs()
	for b.Loop() {
		Evaluate(st, fight, actions, "dps")
	}
}
