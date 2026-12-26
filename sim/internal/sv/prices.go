package sv

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"time"

	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
)

// ErrNoPrices is the error when Auctionator.lua holds no price database.
var ErrNoPrices = errors.New("no price data")

// Prices is Auctionator's price database of the realm with the most entries, as writs.load_prices reads it:
// item key -> {"a": {day: offers}, "h": {day: highest}, "l": {day: lowest}, "m": minimum price, …}. Every key
// is a string, as Python's str(key) writes it; CBOR arrays are list tables.
func Prices(path string) (*Table, error) {
	_, best, err := PricesWithRealm(path)
	return best, err
}

// PricesWithRealm returns the Auctionator realm key (e.g. "PvP Horde") and price database of the realm with
// the most entries.
func PricesWithRealm(path string) (string, *Table, error) {
	all, bestKey, err := AllRealmPrices(path)
	if err != nil {
		return "", nil, err
	}
	return bestKey, all[bestKey], nil
}

// RealmKeys returns all realm keys present in AUCTIONATOR_PRICE_DATABASE (excluding "__dbversion"),
// even when their price tables are currently empty.
func RealmKeys(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	_, _, keys, err := parsePriceDatabase(data)
	if err != nil {
		return nil, err
	}
	return keys, nil
}

// AllRealmPrices decodes every realm entry in AUCTIONATOR_PRICE_DATABASE and returns all realm tables plus
// the key of the largest realm. Supports legacy single-string CBOR blobs, Auctionator's chunked CBOR table
// format (PartsSerialize with ["serialized"] = true), and unserialized Lua tables.
func AllRealmPrices(path string) (map[string]*Table, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	all, bestKey, _, err := parsePriceDatabase(data)
	if err != nil {
		return nil, "", err
	}
	if bestKey == "" {
		return nil, "", fmt.Errorf("%w: %s", ErrNoPrices, i18n.T("No price data found in Auctionator.lua."))
	}
	return all, bestKey, nil
}

const priceDBHeader = "AUCTIONATOR_PRICE_DATABASE = {"

func parsePriceDatabase(data []byte) (map[string]*Table, string, []string, error) {
	start := indexOf(data, []byte(priceDBHeader), 0)
	if start < 0 {
		return nil, "", nil, errors.New("subsection not found") // Python's bytes.index
	}
	s := &rawScanner{data: data, pos: start + len(priceDBHeader)}
	all := map[string]*Table{}
	var bestKey string
	var best *Table
	seen := map[string]bool{}
	seenKey := map[string]bool{}
	var keys []string

	for {
		s.skipSpace()
		if s.pos >= len(s.data) {
			return nil, "", nil, errors.New("subsection not found")
		}
		if s.data[s.pos] == '}' {
			return all, bestKey, keys, nil
		}

		key, hasKey, ok := s.readFieldKey()
		if !ok {
			return nil, "", nil, errors.New("subsection not found")
		}
		if !hasKey {
			if !s.skipValue() {
				return nil, "", nil, errors.New("subsection not found")
			}
			s.eatSep()
			continue
		}
		if key == "__dbversion" || key == "" {
			if !s.skipValue() {
				return nil, "", nil, errors.New("subsection not found")
			}
			s.eatSep()
			continue
		}

		if !seenKey[key] {
			seenKey[key] = true
			keys = append(keys, key)
		}

		s.skipSpace()
		var t *Table
		switch {
		case s.pos < len(s.data) && (s.data[s.pos] == '"' || s.data[s.pos] == '\''):
			raw, ok := s.readString()
			if !ok {
				return nil, "", nil, errors.New("subsection not found")
			}
			t = decodeSingleRealmCBOR(raw)
		case s.pos < len(s.data) && s.data[s.pos] == '{':
			var ok bool
			t, ok = s.readRealmTable()
			if !ok {
				return nil, "", nil, errors.New("subsection not found")
			}
		default:
			if !s.skipValue() {
				return nil, "", nil, errors.New("subsection not found")
			}
		}

		if hasPriceEntries(t) {
			all[key] = t
			if seen[key] {
				// The same realm twice: Python keeps the first place and the last value; only the size counts.
				if best != nil && t.Len() > best.Len() {
					best, bestKey = t, key
				}
			} else {
				seen[key] = true
				if best == nil || t.Len() > best.Len() {
					best, bestKey = t, key
				}
			}
		}
		s.eatSep()
	}
}

