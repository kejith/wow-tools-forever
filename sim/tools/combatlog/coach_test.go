package combatlog

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/run"
	"github.com/kejith/wow-tools-forever/sim/tools/rotations"
)

// A hand-written log of one invented character: the builder writes the lines the parser reads.
const (
	meGUID   = "Player-1-00000001"
	meName   = "\"Brakk-Testrealm\""
	meFlags  = "0x511,0x80000000"
	foeGUID  = "Creature-0-1-1-1-100-0000000001"
	foeFlags = "0xa48,0x80000000"
	foe      = "\"Training Dummy\""
)

// logBuilder collects lines in any order; text() writes them in the order of their time, as the game does.
type logBuilder struct {
	lines []timed
}

type timed struct {
	t    float64
	text string
}

func (b *logBuilder) text() string {
	sort.SliceStable(b.lines, func(i, j int) bool { return b.lines[i].t < b.lines[j].t })
	var sb strings.Builder
	for _, l := range b.lines {
		sb.WriteString(l.text)
	}
	return sb.String()
}

func newLog() *logBuilder {
	b := &logBuilder{}
	b.line(0, "COMBAT_LOG_VERSION,22,ADVANCED_LOG_ENABLED,1,BUILD_VERSION,9.9.9,PROJECT_ID,18")
	return b
}

func (b *logBuilder) line(t float64, text string) {
	min := int(t) / 60
	b.lines = append(b.lines, timed{t, fmt.Sprintf("11/29 12:%02d:%06.3f  %s\n", min, t-float64(min*60), text)})
}

// mine is the advanced block of the character with its mana.
func mine(mana, max int) string {
	return fmt.Sprintf("%s,0000000000000000,700,700,0,110,0,0,0,0,0,%d,%d,100,1.00,2.00,1,0.5,39", meGUID, mana, max)
}

const foeBlock = foeGUID + ",0000000000000000,700,700,0,100,0,0,0,0,0,0,0,0,1.00,2.00,1,0.5,29"

func (b *logBuilder) start(t float64, id int, name string) {
	b.line(t, fmt.Sprintf("SPELL_CAST_START,%s,%s,%s,0000000000000000,nil,0x80000000,0x80000000,%d,\"%s\",0x20",
		meGUID, meName, meFlags, id, name))
}

func (b *logBuilder) cast(t float64, id int, name string, mana int) {
	b.line(t, fmt.Sprintf("SPELL_CAST_SUCCESS,%s,%s,%s,%s,%s,%s,%d,\"%s\",0x20,%s",
		meGUID, meName, meFlags, foeGUID, foe, foeFlags, id, name, mine(mana, 1000)))
}

func (b *logBuilder) hit(t float64, id int, name string, amount int, periodic bool) {
	ev := "SPELL_DAMAGE"
	if periodic {
		ev = "SPELL_PERIODIC_DAMAGE"
	}
	b.line(t, fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%d,\"%s\",0x20,%s,%d,%d,-1,32,0,0,0,nil,nil,nil,ST",
		ev, meGUID, meName, meFlags, foeGUID, foe, foeFlags, id, name, foeBlock, amount, amount))
}

func (b *logBuilder) aura(t float64, ev string, id int, name string) {
	b.line(t, fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%d,\"%s\",0x20,DEBUFF",
		ev, meGUID, meName, meFlags, foeGUID, foe, foeFlags, id, name))
}

func (b *logBuilder) heal(t float64, id int, name string, amount, over int) {
	b.line(t, fmt.Sprintf("SPELL_HEAL,%s,%s,%s,%s,%s,%s,%d,\"%s\",0x2,%s,%d,%d,%d,0,nil",
		meGUID, meName, meFlags, meGUID, meName, meFlags, id, name, mine(900, 1000), amount, amount, over))
}

func (b *logBuilder) taken(t float64, amount int) {
	b.line(t, fmt.Sprintf("SWING_DAMAGE,%s,%s,%s,%s,%s,%s,%s,%d,%d,-1,1,0,0,0,nil,nil,nil,ST",
		foeGUID, foe, foeFlags, meGUID, meName, meFlags, mine(900, 1000), amount, amount))
}

// coachOfLog runs the coach on the log text. model may be nil.
func coachOfLog(t *testing.T, b *logBuilder, m *coachModel) map[string]any {
	t.Helper()
	path := filepath.Join(t.TempDir(), "WoWCombatLog-112926_120000.txt")
	if err := os.WriteFile(path, []byte(b.text()), 0o644); err != nil {
		t.Fatal(err)
	}
	log, err := collect(path)
	if err != nil {
		t.Fatal(err)
	}
	me := log.chars.values()[0]
	fights, _ := coachFights(log, me, fightsOf(me.events, Gap))
	res := coachOf("test.txt", log, me, fights, rotations.NewLabeler(sv.NewTable()), m, "")
	raw, err := res.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func allCoach(res map[string]any) map[string]any { return res["all"].(map[string]any) }

// lineOf is the first line of the coach of that kind, or nil.
func lineOf(c map[string]any, kind string) map[string]any {
	for _, f := range c["findings"].([]any) {
		if m := f.(map[string]any); m["kind"] == kind {
			return m
		}
	}
	return nil
}

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v (+-%v)", what, got, want, tol)
	}
}

