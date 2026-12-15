package run

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/classes/warlock"
	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/talents"
)

// Session holds the prepared character, catalog, rotations and baseline of
// one engine run so callers making several batches in-process (upgrades,
// consumables) avoid rebuilding the catalog, re-solving all rotations, and
// re-running baseline Monte-Carlo on every batch.
type Session struct {
	in          Input
	cat         *catalog.Catalog
	st          *engine.State
	talentMods  engine.Mods // talent + class self-buff mods without item set bonuses
	fight       engine.Fight
	metric      string
	scoreMetric string
	rots        [][]engine.Action
	actions     []engine.Action
	baseline    engine.Metrics
	mcBase      *engine.MCStats
	baseOut     Output
}

// Prepare builds the catalog, decodes talents, picks the best baseline
// rotation and (when Method == "montecarlo") runs baseline Monte-Carlo once.
func Prepare(in Input) (*Session, Output) {
	out := Output{Engine: Version}
	if !Supported(in.Character.ClassFile) {
		out.Error = fmt.Sprintf("class %s is not modeled yet", in.Character.ClassFile)
		return nil, out
	}
	if in.Method != "" && in.Method != "expectation" && in.Method != "montecarlo" {
		out.Error = fmt.Sprintf("unknown method %q", in.Method)
		return nil, out
	}

	cat, err := catalog.Build(in.CacheDir, in.Build, in.Locale, in.Character.ClassFile)
	if err != nil {
		out.Error = err.Error()
		return nil, out
	}

	prepareClass(in.Character.ClassFile, cat)

	ranks := map[int]int{}
	for id, rank := range in.Character.Talents {
		var n int
		if _, err := fmt.Sscanf(id, "%d", &n); err == nil {
			ranks[n] = rank
		}
	}
	talentMods, talentInfos, err := talents.Decode(cat, ranks)
	if err != nil {
		out.Error = err.Error()
		return nil, out
	}
	mods := talentMods.Clone()
	setInfos := talents.DecodeSetBonuses(cat, in.Character.SetBonusSpells, &mods)
	mods.Procs = append(mods.Procs, in.Character.Procs...)
	mods.OnUse = append(mods.OnUse, in.Character.OnUse...)

	st := buildState(in.Character, mods)
	if base := baseManaFromCosts(cat, st, in.Character.SpellCosts); base > 0 {
		st.BaseMana = base
	}

	known := map[int]bool{}
	if len(in.Character.Spellbook) > 0 {
		for _, id := range in.Character.Spellbook {
			known[id] = true
		}
		for id, rank := range ranks { // talent casts are known even if a scan missed them
			if rank > 0 && cat.Spells[id] != nil {
				known[id] = true
			}
		}
		out.SpellbookSource = "export"
	} else {
		known = cat.AssumedSpellbook(in.Character.Level, ranks)
		out.SpellbookSource = "assumed"
	}

	metric := in.Metric
	if metric == "" {
		metric = DefaultMetric(in.Character.ClassFile, in.Character.SpecOverride)
	}
	if !metricAllowed(in.Character.ClassFile, metric) {
		out.Error = fmt.Sprintf("metric %s is not modeled for %s", metric, in.Character.ClassFile)
		return nil, out
	}
	out.Spec = in.Character.SpecOverride

	fight := in.Fight
	if fight.Seconds <= 0 {
		fight.Seconds = 60
	}
	if h, ok := classRegistry[in.Character.ClassFile]; ok && fight.ExecuteShare <= 0 {
		fight.ExecuteShare = h.executeShare
	}
	standard := fight // as asked, with automatic kills still automatic
	fight = resolveKills(fight, metric)
	out.Fight = &fight
	out.Spells = spellNumbers(cat, known, st, engine.NewTarget(in.Character.Level, fight.TargetDelta))
	if len(in.Buffs) > 0 {
		st = st.ApplyDelta(in.Buffs)
		out.Buffs = in.Buffs
	}

	// Self buffs and active class DPS cooldowns registered per class.
	support := map[int]string{} // spell id -> coverage reason
	if h, ok := classRegistry[in.Character.ClassFile]; ok {
		if h.selfBuffs != nil {
			h.selfBuffs(cat, known, in.Character.Level, st, &talentMods, support)
		}
		for _, eff := range h.cooldowns {
			if !known[eff.SpellID] {
				continue
			}
			st.Mods.OnUse = append(st.Mods.OnUse, eff)
			talentMods.OnUse = append(talentMods.OnUse, eff)
			support[eff.SpellID] = "cooldown"
		}
	}

	if in.Character.ClassFile == "WARLOCK" && engine.IsSacrifice(fight.PetKind) {
		support[demonicSacrificeTalent] = "sacrifice" // the talent is in the numbers: no pet, the school's +15%
	}

	if in.HealTable {
		lockouts := map[int]float64{}
		sources, _ := classHealSources(in.Character.ClassFile, cat, known, in.Character.Level, 1)
		for _, src := range sources {
			if src.Action.CycleSec > 0 {
				lockouts[src.Action.Spell.ID] = src.Action.CycleSec
			}
		}
		if t := healTable(cat, known, st, fight, lockouts); len(t.Rows) > 0 {
			out.HealTable = t
		}
	}
	if in.DamageTable {
		if t := damageTable(cat, known, st, fight); len(t.Rows) > 0 {
			out.DamageTable = t
		}
	}
	if in.Situations && metric == "dps" {
		var tap *engine.Spell
		if in.Character.ClassFile == "WARLOCK" {
			tap = cat.BestRank(warlock.LifeTap, known, in.Character.Level)
		}
		out.Situations = damageSituations(in.Character.ClassFile, cat, known, st, standard, tap)
		out.GroupRotations = groupDamageSituations(in.Character.ClassFile, cat, known, st, standard, tap, out.Situations)
	} else if in.Situations {
		out.Situations = healSituations(in.Character.ClassFile, cat, known, st, standard)
	}

	rots := rotations(in.Character.ClassFile, in.Character.SpecOverride, metric, cat, known, in.Character.Level)
	if len(rots) == 0 {
		out.Error = "no castable rotation: the spellbook has none of the modeled spells"
		return nil, out
	}
	scoreMetric := metric
	if metric == "ttoom" {
		scoreMetric = "hps"
	}
	type scored struct {
		actions []engine.Action
		filler  *engine.Spell
		variant string // what the rotation casts besides the filler
		score   float64
	}
	all := make([]scored, len(rots))
	for i, r := range rots {
		m := engine.Evaluate(st, fight, r, scoreMetric)
		var filler *engine.Spell
		variant := ""
		for _, a := range r {
			switch {
			case a.Kind == "heal" || a.Kind == "filler":
				filler = a.Spell
			case a.Spell != nil && a.Kind != "proc_cast":
				variant += fmt.Sprintf("%s%d,", a.Kind, a.Spell.ID)
			}
		}
		all[i] = scored{r, filler, variant, m.Value}
	}
	best := 0
	for i, s := range all {
		if s.score > all[best].score {
			best = i
		}
	}
	actions := all[best].actions
	if len(rots) > 1 && scoreMetric == "hps" {
		chosen := all[best].filler
		same := all[best].variant
		tgt := engine.NewTarget(in.Character.Level, fight.TargetDelta)
		for i, s := range all {
			if s.filler == nil || s.variant != same {
				continue
			}
			sh := engine.Shape(s.filler, st, tgt)
			o := HealOption{
				SpellID: s.filler.ID, Name: s.filler.Name, Rank: cat.RankNumber(s.filler.ID),
				HealPerCast: sh.SampleDirect(nil), ManaPerCast: sh.ManaCost, CastSec: sh.ExecuteSec,
				HPSSustained: s.score, Chosen: i == best,
				BonusLossPct: bonusLossPct(st.Level, s.filler),
			}
			if o.ManaPerCast > 0 {
				o.HealPerMana = o.HealPerCast / o.ManaPerCast
			}
			if o.CastSec > 0 {
				o.HPSThroughput = o.HealPerCast / o.CastSec
			}
			out.HealOptions = append(out.HealOptions, o)
		}
		sort.Slice(out.HealOptions, func(i, j int) bool {
			return out.HealOptions[i].HPSSustained > out.HealOptions[j].HPSSustained
		})

		naive := -1
		if chosen != nil {
			bestSame, bestOther := -1, -1
			for i, s := range all {
				if s.filler == nil || s.filler.ID == chosen.ID || s.variant != same {
					continue
				}
				if cat.BaseOf[s.filler.ID] == cat.BaseOf[chosen.ID] {
					if bestSame < 0 || cat.RankNumber(s.filler.ID) > cat.RankNumber(all[bestSame].filler.ID) {
						bestSame = i
					}
				} else if bestOther < 0 || s.filler.Levels.Base > all[bestOther].filler.Levels.Base {
					bestOther = i
				}
			}
			if bestSame >= 0 && cat.RankNumber(all[bestSame].filler.ID) > cat.RankNumber(chosen.ID) {
				naive = bestSame
			} else if bestOther >= 0 && all[bestOther].filler.Levels.Base > chosen.Levels.Base {
				naive = bestOther
			}
		}
		if naive >= 0 && all[naive].score > 0 && all[best].score > all[naive].score {
			n := all[naive].filler
			out.Downrank = &Downrank{
				SpellID: chosen.ID, Name: chosen.Name, Rank: cat.RankNumber(chosen.ID),
				InsteadID: n.ID, InsteadName: n.Name, InsteadRank: cat.RankNumber(n.ID),
				GainPct: (all[best].score - all[naive].score) / all[naive].score * 100,
			}
		}
	}

	// Coverage: what became of every known spell and every talent.
	tried := map[int]float64{} // spell id -> the best score of a candidate that casts it
	for _, s := range all {
		for _, a := range s.actions {
			if a.Spell == nil || a.Kind == "mana" || a.Kind == "proc_cast" {
				continue
			}
			if old, ok := tried[a.Spell.ID]; !ok || s.score > old {
				tried[a.Spell.ID] = s.score
			}
		}
	}

	baseline := engine.Evaluate(st, fight, actions, metric)
	// A spell that trades health for mana (Dark Sacrifice) is cast on demand:
	// used when the baseline needed it, else idle with the reason.
	unused := map[int]string{} // spell id -> why the rotation does not cast it
	for _, a := range actions {
		if a.Kind != "mana" || a.Spell == nil {
			continue
		}
		cast := false
		for _, row := range baseline.Breakdown {
			cast = cast || (row.Kind == "mana" && row.SpellID == a.Spell.ID)
		}
		// Only a spell with a health cost trades health for mana (Dark
		// Sacrifice); Evocation, Innervate and Mana Tide Totem cost time.
		trades := a.HealthCost != nil
		switch {
		case cast && trades:
			support[a.Spell.ID] = "regen"
		case cast:
			support[a.Spell.ID] = "manacd"
		case baseline.ManaSpentPS <= baseline.ManaBudgetPS && trades:
			unused[a.Spell.ID] = "notneeded"
		case baseline.ManaSpentPS <= baseline.ManaBudgetPS:
			unused[a.Spell.ID] = "manaspare"
		case trades:
			unused[a.Spell.ID] = "notworth"
		default:
			unused[a.Spell.ID] = "mananotworth"
		}
	}
	for _, row := range baseline.Breakdown {
		if row.Kind == "proc_cast" && row.SpellID != 0 {
			support[row.SpellID] = "rotation"
		}
	}
	for _, sp := range classAreaSpells(in.Character.ClassFile, cat, known, in.Character.Level) {
		if _, ok := tried[sp.ID]; !ok {
			unused[sp.ID] = "area"
		}
	}
	out.Coverage = coverage(cat, known, in.Character.Level, metric, actions, tried, support, unused, ranks, talentInfos,
		setInfos, baseline.KillBuffPct)
	out.Coverage.Candidates = len(all)

	for i := range baseline.Breakdown { // rank numbers for the labels ("Heal (Rank 2)")
		row := &baseline.Breakdown[i]
		if row.Kind == "lifetap" { // the spell's own name and rank where the book has it
			for id, reason := range support {
				if reason == "regen" || reason == "manacd" {
					row.SpellID, row.Label = id, cat.Spells[id].Name
				}
			}
		}
		if row.SpellID != 0 {
			row.Rank = cat.RankNumber(row.SpellID)
		}
	}
	sess := &Session{
		in: in, cat: cat, st: st, talentMods: talentMods, fight: fight, metric: metric, scoreMetric: scoreMetric,
		rots: rots, actions: actions, baseline: baseline, baseOut: out,
	}
	if in.Method == "montecarlo" {
		seed := in.Seed
		if seed == 0 {
			seed = 1
		}
		mc := engine.RunMC(st, fight, actions, metric, in.Iterations, seed)
		sess.mcBase = &mc
		sess.baseline.MC = &mc
		sess.baseline.Value = mc.Mean
	}
	b := sess.baseline
	sess.baseOut.Baseline = &b
	return sess, sess.baseOut
}

