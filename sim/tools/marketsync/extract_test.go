package marketsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractAuctionatorScansAndLoadPricesFallback(t *testing.T) {
	wow := t.TempDir()
	wtf := filepath.Join(wow, "WTF")
	svDir := filepath.Join(wtf, "Account", "ACCT1", "SavedVariables")
	if err := os.MkdirAll(svDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(wtf, "Config.wtf"), []byte("SET portal \"EU\"\n"), 0o644)

	// Minimal valid CBOR map for {"2770": {"h": {"2519": 220}, "l": {"2519": 195}, "a": {"2519": 100}, "m": 195}}
	cborBytes := []byte{
		0xa1,
		0x64, '2', '7', '7', '0',
		0xa4,
		0x61, 'h', 0xa1, 0x64, '2', '5', '1', '9', 0x18, 220,
		0x61, 'l', 0xa1, 0x64, '2', '5', '1', '9', 0x18, 195,
		0x61, 'a', 0xa1, 0x64, '2', '5', '1', '9', 0x18, 100,
		0x61, 'm', 0x18, 195,
	}
	var esc strings.Builder
	for _, b := range cborBytes {
		if b >= 32 && b < 127 && b != '"' && b != '\\' {
			esc.WriteByte(b)
		} else {
			esc.WriteString("\\")
			esc.WriteByte(byte('0' + int(b)/100))
			esc.WriteByte(byte('0' + (int(b)/10)%10))
			esc.WriteByte(byte('0' + int(b)%10))
		}
	}
	lua := "AUCTIONATOR_PRICE_DATABASE = {\n[\"__dbversion\"] = 8,\n[\"PvP Horde\"] = \"" + esc.String() + "\",\n}\n"
	if err := os.WriteFile(filepath.Join(svDir, "Auctionator.lua"), []byte(lua), 0o644); err != nil {
		t.Fatal(err)
	}

	scans, primary, ok, err := ExtractAuctionatorScans(wow)
	if err != nil || !ok || len(scans) != 1 {
		t.Fatalf("ExtractAuctionatorScans: scans=%d ok=%v err=%v", len(scans), ok, err)
	}
	if primary.Path() != "eu/pvp/horde" {
		t.Fatalf("primary market = %q, want eu/pvp/horde", primary.Path())
	}
	if len(scans[0].Entries) != 1 || scans[0].Entries[0][0] != 2770 || scans[0].Entries[0][2] != 195 {
		t.Fatalf("unexpected scan entries: %+v", scans[0].Entries)
	}

	// LoadPrices without WOW_TOOLS_SYNC_DIR falls back cleanly to local Auctionator table.
	t.Setenv("WOW_TOOLS_SYNC_DIR", "")
	tab, info, err := LoadPrices(wow)
	if err != nil || tab == nil || info == nil || info.Synced {
		t.Fatalf("LoadPrices local fallback: tab=%v info=%+v err=%v", tab, info, err)
	}
}

func TestDetectPrimaryMarketFallbacksAndCachedLoad(t *testing.T) {
	// 1. Empty Auctionator.lua realm key still identifies the market.
	wowEmpty := t.TempDir()
	wtf := filepath.Join(wowEmpty, "WTF")
	svDir := filepath.Join(wtf, "Account", "ACCT1", "SavedVariables")
	if err := os.MkdirAll(svDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(wtf, "Config.wtf"), []byte("SET portal \"EU\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(svDir, "Auctionator.lua"), []byte("AUCTIONATOR_PRICE_DATABASE = {\n[\"__dbversion\"] = 8,\n[\"PvP Horde\"] = {\n[\"serialized\"] = true,\n},\n}\n"), 0o644)

	mk, ok := DetectPrimaryMarket(wowEmpty)
	if !ok || mk.Path() != "eu/pvp/horde" {
		t.Fatalf("empty Auctionator realm fallback: mk=%+v ok=%v", mk, ok)
	}

	// 2. No Auctionator.lua at all: fallback to WoWToolsForever.lua character metadata.
	wowChar := t.TempDir()
	_ = os.MkdirAll(filepath.Join(wowChar, "WTF"), 0o755)
	_ = os.WriteFile(filepath.Join(wowChar, "WTF", "Config.wtf"), []byte("SET portal \"EU\"\n"), 0o644)
	charSV := filepath.Join(wowChar, "WTF", "Account", "ACCT1", "93", "Tester", "SavedVariables")
	if err := os.MkdirAll(charSV, 0o755); err != nil {
		t.Fatal(err)
	}
	// Forever numeric folder "93" alone with only faction must NOT fabricate realm "93".
	_ = os.WriteFile(filepath.Join(charSV, "WoWToolsForever.lua"), []byte("WoWToolsForever_Char = {\n[\"character\"] = {\n[\"faction\"] = \"Horde\",\n},\n}\n"), 0o644)
	if got, ok := DetectPrimaryMarket(wowChar); ok {
		t.Fatalf("numeric folder 93 should not produce market, got %+v", got)
	}
	if f := DetectPrimaryFaction(wowChar); f != "horde" {
		t.Fatalf("DetectPrimaryFaction = %q, want horde", f)
	}

	// With compound Forever realm name in character.realm -> normalized to PvP.
	_ = os.WriteFile(filepath.Join(charSV, "WoWToolsForever.lua"), []byte("WoWToolsForever_Char = {\n[\"character\"] = {\n[\"faction\"] = \"Horde\",\n[\"realm\"] = \"CAMWOW EU5 Realm 4 PvP\",\n},\n}\n"), 0o644)
	mk, ok = DetectPrimaryMarket(wowChar)
	if !ok || mk.Path() != "eu/pvp/horde" || mk.RealmDisplay != "PvP" {
		t.Fatalf("character compound realm fallback: mk=%+v ok=%v", mk, ok)
	}

	// With cached sync data and no Auctionator.lua, LoadPrices serves synced prices.
	syncDir := t.TempDir()
	synced := &SyncedData{
		Schema:       1,
		Market:       "eu/pvp/horde",
		RealmDisplay: "PvP",
		Faction:      "Horde",
		UpdatedAt:    1764060000,
		FirstDay:     2518,
		LatestDay:    2519,
		Latest:       map[string][2]int64{"2770": {190, 2519}},
		Items:        map[string][][5]int64{"2770": {{2519, 190, 220, 40, 2}}},
	}
	if err := WriteCache(MergedCachePath(syncDir, mk), synced); err != nil {
		t.Fatal(err)
	}
	// Also put an Alliance cache to verify faction disambiguation in FindCachedMarket.
	mkAlly := MarketKey{Region: "eu", Realm: "pvp", RealmDisplay: "PvP", Faction: "alliance"}
	if err := WriteCache(MergedCachePath(syncDir, mkAlly), &SyncedData{
		Schema: 1, Market: "eu/pvp/alliance", RealmDisplay: "PvP", Faction: "Alliance",
		Items: map[string][][5]int64{"2770": {{2519, 999, 999, 1, 1}}},
	}); err != nil {
		t.Fatal(err)
	}
	if got, ok := FindCachedMarket(syncDir, wowChar); !ok || got.Path() != "eu/pvp/horde" {
		t.Fatalf("FindCachedMarket faction disambiguation: got=%+v ok=%v", got, ok)
	}

	t.Setenv(EnvSyncDir, syncDir)
	tab, info, err := LoadPrices(wowChar)
	if err != nil || tab == nil || !info.Synced || tab.Tab("2770").Get("m") != int64(190) {
		t.Fatalf("LoadPrices synced without Auctionator.lua: tab=%v info=%+v err=%v", tab, info, err)
	}
}