// corruptionFight is a minute of Shadow Bolts and Corruption: the DoT runs out at 20.1 and is cast again at
// 28.0 after 8.4 s of nothing, and it is refreshed with 8.4 s left at 37.6.
func corruptionFight() *logBuilder {
	b := newLog()
	b.start(0, 686, "Shadow Bolt")
	b.cast(2.0, 686, "Shadow Bolt", 900)
	b.hit(2.0, 686, "Shadow Bolt", 200, false)
	b.cast(2.1, 172, "Corruption", 880)
	b.aura(2.1, "SPELL_AURA_APPLIED", 172, "Corruption")
	for t := 5.1; t < 20.2; t += 3 {
		b.hit(t, 172, "Corruption", 100, true)
	}
	b.aura(20.1, "SPELL_AURA_REMOVED", 172, "Corruption")
	for t := 3.6; t < 18; t += 2 { // back to back until 19.6
		b.start(t, 686, "Shadow Bolt")
		b.cast(t+2, 686, "Shadow Bolt", 800)
		b.hit(t+2, 686, "Shadow Bolt", 200, false)
	}
	b.cast(28.0, 172, "Corruption", 700)
	b.aura(28.0, "SPELL_AURA_APPLIED", 172, "Corruption")
	for t := 29.5; t < 36; t += 2 {
		b.start(t, 686, "Shadow Bolt")
		b.cast(t+2, 686, "Shadow Bolt", 600)
		b.hit(t+2, 686, "Shadow Bolt", 200, false)
	}
	for t := 31.0; t < 37.5; t += 3 {
		b.hit(t, 172, "Corruption", 100, true)
	}
	b.cast(37.6, 172, "Corruption", 500)
	b.aura(37.6, "SPELL_AURA_REFRESH", 172, "Corruption")
	for t := 39.1; t < 54; t += 2 {
		b.start(t, 686, "Shadow Bolt")
		b.cast(t+2, 686, "Shadow Bolt", 400)
		b.hit(t+2, 686, "Shadow Bolt", 200, false)
	}
	for t := 40.6; t < 56; t += 3 {
		b.hit(t, 172, "Corruption", 100, true)
	}
	b.aura(55.6, "SPELL_AURA_REMOVED", 172, "Corruption")
	return b
}

func TestCoachIdleGapsAndDoTUptime(t *testing.T) {
	res := coachOfLog(t, corruptionFight(), nil)
	c := allCoach(res)
	if res["unit"] != "dps" || res["model"] != false {
		t.Fatalf("unit %v, model %v", res["unit"], res["model"])
	}
	near(t, "seconds", c["seconds"].(float64), 55.6, 0.1)

	idle := lineOf(c, "idle")
	if idle == nil {
		t.Fatalf("no idle finding in %v", c["findings"])
	}
	near(t, "longest gap", idle["longest"].(float64), 8.4, 0.2)
	near(t, "gap starts", idle["at"].(float64), 19.6, 0.2)
	gaps := c["usage"].(map[string]any)["gaps"].([]any)
	if len(gaps) != 1 {
		t.Errorf("%d gaps, want 1: %v", len(gaps), gaps)
	}

	up := lineOf(c, "uptime")
	if up == nil || up["label"] != "Corruption" {
		t.Fatalf("no uptime finding for Corruption in %v", c["findings"])
	}
	// Up 2.1-20.1 and 28.0-55.6 of 55.6 s.
	near(t, "uptime", up["uptimePct"].(float64), (18+27.6)/55.6*100, 0.5)
	near(t, "down seconds", up["downSeconds"].(float64), 7.9, 0.5)

	clip := lineOf(c, "clip")
	if clip == nil {
		t.Fatalf("no clip finding in %v", c["findings"])
	}
	// 9.6 s into an 18 s DoT with 3 s ticks: two ticks left.
	if clip["lostTicks"].(float64) != 2 || clip["refreshes"].(float64) != 1 {
		t.Errorf("clip = %v, want 2 ticks lost in 1 refresh", clip)
	}

	// Ranked by what they cost, the first the most; no dot without a cost.
	last := math.Inf(1)
	for _, f := range c["findings"].([]any) {
		cost := f.(map[string]any)["cost"].(float64)
		if cost > last {
			t.Errorf("findings not ranked: %v", c["findings"])
		}
		last = cost
	}
	if n := len(c["findings"].([]any)); n > maxFindings {
		t.Errorf("%d findings, at most %d", n, maxFindings)
	}
	fights := res["fights"].([]any)
	if len(fights) != 1 || fights[0].(map[string]any)["n"].(float64) != 1 {
		t.Errorf("fights = %v", fights)
	}
}

