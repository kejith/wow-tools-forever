package upgrades

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func parseLuaTableLiteral(s string) (*sv.Table, error) {
	f, err := sv.Parse([]byte("t = " + s))
	if err != nil {
		return nil, err
	}
	return f.Tab("t"), nil
}

func parseLuaMergeBlocks(raw []byte, prefix string) []*sv.Table {
	var out []*sv.Table
	s := string(raw)
	pos := 0
	for {
		idx := strings.Index(s[pos:], prefix)
		if idx < 0 {
			break
		}
		start := pos + idx + len(prefix)
		brace := strings.IndexByte(s[start:], '{')
		if brace < 0 {
			break
		}
		tStart := start + brace
		tEnd := findMatchingBrace(s, tStart)
		if tEnd <= tStart {
			break
		}
		if tab, err := parseLuaTableLiteral(s[tStart:tEnd]); err == nil && tab != nil {
			out = append(out, tab)
		}
		pos = tEnd
	}
	return out
}

func parseLuaNamedTable(s, name string) *sv.Table {
	needle := name + " = (function() return "
	idx := strings.Index(s, needle)
	if idx < 0 {
		return nil
	}
	start := idx + len(needle)
	brace := strings.IndexByte(s[start:], '{')
	if brace < 0 {
		return nil
	}
	tStart := start + brace
	tEnd := findMatchingBrace(s, tStart)
	if tEnd <= tStart {
		return nil
	}
	tab, err := parseLuaTableLiteral(s[tStart:tEnd])
	if err != nil {
		return nil
	}
	return tab
}

