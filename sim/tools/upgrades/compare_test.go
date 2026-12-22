package upgrades

import (
	"testing"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func TestCompareStatsSumsWhatComesOff(t *testing.T) {
	table := func(src string) *sv.Table {
		t.Helper()
		v, err := sv.Parse([]byte("x = " + src))
		if err != nil {
			t.Fatal(err)
		}
		return v.Tab("x")
	}
	rows := compareStats(table(`{ ["intellect"] = 20, ["stamina"] = 9 }`),
		[]*sv.Table{table(`{ ["intellect"] = 12 }`), table(`{ ["intellect"] = 4, ["spirit"] = 7 }`)})
	want := []struct {
		stat     string
		old, new float64
	}{{"Stamina", 0, 9}, {"Intellect", 16, 20}, {"Spirit", 7, 0}}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for i, w := range want {
		r := rows[i].(*pyjson.Obj)
		if r.Get("stat") != w.stat || r.Get("old") != w.old || r.Get("new") != w.new {
			t.Errorf("row %d: %v %v %v, want %+v", i, r.Get("stat"), r.Get("old"), r.Get("new"), w)
		}
	}
}
