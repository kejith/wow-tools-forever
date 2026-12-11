package goldperhour

import (
	"fmt"
	"math"
	"sort"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func intMapFromTable(raw any) *pyjson.Obj {
	t := tab(raw)
	m := map[string]int64{}
	if !t.IsList() {
		for i, k := range t.Keys() {
			v := round(t.Values()[i])
			if v != 0 {
				m[fmt.Sprint(k)] = v
			}
		}
	}
	return mapToObj(m)
}

type repFactionRec struct {
	id            any
	name          string
	gained        int64
	net           int64
	reaction      any
	standing      string
	current       int64
	threshold     int64
	nextThreshold int64
}

func parseRepFactions(raw any, elapsed float64) []any {
	t := tab(raw)
	var list []repFactionRec
	vals := t.Values()
	if t.IsList() {
		vals = t.List()
	}
	for _, v := range vals {
		ft, ok := v.(*sv.Table)
		if !ok || ft.IsList() {
			continue
		}
		gained := round(or(ft.Get("gained"), int64(0)))
		net := round(or(ft.Get("net"), gained))
		if gained == 0 && net == 0 {
			continue
		}
		name := str(ft.Get("name"))
		if name == "" {
			name = fmt.Sprint(or(ft.Get("id"), "?"))
		}
		list = append(list, repFactionRec{
			id:            ft.Get("id"),
			name:          name,
			gained:        gained,
			net:           net,
			reaction:      ft.Get("reaction"),
			standing:      str(ft.Get("standing")),
			current:       round(or(ft.Get("current"), int64(0))),
			threshold:     round(or(ft.Get("threshold"), int64(0))),
			nextThreshold: round(or(ft.Get("nextThreshold"), int64(0))),
		})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].gained != list[j].gained {
			return list[i].gained > list[j].gained
		}
		return list[i].name < list[j].name
	})
	out := make([]any, 0, len(list))
	for _, f := range list {
		perHour := PerHour(float64(f.gained), elapsed)
		var eta any
		if rate, ok := perHour.(float64); ok && rate > 0 && f.nextThreshold > f.current {
			eta = int64(math.Round(float64(f.nextThreshold-f.current) / rate * 3600))
		}
		out = append(out, pyjson.New(
			"id", f.id,
			"name", f.name,
			"gained", f.gained,
			"net", f.net,
			"reaction", f.reaction,
			"standing", f.standing,
			"current", f.current,
			"threshold", f.threshold,
			"nextThreshold", f.nextThreshold,
			"perHour", perHour,
			"etaSeconds", eta,
		))
	}
	return out
}

func globalSummary(db *sv.Table) *pyjson.Obj {
	gtab := tab(db.Get("global"))
	activeChar := str(gtab.Get("activeChar"))
	charsTab := tab(gtab.Get("chars"))

	type charEntry struct {
		key        string
		lastActive int64
		obj        *pyjson.Obj
	}
	var entries []charEntry
	var sumElapsed, sumGold, sumXP, sumHonor, sumHK, sumRep int64

	if !charsTab.IsList() {
		for i, k := range charsTab.Keys() {
			ck := fmt.Sprint(k)
			ct := tab(charsTab.Values()[i])
			elapsed := round(or(ct.Get("elapsed"), int64(0)))
			ef := float64(elapsed)

			sess := sessionSummary(tab(ct.Get("gold")), tab(ct.Get("coin")), tab(ct.Get("items")), elapsed, ct)
			goldTotal := sess.Get("total").(int64)
			xp := round(or(ct.Get("xp"), int64(0)))
			honor := round(or(ct.Get("honor"), int64(0)))
			hk := round(or(ct.Get("hk"), int64(0)))
			rep := round(or(ct.Get("rep"), int64(0)))
			level := round(or(ct.Get("level"), int64(0)))
			xpCurrent := round(or(ct.Get("xpCurrent"), int64(0)))
			xpMax := round(or(ct.Get("xpMax"), int64(0)))
			xpRested := round(or(ct.Get("xpRested"), int64(0)))
			maxLevel := round(or(ct.Get("maxLevel"), int64(60)))

			xpRate := PerHour(float64(xp), ef)
			var ttl any
			if rate, ok := xpRate.(float64); ok && rate > 0 && xpMax > xpCurrent && level < maxLevel {
				ttl = int64(math.Round(float64(xpMax-xpCurrent) / rate * 3600))
			}

			lastActive := round(or(ct.Get("lastActive"), int64(0)))
			obj := pyjson.New(
				"key", ck,
				"started", ct.Get("started"),
				"lastActive", lastActive,
				"elapsed", elapsed,
				"total", goldTotal,
				"vendorTotal", sess.Get("vendorTotal"),
				"perHour", PerHour(float64(goldTotal), ef),
				"categories", sess.Get("categories"),
				"zones", sess.Get("zones"),
				"samples", sess.Get("samples"),
				"xp", xp,
				"xpPerHour", xpRate,
				"xpSources", intMapFromTable(ct.Get("xpSources")),
				"levels", round(or(ct.Get("levels"), int64(0))),
				"level", level,
				"xpCurrent", xpCurrent,
				"xpMax", xpMax,
				"xpRested", xpRested,
				"maxLevel", maxLevel,
				"ttlSeconds", ttl,
				"honor", honor,
				"honorPerHour", PerHour(float64(honor), ef),
				"honorSources", intMapFromTable(ct.Get("honorSources")),
				"hk", hk,
				"pvpRank", round(or(ct.Get("pvpRank"), int64(0))),
				"pvpRankPoints", round(or(ct.Get("pvpRankPoints"), int64(0))),
				"pvpRankThreshold", round(or(ct.Get("pvpRankThreshold"), int64(0))),
				"rep", rep,
				"repPerHour", PerHour(float64(rep), ef),
				"repFactions", parseRepFactions(ct.Get("repFactions"), ef),
			)
			entries = append(entries, charEntry{key: ck, lastActive: lastActive, obj: obj})

			sumElapsed += elapsed
			sumGold += goldTotal
			sumXP += xp
			sumHonor += honor
			sumHK += hk
			sumRep += rep
		}
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].key == activeChar {
			return true
		}
		if entries[j].key == activeChar {
			return false
		}
		if entries[i].lastActive != entries[j].lastActive {
			return entries[i].lastActive > entries[j].lastActive
		}
		return entries[i].key < entries[j].key
	})
	charsOut := make([]any, 0, len(entries))
	for _, e := range entries {
		charsOut = append(charsOut, e.obj)
	}
	if activeChar == "" && len(entries) > 0 {
		activeChar = entries[0].key
	}

	return pyjson.New(
		"activeChar", activeChar,
		"chars", charsOut,
		"total", pyjson.New(
			"elapsed", sumElapsed,
			"gold", sumGold,
			"goldPerHour", PerHour(float64(sumGold), float64(sumElapsed)),
			"xp", sumXP,
			"xpPerHour", PerHour(float64(sumXP), float64(sumElapsed)),
			"honor", sumHonor,
			"honorPerHour", PerHour(float64(sumHonor), float64(sumElapsed)),
			"hk", sumHK,
			"rep", sumRep,
			"repPerHour", PerHour(float64(sumRep), float64(sumElapsed)),
		),
	)
}
