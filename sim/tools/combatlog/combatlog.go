package combatlog

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/internal/game"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/run"
	"github.com/kejith/wow-tools-forever/sim/tools/enginebundle"
	"github.com/kejith/wow-tools-forever/sim/tools/rotations"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

func clockOf(t float64) string {
	s := int64(pyMod(t, 86400))
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}

// FindLogs are the combat logs of the game folder, newest first.
func FindLogs(wow string) []string {
	paths := game.Glob(wow, "Logs", "WoWCombatLog*.txt")
	mtime := map[string]float64{}
	for _, p := range paths {
		mtime[p], _ = game.Mtime(p)
	}
	sort.SliceStable(paths, func(i, j int) bool { return mtime[paths[i]] > mtime[paths[j]] })
	return paths
}

// snapshotOf is the character's WoW Tools Forever snapshot, or nothing: the log itself does not say the level.
func snapshotOf(wow, name string) (*sv.Table, error) {
	files := game.FindChars(wow, name)
	if len(files) == 0 {
		return sv.NewTable(), nil
	}
	return upgrades.LoadChar(files[0])
}

// modelNumbers is combatlog.model_numbers: what the combat model says one cast of each known spell rank
// does, at the spell power given (the log's, which moves with the buffs) instead of the snapshot's, and at
// the character level given (the one the casts of the log show) instead of the snapshot's when level is not 0.
func modelNumbers(wow, name string, spellPower, level int64) (map[int64]run.SpellNumbers, error) {
	_, numbers, err := modelEngine(wow, name, spellPower, level)
	return numbers, err
}

// modelEngine starts the combat engine on the character's snapshot at the log's spell power (and level) and
// returns it with the per-rank numbers; the fight coach asks the same engine for the rotation plan.
func modelEngine(wow, name string, spellPower, level int64) (*enginebundle.Engine, map[int64]run.SpellNumbers, error) {
	atPower := func(c *sv.Table) {
		// The log's own buffs decide about Demonic Sacrifice (see sacrificeSchool): the snapshot's must not
		// add the +15% a second time.
		if buffs := c.Tab("character").Tab("buffs"); buffs != nil {
			kept := sv.NewList()
			for _, b := range buffs.Iter() {
				if t, ok := b.(*sv.Table); ok {
					if id, ok := sv.Num(t.Get("id")); ok && enginebundle.SacrificeBuffs[int(id)] != "" {
						continue
					}
				}
				kept.Set(kept.Len()+1, b)
			}
			c.Tab("character").Set("buffs", kept)
		}
		if level > 0 {
			c.Tab("character").Set("level", level)
		}
		schools := c.Tab("character").Tab("stats").Tab("spellDamage")
		if spellPower == 0 || schools.Len() == 0 {
			return
		}
		high := math.Inf(-1)
		for _, v := range schools.Values() {
			if f, ok := sv.Num(v); ok && f > high {
				high = f
			}
		}
		delta := float64(spellPower) - high
		for _, k := range schools.Keys() {
			f, _ := sv.Num(schools.Get(k))
			schools.Set(k, f+delta)
		}
	}
	setup, err := rotations.Character(wow, name, 60, -1, -1, atPower)
	if err != nil {
		return nil, nil, err
	}
	c := setup.C
	eng, err := setup.Start(enginebundle.DefaultMetric(c.Tab("character").Str("classFile"), enginebundle.SpecOf(c)), 0, nil)
	if err != nil {
		return nil, nil, err
	}
	if _, err := eng.Batch(nil, false); err != nil {
		return nil, nil, err
	}
	out := map[int64]run.SpellNumbers{}
	for _, n := range eng.Spells {
		out[int64(n.SpellID)] = n
	}
	return eng, out, nil
}

type buffRow struct {
	on    *event
	cover []span
}

// Demonic Sacrifice's buffs by the school they raise (Burning Shadow and Touch of Fire in Forever): the pet
// is traded for +15% damage of that school. The spell power in the log does not contain it.
var sacrificeBuffs = map[int64]int64{18789: 32, 18791: 4}

