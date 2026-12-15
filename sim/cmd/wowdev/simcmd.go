package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/engine"
	"github.com/kejith/wow-tools-forever/sim/internal/game"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/run"
	"github.com/kejith/wow-tools-forever/sim/tools/enginebundle"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

func runSim(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(`Usage:
  wowdev sim audit    --char <Name> [--wow DIR] [--spec S] [--metric M] [--pet P] [--json]
  wowdev sim explain  --char <Name> [--item ID] [--vs ID] [--wow DIR] [--spec S] [--metric M] [--pet P] [--json]
  wowdev sim snapshot --char <Name> [--wow DIR] [--spec S] [--metric M] [--pet P] [--out FILE]
  wowdev sim diff     <base.json> <head.json>
`)
		return nil
	}
	sub := args[0]
	switch sub {
	case "audit":
		return simAudit(args[1:])
	case "explain":
		return simExplain(args[1:])
	case "snapshot":
		return simSnapshot(args[1:])
	case "diff":
		return simDiff(args[1:])
	default:
		return fmt.Errorf("unknown sim subcommand %q (expected: audit, explain, snapshot, diff)", sub)
	}
}

type loadedSim struct {
	CharName  string
	ClassFile string
	Spec      string
	Metric    string
	Char      *sv.Table
	Items     map[int64]*sv.Table
	Equipped  map[int64]*sv.Table
	Ratings   map[string]float64
	EqStats   map[int64]upgrades.Stats
	Totals    upgrades.Stats
	Eng       *enginebundle.Engine
}

func loadSimForChar(wowDir, charName, specOverride, metricOverride, pet string) (*loadedSim, error) {
	files := game.FindChars(wowDir, charName)
	if len(files) == 0 {
		return nil, fmt.Errorf("no WoWToolsForever.lua found for %q under %s", charName, wowDir)
	}
	c, err := upgrades.LoadChar(files[0])
	if err != nil {
		return nil, err
	}
	ch := c.Tab("character")
	info := upgrades.ItemExport(wowDir, c)
	itemsTab := info.Tab("items")
	items := map[int64]*sv.Table{}
	var itemList []*sv.Table
	for i, k := range itemsTab.Keys() {
		if id, ok := sv.Num(k); ok {
			if t, ok2 := itemsTab.Values()[i].(*sv.Table); ok2 {
				items[int64(id)] = t
				itemList = append(itemList, t)
			}
		}
	}
	equipped := map[int64]*sv.Table{}
	for _, e := range c.Tab("equipment").Tables() {
		if s, ok := sv.Num(e.Get("slot")); ok {
			equipped[int64(s)] = e
		}
	}
	ratings := upgrades.LearnRatings(itemList)
	eqStats, totals := upgrades.EquippedStats(c, ratings)
	spec := enginebundle.ResolveSpec(c, specOverride)
	metric := metricOverride
	if metric == "" {
		metric = run.DefaultMetric(ch.Str("classFile"), spec)
	}
	fight := engine.Fight{Seconds: 60, Targets: 1, KillsPerMinute: -1}
	switch pet {
	case "":
		// not chosen: an active Demonic Sacrifice buff decides (enginebundle.Start)
	case "none", "imp", "succubus", "felhunter", "sacrifice", "sacrifice-shadow", "sacrifice-fire":
		fight.PetKind = pet // sacrifice = Demonic Sacrifice; none = no pet whatever the buffs say
	default:
		return nil, fmt.Errorf("unknown pet %q (imp, succubus, felhunter, sacrifice, sacrifice-shadow, sacrifice-fire, none)", pet)
	}
	eng, err := enginebundle.Start(c, totals.Gear(), fight, metric, engine.LifeTap{}, enginebundle.Options{
		Spec: specOverride,
	})
	if err != nil {
		return nil, err
	}
	if _, err := eng.Batch(nil, false); err != nil {
		return nil, err
	}
	return &loadedSim{
		CharName:  ch.Str("name"),
		ClassFile: ch.Str("classFile"),
		Spec:      spec,
		Metric:    metric,
		Char:      c,
		Items:     items,
		Equipped:  equipped,
		Ratings:   ratings,
		EqStats:   eqStats,
		Totals:    totals,
		Eng:       eng,
	}, nil
}

func formatTTOOM(t *float64) string {
	if t == nil {
		return "never"
	}
	return fmt.Sprintf("%.1fs", *t)
}

func ttoomVal(t *float64) float64 {
	if t == nil {
		return -1
	}
	return *t
}

