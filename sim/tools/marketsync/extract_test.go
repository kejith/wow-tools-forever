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
