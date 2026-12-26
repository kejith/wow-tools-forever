package sv

import (
	"fmt"
	"testing"
)

// pyInt read keys with fmt.Sscan alone at first; the odd ones must still give the same answer.
func TestPyIntKeepsSscanBehaviour(t *testing.T) {
	for in, want := range map[string]int64{
		"2519": 2519, "0": 0, "-7": -7, "+5": 5, // plain
		" 12": 12, "\n12": 12, "12 ": 12, "12 34": 12, "12abc": 12, "1.5": 1, "1e3": 1, // space, trailing text
		"0x10": 16, "010": 8, "0b11": 3, "0o17": 15, "1_000": 1000, "089": 0, // prefixes as in Go
		"9223372036854775807": 9223372036854775807,
	} {
		if got, err := pyInt(in); err != nil || got != want {
			t.Errorf("pyInt(%q) = %d, %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", " ", "abc", "-", "x12", "0x", "_1", "9223372036854775808"} {
		if got, err := pyInt(in); err == nil {
			t.Errorf("pyInt(%q) = %d, want an error", in, got)
		}
	}
	if got, err := pyInt(int64(42)); err != nil || got != 42 {
		t.Errorf("pyInt(int64) = %d, %v", got, err)
	}
	if _, err := pyInt(1.5); err == nil {
		t.Error("a float key is not a number here")
	}
}

func FuzzPyInt(f *testing.F) {
	for _, s := range []string{"2519", " 12", "12abc", "0x1_0", "010", "089", "+0b1", "1__0", "0_7"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		var want int64
		_, wantErr := fmt.Sscan(in, &want)
		got, err := pyInt(in)
		if (err == nil) != (wantErr == nil) || err == nil && got != want {
			t.Errorf("pyInt(%q) = %d, %v; Sscan: %d, %v", in, got, err, want, wantErr)
		}
	})
}

func TestFreeze(t *testing.T) {
	inner, list := NewTable(), NewList()
	inner.Set("2519", int64(195))
	list.Set(1, inner)
	outer := NewTable()
	outer.Set("days", list)
	if outer.Freeze() != outer || (*Table)(nil).Freeze() != nil {
		t.Error("Freeze returns its table")
	}
	for name, tab := range map[string]*Table{"outer": outer, "list": list, "inner": inner} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: Set on a frozen table must panic", name)
				}
			}()
			tab.Set("2519", int64(1))
		}()
	}
	if inner.Get("2519") != int64(195) {
		t.Error("the value changed")
	}
}