func decodeSingleRealmCBOR(raw []byte) *Table {
	obj, _, err := cbor(raw, 0)
	if err != nil {
		return nil
	}
	t, ok := obj.(*Table)
	if !ok || t.list { // isinstance(obj, dict)
		return nil
	}
	return t
}

func decodeChunkInto(dst *Table, raw []byte) bool {
	obj, _, err := cbor(raw, 0)
	if err != nil {
		return false
	}
	t, ok := obj.(*Table)
	if !ok || t.list {
		return false
	}
	for i, k := range t.Keys() {
		dst.Set(k, t.Values()[i])
	}
	return true
}

func hasPriceEntries(t *Table) bool {
	if t == nil || t.Len() == 0 {
		return false
	}
	for _, k := range t.Keys() {
		s, ok := k.(string)
		if !ok || (s != "suffixes" && s != "version" && s != "serialized") {
			return true
		}
	}
	return false
}

func parseUnserializedRealm(raw []byte) *Table {
	buf := make([]byte, 0, len(raw)+4)
	buf = append(buf, "R = "...)
	buf = append(buf, raw...)
	f, err := Parse(buf)
	if err != nil {
		return nil
	}
	src := f.Tab("R")
	if src == nil {
		return nil
	}
	out := NewTable()
	for i, k := range src.Keys() {
		ks := KeyString(k)
		v := src.Values()[i]
		if entry, ok := v.(*Table); ok && !entry.IsList() {
			out.Set(ks, normalizeRealmItem(entry))
		} else {
			out.Set(ks, v)
		}
	}
	return out
}

func normalizeRealmItem(src *Table) *Table {
	out := NewTable()
	for i, k := range src.Keys() {
		ks := KeyString(k)
		v := src.Values()[i]
		if sub, ok := v.(*Table); ok && (ks == "a" || ks == "h" || ks == "l") {
			if sub.Len() == 0 {
				out.Set(ks, NewTable())
				continue
			}
			norm := NewTable()
			for j, dk := range sub.Keys() {
				norm.Set(KeyString(dk), sub.Values()[j])
			}
			out.Set(ks, norm)
		} else {
			out.Set(ks, v)
		}
	}
	return out
}

// rawScanner walks Lua table syntax on raw bytes without UTF-8 replacement so binary CBOR payloads stay intact.
type rawScanner struct {
	data []byte
	pos  int
}

func (s *rawScanner) skipSpace() {
	for s.pos < len(s.data) {
		c := s.data[s.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			s.pos++
		case c == '-' && s.pos+1 < len(s.data) && s.data[s.pos+1] == '-':
			s.pos += 2
			if level, ok := s.longBracket(); ok {
				s.skipLong(level)
				continue
			}
			for s.pos < len(s.data) && s.data[s.pos] != '\n' {
				s.pos++
			}
		default:
			return
		}
	}
}

func (s *rawScanner) longBracket() (int, bool) {
	if s.pos >= len(s.data) || s.data[s.pos] != '[' {
		return 0, false
	}
	j := s.pos + 1
	for j < len(s.data) && s.data[j] == '=' {
		j++
	}
	if j < len(s.data) && s.data[j] == '[' {
		level := j - s.pos - 1
		s.pos = j + 1
		return level, true
	}
	return 0, false
}

func (s *rawScanner) skipLong(level int) {
	closer := make([]byte, level+2)
	closer[0] = ']'
	for i := 1; i <= level; i++ {
		closer[i] = '='
	}
	closer[level+1] = ']'
	idx := indexOf(s.data, closer, s.pos)
	if idx < 0 {
		s.pos = len(s.data)
		return
	}
	s.pos = idx + len(closer)
}

func (s *rawScanner) eatSep() {
	s.skipSpace()
	if s.pos < len(s.data) && (s.data[s.pos] == ',' || s.data[s.pos] == ';') {
		s.pos++
	}
}

