package goldperhour

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

type tsPoint struct {
	t int64
	v int64
}

func parseHistoryPoints(raw any) []tsPoint {
	var pts []tsPoint
	for _, p := range values(raw) {
		v := values(p)
		if len(v) >= 2 {
			pts = append(pts, tsPoint{t: round(v[0]), v: round(v[1])})
		}
	}
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].t < pts[j].t })
	return pts
}

func encodePoints(pts []tsPoint, valKey string) []any {
	out := make([]any, 0, len(pts))
	for _, p := range pts {
		out = append(out, pyjson.New("t", p.t, valKey, p.v))
	}
	return out
}

func deltaFor(pts []tsPoint, refTs, window, current int64) any {
	if len(pts) == 0 {
		return nil
	}
	cutoff := refTs - window
	base := pts[0].v
	for i := len(pts) - 1; i >= 0; i-- {
		if pts[i].t <= cutoff {
			base = pts[i].v
			break
		}
	}
	return current - base
}

func reconstructAccountHistory(charSeries [][]tsPoint, bankSeries []tsPoint) []tsPoint {
	tsMap := map[int64]bool{}
	for _, s := range charSeries {
		for _, p := range s {
			tsMap[p.t] = true
		}
	}
	for _, p := range bankSeries {
		tsMap[p.t] = true
	}
	if len(tsMap) == 0 {
		return nil
	}
	times := make([]int64, 0, len(tsMap))
	for t := range tsMap {
		times = append(times, t)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })

	valAt := func(series []tsPoint, t int64) int64 {
		var cur int64
		for _, p := range series {
			if p.t <= t {
				cur = p.v
			} else {
				break
			}
		}
		return cur
	}
	out := make([]tsPoint, 0, len(times))
	for _, t := range times {
		var sum int64
		for _, s := range charSeries {
			sum += valAt(s, t)
		}
		sum += valAt(bankSeries, t)
		out = append(out, tsPoint{t: t, v: sum})
	}
	return out
}

func wealthSummary(db *sv.Table, refTs int64) *pyjson.Obj {
	w := tab(db.Get("wealth"))
	charsTab := tab(w.Get("chars"))

	type charRec struct {
		key     string
		name    string
		realm   string
		class   string
		money   int64
		updated int64
		pts     []tsPoint
	}
	var chars []charRec
	var charsTotal int64
	var charSeries [][]tsPoint
	maxTs := refTs

	if !charsTab.IsList() {
		for i, k := range charsTab.Keys() {
			ck := fmt.Sprint(k)
			ct := tab(charsTab.Values()[i])
			pts := parseHistoryPoints(ct.Get("history"))
			m := round(or(ct.Get("money"), int64(0)))
			upd := round(or(ct.Get("updated"), int64(0)))
			if upd > maxTs {
				maxTs = upd
			}
			for _, p := range pts {
				if p.t > maxTs {
					maxTs = p.t
				}
			}
			name := str(ct.Get("name"))
			if name == "" {
				name = ck
			}
			charsTotal += m
			charSeries = append(charSeries, pts)
			chars = append(chars, charRec{
				key: ck, name: name, realm: str(ct.Get("realm")), class: str(ct.Get("class")),
				money: m, updated: upd, pts: pts,
			})
		}
	}

	bankTab := tab(w.Get("accountBank"))
	bankMoney := round(or(bankTab.Get("money"), int64(0)))
	bankUpd := round(or(bankTab.Get("updated"), int64(0)))
	bankPts := parseHistoryPoints(bankTab.Get("history"))
	if bankUpd > maxTs {
		maxTs = bankUpd
	}

	var transitTotal int64
	transitOut := []any{}
	for _, v := range values(w.Get("transit")) {
		tr := tab(v)
		amt := round(or(tr.Get("amount"), int64(0)))
		if amt <= 0 {
			continue
		}
		transitTotal += amt
		transitOut = append(transitOut, pyjson.New(
			"id", round(or(tr.Get("id"), int64(0))),
			"from", str(tr.Get("from")),
			"to", str(tr.Get("to")),
			"amount", amt,
			"sentAt", round(or(tr.Get("sentAt"), int64(0))),
		))
	}

	accPts := parseHistoryPoints(w.Get("accountHistory"))
	if len(accPts) == 0 && (len(charSeries) > 0 || len(bankPts) > 0) {
		accPts = reconstructAccountHistory(charSeries, bankPts)
	}
	for _, p := range accPts {
		if p.t > maxTs {
			maxTs = p.t
		}
	}
	if maxTs == 0 {
		maxTs = time.Now().Unix()
	}

	total := charsTotal + bankMoney + transitTotal
	sort.SliceStable(chars, func(i, j int) bool {
		if chars[i].money != chars[j].money {
			return chars[i].money > chars[j].money
		}
		return chars[i].key < chars[j].key
	})

	charsOut := make([]any, 0, len(chars))
	for _, c := range chars {
		share := 0.0
		if total > 0 {
			share = math.Round(float64(c.money)/float64(total)*1000) / 10
		}
		charsOut = append(charsOut, pyjson.New(
			"key", c.key, "name", c.name, "realm", c.realm, "class", c.class,
			"money", c.money, "share", share, "updated", c.updated,
			"deltas", pyjson.New(
				"day", deltaFor(c.pts, maxTs, 86400, c.money),
				"week", deltaFor(c.pts, maxTs, 7*86400, c.money),
				"month", deltaFor(c.pts, maxTs, 30*86400, c.money),
			),
			"history", encodePoints(c.pts, "money"),
		))
	}

	return pyjson.New(
		"total", total,
		"charsTotal", charsTotal,
		"accountBank", bankMoney,
		"accountBankUpdated", bankUpd,
		"accountBankHistory", encodePoints(bankPts, "money"),
		"transitTotal", transitTotal,
		"transit", transitOut,
		"chars", charsOut,
		"accountHistory", encodePoints(accPts, "total"),
		"deltas", pyjson.New(
			"day", deltaFor(accPts, maxTs, 86400, total),
			"week", deltaFor(accPts, maxTs, 7*86400, total),
			"month", deltaFor(accPts, maxTs, 30*86400, total),
		),
	)
}

