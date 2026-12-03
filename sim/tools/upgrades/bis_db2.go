package upgrades

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kejith/wow-tools-forever/sim/db2"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/internal/tables"
)

var classBitFiles = []struct {
	bit  int
	file string
}{
	{1 << 0, "WARRIOR"},
	{1 << 1, "PALADIN"},
	{1 << 2, "HUNTER"},
	{1 << 3, "ROGUE"},
	{1 << 4, "PRIEST"},
	{1 << 6, "SHAMAN"},
	{1 << 7, "MAGE"},
	{1 << 8, "WARLOCK"},
	{1 << 10, "DRUID"},
}

func decodeClassMask(mask int) []string {
	if mask <= 0 {
		return nil
	}
	var out []string
	for _, cb := range classBitFiles {
		if mask&cb.bit != 0 {
			out = append(out, cb.file)
		}
	}
	// If all 9 Classic classes are set, treat as unrestricted.
	if len(out) >= 9 {
		return nil
	}
	return out
}

// Classic Alliance/Horde race masks (Human=1, Dwarf=4, NightElf=8, Gnome=64; Orc=2, Undead=16, Tauren=32, Troll=128).
const (
	allianceRaceMask = 1 | 4 | 8 | 64
	hordeRaceMask    = 2 | 16 | 32 | 128
)

func decodeRaceFaction(mask int) string {
	if mask <= 0 {
		return ""
	}
	a := (mask & allianceRaceMask) != 0
	h := (mask & hordeRaceMask) != 0
	if a && !h {
		return "alliance"
	}
	if h && !a {
		return "horde"
	}
	return ""
}