func findMatchingBrace(s string, start int) int {
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

var fmbClassMap = map[string]string{
	"warrior": "WARRIOR", "paladin": "PALADIN", "hunter": "HUNTER",
	"rogue": "ROGUE", "priest": "PRIEST", "shaman": "SHAMAN",
	"mage": "MAGE", "warlock": "WARLOCK", "druid": "DRUID",
}

var fmbSlotInv = map[string]int64{
	"head": 1, "neck": 2, "shoulder": 3, "chest": 5, "waist": 6, "legs": 7,
	"feet": 8, "wrist": 9, "hands": 10, "finger": 11, "trinket": 12,
	"one-hand": 13, "shield": 14, "ranged": 15, "back": 16, "two-hand": 17,
	"main-hand": 21, "off-hand": 22, "held-in-off-hand": 23, "thrown": 25, "wand": 26, "relic": 28,
}

func mergeLiveForeverMyBis(cat *BiSCatalog, wow, locale string) bool {
	dir := filepath.Join(wow, "Interface", "AddOns", "ForeverMyBis", "Data")
	itemsRaw, err := os.ReadFile(filepath.Join(dir, "Items.lua"))
	if err != nil {
		return false
	}
	itemsStr := string(itemsRaw)

	// Parse lookup tables at bottom of Items.lua.
	npcs := parseLuaNamedTable(itemsStr, "ns.npcs")
	quests := parseLuaNamedTable(itemsStr, "ns.quests")
	placesTab := parseLuaNamedTable(itemsStr, "ns.places")
	placeMaps := parseLuaNamedTable(itemsStr, "ns.placeMaps")
	skillsTab := parseLuaNamedTable(itemsStr, "ns.skills")
	factionsTab := parseLuaNamedTable(itemsStr, "ns.factions")

	var places []string
	if placesTab != nil {
		for _, v := range placesTab.List() {
			if s, ok := v.(string); ok {
				places = append(places, s)
			}
		}
	}

	// Parse Stats.lua (if present).
	liveStats := map[int64]string{}
	if statsRaw, err := os.ReadFile(filepath.Join(dir, "Stats.lua")); err == nil {
		for _, blk := range parseLuaMergeBlocks(statsRaw, "merge(") {
			for i, k := range blk.Keys() {
				if id, ok := intKey(k); ok && id > 0 {
					if s, ok := blk.Values()[i].(string); ok {
						liveStats[id] = s
					}
				}
			}
		}
	}

	// Parse Procs.lua (if present).
	liveProcs := map[int64][]string{}
	if procsRaw, err := os.ReadFile(filepath.Join(dir, "Procs.lua")); err == nil {
		for _, blk := range parseLuaMergeBlocks(procsRaw, "merge(") {
			for i, k := range blk.Keys() {
				id, ok := intKey(k)
				if !ok || id <= 0 {
					continue
				}
				arr, ok := blk.Values()[i].(*sv.Table)
				if !ok {
					continue
				}
				var list []string
				for _, pt := range arr.Tables() {
					n := pt.Str("n")
					if n == "" {
						continue
					}
					if r := pt.Str("r"); r != "" {
						list = append(list, fmt.Sprintf("%s (%s)", n, r))
					} else {
						list = append(list, n)
					}
				}
				if len(list) > 0 {
					liveProcs[id] = list
				}
			}
		}
	}

	// Parse Names_deDE.lua when present (for German names & dungeon names).
	liveDE := map[int64]string{}
	if deRaw, err := os.ReadFile(filepath.Join(dir, "Names_deDE.lua")); err == nil {
		deStr := string(deRaw)
		if iIdx := strings.Index(deStr, "N.i = {}"); iIdx >= 0 {
			endIdx := strings.Index(deStr[iIdx:], "N.s = {}")
			seg := deStr[iIdx:]
			if endIdx > 0 {
				seg = deStr[iIdx : iIdx+endIdx]
			}
			for _, blk := range parseLuaMergeBlocks([]byte(seg), "merge(N.i,") {
				for i, k := range blk.Keys() {
					if id, ok := intKey(k); ok && id > 0 {
						if s, ok := blk.Values()[i].(string); ok {
							liveDE[id] = s
						}
					}
				}
			}
		}
		if dIdx := strings.Index(deStr, "N.d = {}"); dIdx >= 0 {
			endIdx := strings.Index(deStr[dIdx:], "N.e = {}")
			seg := deStr[dIdx:]
			if endIdx > 0 {
				seg = deStr[dIdx : dIdx+endIdx]
			}
			for _, blk := range parseLuaMergeBlocks([]byte(seg), "merge(N.d,") {
				for i, k := range blk.Keys() {
					ks, ok1 := k.(string)
					vs, ok2 := blk.Values()[i].(string)
					if ok1 && ok2 {
						cat.PlacesDE[ks] = vs
					}
				}
			}
		}
	}

	// Parse Items.lua merge blocks.
	parsed := 0
	for _, blk := range parseLuaMergeBlocks(itemsRaw, "merge(") {
		for i, k := range blk.Keys() {
			id, ok := intKey(k)
			if !ok || id <= 0 {
				continue
			}
			it, ok := blk.Values()[i].(*sv.Table)
			if !ok || sv.Truthy(it.Get("bi")) || sv.Truthy(it.Get("u")) {
				continue
			}
			q, _ := it.Num("q")
			if q < 2 {
				continue
			}
			sources := fmbSources(it, npcs, quests, places, placeMaps, skillsTab, factionsTab)
			if len(sources) == 0 {
				continue
			}
			existing := cat.Items[id]
			if existing == nil {
				existing = &BiSCatalogItem{ID: id}
				cat.Items[id] = existing
			}
			if n := it.Str("n"); n != "" {
				existing.Name = n
			}
			if dn := liveDE[id]; dn != "" {
				existing.NameDE = dn
			}
			existing.Quality = int64(q)
			if il, ok := it.Num("i"); ok && il > 0 {
				existing.ItemLvl = int64(il)
			}
			if rl, ok := it.Num("r"); ok && rl > 0 {
				existing.ReqLvl = int64(rl)
			}
			if existing.InvType == 0 {
				if inv, ok := fmbSlotInv[it.Str("s")]; ok {
					existing.InvType = inv
				}
			}
			if b := it.Str("b"); b != "" {
				existing.Bind = b
			}
			if f := it.Str("f"); f == "alliance" || f == "horde" {
				existing.Faction = f
			}
			if clTab := it.Tab("cl"); clTab.Len() > 0 {
				var cls []string
				for _, v := range clTab.List() {
					if cs, ok := v.(string); ok {
						if mapped, ok := fmbClassMap[strings.ToLower(cs)]; ok {
							cls = append(cls, mapped)
						}
					}
				}
				if len(cls) > 0 {
					existing.Classes = cls
				}
			}
			existing.Sources = mergeBiSSources(existing.Sources, sources)
			if stStr := liveStats[id]; stStr != "" {
				existing.StatStr = stStr
				stats, u, th, hp := parseCompactStats(stStr)
				existing.RawStats = stats
				existing.Unique = existing.Unique || u
				existing.TwoHand = th || existing.InvType == 17
				existing.HasProc = existing.HasProc || hp
			}
			if pr := liveProcs[id]; len(pr) > 0 {
				existing.Procs = pr
				existing.HasProc = true
			}
			parsed++
		}
	}
	// Also apply live Stats.lua to any catalog item not in Items.lua (e.g. raid items).
	for id, stStr := range liveStats {
		if it := cat.Items[id]; it != nil && len(it.RawStats) == 0 {
			it.StatStr = stStr
			stats, u, th, hp := parseCompactStats(stStr)
			it.RawStats = stats
			it.Unique = it.Unique || u
			it.TwoHand = th || it.InvType == 17
			it.HasProc = it.HasProc || hp
		}
	}
	return parsed > 0
}

func fmbLookup(tab *sv.Table, key any) string {
	if tab == nil || key == nil {
		return ""
	}
	if s, ok := key.(string); ok {
		return s
	}
	if id, ok := intKey(key); ok {
		if s, ok := tab.Get(id).(string); ok {
			return s
		}
	}
	return ""
}

func fmbSources(it, npcs, quests *sv.Table, places []string, placeMaps, skillsTab, factionsTab *sv.Table) []BiSSource {
	var out []BiSSource
	dzSet := map[string]bool{}
	var dzFirst string
	for _, v := range it.Tab("dz").List() {
		if s, ok := v.(string); ok && s != "" {
			dzSet[s] = true
			if dzFirst == "" {
				dzFirst = s
			}
		}
	}
	for _, rec := range it.Tab("so").Tables() {
		k := rec.Str("k")
		rf := ""
		switch rec.Str("f") {
		case "a":
			rf = "alliance"
		case "h":
			rf = "horde"
		}
		switch k {
		case "d":
			wVal := rec.Get("w")
			wIdx, hasWIdx := intKey(wVal)
			place := ""
			if hasWIdx && wIdx >= 1 && int(wIdx) <= len(places) {
				place = places[wIdx-1]
			} else if s, ok := wVal.(string); ok {
				place = s
			}
			who := fmbLookup(npcs, rec.Get("n"))
			if who == "World Drop" && place == "" {
				out = append(out, BiSSource{Kind: SrcWorld, Label: "World Drop", Faction: rf})
				continue
			}
			cat := SrcWorld
			switch {
			case raidPlaces[place]:
				cat = SrcRaid
			case dungeonPlaces[place]:
				cat = SrcDungeon
			case len(dzSet) > 0:
				cat = SrcDungeon
				if place == "" {
					place = dzFirst
				}
			case hasWIdx && place != "" && (placeMaps == nil || placeMaps.Get(wIdx) == nil):
				cat = SrcDungeon
			}
			label := "Drop"
			if who != "" && place != "" {
				label = who + ", " + place
			} else if who != "" {
				label = who
			} else if place != "" {
				label = place
			}
			out = append(out, BiSSource{Kind: cat, Label: label, Place: place, Faction: rf})
		case "q":
			qVal := rec.Get("q")
			qid, _ := intKey(qVal)
			qtitle := fmbLookup(quests, qVal)
			if qtitle == "" {
				qtitle = "Quest"
			}
			qt := rec.Str("t")
			cat := SrcQuest
			if qt == "r" {
				cat = SrcRaid
			}
			qlv, _ := rec.Num("lv")
			out = append(out, BiSSource{Kind: cat, Label: qtitle, QuestID: qid, QuestLvl: int64(qlv), QuestType: qt, Faction: rf})
		case "c":
			sk, _ := rec.Num("sk")
			sr, _ := rec.Num("r")
			sname := fmbLookup(skillsTab, int64(sk))
			if sname == "" {
				sname = skillLineNames[int64(sk)]
			}
			if sname == "" {
				sname = "Crafted"
			}
			label := sname
			if sr > 0 {
				label = fmt.Sprintf("%s %d", sname, int64(sr))
			}
			out = append(out, BiSSource{Kind: SrcCrafted, Label: label, Skill: int64(sk), SkillRank: int64(sr)})
		case "v":
			who := fmbLookup(npcs, rec.Get("n"))
			if who == "" {
				who = "Vendor"
			}
			place := ""
			if wIdx, ok := intKey(rec.Get("w")); ok && wIdx >= 1 && int(wIdx) <= len(places) {
				place = places[wIdx-1]
			}
			label := who
			if place != "" {
				label = who + ", " + place
			}
			out = append(out, BiSSource{Kind: SrcVendor, Label: label, Place: place, Faction: rf})
		case "r":
			label := "Reputation"
			if rep := it.Tab("rep"); rep.Len() > 0 {
				if fn := fmbLookup(factionsTab, rep.Get("f")); fn != "" {
					label = fn
				} else if n := rep.Str("n"); n != "" {
					label = n
				}
			}
			out = append(out, BiSSource{Kind: SrcReputation, Label: label, Faction: rf})
		case "h", "hm":
			label := "PvP / Honor"
			if rk, ok := rec.Num("rk"); ok && rk > 0 {
				label = fmt.Sprintf("PvP Rank %d", int64(rk))
			}
			out = append(out, BiSSource{Kind: SrcPvP, Label: label, Faction: rf})
		case "w":
			out = append(out, BiSSource{Kind: SrcWorld, Label: "World Drop"})
		}
	}
	return dedupeBiSSources(out)
}

func dedupeBiSSources(in []BiSSource) []BiSSource {
	seen := map[string]bool{}
	var out []BiSSource
	for _, s := range in {
		key := fmt.Sprintf("%s|%s|%s|%d", s.Kind, s.Label, s.Faction, s.QuestID)
		if !seen[key] {
			seen[key] = true
			out = append(out, s)
		}
	}
	return out
}

func mergeBiSSources(base, extra []BiSSource) []BiSSource {
	return dedupeBiSSources(append(append([]BiSSource(nil), base...), extra...))
}

// ---------- Live AtlasLootContinued parser (runtime-only, never bundled) ----------

var (
	alDataStartRe = regexp.MustCompile(`(?m)^data\["([^"]+)"\]\s*=\s*\{`)
	alContentRe   = regexp.MustCompile(`ContentType\s*=\s*([A-Z0-9_]+)`)
	alBossNameRe  = regexp.MustCompile(`name\s*=\s*(?:AL\["([^"]+)"\]|"([^"]+)")`)
	alItemRowRe   = regexp.MustCompile(`\{\s*\d+\s*,\s*(\d{3,6})\b`)
)

// atlasInstanceNames maps AtlasLoot table keys to clean English instance names.
var atlasInstanceNames = map[string]string{
	"MoltenCore":         "Molten Core",
	"Onyxia":             "Onyxia's Lair",
	"OnyxiasLair":        "Onyxia's Lair",
	"BlackwingLair":      "Blackwing Lair",
	"Zul'Gurub":          "Zul'Gurub",
	"TheRuinsofAhnQiraj": "Ruins of Ahn'Qiraj",
	"TheTempleofAhnQiraj": "Temple of Ahn'Qiraj",
	"Naxxramas":          "Naxxramas",
	"WorldBosses":        "World Bosses",
	"MountHyjal":         "Mount Hyjal",
	"BarrowDeeps":        "Barrow Deeps",
	// Forever dungeons
	"TheHallOfThanes":        "The Hall of Thanes",
	"RuinsOfLordaeron":       "Ruins of Lordaeron",
	"ExcavationSiteWetlands": "Excavation Site: Wetlands",
	"CityOfDalaran":          "City of Dalaran",
	"TheDrownedCity":         "The Drowned City",
	"KroldokStronghold":      "Krol'dok Stronghold",
	"AlcazPrison":            "Alcaz Prison",
	"BlackmawHold":           "Blackmaw Hold",
	"ShapersTerrace":         "The Shaper's Terrace",
}

func mergeLiveAtlasLoot(cat *BiSCatalog, wow string) bool {
	dir := filepath.Join(wow, "Interface", "AddOns", "AtlasLootContinued_DungeonsAndRaids")
	loaded := false
	for _, fname := range []string{"data.lua", "data-forever.lua"} {
		raw, err := os.ReadFile(filepath.Join(dir, fname))
		if err != nil {
			continue
		}
		if parseAtlasLootFile(cat, string(raw), fname == "data-forever.lua") {
			loaded = true
		}
	}
	return loaded
}

func parseAtlasLootFile(cat *BiSCatalog, txt string, foreverFile bool) bool {
	locs := alDataStartRe.FindAllStringSubmatchIndex(txt, -1)
	if len(locs) == 0 {
		return false
	}
	added := 0
	for i, loc := range locs {
		key := txt[loc[2]:loc[3]]
		end := len(txt)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		block := txt[loc[0]:end]
		header := block
		if len(header) > 600 {
			header = header[:600]
		}
		isRaid := false
		if m := alContentRe.FindStringSubmatch(header); m != nil {
			ct := m[1]
			isRaid = strings.Contains(ct, "RAID")
		}
		if !isRaid && !foreverFile {
			// From Classic data.lua, only import Raid tables (dungeons are already in ForeverMyBis/bundled).
			continue
		}
		instName := atlasInstanceNames[key]
		if instName == "" {
			instName = strings.TrimSuffix(key, "Forever")
		}
		srcKind := SrcDungeon
		if isRaid || raidPlaces[instName] {
			srcKind = SrcRaid
		}
		// Walk line by line inside items = { ... } tracking current boss name.
		itemsIdx := strings.Index(block, "items = {")
		if itemsIdx < 0 {
			itemsIdx = strings.Index(block, "items={")
		}
		if itemsIdx < 0 {
			continue
		}
		boss := ""
		for _, line := range strings.Split(block[itemsIdx:], "\n") {
			if bm := alBossNameRe.FindStringSubmatch(line); bm != nil {
				if bm[1] != "" {
					boss = bm[1]
				} else if bm[2] != "" {
					boss = bm[2]
				}
				continue
			}
			for _, im := range alItemRowRe.FindAllStringSubmatch(line, -1) {
				iid, err := strconv.ParseInt(im[1], 10, 64)
				if err != nil || iid <= 0 {
					continue
				}
				label := instName
				if boss != "" && boss != instName {
					label = boss + ", " + instName
				}
				it := cat.Items[iid]
				if it == nil {
					it = &BiSCatalogItem{ID: iid}
					cat.Items[iid] = it
				}
				// Don't duplicate dungeon sources if ForeverMyBis already gave a dungeon boss source.
				if srcKind == SrcDungeon && hasSourceKind(it.Sources, SrcDungeon) {
					continue
				}
				it.Sources = mergeBiSSources(it.Sources, []BiSSource{{
					Kind:  srcKind,
					Label: label,
					Place: instName,
				}})
				added++
			}
		}
	}
	return added > 0
}

func hasSourceKind(srcs []BiSSource, kind string) bool {
	for _, s := range srcs {
		if s.Kind == kind {
			return true
		}
	}
	return false
}

// ---------- DB2 Enrichment (Item, ItemSparse, RandPropPoints, ItemDamage*, ItemEffect, SpellEffect, SkillLineAbility) ----------

// classMaskToFiles decodes WoW AllowableClass bitmask into classFile strings.
