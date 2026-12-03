package upgrades

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"

	"github.com/kejith/wow-tools-forever/sim/data"
	"github.com/kejith/wow-tools-forever/sim/internal/tables"
)

// BiS source category keys (canonical English values shared between Go and JS).
const (
	SrcQuest      = "quest"
	SrcDungeon    = "dungeon"
	SrcRaid       = "raid"
	SrcCrafted    = "crafted"
	SrcVendor     = "vendor"
	SrcReputation = "reputation"
	SrcPvP        = "pvp"
	SrcWorld      = "world"
)

// AllSourceCategories is the canonical display order of source filters.
var AllSourceCategories = []string{
	SrcQuest, SrcDungeon, SrcRaid, SrcCrafted, SrcVendor, SrcReputation, SrcPvP, SrcWorld,
}

// DefaultBiSSources are the primary categories enabled by default.
var DefaultBiSSources = []string{SrcQuest, SrcDungeon, SrcRaid, SrcCrafted}

// BiSSource describes one way to obtain an item.
type BiSSource struct {
	Kind      string `json:"k"`
	Label     string `json:"l"`
	Place     string `json:"p,omitempty"`
	QuestID   int64  `json:"qid,omitempty"`
	QuestLvl  int64  `json:"qlv,omitempty"`
	QuestType string `json:"qt,omitempty"`
	Skill     int64  `json:"sk,omitempty"`
	SkillRank int64  `json:"sr,omitempty"`
	Faction   string `json:"f,omitempty"`
}

// BiSCatalogItem is one equippable item in the merged BiS catalog.
type BiSCatalogItem struct {
	ID       int64       `json:"-"`
	Name     string      `json:"n"`
	NameDE   string      `json:"nd,omitempty"`
	Quality      int64       `json:"q"`
	ItemLvl      int64       `json:"i"`
	ReqLvl       int64       `json:"r"`
	ReqSkill     int64       `json:"rs,omitempty"`
	ReqSkillRank int64       `json:"rsr,omitempty"`
	ClassID      int64       `json:"c"`
	SubID    int64       `json:"sc"`
	InvType  int64       `json:"inv"`
	Classes  []string    `json:"cl,omitempty"`
	Faction  string      `json:"f,omitempty"`
	Bind     string      `json:"b,omitempty"`
	Unique   bool        `json:"u,omitempty"`
	StatStr  string      `json:"st,omitempty"`
	Sources  []BiSSource `json:"so,omitempty"`
	Procs    []string    `json:"pr,omitempty"`
	HasProc  bool        `json:"-"`
	TwoHand  bool        `json:"-"`
	RawStats map[string]float64 `json:"-"` // populated from StatStr or DB2
}

// BiSCatalog holds all merged equippable items, localized place names, and active data sources.
type BiSCatalog struct {
	Build       string
	PlacesDE    map[string]string
	Items       map[int64]*BiSCatalogItem
	DataSources []string // e.g. ["Bundled", "ForeverMyBis", "AtlasLoot", "DB2"]
}

type bundledCatalogJSON struct {
	Version  int                        `json:"version"`
	Build    string                     `json:"build"`
	PlacesDE map[string]string          `json:"placesDe"`
	Items    map[string]*BiSCatalogItem `json:"items"`
}

var (
	bundledOnce sync.Once
	bundledCat  *bundledCatalogJSON
)

func loadBundledCatalog() *bundledCatalogJSON {
	bundledOnce.Do(func() {
		if len(data.BiSSources) == 0 {
			return
		}
		gz, err := gzip.NewReader(bytes.NewReader(data.BiSSources))
		if err != nil {
			return
		}
		defer gz.Close()
		var c bundledCatalogJSON
		if err := json.NewDecoder(gz).Decode(&c); err == nil {
			bundledCat = &c
		}
	})
	return bundledCat
}

// invTypeToEquipLoc converts DB2 InventoryType integers to WoW INVTYPE_* strings.
var invTypeToEquipLoc = map[int64]string{
	1:  "INVTYPE_HEAD",
	2:  "INVTYPE_NECK",
	3:  "INVTYPE_SHOULDER",
	5:  "INVTYPE_CHEST",
	6:  "INVTYPE_WAIST",
	7:  "INVTYPE_LEGS",
	8:  "INVTYPE_FEET",
	9:  "INVTYPE_WRIST",
	10: "INVTYPE_HAND",
	11: "INVTYPE_FINGER",
	12: "INVTYPE_TRINKET",
	13: "INVTYPE_WEAPON",
	14: "INVTYPE_SHIELD",
	15: "INVTYPE_RANGED",
	16: "INVTYPE_CLOAK",
	17: "INVTYPE_2HWEAPON",
	20: "INVTYPE_ROBE",
	21: "INVTYPE_WEAPONMAINHAND",
	22: "INVTYPE_WEAPONOFFHAND",
	23: "INVTYPE_HOLDABLE",
	25: "INVTYPE_THROWN",
	26: "INVTYPE_RANGEDRIGHT",
	28: "INVTYPE_RELIC",
}