// evalSignature returns a canonical string key for an evaluation (stat delta +
// any active set bonus spell changes) so identical evaluations in one batch are
// evaluated only once.
func evalSignature(d map[string]float64, hasSetChange bool, setSpells []int,
	hasProcChange bool, procs []engine.ProcEffect, onUse []engine.OnUseEffect, weapons *WeaponSwap) string {
	var b []byte
	if weapons != nil {
		for _, w := range []*engine.Weapon{weapons.MainHand, weapons.OffHand} {
			if w == nil {
				b = append(b, "W-;"...)
			} else {
				b = fmt.Appendf(b, "W%.6g:%.6g:%.6g:%.6g:%.6g;", w.Min, w.Max, w.Speed, w.NormSpeed, w.DPS)
			}
		}
	}
	if len(d) > 0 {
		keys := make([]string, 0, len(d))
		for k, v := range d {
			if v != 0 {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for i, k := range keys {
			if i > 0 {
				b = append(b, ';')
			}
			b = append(b, k...)
			b = append(b, '=')
			b = fmt.Appendf(b, "%.12g", d[k])
		}
	}
	if hasSetChange {
		b = append(b, '|')
		if len(setSpells) > 0 {
			ids := append([]int(nil), setSpells...)
			sort.Ints(ids)
			for i, id := range ids {
				if i > 0 {
					b = append(b, ',')
				}
				b = fmt.Appendf(b, "%d", id)
			}
		}
	}
	if hasProcChange {
		b = append(b, '#', 'P')
		for _, p := range procs {
			b = fmt.Appendf(b, ",%d:%s:%.4g:%.4g:%.4g", p.SpellID, p.Name, p.ChancePct, p.PPM, p.DamageBonus)
		}
		b = append(b, '#', 'U')
		for _, u := range onUse {
			b = fmt.Appendf(b, ",%d:%s:%.4g:%.4g:%.4g", u.SpellID, u.Name, u.CooldownSec, u.DurationSec, u.HastePct)
		}
	}
	return string(b)
}

func (s *Session) stateFor(delta map[string]float64, hasSetChange bool, setSpells []int,
	hasProcChange bool, procs []engine.ProcEffect, onUse []engine.OnUseEffect, weapons *WeaponSwap) *engine.State {
	st := s.st
	if weapons != nil && (weapons.MainHand != nil || weapons.OffHand != nil) {
		cp := *st
		if weapons.MainHand != nil {
			cp.MainHand = *weapons.MainHand
		}
		if weapons.OffHand != nil {
			cp.OffHand = *weapons.OffHand
		}
		st = &cp
	}
	if hasSetChange || hasProcChange {
		cp := *st
		m := s.talentMods.Clone()
		sets := s.in.Character.SetBonusSpells
		if hasSetChange {
			sets = setSpells
		}
		talents.DecodeSetBonuses(s.cat, sets, &m)
		if hasProcChange {
			m.Procs = append(m.Procs, procs...)
			m.OnUse = append(m.OnUse, onUse...)
		} else {
			m.Procs = append(m.Procs, s.in.Character.Procs...)
			m.OnUse = append(m.OnUse, s.in.Character.OnUse...)
		}
		cp.Mods = m
		st = &cp
	}
	if len(delta) > 0 {
		st = st.ApplyDelta(delta)
	}
	return st
}

// Eval evaluates one batch of deltas against the prepared session. Identical
// deltas are deduplicated; Monte-Carlo refinement skips NoMC evaluations.
func (s *Session) Eval(evals []Evaluation, reoptimize bool) Output {
	out := s.baseOut
	b := s.baseline
	out.Baseline = &b
	out.Results = make(map[string]Result, len(evals))
	if len(evals) == 0 {
		return out
	}

	// Deduplicate identical stat deltas + set bonus changes so items with
	// identical relevant stats are evaluated once.
	type uniqueEval struct {
		delta         map[string]float64
		hasSetChange  bool
		setSpells     []int
		hasProcChange bool
		procs         []engine.ProcEffect
		onUse         []engine.OnUseEffect
		weapons       *WeaponSwap
		res           Result
		best          []engine.Action
	}
	sigIdx := make(map[string]int, len(evals))
	uniques := make([]uniqueEval, 0, len(evals))
	evToUniq := make([]int, len(evals))
	for i, ev := range evals {
		sig := evalSignature(ev.Delta, ev.HasSetChange, ev.SetBonusSpells, ev.HasProcChange, ev.Procs, ev.OnUse, ev.Weapons)
		if idx, ok := sigIdx[sig]; ok {
			evToUniq[i] = idx
			continue
		}
		idx := len(uniques)
		sigIdx[sig] = idx
		evToUniq[i] = idx
		uniques = append(uniques, uniqueEval{
			delta: ev.Delta, hasSetChange: ev.HasSetChange, setSpells: ev.SetBonusSpells,
			hasProcChange: ev.HasProcChange, procs: ev.Procs, onUse: ev.OnUse, weapons: ev.Weapons,
		})
	}

	baseDetVal := s.baseline.Value
	if s.mcBase != nil {
		// Deterministic baseline for closed-form deltas before MC refinement.
		baseDetVal = engine.Evaluate(s.st, s.fight, s.actions, s.metric).Value
	}

	evalOne := func(i int) {
		u := &uniques[i]
		if len(u.delta) == 0 && !u.hasSetChange && !u.hasProcChange && u.weapons == nil {
			u.res = Result{Value: baseDetVal}
			u.best = s.actions
			return
		}
		st := s.stateFor(u.delta, u.hasSetChange, u.setSpells, u.hasProcChange, u.procs, u.onUse, u.weapons)
		with := s.actions
		if reoptimize || u.weapons != nil {
			top := math.Inf(-1)
			for _, r := range s.rots {
				if v := engine.Evaluate(st, s.fight, r, s.scoreMetric).Value; v > top {
					top, with = v, r
				}
			}
		}
		m := engine.Evaluate(st, s.fight, with, s.metric)
		r := Result{Value: m.Value, Gain: m.Value - baseDetVal}
		if baseDetVal != 0 {
			r.GainPct = r.Gain / baseDetVal * 100
		}
		u.res = r
		u.best = with
	}
	workers := runtime.GOMAXPROCS(0)
	if workers > 1 && len(uniques) >= 8 && (reoptimize || len(uniques) >= 64) {
		if workers > len(uniques) {
			workers = len(uniques)
		}
		var wg sync.WaitGroup
		wg.Add(workers)
		chunk := (len(uniques) + workers - 1) / workers
		for w := 0; w < workers; w++ {
			lo := w * chunk
			hi := lo + chunk
			if hi > len(uniques) {
				hi = len(uniques)
			}
			if lo >= hi {
				wg.Done()
				continue
			}
			go func(lo, hi int) {
				defer wg.Done()
				for i := lo; i < hi; i++ {
					evalOne(i)
				}
			}(lo, hi)
		}
		wg.Wait()
	} else {
		for i := range uniques {
			evalOne(i)
		}
	}
	for i, ev := range evals {
		out.Results[ev.Key] = uniques[evToUniq[i]].res
	}

	// Monte-Carlo: refine only eligible (non-NoMC) evaluations with the
	// biggest closed-form gains, deduplicated by unique stat delta.
	if s.mcBase != nil {
		seed := s.in.Seed
		if seed == 0 {
			seed = 1
		}
		top := s.in.MCTop
		if top <= 0 {
			top = 16
		}
		// Collect eligible keys (excluding NoMC helpers such as rm:* and pt:*).
		type cand struct {
			key  string
			uniq int
			abs  float64
		}
		cands := make([]cand, 0, len(evals))
		for i, ev := range evals {
			if ev.NoMC {
				continue
			}
			u := evToUniq[i]
			cands = append(cands, cand{key: ev.Key, uniq: u, abs: math.Abs(uniques[u].res.Gain)})
		}
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].abs != cands[j].abs {
				return cands[i].abs > cands[j].abs
			}
			return cands[i].key < cands[j].key
		})
		mcCache := make(map[int]Result)
		for i := 0; i < len(cands) && i < top; i++ {
			c := cands[i]
			if r, ok := mcCache[c.uniq]; ok {
				out.Results[c.key] = r
				continue
			}
			u := &uniques[c.uniq]
			if len(u.delta) == 0 && !u.hasSetChange && !u.hasProcChange && u.weapons == nil {
				r := Result{Value: s.mcBase.Mean, MC: true}
				mcCache[c.uniq] = r
				out.Results[c.key] = r
				continue
			}
			m := engine.RunMC(s.stateFor(u.delta, u.hasSetChange, u.setSpells, u.hasProcChange, u.procs, u.onUse, u.weapons), s.fight, u.best, s.metric, s.in.Iterations, seed)
			r := Result{Value: m.Mean, Gain: m.Mean - s.mcBase.Mean, MC: true}
			if s.mcBase.Mean != 0 {
				r.GainPct = r.Gain / s.mcBase.Mean * 100
			}
			mcCache[c.uniq] = r
			out.Results[c.key] = r
		}
	}
	return out
}

// Run evaluates one input bundle.
func Run(in Input) Output {
	sess, out := Prepare(in)
	if out.Error != "" {
		return out
	}
	return sess.Eval(in.Evaluations, in.Reoptimize)
}