func enrichCatalogFromDB2(cat *BiSCatalog, build, locale, cache string) bool {
	if cache == "" {
		cache = tables.CacheDir()
	}
	if build == "" {
		build = cat.Build
	}
	if build == "" {
		return false
	}
	// Ensure essential tables exist (gracefully no-ops when offline).
	for _, name := range []string{"Item", "ItemSparse", "RandPropPoints", "ItemDamageOneHand", "ItemDamageOneHandCaster", "ItemDamageTwoHand", "ItemDamageTwoHandCaster", "ItemEffect", "ItemXItemEffect", "SpellEffect", "SkillLineAbility"} {
		tables.Ensure(cache, name, build, locale)
	}
	itemTab, err := db2.Load(cache, "Item", build, locale)
	if err != nil {
		return false
	}

	// 1. Item.db2: authoritative ClassID, SubclassID, InventoryType for every item.
	type itemMeta struct {
		cls, sub, inv int64
	}
	metaMap := make(map[int64]itemMeta, itemTab.Len())
	cID := itemTab.Col("ID")
	cCls := itemTab.Col("ClassID")
	cSub := itemTab.Col("SubclassID")
	cInv := itemTab.Col("InventoryType")
	for i := 0; i < itemTab.Len(); i++ {
		r := itemTab.Row(i)
		id := int64(r.IntAt(cID))
		if id <= 0 {
			continue
		}
		m := itemMeta{int64(r.IntAt(cCls)), int64(r.IntAt(cSub)), int64(r.IntAt(cInv))}
		metaMap[id] = m
		if it := cat.Items[id]; it != nil {
			it.ClassID = m.cls
			it.SubID = m.sub
			if m.inv > 0 {
				it.InvType = m.inv
				it.TwoHand = m.inv == 17
			}
		}
	}

	// 2. SkillLineAbility + SpellEffect(CreateItem=24): detect all DB2 crafted equippable items.
	skillTab, _ := db2.Load(cache, "SkillLineAbility", build, locale)
	spellEffTab, _ := db2.Load(cache, "SpellEffect", build, locale)
	if skillTab != nil && spellEffTab != nil {
		spellToSkill := map[int]struct{ sk, sr int64 }{}
		cSkLine := skillTab.Col("SkillLine")
		cSkSpell := skillTab.Col("Spell")
		cSkMin := skillTab.Col("MinSkillLineRank")
		for i := 0; i < skillTab.Len(); i++ {
			r := skillTab.Row(i)
			sk := int64(r.IntAt(cSkLine))
			if _, ok := skillLineNames[sk]; !ok {
				continue
			}
			sp := r.IntAt(cSkSpell)
			if sp > 0 {
				spellToSkill[sp] = struct{ sk, sr int64 }{sk, int64(r.IntAt(cSkMin))}
			}
		}
		cESpell := spellEffTab.Col("SpellID")
		cEEff := spellEffTab.Col("Effect")
		cEItem := spellEffTab.Col("EffectItemType")
		if cESpell >= 0 && cEEff >= 0 && cEItem >= 0 {
			for i := 0; i < spellEffTab.Len(); i++ {
				r := spellEffTab.Row(i)
				if r.IntAt(cEEff) != 24 { // SPELL_EFFECT_CREATE_ITEM
					continue
				}
				skInfo, ok := spellToSkill[r.IntAt(cESpell)]
				if !ok {
					continue
				}
				iid := int64(r.IntAt(cEItem))
				m, ok := metaMap[iid]
				if !ok || invTypeToEquipLoc[m.inv] == "" {
					continue
				}
				it := cat.Items[iid]
				if it == nil {
					it = &BiSCatalogItem{ID: iid, ClassID: m.cls, SubID: m.sub, InvType: m.inv, TwoHand: m.inv == 17}
					cat.Items[iid] = it
				}
				if !hasSourceKind(it.Sources, SrcCrafted) {
					sname := skillLineNames[skInfo.sk]
					rank := skInfo.sr
					if rank <= 1 {
						rank = 0
					}
					label := sname
					if rank > 0 {
						label = fmt.Sprintf("%s %d", sname, rank)
					}
					it.Sources = mergeBiSSources(it.Sources, []BiSSource{{
						Kind:      SrcCrafted,
						Label:     label,
						Skill:     skInfo.sk,
						SkillRank: rank,
					}})
				}
			}
		}
	}

	// 3. RandPropPoints & ItemDamage tables for reconstructing stats of items not in Stats.lua (e.g. Raid items!).
	rppTab, _ := db2.Load(cache, "RandPropPoints", build, locale)
	rppRow := map[int]db2.Row{}
	if rppTab != nil {
		cRID := rppTab.Col("ID")
		for i := 0; i < rppTab.Len(); i++ {
			r := rppTab.Row(i)
			rppRow[r.IntAt(cRID)] = r
		}
	}
	loadDmgTable := func(name string) map[int][7]float64 {
		out := map[int][7]float64{}
		t, err := db2.Load(cache, name, build, locale)
		if err != nil {
			return out
		}
		cIL := t.Col("ItemLevel")
		var qCols [7]int
		for q := 0; q < 7; q++ {
			qCols[q] = t.Col(fmt.Sprintf("Quality_%d", q))
		}
		for i := 0; i < t.Len(); i++ {
			r := t.Row(i)
			il := r.IntAt(cIL)
			var vals [7]float64
			for q := 0; q < 7; q++ {
				if qCols[q] >= 0 {
					vals[q] = r.FloatAt(qCols[q])
				}
			}
			out[il] = vals
		}
		return out
	}
	dmg1H := loadDmgTable("ItemDamageOneHand")
	dmg1HCaster := loadDmgTable("ItemDamageOneHandCaster")
	dmg2H := loadDmgTable("ItemDamageTwoHand")
	dmg2HCaster := loadDmgTable("ItemDamageTwoHandCaster")

	// 4. ItemSparse (in requested locale, plus fallback enUS): names, quality, reqLevel, class/race masks, stats.
	sparse, err := db2.Load(cache, "ItemSparse", build, locale)
	if err != nil && locale != "enUS" {
		sparse, err = db2.Load(cache, "ItemSparse", build, "enUS")
	}
	if sparse != nil {
		csID := sparse.Col("ID")
		csName := sparse.Col("Display_lang")
		csQ := sparse.Col("OverallQualityID")
		csIL := sparse.Col("ItemLevel")
		csRL := sparse.Col("RequiredLevel")
		csInv := sparse.Col("InventoryType")
		csClass := sparse.Col("AllowableClass")
		csRace := sparse.Col("AllowableRace_0")
		csBond := sparse.Col("Bonding")
		csMax := sparse.Col("MaxCount")
		csFlags1 := sparse.Col("Flags_1")
		csReqSk := sparse.Col("RequiredSkill")
		csReqSkR := sparse.Col("RequiredSkillRank")
		var statTypeCols, statEdCols [10]int
		for k := 0; k < 10; k++ {
			statTypeCols[k] = sparse.Col(fmt.Sprintf("StatModifier_bonusStat_%d", k))
			statEdCols[k] = sparse.Col(fmt.Sprintf("StatPercentEditor_%d", k))
		}

		isDE := strings.HasPrefix(strings.ToLower(locale), "de")
		for i := 0; i < sparse.Len(); i++ {
			r := sparse.Row(i)
			id := int64(r.IntAt(csID))
			it := cat.Items[id]
			if it == nil {
				continue
			}
			q := int64(r.IntAt(csQ))
			if q < 2 {
				continue
			}
			name := r.StrAt(csName)
			if name != "" {
				if isDE {
					it.NameDE = name
					if it.Name == "" {
						it.Name = name
					}
				} else if it.Name == "" {
					it.Name = name
				}
			}
			if it.Quality == 0 {
				it.Quality = q
			}
			il := int64(r.IntAt(csIL))
			if it.ItemLvl == 0 && il > 0 {
				it.ItemLvl = il
			}
			rl := int64(r.IntAt(csRL))
			if it.ReqLvl == 0 && rl > 0 {
				it.ReqLvl = rl
			}
			if csReqSk >= 0 && it.ReqSkill == 0 {
				if sk := int64(r.IntAt(csReqSk)); sk > 0 {
					it.ReqSkill = sk
					if csReqSkR >= 0 {
						it.ReqSkillRank = int64(r.IntAt(csReqSkR))
					}
				}
			}
			inv := int64(r.IntAt(csInv))
			if it.InvType == 0 && inv > 0 {
				it.InvType = inv
				it.TwoHand = inv == 17
			}
			if len(it.Classes) == 0 && csClass >= 0 {
				it.Classes = decodeClassMask(r.IntAt(csClass))
			}
			if it.Faction == "" && csRace >= 0 {
				it.Faction = decodeRaceFaction(r.IntAt(csRace))
			}
			if it.Bind == "" && csBond >= 0 {
				switch r.IntAt(csBond) {
				case 1:
					it.Bind = "bop"
				case 2:
					it.Bind = "boe"
				}
			}
			if csMax >= 0 && r.IntAt(csMax) == 1 {
				it.Unique = true
			}
			if csFlags1 >= 0 && (r.IntAt(csFlags1)&524288) != 0 { // Unique-Equipped
				it.Unique = true
			}

			// Reconstruct stats from RandPropPoints + ItemDamage if not already populated by Stats.lua.
			if len(it.RawStats) == 0 && il > 0 {
				stats := map[string]float64{}
				if rr, ok := rppRow[int(il)]; ok {
					b, okB := randPropBucket[it.InvType]
					if !okB {
						b = 2
					}
					pref := "Superior"
					switch q {
					case 2:
						pref = "Good"
					case 4, 5:
						pref = "Epic"
					}
					pts := float64(rr.IntAt(rppTab.Col(fmt.Sprintf("%s_%d", pref, b))))
					for k := 0; k < 10; k++ {
						if statTypeCols[k] < 0 || statEdCols[k] < 0 {
							continue
						}
						st := r.IntAt(statTypeCols[k])
						ed := r.IntAt(statEdCols[k])
						if st < 0 || ed == 0 {
							continue
						}
						if modKey, ok := db2BonusStatKey[st]; ok {
							val := math.Round(pts * float64(ed) / 10000.0)
							if val != 0 {
								stats[modKey] += val
							}
						}
					}
				}
				// Weapon DPS from ItemDamage*.db2 when weapon.
				if it.ClassID == 2 && q >= 0 && q < 7 {
					caster := (csFlags1 >= 0 && (r.IntAt(csFlags1)&512) != 0) || it.SubID == 10 || it.SubID == 19
					var tbl map[int][7]float64
					if it.InvType == 17 {
						if caster {
							tbl = dmg2HCaster
						} else {
							tbl = dmg2H
						}
					} else {
						if caster {
							tbl = dmg1HCaster
						} else {
							tbl = dmg1H
						}
					}
					if row, ok := tbl[int(il)]; ok && row[q] > 0 {
						stats["ITEM_MOD_DAMAGE_PER_SECOND_SHORT"] = math.Round(row[q]*10) / 10
					}
				}
				if len(stats) > 0 {
					it.RawStats = stats
				}
			}
		}
	}

	// 5. ItemXItemEffect + ItemEffect: flag on-use / proc items (e.g. Raid trinkets like ToEP)
	// and decode passive Equip: stat auras for DB2-only items whose stats live in SpellEffect.
	ixTab, _ := db2.Load(cache, "ItemXItemEffect", build, locale)
	ieTab, _ := db2.Load(cache, "ItemEffect", build, locale)
	if ixTab != nil && ieTab != nil {
		type effInfo struct {
			trig  int
			spell int
		}
		ieMap := make(map[int]effInfo, ieTab.Len())
		cIEID := ieTab.Col("ID")
		cIETrig := ieTab.Col("TriggerType")
		cIESpell := ieTab.Col("SpellID")
		for i := 0; i < ieTab.Len(); i++ {
			r := ieTab.Row(i)
			ieMap[r.IntAt(cIEID)] = effInfo{r.IntAt(cIETrig), r.IntAt(cIESpell)}
		}
		spellNameTab, _ := db2.Load(cache, "SpellName", build, locale)
		spellNames := map[int]string{}
		if spellNameTab != nil {
			cSNID := spellNameTab.Col("ID")
			cSN := spellNameTab.Col("Name_lang")
			for i := 0; i < spellNameTab.Len(); i++ {
				r := spellNameTab.Row(i)
				spellNames[r.IntAt(cSNID)] = r.StrAt(cSN)
			}
		}
		cIXItem := ixTab.Col("ItemID")
		cIXEff := ixTab.Col("ItemEffectID")
		for i := 0; i < ixTab.Len(); i++ {
			r := ixTab.Row(i)
			iid := int64(r.IntAt(cIXItem))
			it := cat.Items[iid]
			if it == nil {
				continue
			}
			ef, ok := ieMap[r.IntAt(cIXEff)]
			if !ok || ef.spell <= 0 {
				continue
			}
			// TriggerType 0=OnUse, 2=ChanceOnHit
			if ef.trig == 0 || ef.trig == 2 {
				it.HasProc = true
				if len(it.Procs) == 0 {
					if sn := spellNames[ef.spell]; sn != "" {
						prefix := "Use"
						if ef.trig == 2 {
							prefix = "Proc"
						}
						it.Procs = append(it.Procs, prefix+": "+sn)
					}
				}
			}
		}
	}

	return true
}

