package sv_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

// Synthetic fixtures only: no account SavedVariables or personal information.
func auctionatorQuote(raw []byte) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range raw {
		switch c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func auctionatorUint(n uint64) []byte {
	if n < 24 {
		return []byte{byte(n)}
	}
	if n < 256 {
		return []byte{0x18, byte(n)}
	}
	out := make([]byte, 3)
	out[0] = 0x19
	binary.BigEndian.PutUint16(out[1:], uint16(n))
	return out
}

type auctionatorPair struct {
	key   string
	value []byte
}

func auctionatorMap(pairs ...auctionatorPair) []byte {
	out := []byte{0xa0 + byte(len(pairs))}
	for _, p := range pairs {
		out = append(out, 0x60+byte(len(p.key)))
		out = append(out, []byte(p.key)...)
		out = append(out, p.value...)
	}
	return out
}
func auctionatorBytes(raw []byte) []byte {
	if len(raw) < 24 {
		return append([]byte{0x40 + byte(len(raw))}, raw...)
	}
	return append([]byte{0x58, byte(len(raw))}, raw...)
}
func auctionatorRecord(price uint64) []byte {
	return auctionatorMap(
		auctionatorPair{"m", auctionatorUint(price)},
		auctionatorPair{"h", auctionatorMap(auctionatorPair{"2523", auctionatorUint(25)}, auctionatorPair{"2524", auctionatorUint(50)})},
		auctionatorPair{"l", auctionatorMap(auctionatorPair{"2523", auctionatorUint(15)}, auctionatorPair{"2524", auctionatorUint(20)})},
		auctionatorPair{"a", auctionatorMap(auctionatorPair{"2523", auctionatorUint(5)}, auctionatorPair{"2524", auctionatorUint(8)})},
	)
}
func auctionatorFile(t *testing.T, realms string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Auctionator.lua")
	text := "AUCTIONATOR_CONFIG = {}\nAUCTIONATOR_PRICE_DATABASE = {\n[\"__dbversion\"] = 8,\n" + realms + "\n}\n"
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAuctionatorStorageLayouts(t *testing.T) {
	record := auctionatorRecord(49)
	blob := auctionatorMap(auctionatorPair{"2589", record})
	for name, layout := range map[string]string{
		"single_cbor":   auctionatorQuote(blob),
		"plain_lua":     `{["2589"]={m=49,h={[2523]=25,[2524]=50},l={[2523]=15,[2524]=20},a={[2523]=5,[2524]=8}}}`,
		"multipart":     `{[1]=` + auctionatorQuote(blob) + `,serialized=true}`,
		"recursive_lua": `{[1]={[1]=` + auctionatorQuote(blob) + `,serialized=true},serialized=true}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := auctionatorFile(t, `["Test Horde"] = `+layout+`,`)
			all, scope, err := sv.AllRealmPrices(path)
			if err != nil {
				t.Fatal(err)
			}
			if scope != "Test Horde" || all[scope] == nil {
				t.Fatalf("missing market: %q", scope)
			}
			got := asJSON(t, all[scope])
			want := `{"2589": {"m": 49, "h": {"2523": 25, "2524": 50}, "l": {"2523": 15, "2524": 20}, "a": {"2523": 5, "2524": 8}}}`
			if got != want {
				t.Fatalf("prices/history changed:\n%s\nwant %s", got, want)
			}
		})
	}
}

func TestAuctionatorPartsAndMarkets(t *testing.T) {
	first := auctionatorMap(auctionatorPair{"2589", auctionatorRecord(49)}, auctionatorPair{"gr:15231:15", auctionatorMap(auctionatorPair{"m", auctionatorUint(5000)})})
	last := auctionatorMap(auctionatorPair{"2589", auctionatorRecord(51)}, auctionatorPair{"2840", auctionatorMap(auctionatorPair{"m", auctionatorUint(199)})})
	path := auctionatorFile(t, `["Test Horde"] = {[1]=`+auctionatorQuote(first)+`,[2]=`+auctionatorQuote(last)+`,serialized=true},`+"\n"+`["Test Alliance"] = { ["2589"]={m=999} },`)
	all, largest, err := sv.AllRealmPrices(path)
	if err != nil {
		t.Fatal(err)
	}
	if largest != "Test Horde" || len(all) != 2 {
		t.Fatalf("market selection: %q / %d", largest, len(all))
	}
	if all["Test Horde"].Tab("2589").Get("m") != int64(51) || all["Test Alliance"].Tab("2589").Get("m") != int64(999) {
		t.Fatal("merge order or market separation changed")
	}
	if all["Test Horde"].Tab("gr:15231:15").Get("m") != int64(5000) || all["Test Horde"].Tab("2840").Get("m") != int64(199) {
		t.Fatal("chunk entries or gear variants lost")
	}
}

func TestAuctionatorMalformedParts(t *testing.T) {
	for name, layout := range map[string]string{
		"truncated": `{[1]="\161",serialized=true}`,
		"empty":     `{serialized=true}`,
		"non_table": `{[1]=true,serialized=true}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := auctionatorFile(t, `["Test Horde"] = `+layout+`,`)
			if _, _, err := sv.AllRealmPrices(path); err == nil {
				t.Fatal("malformed data accepted")
			}
		})
	}
}