// sacrificeSchool is the school a Demonic Sacrifice buff raised for more than half of the time in fights,
// or 0.
func sacrificeSchool(rows *omap[int64, *buffRow], active float64) int64 {
	for _, b := range rows.values() {
		if school, ok := sacrificeBuffs[b.on.spell]; ok && active > 0 && covered(b.cover) > active/2 {
			return school
		}
	}
	return 0
}

// sacrificeBonus is the factor the model's numbers of a school get for the sacrificed pet.
const sacrificeBonus = 1.15

type auraKey struct {
	spell int64
	dst   string
}

// openLog reads the log (default: the newest of the game) and picks the character whose lines it keeps
// (default: the one with the most).
func openLog(wow, char, file string) (path string, log *logData, me *logChar, others []*logChar, err error) {
	path = file
	if path == "" {
		if logs := FindLogs(wow); len(logs) > 0 {
			path = logs[0]
		}
	}
	if st, err := os.Stat(path); path == "" || err != nil || !st.Mode().IsRegular() {
		return "", nil, nil, nil, errors.New(i18n.T("No combat log found. Type /combatlog in the game before the fight; " +
			"the game writes it to its Logs folder."))
	}
	log, err = collect(path)
	if err != nil {
		return "", nil, nil, nil, err
	}
	chars := log.chars.values()
	sort.SliceStable(chars, func(i, j int) bool { return len(chars[i].events) > len(chars[j].events) })
	if char != "" {
		// The app names a character by its key, "Name-Realm"; the log's name is cut at the dash (see collect).
		want, _, _ := strings.Cut(strings.ToLower(char), "-")
		var keep []*logChar
		for _, c := range chars {
			if strings.HasPrefix(strings.ToLower(c.name), want) {
				keep = append(keep, c)
			}
		}
		chars = keep
	}
	if len(chars) == 0 {
		return "", nil, nil, nil, errors.New(i18n.T("The combat log has no fights of this character."))
	}
	return path, log, chars[0], chars[1:], nil
}

