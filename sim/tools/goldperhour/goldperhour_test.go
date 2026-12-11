package goldperhour

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

// fixture is a WoW folder with the SavedVariables file of GoldPerHour 0.5.0 (dumped by tests/test_addon.py).
var fixture = filepath.Join("..", "..", "..", "scripts", "fixtures", "goldperhour")

const peacebloom = "|cffffffff|Hitem:2447::::::::20:::::|h[Peacebloom]|h|r"

func plain(t *testing.T, v any) any {
	t.Helper()
	data, err := pyjson.Encode(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func parseDB(t *testing.T, lua string) *sv.Table {
	t.Helper()
	f, err := sv.Parse([]byte(lua))
	if err != nil {
		t.Fatal(err)
	}
	if db := f.Tab("GoldPerHourDB"); db != nil {
		return db
	}
	return sv.NewTable()
}

// Verifies the original legacy/edge cases (rounding, link parsing, sorting, invalid settings) against the v0.5 schema.
func TestLegacyEdgeCases(t *testing.T) {
	// Case 1: under 1 minute, link fallback for id/name/quality, rounding
	got1, err := FromDB(parseDB(t, fromDBCases[0].lua))
	if err != nil {
		t.Fatal(err)
	}
	o1 := plain(t, got1).(map[string]any)
	cur1 := o1["current"].(map[string]any)
	if cur1["elapsed"] != 59.0 || cur1["total"] != 6.0 || cur1["perHour"] != nil {
		t.Fatalf("case 0 current: %v", cur1)
	}
	herbItems := cur1["categories"].(map[string]any)["herb"].(map[string]any)["items"].([]any)
	if len(herbItems) != 1 || herbItems[0].(map[string]any)["id"] != 2589.0 || herbItems[0].(map[string]any)["quality"] != 2.0 {
		t.Fatalf("case 0 herb items: %v", herbItems)
	}

	// Case 2: 60 s exact, settings filtering, herbSpells sorting, sample filtering
	got2, err := FromDB(parseDB(t, fromDBCases[1].lua))
	if err != nil {
		t.Fatal(err)
	}
	o2 := plain(t, got2).(map[string]any)
	if o2["legacy"] != false {
		t.Fatalf("case 1 legacy: %v", o2["legacy"])
	}
	s2 := o2["settings"].(map[string]any)
	if !reflect.DeepEqual(s2["herbSpells"], []any{5.0, 7.0, 12.0}) || s2["scale"] != 1.5 || s2["priceSource"] != "vendor" {
		t.Fatalf("case 1 settings: %v", s2)
	}
	cur2 := o2["current"].(map[string]any)
	if len(cur2["samples"].([]any)) != 2 || len(cur2["zones"].([]any)) != 3 {
		t.Fatalf("case 1 samples/zones: %v %v", cur2["samples"], cur2["zones"])
	}

	// Case 3: history sorting & best session selection
	got3, err := FromDB(parseDB(t, fromDBCases[2].lua))
	if err != nil {
		t.Fatal(err)
	}
	o3 := plain(t, got3).(map[string]any)
	sum3 := o3["summary"].(map[string]any)
	if sum3["sessions"] != 4.0 || sum3["best"] != 20.0 || sum3["total"] != 407.0 {
		t.Fatalf("case 2 summary: %v", sum3)
	}

	// Case 4: empty DB
	got4, err := FromDB(parseDB(t, fromDBCases[3].lua))
	if err != nil {
		t.Fatal(err)
	}
	o4 := plain(t, got4).(map[string]any)
	if o4["found"] != true || o4["legacy"] != true || len(o4["history"].([]any)) != 0 {
		t.Fatalf("case 3 empty: %v", o4)
	}
}

// The simulated evening of the addon's tests: exercises sessions, gathering, dungeon split & roll,
// AH sales/purchases/pending, repairs, quests, multi-char wealth, account bank and alt mail transit.
func TestSavedByAddon(t *testing.T) {
	out, err := Compute(fixture)
	if err != nil {
		t.Fatal(err)
	}
	o := plain(t, out).(map[string]any)
	if o["found"] != true || o["legacy"] != false || o["version"] != "0.7.0" {
		t.Errorf("found %v legacy %v version %v", o["found"], o["legacy"], o["version"])
	}
	if !strings.HasSuffix(o["file"].(string), "GoldPerHour.lua") || o["updated"] == nil {
		t.Errorf("file %v updated %v", o["file"], o["updated"])
	}
	settings := o["settings"].(map[string]any)
	if settings["scale"] != 2.0 || settings["tooltipItems"] != 3.0 || settings["priceSource"] != "vendor" ||
		settings["language"] != "auto" ||
		settings["deductAhCut"] != false || settings["wealthInterval"] != 120.0 ||
		!reflect.DeepEqual(settings["herbSpells"], []any{1234.0}) ||
		!reflect.DeepEqual(settings["miningSpells"], []any{9876.0}) {
		t.Errorf("settings %v", settings)
	}
	req := o["lastRequest"].(map[string]any)
	if req["id"] != 8.0 || !strings.Contains(req["error"].(string), "unknown action") {
		t.Errorf("lastRequest %v", req)
	}
	cur := o["current"].(map[string]any)
	if cur["total"] != 20.0 || cur["runningAtSave"] != true || cur["perHour"] != nil {
		t.Errorf("current %v", cur)
	}

	// History session includes herb + loot + dungeon (shared gold + epic roll)
	h := o["history"].([]any)[0].(map[string]any)
	wantTotal := 1900.0 + 3350.0 + 12500.0 + 95000.0
	if h["total"] != wantTotal {
		t.Errorf("history total %v want %v", h["total"], wantTotal)
	}
	cats := h["categories"].(map[string]any)
	if cats["dungeon"].(map[string]any)["coin"] != 12500.0 || cats["herb"].(map[string]any)["gold"] != 1900.0 {
		t.Errorf("history categories %v", cats)
	}
	samps := h["samples"].([]any)
	if len(samps) != 3 {
		t.Fatalf("history samples %v", samps)
	}
	s1 := samps[1].(map[string]any)
	if s1["t"] != 400.0 || s1["total"] != wantTotal {
		t.Errorf("sample[1] %v", s1)
	}
	s1Cats := s1["cats"].(map[string]any)
	if s1Cats["dungeon"] != 107500.0 || s1Cats["herb"] != 1900.0 || s1Cats["loot"] != 3350.0 {
		t.Errorf("sample[1] cats %v", s1Cats)
	}

	// Wealth: Bankalt 399970 + Tester 130000 + accountBank 250000 + transit 50000 = 829970
	w := o["wealth"].(map[string]any)
	if w["total"] != 829970.0 || w["accountBank"] != 250000.0 || w["transitTotal"] != 50000.0 {
		t.Errorf("wealth %v", w)
	}
	if len(w["chars"].([]any)) != 2 || len(w["transit"].([]any)) != 1 || len(w["accountHistory"].([]any)) < 2 {
		t.Errorf("wealth chars/transit/history: %v", w)
	}

	// Auction house & cashflow
	ah := o["auctionHouse"].(map[string]any)
	ahAll := ah["summary"].(map[string]any)["allTime"].(map[string]any)
	if ahAll["sales"] != 1.0 || ahAll["gross"] != 20000.0 || ahAll["cut"] != 1000.0 || ahAll["net"] != 19000.0 || ahAll["buyTotal"] != 4000.0 {
		t.Errorf("ah summary %v", ahAll)
	}
	pending := ah["pending"].(map[string]any)
	if pending["pendingMailCopper"] != 28500.0 || pending["listedCopper"] != 25000.0 || pending["listedCount"] != 1.0 {
		t.Errorf("ah pending %v", pending)
	}
	if len(ah["topItems"].([]any)) != 1 || len(ah["sales"].([]any)) != 1 {
		t.Errorf("ah topItems/sales %v", ah)
	}

	// Runs & Drops
	runs := o["runs"].([]any)
	runStats := o["runStats"].([]any)
	if len(runs) != 1 || len(runStats) != 1 || runStats[0].(map[string]any)["instance"] != "Shadowfang Keep" {
		t.Errorf("runs/runStats %v %v", runs, runStats)
	}
	drops := o["drops"].([]any)
	if len(drops) != 1 || drops[0].(map[string]any)["name"] != "Epic BoE Ring" {
		t.Errorf("drops %v", drops)
	}

	// Daily & periods
	allPeriod := o["periods"].(map[string]any)["allTime"].(map[string]any)
	if allPeriod["income"] != 35500.0 || allPeriod["expense"] != 5530.0 || allPeriod["net"] != 29970.0 {
		t.Errorf("allTime cashflow %v", allPeriod)
	}
}

// Reconstructing account history when accountHistory is absent (step function across chars + account bank).
func TestWealthReconstruction(t *testing.T) {
	db := parseDB(t, `GoldPerHourDB = {
	  updated = 200000,
	  wealth = {
	    chars = {
	      ["A-R"] = { name = "A", realm = "R", class = "WARLOCK", money = 150, updated = 200000, history = { { 100000, 100 }, { 200000, 150 } } },
	      ["B-R"] = { name = "B", realm = "R", class = "MAGE", money = 300, updated = 150000, history = { { 150000, 300 } } },
	    },
	    accountBank = { money = 50, updated = 100000, history = { { 100000, 50 } } },
	  }
	}`)
	out, err := FromDB(db)
	if err != nil {
		t.Fatal(err)
	}
	w := plain(t, out).(map[string]any)["wealth"].(map[string]any)
	if w["total"] != 500.0 {
		t.Fatalf("total %v", w["total"])
	}
	hist := w["accountHistory"].([]any)
	// t=100000 -> 100+50=150; t=150000 -> 100+300+50=450; t=200000 -> 150+300+50=500
	want := []any{
		map[string]any{"t": 100000.0, "total": 150.0},
		map[string]any{"t": 150000.0, "total": 450.0},
		map[string]any{"t": 200000.0, "total": 500.0},
	}
	if !reflect.DeepEqual(hist, want) {
		t.Fatalf("reconstructed %v want %v", hist, want)
	}
}

// A 0.2 file: no settings, session or history; items only with a link.
func TestOldSavedVariables(t *testing.T) {
	db := parseDB(t, `GoldPerHourDB = { elapsed = 1800, gold = { herb = 0, loot = 9000 }, coin = { herb = 0, loot = 0 },
  items = { herb = {}, loot = { [2447] = { id = 2447, link = "`+peacebloom+`", count = 9, value = 9000 } } }, herbSpells = {} }`)
	out, err := FromDB(db)
	if err != nil {
		t.Fatal(err)
	}
	o := plain(t, out).(map[string]any)
	settings := o["settings"].(map[string]any)
	if o["legacy"] != true || len(o["history"].([]any)) != 0 || settings["shown"] != true || settings["scale"] != 1.0 {
		t.Errorf("legacy %v history %v settings %v", o["legacy"], o["history"], settings)
	}
	cur := o["current"].(map[string]any)
	item := cur["categories"].(map[string]any)["loot"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if item["name"] != "Peacebloom" || item["quality"] != 1.0 || cur["perHour"] != 18000.0 {
		t.Errorf("item %v perHour %v", item, cur["perHour"])
	}
	missing, err := Compute(filepath.Join("..", "..", "..", "scripts", "does-not-exist"))
	if err != nil || missing.Get("found") != false {
		t.Errorf("missing folder: %v %v", missing, err)
	}
}

func TestDynamicCategoriesAndSamples(t *testing.T) {
	db := parseDB(t, `GoldPerHourDB = {
	  elapsed = 600,
	  gold = { raid = 50000, enchanting = 2400, pickpocket = 800, archaeology = 1200 },
	  coin = { pickpocket = 300 },
	  items = {
	    archaeology = { [1] = { id = 9906, name = "Relic", quality = 3, count = 1, value = 1200, vendorValue = 100 } },
	  },
	  session = {
	    samples = {
	      { 0, 0, 0, 0, 0 },
	      { 300, 1000, 2000, 500, 4000 },
	      { t = 600, c = { raid = 50000, enchanting = 2400, archaeology = 1200 } },
	    },
	  },
	}`)
	out, err := FromDB(db)
	if err != nil {
		t.Fatal(err)
	}
	cur := plain(t, out).(map[string]any)["current"].(map[string]any)
	if cur["total"] != 54400.0 {
		t.Fatalf("total %v want 54400", cur["total"])
	}
	cats := cur["categories"].(map[string]any)
	if cats["raid"].(map[string]any)["gold"] != 50000.0 ||
		cats["enchanting"].(map[string]any)["gold"] != 2400.0 ||
		cats["pickpocket"].(map[string]any)["coin"] != 300.0 ||
		cats["archaeology"].(map[string]any)["gold"] != 1200.0 {
		t.Fatalf("dynamic categories %v", cats)
	}
	samps := cur["samples"].([]any)
	if len(samps) != 3 {
		t.Fatalf("samples %v", samps)
	}
	// Legacy array sample normalized into {t, total, cats}
	legacy := samps[1].(map[string]any)
	if legacy["t"] != 300.0 || legacy["total"] != 7500.0 {
		t.Errorf("legacy sample %v", legacy)
	}
	legacyCats := legacy["cats"].(map[string]any)
	if legacyCats["herb"] != 1000.0 || legacyCats["loot"] != 2000.0 || legacyCats["gather"] != 500.0 || legacyCats["dungeon"] != 4000.0 {
		t.Errorf("legacy sample cats %v", legacyCats)
	}
	// Dynamic map sample
	dyn := samps[2].(map[string]any)
	if dyn["t"] != 600.0 || dyn["total"] != 53600.0 {
		t.Errorf("dynamic sample %v", dyn)
	}
	dynCats := dyn["cats"].(map[string]any)
	if dynCats["raid"] != 50000.0 || dynCats["enchanting"] != 2400.0 || dynCats["archaeology"] != 1200.0 {
		t.Errorf("dynamic sample cats %v", dynCats)
	}
}

func TestAHNetExcludesDepositAndGroupsByItemID(t *testing.T) {
	db := parseDB(t, `GoldPerHourDB = {
	  settings = { language = "de" },
	  ledger = {
	    { t = 1000, kind = "ah", dir = "in", amount = 9700, item = "Peacebloom", itemID = 2447, count = 10, gross = 10000, cut = 500, deposit = 200 },
	    { t = 2000, kind = "ah", dir = "in", amount = 19400, item = "Friedensblume", itemID = 2447, count = 20, gross = 20000, cut = 1000, deposit = 400 },
	  },
	}`)
	out, err := FromDB(db)
	if err != nil {
		t.Fatal(err)
	}
	o := plain(t, out).(map[string]any)
	if o["settings"].(map[string]any)["language"] != "de" {
		t.Fatalf("settings language: %v", o["settings"])
	}
	top := o["auctionHouse"].(map[string]any)["topItems"].([]any)
	if len(top) != 1 {
		t.Fatalf("expected EN+DE sales with same itemID to merge, got %v", top)
	}
	it := top[0].(map[string]any)
	// Gross 30000 - cut 1500 = net 28500 (excluding 600 refunded deposit), avgUnit = 28500 / 30 = 950.
	if it["count"] != 30.0 || it["net"] != 28500.0 || it["avgUnit"] != 950.0 {
		t.Fatalf("unexpected top item stats: %v", it)
	}
}

func TestGlobalAndPerHourMetrics(t *testing.T) {
	db := parseDB(t, `GoldPerHourDB = {
	  version = "0.8.0",
	  updated = 1763403600,
	  elapsed = 1800,
	  gold = { loot = 10000 },
	  session = {
	    id = 7,
	    name = "Evening Grind",
	    category = "farming",
	    started = 1763401800,
	    lastActive = 1763403600,
	    xp = 36000,
	    xpSources = { mob = 24000, quest = 12000 },
	    levels = 1,
	    honor = 1800,
	    honorSources = { hk = 600, bonus = 1200 },
	    hk = 9,
	    rep = 900,
	    repFactions = {
	      [529] = { id = 529, name = "Argent Dawn", gained = 900, net = 900, reaction = 6, standing = "Honored", current = 12000, threshold = 9000, nextThreshold = 21000 },
	    },
	    samples = {
	      { t = 0, ts = 1763401800, c = {}, xp = 0, h = 0, r = 0 },
	      { t = 1800, ts = 1763403600, c = { loot = 10000 }, xp = 36000, h = 1800, r = 900 },
	    },
	  },
	  global = {
	    activeChar = "Tester-Everlook",
	    chars = {
	      ["Tester-Everlook"] = {
	        started = 1763400000,
	        lastActive = 1763403600,
	        elapsed = 3600,
	        gold = { loot = 25000 },
	        xp = 72000,
	        xpSources = { mob = 50000, quest = 22000 },
	        level = 58,
	        xpCurrent = 40000,
	        xpMax = 112000,
	        xpRested = 15000,
	        maxLevel = 60,
	        honor = 3000,
	        honorSources = { hk = 1000, bonus = 2000 },
	        hk = 15,
	        pvpRank = 4,
	        pvpRankPoints = 2200,
	        pvpRankThreshold = 5000,
	        rep = 1500,
	        repFactions = {
	          [529] = { id = 529, name = "Argent Dawn", gained = 1500, net = 1500, reaction = 6, standing = "Honored", current = 12000, threshold = 9000, nextThreshold = 21000 },
	        },
	        samples = {
	          { t = 0, ts = 1763400000, g = 0, c = {} },
	          { t = 3600, ts = 1763403600, g = 25000, c = { loot = 25000 }, xp = 72000, h = 3000, r = 1500 },
	        },
	      },
	    },
	  },
	  daily = {
	    ["2025-11-17"] = {
	      activeTime = 3600,
	      loot = { loot = { v = 25000, vv = 5000, c = 1000 } },
	      xp = 72000,
	      xpSources = { mob = 50000, quest = 22000 },
	      honor = 3000,
	      honorSources = { hk = 1000, bonus = 2000 },
	      hk = 15,
	      rep = 1500,
	      repFactions = {
	        [529] = { id = 529, name = "Argent Dawn", gained = 1500, net = 1500, standing = "Honored" },
	      },
	    },
	  },
	  settings = { showHudXp = true, showHudHonor = false, hudMetric = "xp" },
	}`)
	out, err := FromDB(db)
	if err != nil {
		t.Fatal(err)
	}
	o := plain(t, out).(map[string]any)
	cur := o["current"].(map[string]any)
	if cur["id"] != 7.0 || cur["name"] != "Evening Grind" || cur["category"] != "farming" {
		t.Fatalf("unexpected session metadata: %v", cur)
	}
	if cur["xp"] != 36000.0 || cur["xpPerHour"] != 72000.0 || cur["honor"] != 1800.0 || cur["honorPerHour"] != 3600.0 || cur["rep"] != 900.0 || cur["repPerHour"] != 1800.0 {
		t.Fatalf("unexpected current metrics: %v", cur)
	}
	samps := cur["samples"].([]any)
	if len(samps) != 2 || samps[1].(map[string]any)["xp"] != 36000.0 || samps[1].(map[string]any)["honor"] != 1800.0 || samps[1].(map[string]any)["rep"] != 900.0 {
		t.Fatalf("unexpected sample metrics: %v", samps)
	}
	glob := o["global"].(map[string]any)
	if glob["activeChar"] != "Tester-Everlook" {
		t.Fatalf("unexpected global activeChar: %v", glob)
	}
	gchar := glob["chars"].([]any)[0].(map[string]any)
	// TTL = (112000 - 40000) / 72000 * 3600 = 3600s
	if gchar["xpPerHour"] != 72000.0 || gchar["ttlSeconds"] != 3600.0 || gchar["honorPerHour"] != 3000.0 || gchar["repPerHour"] != 1500.0 {
		t.Fatalf("unexpected global char metrics: %v", gchar)
	}
	facs := gchar["repFactions"].([]any)
	if len(facs) != 1 || facs[0].(map[string]any)["etaSeconds"] != 21600.0 {
		t.Fatalf("unexpected global repFactions: %v", facs)
	}
	day := o["daily"].([]any)[0].(map[string]any)
	if day["activeTime"] != 3600.0 || day["xpPerHour"] != 72000.0 || day["honorPerHour"] != 3000.0 || day["repPerHour"] != 1500.0 {
		t.Fatalf("unexpected daily metrics: %v", day)
	}
	s := o["settings"].(map[string]any)
	if s["showHudXp"] != true || s["showHudHonor"] != false || s["showHudRep"] != true || s["hudMetric"] != "xp" {
		t.Fatalf("unexpected settings: %v", s)
	}
}

func TestDailyMobLootTrackerAggregation(t *testing.T) {
	db := parseDB(t, `GoldPerHourDB = {
	  updated = 1763400000,
	  daily = {
	    ["2025-11-17"] = {
	      mobs = {
	        ["mob:589"] = {
	          key = "mob:589", kind = "mob", npcID = 589, name = "Defias Pillager",
	          kills = 5, coin = 500, val = 1500, vval = 750, zone = "Westfall", last = 1763399000,
	          items = {
	            [2589] = { id = 2589, name = "Linen Cloth", q = 1, n = 6, v = 1000, vv = 250 },
	          },
	        },
	      },
	    },
	    ["2025-11-15"] = {
	      mobs = {
	        ["mob:589"] = {
	          key = "mob:589", kind = "mob", npcID = 589, name = "NPC #589",
	          kills = 3, coin = 300, val = 900, vval = 450, zone = "Westfall", last = 1763200000,
	          items = {
	            [2589] = { id = 2589, name = "Linen Cloth", q = 1, n = 4, v = 600, vv = 150 },
	          },
	        },
	        ["mob:504"] = {
	          key = "mob:504", kind = "mob", npcID = 504, name = "Defias Trapper",
	          kills = 2, coin = 200, val = 5200, vval = 1200, zone = "Westfall", last = 1763201000,
	          items = {
	            [9906] = { id = 9906, name = "Epic BoE Ring", q = 4, n = 1, v = 5000, vv = 1000 },
	          },
	        },
	      },
	    },
	  },
	}`)
	out, err := FromDB(db)
	if err != nil {
		t.Fatal(err)
	}
	o := plain(t, out).(map[string]any)
	periods := o["periods"].(map[string]any)
	mobs7 := periods["days7"].(map[string]any)["mobs"].([]any)
	if len(mobs7) != 2 {
		t.Fatalf("expected 2 mobs in days7, got %d", len(mobs7))
	}
	// Sorted by total value desc: Defias Trapper (5200) first, Defias Pillager (2400) second.
	m0 := mobs7[0].(map[string]any)
	m1 := mobs7[1].(map[string]any)
	if m0["name"] != "Defias Trapper" || m0["kills"] != 2.0 || m0["value"] != 5200.0 || m0["avgPerKill"] != 2600.0 {
		t.Fatalf("unexpected top mob: %v", m0)
	}
	if m1["name"] != "Defias Pillager" || m1["kills"] != 8.0 || m1["coin"] != 800.0 || m1["value"] != 2400.0 || m1["avgPerKill"] != 300.0 {
		t.Fatalf("unexpected merged mob: %v", m1)
	}
	m1Items := m1["items"].([]any)
	if len(m1Items) != 1 || m1Items[0].(map[string]any)["count"] != 10.0 || m1Items[0].(map[string]any)["value"] != 1600.0 {
		t.Fatalf("unexpected merged mob items: %v", m1Items)
	}
}