// ---------- Daily & Period Aggregations ----------

type itemAgg struct {
	id     any
	name   string
	q      any
	count  int64
	value  int64
	vendor int64
	cat    string
}

type zoneAgg struct {
	zone  string
	value int64
	coin  int64
	time  int64
}

type mobAgg struct {
	key    string
	kind   string
	npcID  any
	name   string
	kills  int64
	coin   int64
	value  int64
	vendor int64
	zone   string
	last   int64
	items  map[string]*itemAgg
}

type periodAcc struct {
	days          int
	activeTime    int64
	lootTotal     int64
	vendorTotal   int64
	lootByCat     map[string]int64
	income        int64
	expense       int64
	incomeByKind  map[string]int64
	expenseByKind map[string]int64
	ahSales       int64
	ahGross       int64
	ahCut         int64
	ahDeposit     int64
	ahNet         int64
	ahBuys        int64
	ahBuyTotal    int64
	items         map[string]*itemAgg
	zones         map[string]*zoneAgg
	mobs          map[string]*mobAgg
	chars         map[string]int64
	xp            int64
	xpSources     map[string]int64
	honor         int64
	honorSources  map[string]int64
	hk            int64
	rep           int64
	repFactions   map[string]*repFactionRec
}

func newPeriodAcc() *periodAcc {
	return &periodAcc{
		lootByCat:     map[string]int64{},
		incomeByKind:  map[string]int64{},
		expenseByKind: map[string]int64{},
		items:         map[string]*itemAgg{},
		zones:         map[string]*zoneAgg{},
		mobs:          map[string]*mobAgg{},
		chars:         map[string]int64{},
		xpSources:     map[string]int64{},
		honorSources:  map[string]int64{},
		repFactions:   map[string]*repFactionRec{},
	}
}

func mapToObj(m map[string]int64) *pyjson.Obj {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := pyjson.New()
	for _, k := range keys {
		out.Set(k, m[k])
	}
	return out
}