// readFieldKey parses an optional `["key"] =` or `ident =` prefix.
// Returns (key, true, true) for a string/ident key, ("", false, true) for a positional value,
// or ("", false, false) on syntax error.
func (s *rawScanner) readFieldKey() (string, bool, bool) {
	s.skipSpace()
	if s.pos >= len(s.data) {
		return "", false, false
	}
	if s.data[s.pos] == '[' {
		// Distinguish long string literal `[[...]]` from bracketed key `[expr] =`.
		saved := s.pos
		if _, isLong := s.longBracket(); isLong {
			s.pos = saved
			return "", false, true
		}
		s.pos++ // '['
		s.skipSpace()
		var key string
		if s.pos < len(s.data) && (s.data[s.pos] == '"' || s.data[s.pos] == '\'') {
			raw, ok := s.readString()
			if !ok {
				return "", false, false
			}
			key = DecodeReplace(raw)
		} else {
			if !s.skipValue() {
				return "", false, false
			}
		}
		s.skipSpace()
		if s.pos >= len(s.data) || s.data[s.pos] != ']' {
			return "", false, false
		}
		s.pos++
		s.skipSpace()
		if s.pos >= len(s.data) || s.data[s.pos] != '=' {
			return "", false, false
		}
		s.pos++
		return key, true, true
	}
	if isNameStart(s.data[s.pos]) {
		saved := s.pos
		for s.pos < len(s.data) && isNameChar(s.data[s.pos]) {
			s.pos++
		}
		ident := string(s.data[saved:s.pos])
		s.skipSpace()
		if s.pos < len(s.data) && s.data[s.pos] == '=' {
			s.pos++
			return ident, true, true
		}
		s.pos = saved
	}
	return "", false, true
}

func (s *rawScanner) readRealmTable() (*Table, bool) {
	tableStart := s.pos
	s.pos++ // '{'
	var chunks [][]byte
	var hasPlainEntries bool
	var isSerialized bool

	for {
		s.skipSpace()
		if s.pos >= len(s.data) {
			return nil, false
		}
		if s.data[s.pos] == '}' {
			s.pos++
			tableEnd := s.pos
			if len(chunks) > 0 {
				merged := NewTable()
				for _, raw := range chunks {
					decodeChunkInto(merged, raw)
				}
				return merged, true
			}
			if hasPlainEntries && !isSerialized {
				return parseUnserializedRealm(s.data[tableStart:tableEnd]), true
			}
			return nil, true
		}

		key, hasKey, ok := s.readFieldKey()
		if !ok {
			return nil, false
		}
		s.skipSpace()
		if !hasKey || key == "" {
			// Positional entry (e.g. "chunk" or nested chunk table) or numeric key [1] = "chunk".
			switch {
			case s.pos < len(s.data) && (s.data[s.pos] == '"' || s.data[s.pos] == '\''):
				raw, ok := s.readString()
				if !ok {
					return nil, false
				}
				chunks = append(chunks, raw)
			case s.pos < len(s.data) && s.data[s.pos] == '{':
				sub, ok := s.readNestedChunks()
				if !ok {
					return nil, false
				}
				if len(sub) > 0 {
					chunks = append(chunks, sub...)
				} else {
					hasPlainEntries = true
				}
			default:
				if !s.skipValue() {
					return nil, false
				}
			}
		} else {
			switch key {
			case "serialized":
				isSerialized = true
				if !s.skipValue() {
					return nil, false
				}
			case "suffixes", "version":
				if !s.skipValue() {
					return nil, false
				}
			default:
				hasPlainEntries = true
				if !s.skipValue() {
					return nil, false
				}
			}
		}
		s.eatSep()
	}
}

func (s *rawScanner) readNestedChunks() ([][]byte, bool) {
	s.pos++ // '{'
	var chunks [][]byte
	for {
		s.skipSpace()
		if s.pos >= len(s.data) {
			return nil, false
		}
		if s.data[s.pos] == '}' {
			s.pos++
			return chunks, true
		}
		key, hasKey, ok := s.readFieldKey()
		if !ok {
			return nil, false
		}
		s.skipSpace()
		if !hasKey || key == "" {
			switch {
			case s.pos < len(s.data) && (s.data[s.pos] == '"' || s.data[s.pos] == '\''):
				raw, ok := s.readString()
				if !ok {
					return nil, false
				}
				chunks = append(chunks, raw)
			case s.pos < len(s.data) && s.data[s.pos] == '{':
				sub, ok := s.readNestedChunks()
				if !ok {
					return nil, false
				}
				chunks = append(chunks, sub...)
			default:
				if !s.skipValue() {
					return nil, false
				}
			}
		} else {
			if !s.skipValue() {
				return nil, false
			}
		}
		s.eatSep()
	}
}

