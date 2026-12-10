package goldperhour

import (
	"fmt"
	"sort"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func ledgerAndAH(db *sv.Table, periods *pyjson.Obj) (*pyjson.Obj, []any) {
	raw := values(db.Get("ledger"))
	ledgerOut := make([]any, 0, len(raw))
	salesOut := []any{}

	type ahItemAgg struct {
		item   string
		itemID any
		sales  int64
		count  int64
		gross  int64
		cut    int64
		net    int64
	}
	topMap := map[string]*ahItemAgg{}

	// Newest first
	for i := len(raw) - 1; i >= 0; i-- {
		e := tab(raw[i])
		kind := str(e.Get("kind"))
		dir := str(e.Get("dir"))
		amt := round(or(e.Get("amount"), int64(0)))
		entry := pyjson.New(
			"t", round(or(e.Get("t"), int64(0))),
			"char", str(e.Get("char")),
			"zone", str(e.Get("zone")),
			"kind", kind,
			"dir", dir,
			"amount", amt,
			"item", e.Get("item"),
			"itemID", e.Get("itemID"),
			"count", e.Get("count"),
			"counterparty", e.Get("counterparty"),
			"gross", e.Get("gross"),
			"cut", e.Get("cut"),
			"deposit", e.Get("deposit"),
			"note", e.Get("note"),
		)
		ledgerOut = append(ledgerOut, entry)
		if kind == "ah" && dir == "in" {
			salesOut = append(salesOut, entry)
			name := str(e.Get("item"))
			if name == "" {
				name = "?"
			}
			itemID := e.Get("itemID")
			aggKey := "n:" + name
			if itemID != nil {
				aggKey = fmt.Sprintf("id:%d", round(itemID))
			}
			agg := topMap[aggKey]
			if agg == nil {
				agg = &ahItemAgg{item: name, itemID: itemID}
				topMap[aggKey] = agg
			}
			if agg.item == "?" && name != "?" {
				agg.item = name
			}
			if agg.itemID == nil && itemID != nil {
				agg.itemID = itemID
			}
			cnt := round(or(e.Get("count"), int64(1)))
			if cnt <= 0 {
				cnt = 1
			}
			gross := round(or(e.Get("gross"), int64(0)))
			cut := round(or(e.Get("cut"), int64(0)))
			dep := round(or(e.Get("deposit"), int64(0)))
			saleNet := amt - dep
			if gross > 0 {
				saleNet = gross - cut
			} else {
				gross = amt
			}
			if saleNet < 0 {
				saleNet = 0
			}
			agg.sales++
			agg.count += cnt
			agg.gross += gross
			agg.cut += cut
			agg.net += saleNet
		}
	}

	topList := make([]*ahItemAgg, 0, len(topMap))
	for _, v := range topMap {
		topList = append(topList, v)
	}
	sort.SliceStable(topList, func(i, j int) bool {
		if topList[i].net != topList[j].net {
			return topList[i].net > topList[j].net
		}
		return topList[i].item < topList[j].item
	})
	topOut := make([]any, 0, len(topList))
	for _, it := range topList {
		avgUnit := int64(0)
		if it.count > 0 {
			avgUnit = it.net / it.count
		}
		topOut = append(topOut, pyjson.New(
			"item", it.item, "itemID", it.itemID, "sales", it.sales, "count", it.count,
			"gross", it.gross, "cut", it.cut, "net", it.net, "avgUnit", avgUnit,
		))
	}

	var pendingMail, listedCopper, listedCount int64
	pendingTab := tab(db.Get("ahPending"))
	byChar := []any{}
	if !pendingTab.IsList() {
		for i, k := range pendingTab.Keys() {
			pt := tab(pendingTab.Values()[i])
			pm := round(or(pt.Get("pendingMailCopper"), int64(0)))
			lc := round(or(pt.Get("listedCopper"), int64(0)))
			ln := round(or(pt.Get("listedCount"), int64(0)))
			pendingMail += pm
			listedCopper += lc
			listedCount += ln
			byChar = append(byChar, pyjson.New(
				"char", fmt.Sprint(k), "pendingMailCopper", pm,
				"listedCopper", lc, "listedCount", ln, "updated", round(or(pt.Get("updated"), int64(0))),
			))
		}
	}

	ahSummary := pyjson.New(
		"today", periods.Get("today").(*pyjson.Obj).Get("ah"),
		"days7", periods.Get("days7").(*pyjson.Obj).Get("ah"),
		"days30", periods.Get("days30").(*pyjson.Obj).Get("ah"),
		"allTime", periods.Get("allTime").(*pyjson.Obj).Get("ah"),
	)
	ahObj := pyjson.New(
		"summary", ahSummary,
		"pending", pyjson.New("pendingMailCopper", pendingMail, "listedCopper", listedCopper, "listedCount", listedCount, "byChar", byChar),
		"topItems", topOut,
		"sales", salesOut,
	)
	return ahObj, ledgerOut
}

func runsSummary(db *sv.Table) ([]any, []any) {
	raw := values(db.Get("runs"))
	runsOut := make([]any, 0, len(raw))

	type instAgg struct {
		instance    string
		runs        int64
		elapsed     int64
		total       int64
		coin        int64
		dungeonCoin int64
		rollsWon    int64
	}
	instMap := map[string]*instAgg{}

	for i := len(raw) - 1; i >= 0; i-- {
		r := tab(raw[i])
		inst := str(r.Get("instance"))
		if inst == "" {
			inst = "?"
		}
		elapsed := round(or(r.Get("elapsed"), int64(0)))
		coin := round(or(r.Get("coin"), int64(0)))
		dcoin := round(or(r.Get("dungeonCoin"), int64(0)))
		lootVal := round(or(r.Get("lootValue"), int64(0)))
		vendorVal := round(or(r.Get("vendorValue"), int64(0)))
		total := round(or(r.Get("total"), coin+lootVal))
		rolls := round(or(r.Get("rollsWon"), int64(0)))

		var items []any
		for _, iv := range values(r.Get("items")) {
			items = append(items, ItemEntry(tab(iv)))
		}
		if items == nil {
			items = []any{}
		}

		runsOut = append(runsOut, pyjson.New(
			"started", round(or(r.Get("started"), int64(0))),
			"ended", round(or(r.Get("ended"), int64(0))),
			"elapsed", elapsed,
			"instance", inst,
			"instanceID", round(or(r.Get("instanceID"), int64(0))),
			"difficulty", str(r.Get("difficulty")),
			"char", str(r.Get("char")),
			"coin", coin,
			"dungeonCoin", dcoin,
			"lootValue", lootVal,
			"vendorValue", vendorVal,
			"total", total,
			"perHour", PerHour(float64(total), float64(elapsed)),
			"rollsWon", rolls,
			"items", items,
		))

		agg := instMap[inst]
		if agg == nil {
			agg = &instAgg{instance: inst}
			instMap[inst] = agg
		}
		agg.runs++
		agg.elapsed += elapsed
		agg.total += total
		agg.coin += coin
		agg.dungeonCoin += dcoin
		agg.rollsWon += rolls
	}

	stats := make([]*instAgg, 0, len(instMap))
	for _, a := range instMap {
		stats = append(stats, a)
	}
	sort.SliceStable(stats, func(i, j int) bool {
		if stats[i].total != stats[j].total {
			return stats[i].total > stats[j].total
		}
		return stats[i].instance < stats[j].instance
	})
	statsOut := make([]any, 0, len(stats))
	for _, a := range stats {
		statsOut = append(statsOut, pyjson.New(
			"instance", a.instance, "runs", a.runs, "elapsed", a.elapsed,
			"avgElapsed", a.elapsed/a.runs, "total", a.total, "avgTotal", a.total/a.runs,
			"avgPerHour", PerHour(float64(a.total), float64(a.elapsed)),
			"coin", a.coin, "dungeonCoin", a.dungeonCoin, "rollsWon", a.rollsWon,
		))
	}
	return runsOut, statsOut
}

func dropsSummary(db *sv.Table) []any {
	raw := values(db.Get("drops"))
	out := make([]any, 0, len(raw))
	for i := len(raw) - 1; i >= 0; i-- {
		dr := tab(raw[i])
		out = append(out, pyjson.New(
			"t", round(or(dr.Get("t"), int64(0))),
			"char", str(dr.Get("char")),
			"zone", str(dr.Get("zone")),
			"cat", str(dr.Get("cat")),
			"id", dr.Get("id"),
			"name", str(dr.Get("name")),
			"quality", dr.Get("quality"),
			"count", round(or(dr.Get("count"), int64(1))),
			"value", round(or(dr.Get("value"), int64(0))),
			"vendorValue", round(or(dr.Get("vendor"), int64(0))),
			"source", dr.Get("source"),
		))
	}
	return out
}

// FromDB builds the complete desktop-app payload from GoldPerHourDB.
