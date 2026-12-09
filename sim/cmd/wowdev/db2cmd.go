package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/db2"
	"github.com/kejith/wow-tools-forever/sim/internal/tables"
)

func runDB2(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(`Usage:
  wowdev db2 tables [--cache DIR]
  wowdev db2 spell  <id|name> [--build B] [--locale enUS|deDE] [--limit 10] [--json]
  wowdev db2 talent <id|name> [--build B] [--locale enUS|deDE] [--limit 10] [--json]
  wowdev db2 item   <id|name> [--build B] [--locale enUS|deDE] [--limit 10] [--json]
  wowdev db2 set    <id|name> [--build B] [--locale enUS|deDE] [--limit 10] [--json]
`)
		return nil
	}
	sub := args[0]
	fs := flag.NewFlagSet("db2 "+sub, flag.ContinueOnError)
	cacheDir := fs.String("cache", tables.CacheDir(), "DB2 cache directory")
	build := fs.String("build", "", "Client build (default: latest cached)")
	locale := fs.String("locale", "enUS", "Locale for localized tables (enUS, deDE)")
	limit := fs.Int("limit", 10, "Maximum matches for name queries")
	asJSON := fs.Bool("json", false, "Emit JSON output")
	// Allow flags both before and after positional query args (agent-friendly).
	var flagArgs, posArgs []string
	for i := 1; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flagArgs = append(flagArgs, a)
			if !strings.Contains(a, "=") && a != "--json" && a != "-json" && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		} else {
			posArgs = append(posArgs, a)
		}
	}
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}
	if sub == "tables" {
		return db2ListTables(*cacheDir)
	}
	posArgs = append(posArgs, fs.Args()...)
	if len(posArgs) == 0 {
		return fmt.Errorf("db2 %s requires an ID or name query", sub)
	}
	query := strings.Join(posArgs, " ")
	b := *build
	if b == "" {
		b = latestCachedBuild(*cacheDir)
		if b == "" {
			return fmt.Errorf("no DB2 CSV files found in %s", *cacheDir)
		}
	}
	loc := resolveCachedLocale(*cacheDir, b, *locale)
	switch sub {
	case "spell":
		return db2Spell(*cacheDir, b, loc, query, *limit, *asJSON)
	case "talent":
		return db2Talent(*cacheDir, b, loc, query, *limit, *asJSON)
	case "item":
		return db2Item(*cacheDir, b, loc, query, *limit, *asJSON)
	case "set":
		return db2Set(*cacheDir, b, loc, query, *limit, *asJSON)
	default:
		return fmt.Errorf("unknown db2 subcommand %q (expected: tables, spell, talent, item, set)", sub)
	}
}

var buildFileRx = regexp.MustCompile(`^([A-Za-z0-9_]+)-(\d+\.\d+\.\d+\.\d+)(?:-([A-Za-z]{4}))?\.csv$`)

func parseBuildNum(ver string) int64 {
	parts := strings.Split(ver, ".")
	var n int64
	for _, p := range parts {
		v, _ := strconv.ParseInt(p, 10, 64)
		n = n*100000 + v
	}
	return n
}

func latestCachedBuild(cacheDir string) string {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return ""
	}
	var best string
	var bestNum int64
	for _, e := range entries {
		m := buildFileRx.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n := parseBuildNum(m[2])
		if n > bestNum {
			bestNum = n
			best = m[2]
		}
	}
	return best
}

func resolveCachedLocale(cacheDir, build, pref string) string {
	if _, err := os.Stat(db2.Path(cacheDir, "SpellName", build, pref)); err == nil {
		return pref
	}
	for _, alt := range []string{"enUS", "deDE"} {
		if _, err := os.Stat(db2.Path(cacheDir, "SpellName", build, alt)); err == nil {
			return alt
		}
	}
	return pref
}

func db2ListTables(cacheDir string) error {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return err
	}
	latest := latestCachedBuild(cacheDir)
	byTable := map[string][]string{}
	for _, e := range entries {
		m := buildFileRx.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		tag := m[2]
		if m[3] != "" {
			tag += "-" + m[3]
		}
		byTable[m[1]] = append(byTable[m[1]], tag)
	}
	var names []string
	for k := range byTable {
		names = append(names, k)
	}
	sort.Strings(names)
	fmt.Printf("Cache: %s (latest build: %s, %d tables)\n", cacheDir, latest, len(names))
	for _, name := range names {
		tags := byTable[name]
		sort.Strings(tags)
		fmt.Printf("  %-30s %s\n", name, strings.Join(tags, ", "))
	}
	return nil
}