func (s *rawScanner) skipValue() bool {
	s.skipSpace()
	if s.pos >= len(s.data) {
		return false
	}
	c := s.data[s.pos]
	switch {
	case c == '"' || c == '\'':
		return s.skipString()
	case c == '[':
		if level, ok := s.longBracket(); ok {
			s.skipLong(level)
			return true
		}
		return false
	case c == '{':
		s.pos++
		for {
			s.skipSpace()
			if s.pos >= len(s.data) {
				return false
			}
			if s.data[s.pos] == '}' {
				s.pos++
				return true
			}
			_, _, ok := s.readFieldKey()
			if !ok {
				return false
			}
			if !s.skipValue() {
				return false
			}
			s.eatSep()
		}
	default:
		start := s.pos
		for s.pos < len(s.data) {
			b := s.data[s.pos]
			if b == ',' || b == ';' || b == '}' || b == ']' || b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v' {
				break
			}
			if b == '-' && s.pos+1 < len(s.data) && s.data[s.pos+1] == '-' {
				break
			}
			s.pos++
		}
		return s.pos > start
	}
}

func (s *rawScanner) skipString() bool {
	quote := s.data[s.pos]
	s.pos++
	for s.pos < len(s.data) {
		c := s.data[s.pos]
		if c == quote {
			s.pos++
			return true
		}
		if c == '\\' {
			s.pos += 2
			continue
		}
		s.pos++
	}
	return false
}

// readString reads a Lua quoted string literal with the escapes writs.lua_string knows
// (\ddd with up to three digits, \n \r \t \" \\ \' \a \b \f \v and a backslash before a newline).
func (s *rawScanner) readString() ([]byte, bool) {
	raw, next, ok := luaString(s.data, s.pos)
	if !ok {
		return nil, false
	}
	s.pos = next
	return raw, true
}

func indexOf(data, sub []byte, from int) int {
	for i := from; i+len(sub) <= len(data); i++ {
		if data[i] == sub[0] && string(data[i:i+len(sub)]) == string(sub) {
			return i
		}
	}
	return -1
}

// luaString reads the Lua string literal whose opening quote is at i, returning the unescaped bytes
// and the byte offset immediately after the closing quote.
func luaString(b []byte, i int) ([]byte, int, bool) {
	if i >= len(b) || (b[i] != '"' && b[i] != '\'') {
		return nil, i, false
	}
	quote := b[i]
	esc := map[byte]byte{'n': 10, 'r': 13, 't': 9, '"': 34, '\\': 92, '\'': 39, 'a': 7, 'b': 8, 'f': 12, 'v': 11,
		'\n': 10}
	var out []byte
	i++
	for i < len(b) {
		c := b[i]
		switch {
		case c == quote:
			return out, i + 1, true
		case c == '\\':
			if i+1 >= len(b) {
				return nil, i, false
			}
			n := b[i+1]
			if n >= '0' && n <= '9' {
				j := i + 1
				for j < len(b) && j-i <= 3 && b[j] >= '0' && b[j] <= '9' {
					j++
				}
				v := 0
				for _, d := range b[i+1 : j] {
					v = v*10 + int(d-'0')
				}
				if v > 255 {
					return nil, i, false // bytearray.append raises
				}
				out = append(out, byte(v))
				i = j
				continue
			}
			if n == '\r' && i+2 < len(b) && b[i+2] == '\n' {
				out = append(out, '\n')
				i += 3
				continue
			}
			e, ok := esc[n]
			if !ok {
				return nil, i, false
			}
			out = append(out, e)
			i += 2
		default:
			out = append(out, c)
			i++
		}
	}
	return nil, i, false
}