func formatRotation(b *engine.Metrics) string {
	if b == nil || len(b.Breakdown) == 0 {
		return "(none)"
	}
	parts := make([]string, 0, len(b.Breakdown))
	for _, r := range b.Breakdown {
		if r.Rank > 0 {
			parts = append(parts, fmt.Sprintf("%s(r%d %.0f%%)", r.Label, r.Rank, r.SharePct))
		} else {
			parts = append(parts, fmt.Sprintf("%s(%.0f%%)", r.Label, r.SharePct))
		}
	}
	return strings.Join(parts, " + ")
}

func filterCoverage(entries []run.CoverageEntry, statuses ...string) []run.CoverageEntry {
	want := map[string]bool{}
	for _, s := range statuses {
		want[s] = true
	}
	var out []run.CoverageEntry
	for _, e := range entries {
		if want[e.Status] {
			out = append(out, e)
		}
	}
	return out
}

func joinCoverage(entries []run.CoverageEntry) string {
	if len(entries) == 0 {
		return "(none)"
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		tag := e.Name
		if e.Rank > 0 {
			tag = fmt.Sprintf("%s(r%d)", e.Name, e.Rank)
		}
		if e.Reason != "" && (e.Status == "unmodeled" || e.Unverified) {
			tag += "[" + e.Reason + "]"
		}
		names[i] = tag
	}
	return strings.Join(names, ", ")
}

func simAudit(args []string) error {
	fs := flag.NewFlagSet("sim audit", flag.ContinueOnError)
	wowDir := fs.String("wow", game.DefaultWow(), "WoW Forever directory")
	charName := fs.String("char", "", "Character name")
	spec := fs.String("spec", "", "Optional spec override")
	metric := fs.String("metric", "", "Optional metric override (dps, hps, ttoom)")
	pet := fs.String("pet", "", "Warlock pet: imp, succubus, felhunter, sacrifice[-shadow|-fire] (Demonic Sacrifice), none; default: sacrifice if its buff is active")
	asJSON := fs.Bool("json", false, "Emit JSON output")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ls, err := loadSimForChar(*wowDir, *charName, *spec, *metric, *pet)
	if err != nil {
		return err
	}
	out := map[string]any{
		"character": ls.CharName,
		"class":     ls.ClassFile,
		"spec":      ls.Spec,
		"metric":    ls.Metric,
		"engine":    ls.Eng.Version,
		"baseline":  ls.Eng.Baseline,
		"coverage":  ls.Eng.Coverage,
	}
	if a := ls.Eng.PetAssumption(); a != "" {
		out["assumptions"] = []string{a}
	}
	if *asJSON {
		return printJSON(out)
	}
	b := ls.Eng.Baseline
	fmt.Printf("Audit: %s (%s / %s)  metric=%s  engine=%s\n", ls.CharName, ls.ClassFile, ls.Spec, ls.Metric, ls.Eng.Version)
	if a := ls.Eng.PetAssumption(); a != "" {
		fmt.Printf("  Assumption: %s\n", a)
	}
	if b != nil {
		fmt.Printf("  Baseline: DPS=%.2f  HPS=%.2f  TTOOM=%s\n", b.DPS, b.HPS, formatTTOOM(b.TTOOMSec))
		fmt.Printf("  Rotation: %s\n", formatRotation(b))
	}
	cov := ls.Eng.Coverage
	if cov == nil {
		fmt.Println("  (no coverage report available)")
		return nil
	}
	fmt.Printf("  Talent values: %s (candidates=%d)\n", cov.TalentValues, cov.Candidates)
	usedSpells := filterCoverage(cov.Spells, "used", "idle")
	unmodSpells := filterCoverage(cov.Spells, "unmodeled")
	usedTal := filterCoverage(cov.Talents, "used", "sheet")
	unmodTal := filterCoverage(cov.Talents, "unmodeled")
	fmt.Printf("  Modeled spells (%d):    %s\n", len(usedSpells), joinCoverage(usedSpells))
	fmt.Printf("  Unmodeled spells (%d):  %s\n", len(unmodSpells), joinCoverage(unmodSpells))
	fmt.Printf("  Modeled talents (%d):   %s\n", len(usedTal), joinCoverage(usedTal))
	fmt.Printf("  Unmodeled talents (%d): %s\n", len(unmodTal), joinCoverage(unmodTal))
	if len(cov.SetBonuses) > 0 {
		fmt.Printf("  Set bonuses (%d):       %s\n", len(cov.SetBonuses), joinCoverage(cov.SetBonuses))
	}
	return nil
}