// randPropBucket maps InventoryType to RandPropPoints column index (0..3).
var randPropBucket = map[int64]int{
	1: 0, 5: 0, 7: 0, 17: 0, 20: 0,
	3: 1, 6: 1, 8: 1, 10: 1, 12: 1,
	2: 2, 9: 2, 11: 2, 14: 2, 16: 2, 23: 2,
	13: 3, 15: 3, 21: 3, 22: 3, 25: 3, 26: 3, 28: 3,
}

// DB2 ItemModType (StatModifier_bonusStat_*) -> WoW ITEM_MOD_*_SHORT key used by NormStats / NormItem.
var db2BonusStatKey = map[int]string{
	3:  "ITEM_MOD_AGILITY_SHORT",
	4:  "ITEM_MOD_STRENGTH_SHORT",
	5:  "ITEM_MOD_INTELLECT_SHORT",
	6:  "ITEM_MOD_SPIRIT_SHORT",
	7:  "ITEM_MOD_STAMINA_SHORT",
	12: "ITEM_MOD_DEFENSE_SKILL_RATING_SHORT",
	13: "ITEM_MOD_DODGE_RATING_SHORT",
	14: "ITEM_MOD_PARRY_RATING_SHORT",
	15: "ITEM_MOD_BLOCK_RATING_SHORT",
	31: "ITEM_MOD_HIT_RATING_SHORT",
	32: "ITEM_MOD_CRIT_RATING_SHORT",
	36: "ITEM_MOD_HASTE_RATING_SHORT",
	38: "ITEM_MOD_ATTACK_POWER_SHORT",
	39: "ITEM_MOD_RANGED_ATTACK_POWER_SHORT",
	41: "ITEM_MOD_SPELL_HEALING_DONE_SHORT",
	42: "ITEM_MOD_SPELL_DAMAGE_DONE_SHORT",
	43: "ITEM_MOD_MANA_REGENERATION_SHORT",
	45: "ITEM_MOD_SPELL_POWER_SHORT",
	46: "ITEM_MOD_HEALTH_REGEN_SHORT",
	48: "ITEM_MOD_BLOCK_VALUE_SHORT",
	50: "RESISTANCE0_NAME",
}

// compactStatToItemMod maps ForeverMyBis compact stat codes (Stats.lua) to ITEM_MOD_*_SHORT keys.
var compactStatToItemMod = map[string]string{
	"st":  "ITEM_MOD_STAMINA_SHORT",
	"sr":  "ITEM_MOD_STRENGTH_SHORT",
	"ag":  "ITEM_MOD_AGILITY_SHORT",
	"in":  "ITEM_MOD_INTELLECT_SHORT",
	"si":  "ITEM_MOD_SPIRIT_SHORT",
	"ap":  "ITEM_MOD_ATTACK_POWER_SHORT",
	"rap": "ITEM_MOD_RANGED_ATTACK_POWER_SHORT",
	"fap": "ITEM_MOD_FERAL_ATTACK_POWER_SHORT",
	"sp":  "ITEM_MOD_SPELL_POWER_SHORT",
	"he":  "ITEM_MOD_SPELL_HEALING_DONE_SHORT",
	"sd":  "ITEM_MOD_SPELL_DAMAGE_DONE_SHORT",
	"hd":  "ITEM_MOD_HOLY_DAMAGE_DONE_SHORT",
	"fd":  "ITEM_MOD_FIRE_DAMAGE_DONE_SHORT",
	"nd":  "ITEM_MOD_NATURE_DAMAGE_DONE_SHORT",
	"fzd": "ITEM_MOD_FROST_DAMAGE_DONE_SHORT",
	"shd": "ITEM_MOD_SHADOW_DAMAGE_DONE_SHORT",
	"ad":  "ITEM_MOD_ARCANE_DAMAGE_DONE_SHORT",
	"cr":  "ITEM_MOD_CRIT_RATING_SHORT",
	"hi":  "ITEM_MOD_HIT_RATING_SHORT",
	"ha":  "ITEM_MOD_HASTE_RATING_SHORT",
	"de":  "ITEM_MOD_DEFENSE_SKILL_RATING_SHORT",
	"do":  "ITEM_MOD_DODGE_RATING_SHORT",
	"pa":  "ITEM_MOD_PARRY_RATING_SHORT",
	"bl":  "ITEM_MOD_BLOCK_RATING_SHORT",
	"bv":  "ITEM_MOD_BLOCK_VALUE_SHORT",
	"mp":  "ITEM_MOD_MANA_REGENERATION_SHORT",
	"hp":  "ITEM_MOD_HEALTH_REGEN_SHORT",
	"a":   "RESISTANCE0_NAME",
	"w":   "ITEM_MOD_DAMAGE_PER_SECOND_SHORT",
}