func loadLatestTable(cacheDir, name, build, locale string) (*db2.Table, string, error) {
	if t, err := db2.Load(cacheDir, name, build, locale); err == nil {
		return t, build, nil
	}
	// Fallback: newest cached file for this table across builds
	matches, _ := filepath.Glob(filepath.Join(cacheDir, name+"-*.csv"))
	var bestPath, bestBuild string
	var bestNum int64
	for _, p := range matches {
		m := buildFileRx.FindStringSubmatch(filepath.Base(p))
		if m == nil || m[1] != name {
			continue
		}
		if db2.Localized[name] && locale != "" && m[3] != "" && m[3] != locale {
			continue
		}
		n := parseBuildNum(m[2])
		if n > bestNum {
			bestNum = n
			bestPath = p
			bestBuild = m[2]
		}
	}
	if bestPath == "" {
		return nil, "", fmt.Errorf("table %s not found in %s (build %s)", name, cacheDir, build)
	}
	f, err := os.Open(bestPath)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	t, err := db2.Read(name, f)
	return t, bestBuild, err
}

func findNamedIDs(t *db2.Table, idCol, nameCol, query string, limit int) []struct {
	ID   int
	Name string
	Row  db2.Row
} {
	cID := t.Col(idCol)
	cName := t.Col(nameCol)
	type hit struct {
		ID   int
		Name string
		Row  db2.Row
	}
	if id, err := strconv.Atoi(strings.TrimSpace(query)); err == nil {
		for i := 0; i < t.Len(); i++ {
			r := t.Row(i)
			if r.IntAt(cID) == id {
				return []struct {
					ID   int
					Name string
					Row  db2.Row
				}{{ID: id, Name: r.StrAt(cName), Row: r}}
			}
		}
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var exact, partial []hit
	for i := 0; i < t.Len(); i++ {
		r := t.Row(i)
		nm := r.StrAt(cName)
		low := strings.ToLower(nm)
		if low == q {
			exact = append(exact, hit{ID: r.IntAt(cID), Name: nm, Row: r})
		} else if strings.Contains(low, q) {
			partial = append(partial, hit{ID: r.IntAt(cID), Name: nm, Row: r})
		}
	}
	all := append(exact, partial...)
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	out := make([]struct {
		ID   int
		Name string
		Row  db2.Row
	}, len(all))
	for i, h := range all {
		out[i].ID, out[i].Name, out[i].Row = h.ID, h.Name, h.Row
	}
	return out
}

type spellEffectView struct {
	Index      int     `json:"index"`
	Effect     int     `json:"effect"`
	Aura       int     `json:"aura,omitempty"`
	BasePoints float64 `json:"basePoints"`
	DieSides   int     `json:"dieSides,omitempty"`
	SPCoeff    float64 `json:"spCoeff,omitempty"`
	APCoeff    float64 `json:"apCoeff,omitempty"`
	PeriodMS   int     `json:"periodMs,omitempty"`
	Misc0      int     `json:"misc0,omitempty"`
	RadiusIdx  int     `json:"radiusIdx,omitempty"`
	Trigger    int     `json:"triggerSpell,omitempty"`
}

type spellView struct {
	ID         int               `json:"id"`
	Name       string            `json:"name"`
	Build      string            `json:"build"`
	BaseLevel  int               `json:"baseLevel,omitempty"`
	MaxLevel   int               `json:"maxLevel,omitempty"`
	SpellLevel int               `json:"spellLevel,omitempty"`
	SchoolMask int               `json:"schoolMask,omitempty"`
	ManaCost   int               `json:"manaCost,omitempty"`
	ManaPct    float64           `json:"manaPct,omitempty"`
	CooldownMS int               `json:"cooldownMs,omitempty"`
	Effects    []spellEffectView `json:"effects"`
}

func db2Spell(cacheDir, build, locale, query string, limit int, asJSON bool) error {
	sn, b, err := loadLatestTable(cacheDir, "SpellName", build, locale)
	if err != nil {
		return err
	}
	hits := findNamedIDs(sn, "ID", "Name_lang", query, limit)
	if len(hits) == 0 {
		return fmt.Errorf("no spell matching %q in SpellName (%s/%s)", query, b, locale)
	}
	want := map[int]bool{}
	for _, h := range hits {
		want[h.ID] = true
	}

	effectsBySpell := map[int][]spellEffectView{}
	if se, _, err := loadLatestTable(cacheDir, "SpellEffect", build, ""); err == nil {
		cSpell := se.Col("SpellID")
		cIdx := se.Col("EffectIndex")
		cEff := se.Col("Effect")
		cAura := se.Col("EffectAura")
		cBase := se.Col("EffectBasePointsF")
		if cBase < 0 {
			cBase = se.Col("EffectBasePoints")
		}
		cDie := se.Col("EffectDieSides")
		cSP := se.Col("EffectBonusCoefficient")
		cAP := se.Col("BonusCoefficientFromAP")
		cPer := se.Col("EffectAuraPeriod")
		cMisc := se.Col("EffectMiscValue_0")
		cRad := se.Col("EffectRadiusIndex_0")
		cTrig := se.Col("EffectTriggerSpell")
		for i := 0; i < se.Len(); i++ {
			r := se.Row(i)
			sid := r.IntAt(cSpell)
			if !want[sid] {
				continue
			}
			effectsBySpell[sid] = append(effectsBySpell[sid], spellEffectView{
				Index:      r.IntAt(cIdx),
				Effect:     r.IntAt(cEff),
				Aura:       r.IntAt(cAura),
				BasePoints: r.FloatAt(cBase),
				DieSides:   r.IntAt(cDie),
				SPCoeff:    r.FloatAt(cSP),
				APCoeff:    r.FloatAt(cAP),
				PeriodMS:   r.IntAt(cPer),
				Misc0:      r.IntAt(cMisc),
				RadiusIdx:  r.IntAt(cRad),
				Trigger:    r.IntAt(cTrig),
			})
		}
	}

	levels := map[int][3]int{}
	if sl, _, err := loadLatestTable(cacheDir, "SpellLevels", build, ""); err == nil {
		cS, cB, cM, cL := sl.Col("SpellID"), sl.Col("BaseLevel"), sl.Col("MaxLevel"), sl.Col("SpellLevel")
		for i := 0; i < sl.Len(); i++ {
			r := sl.Row(i)
			if sid := r.IntAt(cS); want[sid] {
				levels[sid] = [3]int{r.IntAt(cB), r.IntAt(cM), r.IntAt(cL)}
			}
		}
	}
	school := map[int]int{}
	if sm, _, err := loadLatestTable(cacheDir, "SpellMisc", build, ""); err == nil {
		cS, cM := sm.Col("SpellID"), sm.Col("SchoolMask")
		for i := 0; i < sm.Len(); i++ {
			r := sm.Row(i)
			if sid := r.IntAt(cS); want[sid] {
				school[sid] = r.IntAt(cM)
			}
		}
	}
	power := map[int]struct {
		cost int
		pct  float64
	}{}
	if sp, _, err := loadLatestTable(cacheDir, "SpellPower", build, ""); err == nil {
		cS, cC, cP := sp.Col("SpellID"), sp.Col("ManaCost"), sp.Col("PowerCostPct")
		for i := 0; i < sp.Len(); i++ {
			r := sp.Row(i)
			if sid := r.IntAt(cS); want[sid] {
				power[sid] = struct {
					cost int
					pct  float64
				}{cost: r.IntAt(cC), pct: r.FloatAt(cP)}
			}
		}
	}
	cds := map[int]int{}
	if sc, _, err := loadLatestTable(cacheDir, "SpellCooldowns", build, ""); err == nil {
		cS, cR, cC := sc.Col("SpellID"), sc.Col("RecoveryTime"), sc.Col("CategoryRecoveryTime")
		for i := 0; i < sc.Len(); i++ {
			r := sc.Row(i)
			if sid := r.IntAt(cS); want[sid] {
				v := r.IntAt(cR)
				if c := r.IntAt(cC); c > v {
					v = c
				}
				cds[sid] = v
			}
		}
	}

	var views []spellView
	for _, h := range hits {
		effs := effectsBySpell[h.ID]
		sort.Slice(effs, func(i, j int) bool { return effs[i].Index < effs[j].Index })
		lv := levels[h.ID]
		pw := power[h.ID]
		views = append(views, spellView{
			ID:         h.ID,
			Name:       h.Name,
			Build:      b,
			BaseLevel:  lv[0],
			MaxLevel:   lv[1],
			SpellLevel: lv[2],
			SchoolMask: school[h.ID],
			ManaCost:   pw.cost,
			ManaPct:    pw.pct,
			CooldownMS: cds[h.ID],
			Effects:    effs,
		})
	}
	if asJSON {
		return printJSON(views)
	}
	fmt.Printf("DB2 spell query %q (build %s, %s) -> %d match(es)\n", query, b, locale, len(views))
	for _, v := range views {
		fmt.Printf("\n[%d] %s  lvl=%d/%d (max=%d) school=0x%x mana=%d (%.1f%%) cd=%.1fs\n",
			v.ID, v.Name, v.SpellLevel, v.BaseLevel, v.MaxLevel, v.SchoolMask, v.ManaCost, v.ManaPct, float64(v.CooldownMS)/1000)
		for _, e := range v.Effects {
			fmt.Printf("  eff[%d] type=%d aura=%d base=%.2f die=%d sp=%.4f ap=%.4f period=%dms misc0=%d trig=%d\n",
				e.Index, e.Effect, e.Aura, e.BasePoints, e.DieSides, e.SPCoeff, e.APCoeff, e.PeriodMS, e.Misc0, e.Trigger)
		}
	}
	return nil
}

type talentCurveView struct {
	EffectIndex int             `json:"effectIndex"`
	CurveID     int             `json:"curveId"`
	RankValues  map[int]float64 `json:"rankValues"`
}

type talentView struct {
	SpellID   int               `json:"spellId"`
	Name      string            `json:"name"`
	TraitID   int               `json:"traitDefinitionId"`
	MaxRanks  int               `json:"maxRanks,omitempty"`
	Curves    []talentCurveView `json:"curves"`
	BaseNote  string            `json:"note,omitempty"`
}

func db2Talent(cacheDir, build, locale, query string, limit int, asJSON bool) error {
	sn, b, err := loadLatestTable(cacheDir, "SpellName", build, locale)
	if err != nil {
		return err
	}
	td, _, err := loadLatestTable(cacheDir, "TraitDefinition", build, "")
	if err != nil {
		return err
	}
	tdep, _, err := loadLatestTable(cacheDir, "TraitDefinitionEffectPoints", build, "")
	if err != nil {
		return err
	}
	cp, _, err := loadLatestTable(cacheDir, "CurvePoint", build, "")
	if err != nil {
		return err
	}

	// Index TraitDefinition by SpellID
	spellToTrait := map[int][]int{}
	cTDID, cTDSpell := td.Col("ID"), td.Col("SpellID")
	for i := 0; i < td.Len(); i++ {
		r := td.Row(i)
		sid := r.IntAt(cTDSpell)
		if sid > 0 {
			spellToTrait[sid] = append(spellToTrait[sid], r.IntAt(cTDID))
		}
	}

	// MaxRanks by TraitDefinitionID
	maxRanks := map[int]int{}
	if tne, _, err := loadLatestTable(cacheDir, "TraitNodeEntry", build, ""); err == nil {
		cDef, cMax := tne.Col("TraitDefinitionID"), tne.Col("MaxRanks")
		for i := 0; i < tne.Len(); i++ {
			r := tne.Row(i)
			if defID := r.IntAt(cDef); defID > 0 {
				if mr := r.IntAt(cMax); mr > maxRanks[defID] {
					maxRanks[defID] = mr
				}
			}
		}
	}

	// Find candidate spells that are actually talents (in TraitDefinition)
	allHits := findNamedIDs(sn, "ID", "Name_lang", query, 0)
	var hits []struct {
		ID   int
		Name string
	}
	for _, h := range allHits {
		if _, ok := spellToTrait[h.ID]; ok {
			hits = append(hits, struct {
				ID   int
				Name string
			}{ID: h.ID, Name: h.Name})
		}
	}
	if len(hits) == 0 {
		return fmt.Errorf("no talent matching %q in TraitDefinition (%s/%s)", query, b, locale)
	}
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}

	// Index CurvePoint
	curves := map[int]map[int]float64{}
	cCID, cP0, cP1 := cp.Col("CurveID"), cp.Col("Pos_0"), cp.Col("Pos_1")
	for i := 0; i < cp.Len(); i++ {
		r := cp.Row(i)
		cid := r.IntAt(cCID)
		if curves[cid] == nil {
			curves[cid] = map[int]float64{}
		}
		curves[cid][int(r.FloatAt(cP0)+0.5)] = r.FloatAt(cP1)
	}

	// Index TraitDefinitionEffectPoints
	traitCurves := map[int][]talentCurveView{}
	cTDef, cEIdx, cECurve := tdep.Col("TraitDefinitionID"), tdep.Col("EffectIndex"), tdep.Col("CurveID")
	for i := 0; i < tdep.Len(); i++ {
		r := tdep.Row(i)
		defID := r.IntAt(cTDef)
		cid := r.IntAt(cECurve)
		traitCurves[defID] = append(traitCurves[defID], talentCurveView{
			EffectIndex: r.IntAt(cEIdx),
			CurveID:     cid,
			RankValues:  curves[cid],
		})
	}

	var views []talentView
	for _, h := range hits {
		for _, defID := range spellToTrait[h.ID] {
			cs := traitCurves[defID]
			sort.Slice(cs, func(i, j int) bool { return cs[i].EffectIndex < cs[j].EffectIndex })
			tv := talentView{
				SpellID:  h.ID,
				Name:     h.Name,
				TraitID:  defID,
				MaxRanks: maxRanks[defID],
				Curves:   cs,
			}
			if len(cs) == 0 {
				tv.BaseNote = "no TraitDefinitionEffectPoints rows (check SpellEffect directly)"
			}
			views = append(views, tv)
		}
	}
	if asJSON {
		return printJSON(views)
	}
	fmt.Printf("DB2 talent query %q (build %s, %s) -> %d match(es)\n", query, b, locale, len(views))
	for _, v := range views {
		fmt.Printf("\n[%d] %s  traitDef=%d maxRanks=%d\n", v.SpellID, v.Name, v.TraitID, v.MaxRanks)
		if v.BaseNote != "" {
			fmt.Printf("  (%s)\n", v.BaseNote)
		}
		for _, c := range v.Curves {
			var ranks []int
			for rk := range c.RankValues {
				ranks = append(ranks, rk)
			}
			sort.Ints(ranks)
			var parts []string
			for _, rk := range ranks {
				parts = append(parts, fmt.Sprintf("r%d=%g", rk, c.RankValues[rk]))
			}
			fmt.Printf("  eff[%d] curve=%d: %s\n", c.EffectIndex, c.CurveID, strings.Join(parts, ", "))
		}
	}
	return nil
}