func (p *periodAcc) toJSON() *pyjson.Obj {
	items := make([]*itemAgg, 0, len(p.items))
	for _, it := range p.items {
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].value != items[j].value {
			return items[i].value > items[j].value
		}
		return items[i].name < items[j].name
	})
	itemsOut := make([]any, 0, len(items))
	for _, it := range items {
		itemsOut = append(itemsOut, pyjson.New(
			"id", it.id, "name", it.name, "quality", it.q,
			"count", it.count, "value", it.value, "vendorValue", it.vendor, "cat", it.cat,
		))
	}

	zones := make([]*zoneAgg, 0, len(p.zones))
	for _, z := range p.zones {
		zones = append(zones, z)
	}
	sort.SliceStable(zones, func(i, j int) bool {
		if zones[i].value != zones[j].value {
			return zones[i].value > zones[j].value
		}
		return zones[i].zone < zones[j].zone
	})
	zonesOut := make([]any, 0, len(zones))
	for _, z := range zones {
		zonesOut = append(zonesOut, pyjson.New(
			"zone", z.zone, "value", z.value, "coin", z.coin,
			"time", z.time, "perHour", PerHour(float64(z.value), float64(z.time)),
		))
	}

	type ch struct {
		name string
		val  int64
	}
	chList := make([]ch, 0, len(p.chars))
	for k, v := range p.chars {
		chList = append(chList, ch{name: k, val: v})
	}
	sort.SliceStable(chList, func(i, j int) bool {
		if chList[i].val != chList[j].val {
			return chList[i].val > chList[j].val
		}
		return chList[i].name < chList[j].name
	})
	charsOut := make([]any, 0, len(chList))
	for _, c := range chList {
		charsOut = append(charsOut, pyjson.New("char", c.name, "value", c.val))
	}

	repFacList := make([]*repFactionRec, 0, len(p.repFactions))
	for _, rf := range p.repFactions {
		repFacList = append(repFacList, rf)
	}
	sort.SliceStable(repFacList, func(i, j int) bool {
		if repFacList[i].gained != repFacList[j].gained {
			return repFacList[i].gained > repFacList[j].gained
		}
		return repFacList[i].name < repFacList[j].name
	})
	repFacOut := make([]any, 0, len(repFacList))
	for _, rf := range repFacList {
		repFacOut = append(repFacOut, pyjson.New(
			"id", rf.id, "name", rf.name, "gained", rf.gained, "net", rf.net,
			"reaction", rf.reaction, "standing", rf.standing,
			"perHour", PerHour(float64(rf.gained), float64(p.activeTime)),
		))
	}

	mobs := make([]*mobAgg, 0, len(p.mobs))
	for _, m := range p.mobs {
		mobs = append(mobs, m)
	}
	sort.SliceStable(mobs, func(i, j int) bool {
		if mobs[i].value != mobs[j].value {
			return mobs[i].value > mobs[j].value
		}
		if mobs[i].kills != mobs[j].kills {
			return mobs[i].kills > mobs[j].kills
		}
		return mobs[i].name < mobs[j].name
	})
	mobsOut := make([]any, 0, len(mobs))
	for _, m := range mobs {
		mItems := make([]*itemAgg, 0, len(m.items))
		var itemVal int64
		for _, it := range m.items {
			mItems = append(mItems, it)
			itemVal += it.value
		}
		sort.SliceStable(mItems, func(i, j int) bool {
			if mItems[i].value != mItems[j].value {
				return mItems[i].value > mItems[j].value
			}
			return mItems[i].name < mItems[j].name
		})
		mItemsOut := make([]any, 0, len(mItems))
		for _, it := range mItems {
			mItemsOut = append(mItemsOut, pyjson.New(
				"id", it.id, "name", it.name, "quality", it.q,
				"count", it.count, "value", it.value, "vendorValue", it.vendor,
			))
		}
		avgKill := int64(0)
		if m.kills > 0 {
			avgKill = round(float64(m.value) / float64(m.kills))
		}
		mobsOut = append(mobsOut, pyjson.New(
			"key", m.key, "kind", m.kind, "npcID", m.npcID, "name", m.name,
			"kills", m.kills, "coin", m.coin, "itemValue", itemVal,
			"value", m.value, "vendorValue", m.vendor, "avgPerKill", avgKill,
			"zone", m.zone, "last", m.last, "items", mItemsOut,
		))
	}

	return pyjson.New(
		"days", p.days,
		"activeTime", p.activeTime,
		"lootTotal", p.lootTotal,
		"lootPerHour", PerHour(float64(p.lootTotal), float64(p.activeTime)),
		"vendorTotal", p.vendorTotal,
		"lootByCat", mapToObj(p.lootByCat),
		"income", p.income,
		"expense", p.expense,
		"net", p.income-p.expense,
		"incomeByKind", mapToObj(p.incomeByKind),
		"expenseByKind", mapToObj(p.expenseByKind),
		"ah", pyjson.New(
			"sales", p.ahSales, "gross", p.ahGross, "cut", p.ahCut,
			"deposit", p.ahDeposit, "net", p.ahNet, "buys", p.ahBuys, "buyTotal", p.ahBuyTotal,
		),
		"items", itemsOut,
		"zones", zonesOut,
		"mobs", mobsOut,
		"chars", charsOut,
		"xp", p.xp,
		"xpPerHour", PerHour(float64(p.xp), float64(p.activeTime)),
		"xpSources", mapToObj(p.xpSources),
		"honor", p.honor,
		"honorPerHour", PerHour(float64(p.honor), float64(p.activeTime)),
		"honorSources", mapToObj(p.honorSources),
		"hk", p.hk,
		"rep", p.rep,
		"repPerHour", PerHour(float64(p.rep), float64(p.activeTime)),
		"repFactions", repFacOut,
	)
}