// Compute is combatlog.compute: the evaluation of a combat log as plain data. file is the log to read
// (default: the newest of the game); model asks the combat engine for its numbers.
func Compute(wow, char, file string, gap float64, model bool) (*pyjson.Obj, error) {
	path, log, me, rest, err := openLog(wow, char, file)
	if err != nil {
		return nil, err
	}
	events := me.events
	spans := fightsOf(events, gap)

	snapshot, err := snapshotOf(wow, me.name)
	if err != nil {
		return nil, err
	}
	label := rotations.NewLabeler(snapshot)

	rows := newOmap[rowKey, *row]()
	var fights []*pyjson.Obj
	var fightSeconds, fightDamage, fightHealing []float64
	var fightKills []int64
	auras := newOmap[auraKey, *event]()
	buffs := newOmap[int64, *event]()      // the buffs up right now
	buffRows := newOmap[int64, *buffRow]() // per buff when it was up during the fights
	snapshotLevel, _ := snapshot.Tab("character").Num("level")
	level := snapshotLevel
	power := castPower(events, spans)
	numbers := map[int64]run.SpellNumbers{}
	modelError := ""
	modelPower := int64(0)
	if len(power) > 0 {
		modelPower = pyfmt.RoundInt(pyfmt.Median(power))
	}
	levelFromCasts := false
	if model {
		if n, err := modelNumbers(wow, me.name, modelPower, 0); err != nil {
			modelError = err.Error()
		} else {
			numbers = n
			// The snapshot is of today's character, the log may be from earlier: the ranks it casts say how
			// high the level was at least. The model and the levels of the enemies then use that level.
			if seen := LevelOfCasts(events, n); seen > 0 && snapshotLevel > 0 && float64(seen) < snapshotLevel {
				if n2, err := modelNumbers(wow, me.name, modelPower, int64(seen)); err != nil {
					modelError = err.Error()
					numbers = map[int64]run.SpellNumbers{}
				} else {
					numbers, level, levelFromCasts = n2, float64(seen), true
				}
			}
		}
	}
	type hitCount struct{ casts, misses int64 }
	byDelta := map[int64]*hitCount{} // casts on enemies and how many missed, by the enemy's level above
	coverRow := func(on *event, a, b float64) {
		x := *on
		x.kind = ""
		r := add(rows, &x)
		r.cover = append(r.cover, span{a, b})
	}
	coverBuff := func(on *event, a, b float64) {
		br := buffRows.setdefault(on.spell, &buffRow{on: on})
		br.cover = append(br.cover, span{a, b})
	}
	i := 0
	for _, sp := range spans {
		start, end := sp.a, sp.b
		var mine []*event
		for i < len(events) && events[i].t <= end {
			e := events[i]
			i++
			// Debuffs are followed outside the fights too: one may be older than the fight it works in.
			switch e.kind {
			case "aura+":
				auras.setdefault(auraKey{e.spell, e.dst}, e)
			case "aura-":
				if on, ok := auras.pop(auraKey{e.spell, e.dst}); ok && e.t > start {
					coverRow(on, math.Max(on.t, start), e.t)
				}
			case "buff+":
				buffs.setdefault(e.spell, e)
			case "buff-":
				if on, ok := buffs.pop(e.spell); ok && e.t > start {
					coverBuff(on, math.Max(on.t, start), e.t)
				}
			}
			if e.t >= start {
				mine = append(mine, e)
			}
		}
		for _, on := range buffs.values() {
			coverBuff(on, math.Max(on.t, start), end)
		}
		for _, key := range append([]auraKey(nil), auras.keys...) { // still up when the fight ends
			on := auras.m[key]
			if on.t < start-stale {
				auras.pop(key)
			} else {
				coverRow(on, math.Max(on.t, start), end)
			}
		}
		fRows := newOmap[rowKey, *row]()
		enemies := newOmap[string, string]()
		var mana, hp []float64
		var casts []any
		taken := 0.0
		for _, e := range mine {
			k := e.kind
			switch k {
			case "aura+", "aura-", "buff+", "buff-", "start":
				continue
			case "taken":
				taken += e.amount
				continue
			}
			add(rows, e)
			add(fRows, e)
			if (k == "damage" || k == "miss") && e.hostile {
				enemies.setdefault(e.dst, e.dstName)
			}
			if lv, ok := log.levels[e.dst]; e.hostile && e.pet == "" && level != 0 && ok {
				d := lv - int64(level)
				hc := byDelta[d]
				if hc == nil {
					hc = &hitCount{}
					byDelta[d] = hc
				}
				if k == "cast" {
					hc.casts++
				} else if k == "miss" && !e.periodic && !notAMiss[e.how] {
					hc.misses++
				}
			}
			if k == "cast" {
				if e.manaMax != 0 {
					mana = append(mana, e.mana/e.manaMax*100)
				}
				if e.hpMax != 0 {
					hp = append(hp, e.hp/e.hpMax*100)
				}
				target := ""
				if e.hostile {
					target = e.dstName
				}
				var manaPct, healthPct any
				if e.manaMax != 0 {
					manaPct = pyfmt.RoundInt(mana[len(mana)-1])
				}
				if e.hpMax != 0 {
					healthPct = pyfmt.RoundInt(hp[len(hp)-1])
				}
				casts = append(casts, pyjson.New("t", pyfmt.Round(e.t-start, 1), "spellId", e.spell,
					"label", label(int(e.spell), e.name, 0), "target", target, "manaPct", manaPct,
					"healthPct", healthPct))
			}
		}
		seconds := math.Max(end-start, 1.0)
		var dmg, heal []float64
		for _, r := range fRows.values() {
			dmg = append(dmg, r.damage)
			heal = append(heal, r.healing)
		}
		damage := pyfmt.Sum(dmg...)
		anyHealing := false
		for _, h := range heal {
			anyHealing = anyHealing || h != 0
		}
		if damage == 0 && !anyHealing {
			continue
		}
		var deltas []int64
		for _, g := range enemies.keys {
			if lv, ok := log.levels[g]; ok && level != 0 {
				deltas = append(deltas, lv-int64(level))
			}
		}
		merge(fRows)
		var boss *encounter
		for _, x := range log.encounters {
			xEnd := x.start
			if x.ended && x.end != 0 {
				xEnd = x.end
			}
			if x.start <= end && xEnd >= start {
				boss = x
				break
			}
		}
		encounterName := ""
		if boss != nil {
			encounterName = boss.name
		}
		names := map[string]bool{}
		var targets []string
		for _, n := range enemies.values() {
			if !names[n] {
				names[n] = true
				targets = append(targets, n)
			}
		}
		sort.Strings(targets)
		kills := int64(0)
		for _, g := range enemies.keys {
			for _, t := range log.deaths[g] {
				if start <= t && t <= end+2 {
					kills++
					break
				}
			}
		}
		var levelDelta any
		if len(deltas) > 0 {
			high := deltas[0]
			for _, d := range deltas[1:] {
				if d > high {
					high = d
				}
			}
			levelDelta = high
		}
		type fightSpell struct {
			obj  *pyjson.Obj
			sort int64
		}
		var fspells []fightSpell
		healing := pyfmt.Sum(func() []float64 {
			var h []float64
			for _, r := range fRows.values() {
				h = append(h, r.healing)
			}
			return h
		}()...)
		for _, r := range fRows.values() {
			if r.casts == 0 && r.damage == 0 && r.healing == 0 && r.mana == 0 {
				continue
			}
			d, h := pyfmt.RoundInt(r.damage), pyfmt.RoundInt(r.healing)
			fspells = append(fspells, fightSpell{pyjson.New("spellId", r.spellID,
				"label", label(int(r.spellID), r.name, 0), "pet", r.pet, "casts", r.casts, "damage", d,
				"healing", h, "mana", pyfmt.RoundInt(r.mana)), -(d + h)})
		}
		sort.SliceStable(fspells, func(a, b int) bool { return fspells[a].sort < fspells[b].sort })
		spellList := make([]any, len(fspells))
		for j, s := range fspells {
			spellList[j] = s.obj
		}
		pct := func(xs []float64, pick func([]float64) float64) any {
			if len(xs) == 0 {
				return nil
			}
			return pyfmt.RoundInt(pick(xs))
		}
		first := func(xs []float64) float64 { return xs[0] }
		lastOf := func(xs []float64) float64 { return xs[len(xs)-1] }
		low := func(xs []float64) float64 {
			m := xs[0]
			for _, x := range xs[1:] {
				m = math.Min(m, x)
			}
			return m
		}
		shown := casts
		if len(shown) > maxTimeline {
			shown = shown[:maxTimeline]
		}
		more := len(casts) - maxTimeline
		if more < 0 {
			more = 0
		}
		secRounded := pyfmt.Round(seconds, 1)
		damageRounded := pyfmt.RoundInt(damage)
		healingRounded := pyfmt.RoundInt(healing)
		fightSeconds = append(fightSeconds, secRounded)
		fightDamage = append(fightDamage, float64(damageRounded))
		fightHealing = append(fightHealing, float64(healingRounded))
		fightKills = append(fightKills, kills)
		if targets == nil {
			targets = []string{}
		}
		fights = append(fights, pyjson.New("encounter", encounterName, "n", len(fights)+1, "start", clockOf(start),
			"seconds", secRounded, "enemies", enemies.len(), "targets", targets, "levelDelta", levelDelta,
			"kills", kills, "damage", damageRounded, "dps", pyfmt.Round(damage/seconds, 1),
			"healing", healingRounded, "taken", pyfmt.RoundInt(taken),
			"manaStartPct", pct(mana, first), "manaEndPct", pct(mana, lastOf), "manaLowPct", pct(mana, low),
			"healthLowPct", pct(hp, low), "spells", spellList, "casts", shown, "moreCasts", more))
	}

	active := pyfmt.Sum(fightSeconds...)
	sacSchool := sacrificeSchool(buffRows, active)
	merge(rows)
	ends := channels(events, spans, log.deaths, numbers)
	total := pyfmt.Sum(fightDamage...)
	stats := snapshot.Tab("character").Tab("stats")
	spellHit, _ := stats.Num("spellHit")
	if snapshot.Len() > 0 { // the sheet's number is without the gear's hit rating (enginebundle.Gear)
		_, totals := upgrades.EquippedStats(snapshot, nil)
		spellHit += totals["hit"]
	}
	var deltas []int64
	for d := range byDelta {
		deltas = append(deltas, d)
	}
	sort.Slice(deltas, func(a, b int) bool { return deltas[a] < deltas[b] })
	hit := []any{}
	for _, d := range deltas {
		v := byDelta[d]
		if v.casts == 0 {
			continue
		}
		var modelMiss any
		if snapshot.Len() > 0 && d <= 3 {
			modelMiss = math.Max(upgrades.MinMiss, upgrades.SpellMiss[int(min(max(d, 0), 3))]-spellHit)
		}
		hit = append(hit, pyjson.New("levelDelta", d, "casts", v.casts, "misses", v.misses,
			"missPct", pyfmt.Round(float64(v.misses)/float64(v.casts)*100, 1), "modelMissPct", modelMiss))
	}

	type spellOut struct {
		obj  *pyjson.Obj
		sort int64
	}
	var spells []spellOut
	crits := stats.Tab("spellCrit")
	for _, r := range rows.values() {
		var m *run.SpellNumbers
		if r.pet == "" {
			if n, ok := numbers[r.spellID]; ok {
				if sacSchool != 0 && r.school == sacSchool { // the model's numbers are those of the sheet
					n.DirectMin *= sacrificeBonus
					n.DirectMax *= sacrificeBonus
					n.Periodic *= sacrificeBonus
				}
				m = &n
			}
		}
		f := finish(r, active, m)
		if f.casts == 0 && f.damage == 0 && f.healing == 0 && f.mana == 0 && f.selfDamage == 0 {
			continue
		}
		out := f.obj
		out.Set("label", label(int(f.spellID), f.name, 0))
		if total != 0 {
			out.Set("sharePct", pyfmt.Round(float64(f.damage)/total*100, 1))
		} else {
			out.Set("sharePct", 0.0)
		}
		if crit := crits.Get(schools[f.school]); crit != nil && f.pet == "" {
			if c, ok := sv.Num(crit); ok {
				out.Set("sheetCritPct", pyfmt.Round(c, 1))
			}
		}
		if c, ok := ends[f.spellID]; ok && f.pet == "" {
			out.Set("channel", c.obj())
		}
		spells = append(spells, spellOut{out, -(f.damage + f.healing)})
	}
	sort.SliceStable(spells, func(a, b int) bool { return spells[a].sort < spells[b].sort })
	spellList := make([]any, len(spells))
	for j, s := range spells {
		spellList[j] = s.obj
	}

	type buffOut struct {
		obj    *pyjson.Obj
		uptime float64
		name   string
	}
	var buffList []buffOut
	for _, b := range buffRows.values() {
		c := covered(b.cover)
		if active == 0 || c <= 0 {
			continue
		}
		up := pyfmt.Round(c/active*100, 1)
		buffList = append(buffList, buffOut{pyjson.New("spellId", b.on.spell, "name", b.on.name, "own", b.on.own,
			"uptimePct", up), up, b.on.name})
	}
	sort.SliceStable(buffList, func(a, b int) bool {
		if buffList[a].uptime != buffList[b].uptime {
			return buffList[a].uptime > buffList[b].uptime
		}
		return buffList[a].name < buffList[b].name
	})
	buffObjs := make([]any, len(buffList))
	for j, b := range buffList {
		buffObjs[j] = b.obj
	}

	modified, _ := game.Mtime(path)
	others := []any{}
	for _, c := range rest {
		others = append(others, c.name)
	}
	var spellPower any
	if len(power) > 0 {
		lo, hi := power[0], power[0]
		for _, p := range power[1:] {
			lo, hi = math.Min(lo, p), math.Max(hi, p)
		}
		spellPower = pyjson.New("low", pyfmt.RoundInt(lo), "high", pyfmt.RoundInt(hi))
	}
	var sheetSpellDamage any
	if sd := stats.Tab("spellDamage"); sd.Len() > 0 {
		sheetSpellDamage = sd
	}
	var modelSpellPower any
	if len(numbers) > 0 && modelPower != 0 {
		modelSpellPower = modelPower
	}
	var levelOut any
	if level != 0 {
		levelOut = snapshot.Tab("character").Get("level")
		if levelFromCasts {
			levelOut = int64(level)
		}
	}

	totalDPS := any(0.0)
	if active != 0 {
		totalDPS = pyfmt.Round(total/active, 1)
	}
	totalHealing := int64(0)
	for _, h := range fightHealing {
		totalHealing += int64(h)
	}
	totalKills := int64(0)
	for _, k := range fightKills {
		totalKills += k
	}
	fightList := make([]any, len(fights))
	for j, f := range fights {
		fightList[j] = f
	}
	result := pyjson.New(
		"file", filepath.Base(path), "modified", modified,
		"started", clockOf(log.first), "seconds", pyfmt.RoundInt(log.last-log.first),
		"lines", log.lines, "version", log.version, "advanced", log.advanced, "build", log.build,
		"name", me.name, "level", levelOut, "others", others,
		"spellPower", spellPower, "sheetSpellDamage", sheetSpellDamage, "modelSpellPower", modelSpellPower,
		"total", pyjson.New("fights", len(fights), "seconds", pyfmt.Round(active, 1),
			"damage", pyfmt.RoundInt(total), "dps", totalDPS, "healing", totalHealing, "kills", totalKills),
		"spells", spellList, "hit", hit, "fights", fightList,
		// Buffs the log saw start (one that was up before the log began is not in it).
		"buffs", buffObjs, "model", len(numbers) > 0, "modelError", modelError)
	if levelFromCasts { // only when it applies: the other results keep their shape
		result.Set("levelFromCasts", pyjson.New("snapshot", int64(snapshotLevel), "fromCasts", int64(level)))
	}
	return result, nil
}