type itemView struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	ItemLevel   int      `json:"itemLevel"`
	ReqLevel    int      `json:"requiredLevel"`
	Quality     int      `json:"quality"`
	InvType     int      `json:"inventoryType"`
	ItemSetID   int      `json:"itemSetId,omitempty"`
	Stats       []string `json:"stats,omitempty"`
	EffectSpell []int    `json:"effectSpells,omitempty"`
}

func db2Item(cacheDir, build, locale, query string, limit int, asJSON bool) error {
	is, b, err := loadLatestTable(cacheDir, "ItemSparse", build, locale)
	if err != nil {
		return err
	}
	hits := findNamedIDs(is, "ID", "Display_lang", query, limit)
	if len(hits) == 0 {
		return fmt.Errorf("no item matching %q in ItemSparse (%s/%s)", query, b, locale)
	}
	want := map[int]bool{}
	for _, h := range hits {
		want[h.ID] = true
	}

	effSpells := map[int][]int{}
	if ie, _, err := loadLatestTable(cacheDir, "ItemEffect", build, ""); err == nil {
		cItem := ie.Col("ParentItemID")
		cSpell := ie.Col("SpellID")
		for i := 0; i < ie.Len(); i++ {
			r := ie.Row(i)
			iid := r.IntAt(cItem)
			if want[iid] {
				if sid := r.IntAt(cSpell); sid > 0 {
					effSpells[iid] = append(effSpells[iid], sid)
				}
			}
		}
	}

	cIlvl := is.Col("ItemLevel")
	cReq := is.Col("RequiredLevel")
	cQual := is.Col("OverallQualityID")
	cInv := is.Col("InventoryType")
	cSet := is.Col("ItemSet")
	statTypeCols := make([]int, 10)
	statValCols := make([]int, 10)
	for k := 0; k < 10; k++ {
		statTypeCols[k] = is.Col(fmt.Sprintf("StatModifier_bonusStat_%d", k))
		statValCols[k] = is.Col(fmt.Sprintf("StatModifier_bonusAmount_%d", k))
	}

	var views []itemView
	for _, h := range hits {
		var stats []string
		for k := 0; k < 10; k++ {
			st := h.Row.IntAt(statTypeCols[k])
			val := h.Row.IntAt(statValCols[k])
			if val != 0 && st >= 0 {
				stats = append(stats, fmt.Sprintf("stat(%d)=%+d", st, val))
			}
		}
		views = append(views, itemView{
			ID:          h.ID,
			Name:        h.Name,
			ItemLevel:   h.Row.IntAt(cIlvl),
			ReqLevel:    h.Row.IntAt(cReq),
			Quality:     h.Row.IntAt(cQual),
			InvType:     h.Row.IntAt(cInv),
			ItemSetID:   h.Row.IntAt(cSet),
			Stats:       stats,
			EffectSpell: effSpells[h.ID],
		})
	}
	if asJSON {
		return printJSON(views)
	}
	fmt.Printf("DB2 item query %q (build %s, %s) -> %d match(es)\n", query, b, locale, len(views))
	for _, v := range views {
		fmt.Printf("[%d] %s  ilvl=%d req=%d qual=%d inv=%d set=%d\n",
			v.ID, v.Name, v.ItemLevel, v.ReqLevel, v.Quality, v.InvType, v.ItemSetID)
		if len(v.Stats) > 0 {
			fmt.Printf("  stats: %s\n", strings.Join(v.Stats, ", "))
		}
		if len(v.EffectSpell) > 0 {
			fmt.Printf("  effectSpells: %v\n", v.EffectSpell)
		}
	}
	return nil
}

