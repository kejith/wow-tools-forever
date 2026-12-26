package marketsync

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

// cborHead writes the head of a CBOR item: major type and value.
func cborHead(b []byte, major byte, v uint64) []byte {
	switch {
	case v < 24:
		return append(b, major<<5|byte(v))
	case v < 1<<8:
		return append(b, major<<5|24, byte(v))
	case v < 1<<16:
		return binary.BigEndian.AppendUint16(append(b, major<<5|25), uint16(v))
	}
	return binary.BigEndian.AppendUint32(append(b, major<<5|26), uint32(v))
}

func cborText(b []byte, s string) []byte { return append(cborHead(b, 3, uint64(len(s))), s...) }

// writeAuctionator writes a game folder whose Auctionator.lua holds that many items with prices of that many
// days, the last one being day 2519. Every price is `price` or a little above.
func writeAuctionator(t testing.TB, wow string, items, days int, price uint64) string {
	t.Helper()
	blob := cborHead(nil, 5, uint64(items))
	for i := range items {
		blob = cborText(blob, strconv.Itoa(2770+i))
		blob = cborHead(blob, 5, 4)
		for n, field := range []string{"a", "h", "l"} {
			blob = cborHead(cborText(blob, field), 5, uint64(days))
			for d := range days {
				blob = cborText(blob, strconv.Itoa(2520-days+d))
				blob = cborHead(blob, 0, price+uint64(n*(i+d)%50))
			}
		}
		blob = cborHead(cborText(blob, "m"), 0, price)
	}
	lua := []byte("AUCTIONATOR_PRICE_DATABASE = {\n[\"__dbversion\"] = 8,\n[\"PvP Horde\"] = \"")
	for _, c := range blob {
		switch c { // as the game escapes a string
		case '"', '\\', '\n':
			lua = append(lua, '\\', c)
		case '\r':
			lua = append(lua, `\r`...)
		case 0:
			lua = append(lua, `\000`...)
		default:
			lua = append(lua, c)
		}
	}
	lua = append(lua, "\",\n}\n"...)

	path := filepath.Join(wow, "WTF", "Account", "ACCT1", "SavedVariables", "Auctionator.lua")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wow, "WTF", "Config.wtf"), []byte("SET portal \"EU\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, lua, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeSynced(t testing.TB, dir string, price int64) string {
	t.Helper()
	mk := MarketKey{Region: "eu", Realm: "pvp", RealmDisplay: "PvP", Faction: "horde"}
	path := MergedCachePath(dir, mk)
	if err := WriteCache(path, &SyncedData{Schema: 1, UpdatedAt: 1764060000,
		Latest: map[string][2]int64{"2770": {price, 2600}},
		Items:  map[string][][5]int64{"2770": {{2600, price, price, 40, 2}}}}); err != nil {
		t.Fatal(err)
	}
	return path
}

func setMtime(t testing.TB, path string, sec int64) {
	t.Helper()
	if err := os.Chtimes(path, time.Unix(sec, 0), time.Unix(sec, 0)); err != nil {
		t.Fatal(err)
	}
}

func TestLoadPricesKeepsTheTable(t *testing.T) {
	load := func(wow string) (*sv.Table, *SourceInfo) {
		t.Helper()
		tab, info, err := LoadPrices(wow)
		if err != nil {
			t.Fatal(err)
		}
		return tab, info
	}
	price := func(tab *sv.Table) any { return tab.Tab("2770").Get("m") }

	wow := t.TempDir()
	t.Setenv(EnvSyncDir, "")
	auctionator := writeAuctionator(t, wow, 3, 2, 195)
	setMtime(t, auctionator, 1764000000)

	first, info := load(wow)
	info.LocalPath = "changed by a caller"
	again, info := load(wow)
	if first != again {
		t.Error("an unchanged file was read again")
	}
	if info.LocalPath != auctionator || info.LocalMtime != 1764000000 || info.Market.Path() != "eu/pvp/horde" || info.Synced {
		t.Errorf("source of the kept table: %+v", info)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("a caller could change the shared table")
			}
		}()
		first.Tab("2770").Set("m", int64(1))
	}()

	// A new scan: the size stays the same, only the time tells.
	writeAuctionator(t, wow, 3, 2, 196)
	setMtime(t, auctionator, 1764000100)
	if tab, info := load(wow); price(tab) != int64(196) || info.LocalMtime != 1764000100 {
		t.Errorf("after a new scan: %v, %+v", price(tab), info)
	}

	// The sync directory appears, its file changes, another one is used, and it goes away again.
	dirA, dirB := t.TempDir(), t.TempDir()
	syncedA := writeSynced(t, dirA, 300)
	setMtime(t, syncedA, 1764000200)
	t.Setenv(EnvSyncDir, dirA)
	tab, info := load(wow)
	if price(tab) != int64(300) || !info.Synced || tab.Len() != 3 {
		t.Errorf("with a sync directory: %v, %+v", price(tab), info)
	}
	if same, _ := load(wow); same != tab {
		t.Error("unchanged synced prices were read again")
	}
	writeSynced(t, dirA, 301)
	setMtime(t, syncedA, 1764000300)
	if tab, _ := load(wow); price(tab) != int64(301) {
		t.Errorf("after a sync: %v", price(tab))
	}
	writeSynced(t, dirB, 400)
	t.Setenv(EnvSyncDir, dirB)
	if tab, _ := load(wow); price(tab) != int64(400) {
		t.Errorf("another sync directory: %v", price(tab))
	}
	t.Setenv(EnvSyncDir, "")
	if tab, info := load(wow); price(tab) != int64(196) || info.Synced {
		t.Errorf("without the sync directory: %v, %+v", price(tab), info)
	}

	// Another game folder, and one without prices, never get the kept table.
	other := t.TempDir()
	writeAuctionator(t, other, 1, 1, 50)
	if tab, _ := load(other); price(tab) != int64(50) || tab.Len() != 1 {
		t.Errorf("another game folder: %v", price(tab))
	}
	if tab, _, err := LoadPrices(t.TempDir()); err == nil || tab != nil {
		t.Errorf("a folder without Auctionator.lua: %v, %v", tab, err)
	}
}

// BenchmarkLoadPrices reads a price file as large as that of a player who scans every day (about 10 MB; the
// one of the test folder is far smaller): "cold" decodes it, "kept" is every further call in the process, and
// "scandate" walks all its days.
func BenchmarkLoadPrices(b *testing.B) {
	b.Setenv(EnvSyncDir, "")
	wow := b.TempDir()
	path := writeAuctionator(b, wow, 6500, 64, 19500)
	info, err := os.Stat(path)
	if err != nil {
		b.Fatal(err)
	}
	load := func() *sv.Table {
		tab, _, err := LoadPrices(wow)
		if err != nil {
			b.Fatal(err)
		}
		return tab
	}
	b.Run("cold", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(info.Size())
		for b.Loop() {
			loaded.prices = nil
			load()
		}
	})
	b.Run("kept", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			load()
		}
	})
	b.Run("scandate", func(b *testing.B) {
		b.ReportAllocs()
		tab := load()
		for b.Loop() {
			if _, ok := sv.ScanDate(tab); !ok {
				b.Fatal("no scan day")
			}
		}
	})
}