// cbor decodes one CBOR item as writs.cbor does: maps become tables with str() keys, arrays list tables,
// byte and text strings text (invalid UTF-8 replaced), tags are skipped.
func cbor(b []byte, i int) (any, int, error) {
	if i >= len(b) {
		return nil, i, errors.New("truncated")
	}
	ib := b[i]
	mt, ai := ib>>5, ib&31
	i++
	if mt == 7 {
		switch ai {
		case 20:
			return false, i, nil
		case 21:
			return true, i, nil
		case 22:
			return nil, i, nil
		case 25:
			if i+2 > len(b) {
				return nil, i, errors.New("truncated")
			}
			return halfFloat(binary.BigEndian.Uint16(b[i:])), i + 2, nil
		case 26:
			if i+4 > len(b) {
				return nil, i, errors.New("truncated")
			}
			return float64(math.Float32frombits(binary.BigEndian.Uint32(b[i:]))), i + 4, nil
		case 27:
			if i+8 > len(b) {
				return nil, i, errors.New("truncated")
			}
			return math.Float64frombits(binary.BigEndian.Uint64(b[i:])), i + 8, nil
		}
		return nil, i, fmt.Errorf("simple value %d", ai)
	}
	var v uint64
	if ai >= 24 {
		size := map[byte]int{24: 1, 25: 2, 26: 4, 27: 8}[ai]
		if size == 0 {
			return nil, i, fmt.Errorf("additional information %d", ai)
		}
		if i+size > len(b) {
			return nil, i, errors.New("truncated")
		}
		for _, x := range b[i : i+size] {
			v = v<<8 | uint64(x)
		}
		i += size
	} else {
		v = uint64(ai)
	}
	switch mt {
	case 0:
		return int64(v), i, nil
	case 1:
		return -1 - int64(v), i, nil
	case 2, 3:
		if uint64(len(b)-i) < v {
			// Python slices what is there and goes on; the next item then fails.
			return DecodeReplace(b[i:]), len(b), nil
		}
		return DecodeReplace(b[i : i+int(v)]), i + int(v), nil
	case 4:
		t := NewList()
		for k := uint64(0); k < v; k++ {
			x, j, err := cbor(b, i)
			if err != nil {
				return nil, j, err
			}
			i = j
			t.Set(int64(k+1), keepNone(x))
		}
		return t, i, nil
	case 5:
		t := NewTable()
		for k := uint64(0); k < v; k++ {
			key, j, err := cbor(b, i)
			if err != nil {
				return nil, j, err
			}
			x, j, err := cbor(b, j)
			if err != nil {
				return nil, j, err
			}
			i = j
			t.Set(pyfmt.Str(key), keepNone(x))
		}
		return t, i, nil
	case 6:
		return cbor(b, i)
	}
	return nil, i, fmt.Errorf("CBOR major type %d", mt)
}

// keepNone turns a CBOR null into Null, which a table keeps (Python keeps None in a list or dict).
func keepNone(v any) any {
	if v == nil {
		return Null{}
	}
	return v
}

// Null is a None inside a CBOR array or map that Python keeps (a Lua table cannot hold nil).
type Null struct{}

func halfFloat(h uint16) float64 {
	sign := 1.0
	if h&0x8000 != 0 {
		sign = -1
	}
	exp := int(h>>10) & 0x1f
	frac := float64(h & 0x3ff)
	switch exp {
	case 0:
		return sign * math.Ldexp(frac, -24)
	case 31:
		if frac == 0 {
			return math.Inf(int(sign))
		}
		return math.NaN()
	}
	return sign * math.Ldexp(frac+1024, exp-25)
}

// ScanDate is the newest scan day of the database (writs.scan_date): days since 2020-01-01 in the "a"
// tables; false when there is none.
func ScanDate(prices *Table) (time.Time, bool) {
	best, found := int64(0), false
	for _, v := range prices.Values() {
		entry, ok := v.(*Table)
		if !ok {
			continue
		}
		a, _ := entry.Get("a").(*Table) // `v.get('a') or {}`: a list is walked by its values
		for _, k := range a.Iter() {
			day, err := pyInt(k)
			if err != nil {
				continue
			}
			if !found || day > best {
				best, found = day, true
			}
		}
	}
	if !found {
		return time.Time{}, false
	}
	return time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(best)), true
}

// pyInt is Python's int() of a key text.
func pyInt(k any) (int64, error) {
	switch x := k.(type) {
	case int64:
		return x, nil
	case string:
		// Base 0 reads what Sscan reads (0x10, 010, 1_000), only much faster. Sscan stays for the keys it alone
		// accepts: leading spaces and text after the number.
		if n, err := strconv.ParseInt(x, 0, 64); err == nil {
			return n, nil
		}
		var n int64
		_, err := fmt.Sscan(x, &n)
		return n, err
	}
	return 0, errors.New("not a number")
}