func TestCoachWithoutIdleOrDebuffsIsQuiet(t *testing.T) {
	b := newLog()
	for t := 0.0; t < 30; t += 2 { // Shadow Bolt after Shadow Bolt
		b.start(t, 686, "Shadow Bolt")
		b.cast(t+2, 686, "Shadow Bolt", 900)
		b.hit(t+2, 686, "Shadow Bolt", 200, false)
	}
	c := allCoach(coachOfLog(t, b, nil))
	for _, f := range c["findings"].([]any) {
		if f.(map[string]any)["severity"] != "green" || f.(map[string]any)["cost"].(float64) != 0 {
			t.Errorf("a finding for a clean fight: %v", f)
		}
	}
	if lineOf(c, "idleOk") == nil {
		t.Errorf("no word that the casting went well: %v", c["findings"])
	}
	near(t, "busy", c["usage"].(map[string]any)["busyPct"].(float64), 100, 1)
}

// drainModel knows Drain Life as a five second channel and Shadow Bolt as a two second cast.
func drainModel() *coachModel {
	return &coachModel{
		numbers: map[int64]run.SpellNumbers{
			689: {SpellID: 689, BaseID: 689, Periodic: 750, Ticks: 5, CastSec: 5, GCDSec: 1.5, Channeled: true, Mana: 100},
			686: {SpellID: 686, BaseID: 686, DirectMin: 190, DirectMax: 210, CastSec: 2, GCDSec: 1.5, Mana: 100},
		},
		plans: map[string]*coachPlan{
			"quick": {key: "quick", steps: map[int64]planStep{}, filler: 50}, "standard": {key: "standard", steps: map[int64]planStep{}, filler: 50},
		},
	}
}