// castPower is the spell power the log shows on the player's casts in the fights, one value per cast.
func castPower(events []*event, spans []span) []float64 {
	var power []float64
	i := 0
	for _, sp := range spans {
		for i < len(events) && events[i].t <= sp.b {
			if e := events[i]; e.t >= sp.a && e.kind == "cast" && e.hpMax != 0 {
				power = append(power, e.power)
			}
			i++
		}
	}
	return power
}

// minRankLevel is the lowest level a rank must be learned at to tell the character's level: the starter ranks
// (Shadow Bolt 1, Life Tap 1, Corruption 1) are cast at every level, so a log of a level 60 who only cast
// them would pass for one of level 4.
const minRankLevel = 10

// LevelOfCasts is the character level the player's own casts show: the highest level a spell rank was
// learned at among the spells cast (ranks learned below minRankLevel do not count), as the model's numbers
// know them; 0 when no cast tells. It is a lower bound of the level at the time: the character may have been
// a few levels past the rank, or have cast an old rank on purpose (downranking), but not the other way round.
func LevelOfCasts(events []*event, numbers map[int64]run.SpellNumbers) int {
	seen := 0
	for _, e := range events {
		if e.kind != "cast" || e.pet != "" {
			continue
		}
		if n, ok := numbers[e.spell]; ok && n.Level >= minRankLevel && n.Level > seen {
			seen = n.Level
		}
	}
	return seen
}