var compactStatRe = regexp.MustCompile(`([a-z]+)(-?\d+(?:\.\d+)?)`)

// parseCompactStats decodes a ForeverMyBis stat string (e.g. "sp44hi20u1") into ITEM_MOD_* stats + flags.
func parseCompactStats(s string) (stats map[string]float64, unique, twoHand, hasProc bool) {
	stats = map[string]float64{}
	if s == "" {
		return
	}
	for _, m := range compactStatRe.FindAllStringSubmatch(s, -1) {
		code := m[1]
		val, err := strconv.ParseFloat(m[2], 64)
		if err != nil || val == 0 {
			continue
		}
		switch code {
		case "u":
			unique = true
		case "t":
			twoHand = true
		case "x":
			hasProc = true
		case "ba":
			stats["RESISTANCE0_NAME"] += val
		default:
			if key, ok := compactStatToItemMod[code]; ok {
				stats[key] += val
			}
		}
	}
	return
}

// skillLineNames are crafting profession names by WoW SkillLine ID.
var skillLineNames = map[int64]string{
	164: "Blacksmithing",
	165: "Leatherworking",
	171: "Alchemy",
	182: "Herbalism",
	185: "Cooking",
	197: "Tailoring",
	202: "Engineering",
	333: "Enchanting",
}

// dungeonPlaces are non-raid instances in Classic and WoW: Forever.
var dungeonPlaces = map[string]bool{
	"Ragefire Chasm": true, "Wailing Caverns": true,
	"The Deadmines": true, "Deadmines": true,
	"Shadowfang Keep": true, "Blackfathom Deeps": true,
	"The Stockade": true, "Stormwind Stockade": true,
	"Gnomeregan": true, "Razorfen Kraul": true,
	"Scarlet Monastery": true, "Scarlet Monastery Graveyard": true,
	"Scarlet Monastery Library": true, "Scarlet Monastery Armory": true,
	"Scarlet Monastery Cathedral": true,
	"Razorfen Downs": true, "Uldaman": true, "Zul'Farrak": true, "Maraudon": true,
	"The Temple of Atal'Hakkar": true, "Sunken Temple": true,
	"Blackrock Depths": true,
	"Blackrock Spire": true, "Lower Blackrock Spire": true, "Upper Blackrock Spire": true,
	"Dire Maul": true, "Dire Maul East": true, "Dire Maul West": true, "Dire Maul North": true,
	"Scholomance": true,
	"Stratholme": true, "Stratholme Live": true, "Stratholme Undead": true,
	// Forever new dungeons
	"Ruins of Lordaeron": true, "Excavation Site: Wetlands": true,
	"The Hall of Thanes": true, "The Drowned City": true, "City of Dalaran": true,
	"Krol'dok Stronghold": true, "Alcaz Prison": true,
	"The Shaper's Terrace": true, "Shaper's Terrace": true, "Blackmaw Hold": true,
}

// raidPlaces are Classic and WoW: Forever raid instances and world bosses.
var raidPlaces = map[string]bool{
	"Molten Core": true, "Onyxia's Lair": true, "Onyxia": true,
	"Blackwing Lair": true, "Zul'Gurub": true,
	"Ruins of Ahn'Qiraj": true, "The Ruins of Ahn'Qiraj": true,
	"Temple of Ahn'Qiraj": true, "The Temple of Ahn'Qiraj": true,
	"Ahn'Qiraj": true, "Ahn'Qiraj Temple": true,
	"Naxxramas": true, "World Bosses": true,
	"Mount Hyjal": true, "Barrow Deeps": true,
}

var bisCatCache struct {
	mu      sync.Mutex
	key     string
	mtime   int64
	catalog *BiSCatalog
}

// LoadBiSCatalog builds (or returns a cached) merged BiS catalog using the default DB2 cache directory.
func LoadBiSCatalog(wow, build, locale string) *BiSCatalog {
	return LoadBiSCatalogWithCache(wow, build, locale, "")
}