// DisplayName returns the localized name of a BiS catalog item.
func (it *BiSCatalogItem) DisplayName(lang string) string {
	if lang == "de" && it.NameDE != "" {
		return it.NameDE
	}
	if it.Name != "" {
		return it.Name
	}
	if it.NameDE != "" {
		return it.NameDE
	}
	return fmt.Sprintf("Item #%d", it.ID)
}

// EquipLoc returns the WoW INVTYPE_* string for this item.
func (it *BiSCatalogItem) EquipLoc() string {
	return invTypeToEquipLoc[it.InvType]
}

// ToSVTable converts a BiSCatalogItem into a *sv.Table compatible with NormStats, NormItem, Short, and Tooltip.
// If an in-game exported item exists in exported, its authoritative stats & tooltip are preferred.
func (it *BiSCatalogItem) ToSVTable(exported *sv.Table, lang string) *sv.Table {
	if exported != nil {
		return exported
	}
	t := sv.NewTable()
	t.Set("id", it.ID)
	t.Set("name", it.DisplayName(lang))
	t.Set("quality", it.Quality)
	t.Set("ilvl", it.ItemLvl)
	t.Set("reqLevel", it.ReqLvl)
	t.Set("equipLoc", it.EquipLoc())
	t.Set("classID", it.ClassID)
	t.Set("subclassID", it.SubID)
	st := sv.NewTable()
	// Deterministic key order for reproducible stat summaries.
	keys := make([]string, 0, len(it.RawStats))
	for k := range it.RawStats {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := it.RawStats[k]; v != 0 {
			st.Set(k, v)
		}
	}
	t.Set("stats", st)
	return t
}