func statWeightProbes() []struct {
	Key   string
	Stat  string
	Delta float64
} {
	return []struct {
		Key   string
		Stat  string
		Delta float64
	}{
		{"sp+10", "sp", 10},
		{"spShadow+10", "spShadow", 10},
		{"spFire+10", "spFire", 10},
		{"spFrost+10", "spFrost", 10},
		{"spNature+10", "spNature", 10},
		{"spArcane+10", "spArcane", 10},
		{"spHoly+10", "spHoly", 10},
		{"heal+10", "healing", 10},
		{"int+10", "int", 10},
		{"spi+10", "spi", 10},
		{"hit+1%", "hit", 1},
		{"spellCrit+1%", "spellCrit", 1},
		{"haste+1%", "haste", 1},
		{"mp5+10", "mp5", 10},
		{"ap+20", "ap", 20},
		{"str+10", "str", 10},
		{"agi+10", "agi", 10},
		{"meleeHit+1%", "meleeHit", 1},
		{"meleeCrit+1%", "meleeCrit", 1},
		{"meleeHaste+1%", "meleeHaste", 1},
	}
}

func computeStatWeights(eng *enginebundle.Engine) map[string]float64 {
	probes := statWeightProbes()
	evals := make([]enginebundle.Eval, len(probes))
	for i, p := range probes {
		evals[i] = enginebundle.Eval{
			Key:   p.Key,
			Delta: map[string]float64{p.Stat: p.Delta},
			NoMC:  true,
		}
	}
	gains, err := eng.Batch(evals, false)
	if err != nil {
		return nil
	}
	out := map[string]float64{}
	for _, p := range probes {
		if g := gains[p.Key]; math.Abs(g) > 1e-6 {
			out[p.Stat] = g / p.Delta
		}
	}
	return out
}

func simExplain(args []string) error {
	fs := flag.NewFlagSet("sim explain", flag.ContinueOnError)
	wowDir := fs.String("wow", game.DefaultWow(), "WoW Forever directory")
	charName := fs.String("char", "", "Character name")
	itemID := fs.Int64("item", 0, "Item ID to evaluate against current gear")
	vsID := fs.Int64("vs", 0, "Optional second Item ID to compare head-to-head")
	spec := fs.String("spec", "", "Optional spec override")
	metric := fs.String("metric", "", "Optional metric override")
	pet := fs.String("pet", "", "Warlock pet: imp, succubus, felhunter, sacrifice[-shadow|-fire] (Demonic Sacrifice), none; default: sacrifice if its buff is active")
	asJSON := fs.Bool("json", false, "Emit JSON output")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ls, err := loadSimForChar(*wowDir, *charName, *spec, *metric, *pet)
	if err != nil {
		return err
	}

	weights := computeStatWeights(ls.Eng)
	pct := map[string]*regexp.Regexp{}
	for _, pl := range upgrades.PctLine {
		pct[pl.Kind] = pl.Re
	}

	evalItem := func(id int64) (string, map[string]float64, map[string]float64, float64, error) {
		rec := ls.Items[id]
		if rec == nil {
			for _, e := range ls.Equipped {
				if eid, ok := e.Num("id"); ok && int64(eid) == id {
					rec = e
					break
				}
			}
		}
		if rec == nil {
			return "", nil, nil, 0, fmt.Errorf("item %d not found in item export or equipment", id)
		}
		ranged := rec.Str("equipLoc") == "INVTYPE_RANGED" || rec.Str("equipLoc") == "INVTYPE_RANGEDRIGHT"
		newNorm := enginebundle.NormItem(rec, ranged, ls.Ratings, pct)
		slot := guessSlotForEquipLoc(rec.Str("equipLoc"))
		var curNorm map[string]float64
		if cur := ls.Equipped[slot]; cur != nil {
			curNorm = enginebundle.NormItem(cur, ranged, ls.Ratings, pct)
		}
		delta := enginebundle.Delta([]map[string]float64{newNorm}, []map[string]float64{curNorm})
		gains, err := ls.Eng.Batch([]enginebundle.Eval{{Key: "item", Delta: delta, NoMC: true}}, false)
		if err != nil {
			return "", nil, nil, 0, err
		}
		return rec.Str("name"), newNorm, delta, gains["item"], nil
	}

	result := map[string]any{
		"character":   ls.CharName,
		"class":       ls.ClassFile,
		"spec":        ls.Spec,
		"metric":      ls.Metric,
		"baseline":    ls.Eng.Baseline,
		"statWeights": weights,
	}
	if a := ls.Eng.PetAssumption(); a != "" {
		result["assumptions"] = []string{a}
	}

	var itemA, itemB map[string]any
	if *itemID > 0 {
		nm, st, dl, gain, err := evalItem(*itemID)
		if err != nil {
			return err
		}
		itemA = map[string]any{"id": *itemID, "name": nm, "stats": st, "deltaVsEquipped": dl, "gain": gain}
		result["item"] = itemA
	}
	if *vsID > 0 {
		nm, st, dl, gain, err := evalItem(*vsID)
		if err != nil {
			return err
		}
		itemB = map[string]any{"id": *vsID, "name": nm, "stats": st, "deltaVsEquipped": dl, "gain": gain}
		result["vs"] = itemB
		if itemA != nil {
			result["diffItemMinusVs"] = itemA["gain"].(float64) - gain
		}
	}

	if *asJSON {
		return printJSON(result)
	}
	b := ls.Eng.Baseline
	fmt.Printf("Explain: %s (%s / %s)  metric=%s\n", ls.CharName, ls.ClassFile, ls.Spec, ls.Metric)
	if a := ls.Eng.PetAssumption(); a != "" {
		fmt.Printf("  Assumption: %s\n", a)
	}
	if b != nil {
		fmt.Printf("  Baseline: DPS=%.2f  HPS=%.2f  TTOOM=%s\n", b.DPS, b.HPS, formatTTOOM(b.TTOOMSec))
		fmt.Printf("  Rotation: %s\n", formatRotation(b))
	}
	fmt.Println("  Marginal stat weights (gain per +1 point / +1%):")
	var wkeys []string
	for k := range weights {
		wkeys = append(wkeys, k)
	}
	sort.Slice(wkeys, func(i, j int) bool { return math.Abs(weights[wkeys[i]]) > math.Abs(weights[wkeys[j]]) })
	for _, k := range wkeys {
		fmt.Printf("    %-14s %+.4f\n", k, weights[k])
	}
	for label, it := range map[string]map[string]any{"Item A": itemA, "Item B (--vs)": itemB} {
		if it == nil {
			continue
		}
		fmt.Printf("\n  %s: [%d] %s -> gain=%+.3f %s\n", label, it["id"], it["name"], it["gain"], ls.Metric)
		fmt.Printf("    stats: %s\n", formatFloatMap(it["stats"].(map[string]float64)))
		fmt.Printf("    delta: %s\n", formatFloatMap(it["deltaVsEquipped"].(map[string]float64)))
	}
	if itemA != nil && itemB != nil {
		fmt.Printf("\n  Comparison: A - B = %+.3f %s\n", itemA["gain"].(float64)-itemB["gain"].(float64), ls.Metric)
	}
	return nil
}