func TestCoachChannelCutShort(t *testing.T) {
	b := newLog()
	for i := 0; i < 3; i++ {
		t0 := float64(i) * 5.2
		b.cast(t0, 689, "Drain Life", 900)
		ticks := 5
		if i == 1 {
			ticks = 2 // the second channel is cut after two ticks by the next spell
		}
		for k := 1; k <= ticks; k++ {
			b.hit(t0+float64(k), 689, "Drain Life", 150, false)
		}
		if i == 1 {
			b.start(t0+2.1, 686, "Shadow Bolt")
			b.cast(t0+4.1, 686, "Shadow Bolt", 800)
			b.hit(t0+4.1, 686, "Shadow Bolt", 200, false)
		}
	}
	c := allCoach(coachOfLog(t, b, drainModel()))
	ch := lineOf(c, "channel")
	if ch == nil {
		t.Fatalf("no channel finding in %v", c["findings"])
	}
	if ch["lostTicks"].(float64) != 3 || ch["ticks"].(float64) != 12 || ch["fullTicks"].(float64) != 15 {
		t.Errorf("channel = %v, want 12 of 15 ticks, 3 lost", ch)
	}
	if ch["cost"].(float64) <= 0 {
		t.Errorf("a cut channel costs nothing: %v", ch)
	}
	// Priced as the ticks lost, less what the freed time does at the filler's rate: 3 x (150 - 1 x 50) over
	// the fight's length.
	secs := c["seconds"].(float64)
	near(t, "cost", ch["cost"].(float64), 300/secs, 0.2)
	rows := c["channels"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["lostCut"].(float64) != 3 {
		t.Errorf("channels = %v", rows)
	}
}

func TestCoachManaRunsDry(t *testing.T) {
	b := newLog()
	mana := 900
	for t0 := 0.0; t0 < 40; t0 += 2 {
		b.start(t0, 686, "Shadow Bolt")
		mana -= 100
		if mana < 20 {
			mana = 20
		}
		b.cast(t0+2, 686, "Shadow Bolt", mana)
		amount := 400 // twice a second of damage while the bar lasts, a wand's worth after it
		if t0+2 > 20 {
			amount = 100
		}
		b.hit(t0+2, 686, "Shadow Bolt", amount, false)
	}
	c := allCoach(coachOfLog(t, b, drainModel()))
	m := lineOf(c, "mana")
	if m == nil {
		t.Fatalf("no mana finding in %v", c["findings"])
	}
	near(t, "dry at", m["at"].(float64), 16, 3)
	if m["cost"].(float64) <= 0 {
		t.Errorf("running dry costs nothing: %v", m)
	}
	mm := c["mana"].(map[string]any)
	if mm["dryFights"].(float64) != 1 || mm["lowPct"].(float64) > 5 {
		t.Errorf("mana = %v", mm)
	}
	if mm["spent"] == nil || mm["spent"].(float64) <= 0 {
		t.Errorf("spent = %v: the model knows the cost", mm["spent"])
	}
}

func TestCoachHealerOverhealAndTank(t *testing.T) {
	b := newLog()
	for t0 := 0.0; t0 < 30; t0 += 3 {
		b.taken(t0, 300)
		b.heal(t0+1, 2061, "Flash Heal", 1000, 700)
	}
	b.taken(31, 300)
	c := allCoach(coachOfLog(t, b, nil))
	if c["unit"] != "hps" {
		t.Fatalf("unit %v, want hps", c["unit"])
	}
	o := lineOf(c, "overheal")
	if o == nil {
		t.Fatalf("no overheal finding in %v", c["findings"])
	}
	near(t, "overheal", o["overhealPct"].(float64), 70, 0.5)
	heal := c["heal"].(map[string]any)
	if heal["overheal"].(float64) != 7000 {
		t.Errorf("heal = %v", heal)
	}
	// What the character took is more than it dealt: the breakdown by source is there.
	taken := c["taken"].(map[string]any)
	src := taken["sources"].([]any)
	if len(src) != 1 || src[0].(map[string]any)["source"] != "melee" {
		t.Errorf("taken = %v", taken)
	}
	// Nothing to compare with the plan, no damage buffs: silently left out.
	if c["mana"] != nil && c["mana"].(map[string]any)["spent"] != nil {
		t.Errorf("mana spent without a model: %v", c["mana"])
	}
}

func TestCoachCastsAgainstPlan(t *testing.T) {
	m := drainModel()
	m.numbers[17962] = run.SpellNumbers{SpellID: 17962, BaseID: 17962, DirectMin: 500, DirectMax: 500, CastSec: 1.5,
		GCDSec: 1.5, Mana: 100}
	m.plans["standard"] = &coachPlan{key: "standard", filler: 100, order: []int64{17962, 686},
		steps: map[int64]planStep{
			17962: {spell: 17962, name: "Conflagrate", kind: "cooldown", perMin: 4, value: 60},
			686:   {spell: 686, name: "Shadow Bolt", kind: "filler", perMin: 20, value: 150},
		}}
	b := newLog()
	for t0 := 0.0; t0 < 60; t0 += 2 {
		b.start(t0, 686, "Shadow Bolt")
		b.cast(t0+2, 686, "Shadow Bolt", 900)
		b.hit(t0+2, 686, "Shadow Bolt", 200, false)
	}
	c := allCoach(coachOfLog(t, b, m))
	f := lineOf(c, "missing")
	if f == nil || f["label"] != "Conflagrate" {
		t.Fatalf("no finding for the cooldown that was never cast: %v", c["findings"])
	}
	// The plan has it four times a minute and it is worth 60 per second: all of it is lost.
	near(t, "cost", f["cost"].(float64), 60, 0.1)
	rows := c["casts"].([]any)
	if len(rows) != 2 || rows[1].(map[string]any)["perMin"].(float64) < 29 {
		t.Errorf("casts table = %v", rows)
	}
}

func TestCoachWholeLogAddsTheFights(t *testing.T) {
	b := corruptionFight()
	// A second fight, a minute later, of idle time only.
	for t0 := 120.0; t0 < 150; t0 += 2 {
		b.start(t0, 686, "Shadow Bolt")
		b.cast(t0+2, 686, "Shadow Bolt", 900)
		b.hit(t0+2, 686, "Shadow Bolt", 200, false)
	}
	res := coachOfLog(t, b, nil)
	fights := res["fights"].([]any)
	if len(fights) != 2 {
		t.Fatalf("%d fights, want 2", len(fights))
	}
	sum := 0.0
	for _, f := range fights {
		sum += f.(map[string]any)["coach"].(map[string]any)["seconds"].(float64)
	}
	near(t, "seconds of the log", allCoach(res)["seconds"].(float64), sum, 0.2)
	gaps := allCoach(res)["usage"].(map[string]any)["gaps"].([]any)
	if len(gaps) != 1 || gaps[0].(map[string]any)["fight"].(float64) != 1 {
		t.Errorf("the gap names its fight: %v", gaps)
	}
}

func TestCoachNoModelKeepsLogOnlyLines(t *testing.T) {
	res := coachOfLog(t, corruptionFight(), nil)
	c := allCoach(res)
	if lineOf(c, "missing") != nil || lineOf(c, "casts") != nil || c["plan"] != false {
		t.Errorf("plan lines without a plan: %v", c["findings"])
	}
	if c["channels"] == nil {
		t.Error("channels is null, want an empty list")
	}
}