func dailySummary(db *sv.Table, refTs int64) ([]any, *pyjson.Obj) {
	dailyTab := tab(db.Get("daily"))
	if dailyTab.IsList() || dailyTab.Len() == 0 {
		empty := pyjson.New(
			"today", newPeriodAcc().toJSON(),
			"days7", newPeriodAcc().toJSON(),
			"days30", newPeriodAcc().toJSON(),
			"allTime", newPeriodAcc().toJSON(),
		)
		return []any{}, empty
	}

	type dayEntry struct {
		key string
		t   *sv.Table
	}
	days := make([]dayEntry, 0, dailyTab.Len())
	for i, k := range dailyTab.Keys() {
		ks := fmt.Sprint(k)
		days = append(days, dayEntry{key: ks, t: tab(dailyTab.Values()[i])})
	}
	sort.Slice(days, func(i, j int) bool { return days[i].key > days[j].key })

	anchorTime := time.Unix(refTs, 0).In(time.Local)
	if refTs == 0 {
		if parsed, err := time.ParseInLocation("2006-01-02", days[0].key, time.Local); err == nil {
			anchorTime = parsed
		} else {
			anchorTime = time.Now().In(time.Local)
		}
	}
	todayStr := anchorTime.Format("2006-01-02")
	cut7 := anchorTime.AddDate(0, 0, -6).Format("2006-01-02")
	cut30 := anchorTime.AddDate(0, 0, -29).Format("2006-01-02")

	pToday := newPeriodAcc()
	p7 := newPeriodAcc()
	p30 := newPeriodAcc()
	pAll := newPeriodAcc()

	dailyOut := make([]any, 0, len(days))
	for _, d := range days {
		var targets []*periodAcc
		targets = append(targets, pAll)
		if d.key >= cut30 {
			targets = append(targets, p30)
		}
		if d.key >= cut7 {
			targets = append(targets, p7)
		}
		if d.key == todayStr {
			targets = append(targets, pToday)
		}
		for _, p := range targets {
			p.days++
		}

		// Loot by category
		dayLootTotal, dayVendorTotal := int64(0), int64(0)
		dayLootByCat := map[string]int64{}
		lootTab := tab(d.t.Get("loot"))
		if !lootTab.IsList() {
			for i, k := range lootTab.Keys() {
				cat := fmt.Sprint(k)
				lb := tab(lootTab.Values()[i])
				v := round(or(lb.Get("v"), int64(0)))
				vv := round(or(lb.Get("vv"), int64(0)))
				dayLootTotal += v
				dayVendorTotal += vv
				dayLootByCat[cat] += v
				for _, p := range targets {
					p.lootTotal += v
					p.vendorTotal += vv
					p.lootByCat[cat] += v
				}
			}
		}

		// Cashflow
		cf := tab(d.t.Get("cashflow"))
		dayInc, dayExp := int64(0), int64(0)
		incTab := tab(cf.Get("income"))
		if !incTab.IsList() {
			for i, k := range incTab.Keys() {
				kind := fmt.Sprint(k)
				v := round(incTab.Values()[i])
				dayInc += v
				for _, p := range targets {
					p.income += v
					p.incomeByKind[kind] += v
				}
			}
		}
		expTab := tab(cf.Get("expense"))
		if !expTab.IsList() {
			for i, k := range expTab.Keys() {
				kind := fmt.Sprint(k)
				v := round(expTab.Values()[i])
				dayExp += v
				for _, p := range targets {
					p.expense += v
					p.expenseByKind[kind] += v
				}
			}
		}

		// AH daily totals
		ahTab := tab(d.t.Get("ah"))
		ahSales := round(or(ahTab.Get("sales"), int64(0)))
		ahGross := round(or(ahTab.Get("gross"), int64(0)))
		ahCut := round(or(ahTab.Get("cut"), int64(0)))
		ahDep := round(or(ahTab.Get("deposit"), int64(0)))
		ahNet := round(or(ahTab.Get("net"), int64(0)))
		ahBuys := round(or(ahTab.Get("buys"), int64(0)))
		ahBuyTotal := round(or(ahTab.Get("buyTotal"), int64(0)))
		for _, p := range targets {
			p.ahSales += ahSales
			p.ahGross += ahGross
			p.ahCut += ahCut
			p.ahDeposit += ahDep
			p.ahNet += ahNet
			p.ahBuys += ahBuys
			p.ahBuyTotal += ahBuyTotal
		}

		// Items
		itemsTab := tab(d.t.Get("items"))
		for _, v := range values(itemsTab) {
			it := tab(v)
			id := it.Get("id")
			name := str(it.Get("name"))
			if name == "" {
				name = "?"
			}
			key := fmt.Sprintf("%v|%s", id, name)
			cnt := round(or(it.Get("n"), int64(0)))
			val := round(or(it.Get("v"), int64(0)))
			vv := round(or(it.Get("vv"), int64(0)))
			cat := str(it.Get("cat"))
			q := it.Get("q")
			for _, p := range targets {
				agg := p.items[key]
				if agg == nil {
					agg = &itemAgg{id: id, name: name, q: q, cat: cat}
					p.items[key] = agg
				}
				if agg.q == nil && q != nil {
					agg.q = q
				}
				agg.count += cnt
				agg.value += val
				agg.vendor += vv
			}
		}

		// Zones
		zonesTab := tab(d.t.Get("zones"))
		if !zonesTab.IsList() {
			for i, k := range zonesTab.Keys() {
				zname := fmt.Sprint(k)
				zt := tab(zonesTab.Values()[i])
				zv := round(or(zt.Get("v"), int64(0)))
				zc := round(or(zt.Get("c"), int64(0)))
				ztime := round(or(zt.Get("t"), int64(0)))
				for _, p := range targets {
					agg := p.zones[zname]
					if agg == nil {
						agg = &zoneAgg{zone: zname}
						p.zones[zname] = agg
					}
					agg.value += zv
					agg.coin += zc
					agg.time += ztime
				}
			}
		}

		// Mobs (RuneLite-style per-mob loot tracker history)
		mobsTab := tab(d.t.Get("mobs"))
		if !mobsTab.IsList() {
			for i, k := range mobsTab.Keys() {
				mKey := fmt.Sprint(k)
				mt := tab(mobsTab.Values()[i])
				if rawKey := str(mt.Get("key")); rawKey != "" {
					mKey = rawKey
				}
				kind := str(mt.Get("kind"))
				if kind == "" {
					kind = "mob"
				}
				name := str(mt.Get("name"))
				if name == "" {
					name = "?"
				}
				npcID := mt.Get("npcID")
				kills := round(or(mt.Get("kills"), int64(0)))
				coin := round(or(mt.Get("coin"), int64(0)))
				val := round(or(mt.Get("val"), int64(0)))
				vval := round(or(mt.Get("vval"), int64(0)))
				mZone := str(mt.Get("zone"))
				last := round(or(mt.Get("last"), int64(0)))
				mItemsTab := tab(mt.Get("items"))
				for _, p := range targets {
					agg := p.mobs[mKey]
					if agg == nil {
						agg = &mobAgg{key: mKey, kind: kind, npcID: npcID, name: name, zone: mZone, last: last, items: map[string]*itemAgg{}}
						p.mobs[mKey] = agg
					}
					if name != "?" && (agg.name == "?" || strings.HasPrefix(agg.name, "NPC #")) {
						agg.name = name
					}
					if agg.npcID == nil && npcID != nil {
						agg.npcID = npcID
					}
					if last >= agg.last {
						agg.last = last
						if mZone != "" {
							agg.zone = mZone
						}
					}
					agg.kills += kills
					agg.coin += coin
					agg.value += val
					agg.vendor += vval
					for _, iv := range values(mItemsTab) {
						it := tab(iv)
						iid := it.Get("id")
						iname := str(it.Get("name"))
						if iname == "" {
							iname = "?"
						}
						ikey := fmt.Sprintf("%v|%s", iid, iname)
						iagg := agg.items[ikey]
						if iagg == nil {
							iagg = &itemAgg{id: iid, name: iname, q: it.Get("q")}
							agg.items[ikey] = iagg
						}
						if iagg.q == nil && it.Get("q") != nil {
							iagg.q = it.Get("q")
						}
						iagg.count += round(or(it.Get("n"), int64(0)))
						iagg.value += round(or(it.Get("v"), int64(0)))
						iagg.vendor += round(or(it.Get("vv"), int64(0)))
					}
				}
			}
		}

		// Chars
		charsTab := tab(d.t.Get("chars"))
		if !charsTab.IsList() {
			for i, k := range charsTab.Keys() {
				cn := fmt.Sprint(k)
				cv := round(charsTab.Values()[i])
				for _, p := range targets {
					p.chars[cn] += cv
				}
			}
		}

		// XP, Honor, Reputation & activeTime
		dayActive := round(or(d.t.Get("activeTime"), int64(0)))
		dayXP := round(or(d.t.Get("xp"), int64(0)))
		dayHonor := round(or(d.t.Get("honor"), int64(0)))
		dayHK := round(or(d.t.Get("hk"), int64(0)))
		dayRep := round(or(d.t.Get("rep"), int64(0)))
		for _, p := range targets {
			p.activeTime += dayActive
			p.xp += dayXP
			p.honor += dayHonor
			p.hk += dayHK
			p.rep += dayRep
		}
		xpSrcTab := tab(d.t.Get("xpSources"))
		if !xpSrcTab.IsList() {
			for i, k := range xpSrcTab.Keys() {
				sk, svVal := fmt.Sprint(k), round(xpSrcTab.Values()[i])
				if svVal > 0 {
					for _, p := range targets {
						p.xpSources[sk] += svVal
					}
				}
			}
		}
		honorSrcTab := tab(d.t.Get("honorSources"))
		if !honorSrcTab.IsList() {
			for i, k := range honorSrcTab.Keys() {
				sk, svVal := fmt.Sprint(k), round(honorSrcTab.Values()[i])
				if svVal > 0 {
					for _, p := range targets {
						p.honorSources[sk] += svVal
					}
				}
			}
		}
		repFacTab := tab(d.t.Get("repFactions"))
		rfVals := repFacTab.Values()
		if repFacTab.IsList() {
			rfVals = repFacTab.List()
		}
		for _, v := range rfVals {
			ft, ok := v.(*sv.Table)
			if !ok || ft.IsList() {
				continue
			}
			gained := round(or(ft.Get("gained"), int64(0)))
			net := round(or(ft.Get("net"), gained))
			if gained == 0 && net == 0 {
				continue
			}
			fid := ft.Get("id")
			fname := str(ft.Get("name"))
			if fname == "" {
				fname = fmt.Sprint(or(fid, "?"))
			}
			fkey := fmt.Sprintf("%v|%s", fid, fname)
			for _, p := range targets {
				agg := p.repFactions[fkey]
				if agg == nil {
					agg = &repFactionRec{id: fid, name: fname, reaction: ft.Get("reaction"), standing: str(ft.Get("standing"))}
					p.repFactions[fkey] = agg
				}
				if agg.standing == "" {
					agg.standing = str(ft.Get("standing"))
				}
				agg.gained += gained
				agg.net += net
			}
		}

		dailyOut = append(dailyOut, pyjson.New(
			"day", d.key,
			"activeTime", dayActive,
			"lootTotal", dayLootTotal,
			"lootPerHour", PerHour(float64(dayLootTotal), float64(dayActive)),
			"vendorTotal", dayVendorTotal,
			"lootByCat", mapToObj(dayLootByCat),
			"income", dayInc,
			"expense", dayExp,
			"net", dayInc-dayExp,
			"ahNet", ahNet,
			"ahSales", ahSales,
			"xp", dayXP,
			"xpPerHour", PerHour(float64(dayXP), float64(dayActive)),
			"honor", dayHonor,
			"honorPerHour", PerHour(float64(dayHonor), float64(dayActive)),
			"hk", dayHK,
			"rep", dayRep,
			"repPerHour", PerHour(float64(dayRep), float64(dayActive)),
		))
	}

	periods := pyjson.New(
		"today", pToday.toJSON(),
		"days7", p7.toJSON(),
		"days30", p30.toJSON(),
		"allTime", pAll.toJSON(),
	)
	return dailyOut, periods
}

// ---------- Ledger, Auction House, Runs & Drops ----------