var fallbackPlacesDE = map[string]string{
	"Molten Core":         "Geschmolzener Kern",
	"Onyxia's Lair":       "Onyxias Hort",
	"Blackwing Lair":      "Pechschwingenhort",
	"Zul'Gurub":           "Zul'Gurub",
	"Ruins of Ahn'Qiraj":  "Ruinen von Ahn'Qiraj",
	"Temple of Ahn'Qiraj": "Tempel von Ahn'Qiraj",
	"Naxxramas":           "Naxxramas",
	"World Bosses":        "Weltbosse",
	"Mount Hyjal":         "Berg Hyjal",
	"Barrow Deeps":        "Grabhügeltiefen",
}

// LocalizePlace translates a dungeon/raid/zone name when language is German.
func (c *BiSCatalog) LocalizePlace(place, lang string) string {
	if lang == "de" {
		if de, ok := c.PlacesDE[place]; ok && de != "" {
			return de
		}
		if de, ok := fallbackPlacesDE[place]; ok && de != "" {
			return de
		}
	}
	return place
}

// SourceKindLabel returns the localized short label of a source category.
func SourceKindLabel(kind string) string {
	switch kind {
	case SrcQuest:
		return i18n.T("Quest")
	case SrcDungeon:
		return i18n.T("Dungeon")
	case SrcRaid:
		return i18n.T("Raid")
	case SrcCrafted:
		return i18n.T("Profession")
	case SrcVendor:
		return i18n.T("Vendor")
	case SrcReputation:
		return i18n.T("Reputation")
	case SrcPvP:
		return i18n.T("PvP")
	case SrcWorld:
		return i18n.T("World drop")
	default:
		return kind
	}
}