func guessSlotForEquipLoc(loc string) int64 {
	switch loc {
	case "INVTYPE_HEAD":
		return 1
	case "INVTYPE_NECK":
		return 2
	case "INVTYPE_SHOULDER":
		return 3
	case "INVTYPE_CHEST", "INVTYPE_ROBE":
		return 5
	case "INVTYPE_WAIST":
		return 6
	case "INVTYPE_LEGS":
		return 7
	case "INVTYPE_FEET":
		return 8
	case "INVTYPE_WRIST":
		return 9
	case "INVTYPE_HAND":
		return 10
	case "INVTYPE_FINGER":
		return 11
	case "INVTYPE_TRINKET":
		return 13
	case "INVTYPE_CLOAK":
		return 15
	case "INVTYPE_WEAPON", "INVTYPE_2HWEAPON", "INVTYPE_WEAPONMAINHAND":
		return 16
	case "INVTYPE_SHIELD", "INVTYPE_HOLDABLE", "INVTYPE_WEAPONOFFHAND":
		return 17
	case "INVTYPE_RANGED", "INVTYPE_RANGEDRIGHT", "INVTYPE_RELIC":
		return 18
	default:
		return 0
	}
}

func formatFloatMap(m map[string]float64) string {
	var keys []string
	for k, v := range m {
		if math.Abs(v) > 1e-6 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "(none)"
	}
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%+.2g", k, m[k])
	}
	return strings.Join(parts, ", ")
}

type simSnapshotDoc struct {
	Character   string             `json:"character"`
	ClassFile   string             `json:"classFile"`
	Spec        string             `json:"spec"`
	Metric      string             `json:"metric"`
	Engine      string             `json:"engine"`
	DPS         float64            `json:"dps"`
	HPS         float64            `json:"hps"`
	TTOOM       float64            `json:"ttoom"`
	Rotation    string             `json:"rotation"`
	StatWeights map[string]float64 `json:"statWeights"`
	Unmodeled   int                `json:"unmodeledCount"`
}

