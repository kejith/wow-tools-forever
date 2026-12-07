package pricehistory

import (
	"strconv"

	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/tables"
)

// SubclassNames are the auction house's names of the item subclasses in the client's language, from the DB2
// table ItemSubClass ("One-Handed Axes": VerboseName_lang, else DisplayName_lang), as class ID -> subclass ID
// -> name, both as text, for the subclasses in used only. Without the table the answer is empty and the
// window names a subclass by its number.
func SubclassNames(cache, build, locale string, used map[[2]int64]bool) (*pyjson.Obj, error) {
	out := pyjson.New()
	if len(used) == 0 {
		return out, nil
	}
	tbl, err := tables.Read(cache, "ItemSubClass", build, locale)
	if err != nil || tbl == nil {
		return out, err
	}
	byClass := map[int64]*pyjson.Obj{}
	var order []int64
	for _, r := range tbl.Rows() {
		cls, okC := pyfmt.ParseInt(r.Str("ClassID"))
		sub, okS := pyfmt.ParseInt(r.Str("SubClassID"))
		if !okC || !okS || !used[[2]int64{cls, sub}] {
			continue
		}
		name := r.Str("VerboseName_lang")
		if name == "" {
			name = r.Str("DisplayName_lang")
		}
		if name == "" {
			continue
		}
		o := byClass[cls]
		if o == nil {
			o = pyjson.New()
			byClass[cls] = o
			order = append(order, cls)
		}
		o.Set(strconv.FormatInt(sub, 10), name)
	}
	for _, cls := range order {
		out.Set(strconv.FormatInt(cls, 10), byClass[cls])
	}
	return out, nil
}