// LoadBiSCatalogWithCache builds (or returns a cached) merged BiS catalog from:
//  1. Bundled CC BY-SA 4.0 fallback catalog (sim/data/bis_sources.json.gz)
//  2. Live local ForeverMyBis addon data (if installed in <wow>/Interface/AddOns/ForeverMyBis)
//  3. Live local AtlasLootContinued raid & dungeon tables (if installed in <wow>/Interface/AddOns/AtlasLootContinued_DungeonsAndRaids)
//  4. DB2 tables (Item, ItemSparse, RandPropPoints, ItemDamage*, ItemEffect, SpellEffect, SkillLineAbility)
func LoadBiSCatalogWithCache(wow, build, locale, cacheDir string) *BiSCatalog {
	if locale == "" {
		locale = "enUS"
	}
	if cacheDir == "" {
		cacheDir = tables.CacheDir()
	}
	mtime := addonMtime(wow)
	cacheKey := wow + "|" + build + "|" + locale + "|" + cacheDir
	bisCatCache.mu.Lock()
	if bisCatCache.catalog != nil && bisCatCache.key == cacheKey && bisCatCache.mtime == mtime {
		cat := bisCatCache.catalog
		bisCatCache.mu.Unlock()
		return cat
	}
	bisCatCache.mu.Unlock()

	cat := &BiSCatalog{
		Build:    build,
		PlacesDE: map[string]string{},
		Items:    map[int64]*BiSCatalogItem{},
	}

	// Layer 1: Bundled CC BY-SA 4.0 catalog (works out of the box with zero third-party addons).
	if bc := loadBundledCatalog(); bc != nil {
		if cat.Build == "" {
			cat.Build = bc.Build
		}
		for k, v := range bc.PlacesDE {
			cat.PlacesDE[k] = v
		}
		for idStr, src := range bc.Items {
			id, err := strconv.ParseInt(idStr, 10, 64)
			if err != nil || id <= 0 || src == nil {
				continue
			}
			cp := *src
			cp.ID = id
			cp.Sources = append([]BiSSource(nil), src.Sources...)
			cp.Classes = append([]string(nil), src.Classes...)
			cp.Procs = append([]string(nil), src.Procs...)
			stats, u, th, hp := parseCompactStats(cp.StatStr)
			cp.RawStats = stats
			cp.Unique = cp.Unique || u
			cp.TwoHand = th || cp.InvType == 17
			cp.HasProc = hp || len(cp.Procs) > 0
			cat.Items[id] = &cp
		}
		cat.DataSources = append(cat.DataSources, "Bundled")
	}

	// Layer 2: Live ForeverMyBis addon (if installed locally, keeps items/sources/stats up-to-date).
	if wow != "" && mergeLiveForeverMyBis(cat, wow, locale) {
		cat.DataSources = append(cat.DataSources, "ForeverMyBis")
	}

	// Layer 3: Live AtlasLootContinued (if installed locally, adds Classic & Forever Raid loot + dungeons).
	if wow != "" && mergeLiveAtlasLoot(cat, wow) {
		cat.DataSources = append(cat.DataSources, "AtlasLoot")
	}

	// Layer 4: DB2 enrichment (authoritative Item class/subclass/invType, ItemSparse + RandPropPoints stats
	// for raid items missing from Stats.lua, localized names, and DB2 SkillLineAbility crafted detection).
	if (wow != "" || build != "") && enrichCatalogFromDB2(cat, build, locale, cacheDir) {
		cat.DataSources = append(cat.DataSources, "DB2")
	}

	bisCatCache.mu.Lock()
	bisCatCache.key = cacheKey
	bisCatCache.mtime = mtime
	bisCatCache.catalog = cat
	bisCatCache.mu.Unlock()
	return cat
}

func addonMtime(wow string) int64 {
	if wow == "" {
		return 0
	}
	var sum int64
	paths := []string{
		filepath.Join(wow, "Interface", "AddOns", "ForeverMyBis", "Data", "Items.lua"),
		filepath.Join(wow, "Interface", "AddOns", "ForeverMyBis", "Data", "Stats.lua"),
		filepath.Join(wow, "Interface", "AddOns", "AtlasLootContinued_DungeonsAndRaids", "data.lua"),
		filepath.Join(wow, "Interface", "AddOns", "AtlasLootContinued_DungeonsAndRaids", "data-forever.lua"),
	}
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil {
			sum ^= st.ModTime().UnixNano()
		}
	}
	return sum
}

// ---------- Live ForeverMyBis parser ----------