type setBonusView struct {
	Threshold int    `json:"threshold"`
	SpellID   int    `json:"spellId"`
	SpellName string `json:"spellName,omitempty"`
}

type setView struct {
	ID      int            `json:"id"`
	Name    string         `json:"name"`
	ItemIDs []int          `json:"itemIds"`
	Bonuses []setBonusView `json:"bonuses"`
}

func db2Set(cacheDir, build, locale, query string, limit int, asJSON bool) error {
	iset, b, err := loadLatestTable(cacheDir, "ItemSet", build, locale)
	if err != nil {
		return err
	}
	hits := findNamedIDs(iset, "ID", "Name_lang", query, limit)
	if len(hits) == 0 {
		return fmt.Errorf("no set matching %q in ItemSet (%s/%s)", query, b, locale)
	}
	want := map[int]bool{}
	for _, h := range hits {
		want[h.ID] = true
	}

	spellNames := map[int]string{}
	if sn, _, err := loadLatestTable(cacheDir, "SpellName", build, locale); err == nil {
		cI, cN := sn.Col("ID"), sn.Col("Name_lang")
		for i := 0; i < sn.Len(); i++ {
			r := sn.Row(i)
			spellNames[r.IntAt(cI)] = r.StrAt(cN)
		}
	}

	bonuses := map[int][]setBonusView{}
	if iss, _, err := loadLatestTable(cacheDir, "ItemSetSpell", build, ""); err == nil {
		cSet, cThr, cSp := iss.Col("ItemSetID"), iss.Col("Threshold"), iss.Col("SpellID")
		for i := 0; i < iss.Len(); i++ {
			r := iss.Row(i)
			sid := r.IntAt(cSet)
			if want[sid] {
				spid := r.IntAt(cSp)
				bonuses[sid] = append(bonuses[sid], setBonusView{
					Threshold: r.IntAt(cThr),
					SpellID:   spid,
					SpellName: spellNames[spid],
				})
			}
		}
	}

	itemCols := make([]int, 17)
	for k := 0; k < 17; k++ {
		itemCols[k] = iset.Col(fmt.Sprintf("ItemID_%d", k))
	}

	var views []setView
	for _, h := range hits {
		var items []int
		for _, c := range itemCols {
			if v := h.Row.IntAt(c); v > 0 {
				items = append(items, v)
			}
		}
		bs := bonuses[h.ID]
		sort.Slice(bs, func(i, j int) bool { return bs[i].Threshold < bs[j].Threshold })
		views = append(views, setView{ID: h.ID, Name: h.Name, ItemIDs: items, Bonuses: bs})
	}
	if asJSON {
		return printJSON(views)
	}
	fmt.Printf("DB2 set query %q (build %s, %s) -> %d match(es)\n", query, b, locale, len(views))
	for _, v := range views {
		fmt.Printf("\n[%d] %s  items=%v\n", v.ID, v.Name, v.ItemIDs)
		for _, bn := range v.Bonuses {
			fmt.Printf("  (%dpc) spell=%d %s\n", bn.Threshold, bn.SpellID, bn.SpellName)
		}
	}
	return nil
}