func simSnapshot(args []string) error {
	fs := flag.NewFlagSet("sim snapshot", flag.ContinueOnError)
	wowDir := fs.String("wow", game.DefaultWow(), "WoW Forever directory")
	charName := fs.String("char", "", "Character name")
	spec := fs.String("spec", "", "Optional spec override")
	metric := fs.String("metric", "", "Optional metric override")
	pet := fs.String("pet", "", "Warlock pet: imp, succubus, felhunter, sacrifice[-shadow|-fire] (Demonic Sacrifice), none; default: sacrifice if its buff is active")
	outFile := fs.String("out", "", "Write snapshot JSON to file instead of stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ls, err := loadSimForChar(*wowDir, *charName, *spec, *metric, *pet)
	if err != nil {
		return err
	}
	doc := simSnapshotDoc{
		Character:   ls.CharName,
		ClassFile:   ls.ClassFile,
		Spec:        ls.Spec,
		Metric:      ls.Metric,
		Engine:      ls.Eng.Version,
		StatWeights: computeStatWeights(ls.Eng),
	}
	if ls.Eng.Baseline != nil {
		doc.DPS = ls.Eng.Baseline.DPS
		doc.HPS = ls.Eng.Baseline.HPS
		doc.TTOOM = ttoomVal(ls.Eng.Baseline.TTOOMSec)
		doc.Rotation = formatRotation(ls.Eng.Baseline)
	}
	if ls.Eng.Coverage != nil {
		doc.Unmodeled = len(filterCoverage(ls.Eng.Coverage.Spells, "unmodeled")) +
			len(filterCoverage(ls.Eng.Coverage.Talents, "unmodeled"))
	}
	if *outFile != "" {
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*outFile, append(raw, '\n'), 0644); err != nil {
			return err
		}
		fmt.Printf("Wrote snapshot to %s (%s %s: DPS=%.2f HPS=%.2f)\n", *outFile, doc.Character, doc.Spec, doc.DPS, doc.HPS)
		return nil
	}
	return printJSON(doc)
}

func simDiff(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: wowdev sim diff <base.json> <head.json>")
	}
	var a, b simSnapshotDoc
	rawA, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	rawB, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	if err := json.Unmarshal(rawA, &a); err != nil {
		return err
	}
	if err := json.Unmarshal(rawB, &b); err != nil {
		return err
	}
	pct := func(oldV, newV float64) string {
		if math.Abs(oldV) < 1e-9 {
			return "n/a"
		}
		return fmt.Sprintf("%+.2f%%", (newV-oldV)/oldV*100)
	}
	fmt.Printf("Sim Diff: %s (%s/%s)\n", b.Character, b.ClassFile, b.Spec)
	fmt.Printf("  DPS:   %.2f -> %.2f (%+.2f, %s)\n", a.DPS, b.DPS, b.DPS-a.DPS, pct(a.DPS, b.DPS))
	fmt.Printf("  HPS:   %.2f -> %.2f (%+.2f, %s)\n", a.HPS, b.HPS, b.HPS-a.HPS, pct(a.HPS, b.HPS))
	fmt.Printf("  TTOOM: %.1fs -> %.1fs (%+.1fs)\n", a.TTOOM, b.TTOOM, b.TTOOM-a.TTOOM)
	if a.Rotation != b.Rotation {
		fmt.Printf("  Rotation CHANGED:\n    old: %s\n    new: %s\n", a.Rotation, b.Rotation)
	} else {
		fmt.Printf("  Rotation: unchanged (%s)\n", b.Rotation)
	}
	allW := map[string]bool{}
	for k := range a.StatWeights {
		allW[k] = true
	}
	for k := range b.StatWeights {
		allW[k] = true
	}
	var wkeys []string
	for k := range allW {
		wkeys = append(wkeys, k)
	}
	sort.Strings(wkeys)
	var diffs []string
	for _, k := range wkeys {
		va, vb := a.StatWeights[k], b.StatWeights[k]
		if math.Abs(vb-va) > 1e-4 {
			diffs = append(diffs, fmt.Sprintf("    %-14s %.4f -> %.4f (%+.4f)", k, va, vb, vb-va))
		}
	}
	if len(diffs) > 0 {
		fmt.Println("  Stat weight changes:")
		for _, d := range diffs {
			fmt.Println(d)
		}
	}
	return nil
}