// FormatSourceLabel localizes the place and profession parts of a source label.
func (c *BiSCatalog) FormatSourceLabel(s BiSSource, lang string) string {
	if s.Kind == SrcCrafted && s.Skill > 0 {
		name := skillLocalized(s.Skill, lang)
		if s.SkillRank > 0 {
			return fmt.Sprintf("%s %d", name, s.SkillRank)
		}
		return name
	}
	if s.Kind == SrcWorld && s.Label == "World Drop" {
		return i18n.T("World drop")
	}
	label := s.Label
	if lang == "de" && s.Place != "" {
		if de := c.LocalizePlace(s.Place, lang); de != "" && de != s.Place {
			label = strings.Replace(label, s.Place, de, 1)
		}
	}
	if s.Kind == SrcQuest && s.QuestType != "" {
		var tag string
		switch s.QuestType {
		case "d":
			tag = i18n.T("Dungeon")
		case "r":
			tag = i18n.T("Raid")
		case "e":
			tag = i18n.T("Elite")
		case "g":
			tag = i18n.T("Group")
		}
		if tag != "" {
			label = fmt.Sprintf("%s (%s)", label, tag)
		}
	}
	return label
}

func skillLocalized(skillID int64, lang string) string {
	if lang == "de" {
		switch skillID {
		case 164:
			return "Schmiedekunst"
		case 165:
			return "Lederverarbeitung"
		case 171:
			return "Alchemie"
		case 182:
			return "Kräuterkunde"
		case 185:
			return "Kochkunst"
		case 197:
			return "Schneiderei"
		case 202:
			return "Ingenieurskunst"
		case 333:
			return "Verzauberkunst"
		}
	}
	if s, ok := skillLineNames[skillID]; ok {
		return s
	}
	return i18n.T("Profession")
}

// BiSCatalogUpdated returns a short timestamp string when live addon data is loaded (used for UI diagnostics).
func BiSCatalogUpdated(wow string) string {
	p := filepath.Join(wow, "Interface", "AddOns", "ForeverMyBis", "Data", "Items.lua")
	if st, err := os.Stat(p); err == nil {
		return st.ModTime().UTC().Format(time.DateOnly)
	}
	return ""
}
