package enginebundle

import (
	"encoding/json"
	"sort"
	"sync"

	"github.com/kejith/wow-tools-forever/sim/data"
	"github.com/kejith/wow-tools-forever/sim/db2"
	"github.com/kejith/wow-tools-forever/sim/engine"
)

// TrinketCatalog decodes On-Use trinket stat buffs and Equip proc effects from
// Forever DB2 tables (ItemXItemEffect, ItemEffect, SpellEffect, SpellDuration,
// SpellCooldowns, SpellName) and overlays curated Classic/Forever entries from
// sim/data/procs.json.
type TrinketCatalog struct {
	OnUse        map[int][]engine.OnUseEffect // itemID -> on-use effects
	Procs        map[int][]engine.ProcEffect  // itemID -> equip proc effects
	EnchantProcs map[int][]engine.ProcEffect  // enchant spellID -> proc effects
}

type curatedProcsFile struct {
	Items []struct {
		ItemID int                  `json:"itemId"`
		OnUse  []engine.OnUseEffect `json:"onUse"`
		Procs  []engine.ProcEffect  `json:"procs"`
	} `json:"items"`
	Enchants []struct {
		SpellID int                 `json:"spellId"`
		Procs   []engine.ProcEffect `json:"procs"`
	} `json:"enchants"`
}

var (
	trinketMu   sync.Mutex
	trinketMemo = map[string]*TrinketCatalog{}
)

// sitDown are the cooldown categories of eating (11) and drinking (59), as tools/consumables knows them.
// Their regeneration ends when the character stands up, so it is nothing a fight has, also when an
// equippable item carries the spell with a cooldown of its own (a tankard that never runs empty: the
// spell is the drink of its level, the category is on the spell and not on the item).
var sitDown = map[int]bool{11: true, 59: true}

// TrinketTables are the tables LoadTrinkets reads that no other part of the engine asks for.
var TrinketTables = []string{"SpellCategories"}

// applyCurated overlays sim/data/procs.json entries onto cat, replacing any
// conservative DB2 fallback heuristics for curated items and populating EnchantProcs.
func (c *TrinketCatalog) applyCurated() {
	var cf curatedProcsFile
	if err := json.Unmarshal(data.Procs, &cf); err != nil {
		return
	}
	for _, it := range cf.Items {
		if len(it.OnUse) > 0 {
			c.OnUse[it.ItemID] = append([]engine.OnUseEffect(nil), it.OnUse...)
		}
		if len(it.Procs) > 0 {
			c.Procs[it.ItemID] = append([]engine.ProcEffect(nil), it.Procs...)
		}
	}
	for _, en := range cf.Enchants {
		if len(en.Procs) > 0 {
			c.EnchantProcs[en.SpellID] = append([]engine.ProcEffect(nil), en.Procs...)
		}
	}
}

// HasEffects reports whether itemID has any modeled On-Use or Proc effects.
func (c *TrinketCatalog) HasEffects(itemID int) bool {
	if c == nil || itemID <= 0 {
		return false
	}
	return len(c.OnUse[itemID]) > 0 || len(c.Procs[itemID]) > 0
}

// SwapEffects computes the complete item-sourced Procs and OnUse slices after
// replacing removeSlots with addIDs against equippedBySlot. Returns changed=false
// when neither removed nor added items carry modeled proc/on-use effects.
func (c *TrinketCatalog) SwapEffects(equippedBySlot map[int64]int64, removeSlots []int64, addIDs []int64) ([]engine.ProcEffect, []engine.OnUseEffect, bool) {
	if c == nil {
		return nil, nil, false
	}
	rmSet := make(map[int64]bool, len(removeSlots))
	changed := false
	for _, s := range removeSlots {
		rmSet[s] = true
		if c.HasEffects(int(equippedBySlot[s])) {
			changed = true
		}
	}
	for _, id := range addIDs {
		if c.HasEffects(int(id)) {
			changed = true
		}
	}
	if !changed {
		return nil, nil, false
	}
	// Deterministic slot order so deduplication signatures match.
	slots := make([]int64, 0, len(equippedBySlot))
	for s := range equippedBySlot {
		if !rmSet[s] {
			slots = append(slots, s)
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
	var procs []engine.ProcEffect
	var onUse []engine.OnUseEffect
	for _, s := range slots {
		id := int(equippedBySlot[s])
		procs = append(procs, c.Procs[id]...)
		onUse = append(onUse, c.OnUse[id]...)
	}
	sortedAdds := append([]int64(nil), addIDs...)
	sort.Slice(sortedAdds, func(i, j int) bool { return sortedAdds[i] < sortedAdds[j] })
	for _, id := range sortedAdds {
		procs = append(procs, c.Procs[int(id)]...)
		onUse = append(onUse, c.OnUse[int(id)]...)
	}
	return procs, onUse, true
}

// LoadTrinkets loads and caches decoded On-Use and Proc effects for items.
func LoadTrinkets(cacheDir, build, locale string) *TrinketCatalog {
	key := cacheDir + "|" + build + "|" + locale
	trinketMu.Lock()
	if c, ok := trinketMemo[key]; ok {
		trinketMu.Unlock()
		return c
	}
	trinketMu.Unlock()

	cat := &TrinketCatalog{
		OnUse:        map[int][]engine.OnUseEffect{},
		Procs:        map[int][]engine.ProcEffect{},
		EnchantProcs: map[int][]engine.ProcEffect{},
	}
	ix, err1 := db2.Load(cacheDir, "ItemXItemEffect", build, locale)
	ie, err2 := db2.Load(cacheDir, "ItemEffect", build, locale)
	se, err3 := db2.Load(cacheDir, "SpellEffect", build, locale)
	sm, err4 := db2.Load(cacheDir, "SpellMisc", build, locale)
	sd, err5 := db2.Load(cacheDir, "SpellDuration", build, locale)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
		cat.applyCurated()
		return cat
	}
	sc, _ := db2.Load(cacheDir, "SpellCooldowns", build, locale)
	sn, _ := db2.Load(cacheDir, "SpellName", build, locale)
	// The cooldown category of a spell tells a meal or a drink from a buff (sitDown).
	cats, _ := db2.Load(cacheDir, "SpellCategories", build, locale)
	spellCat := map[int]int{}
	if cats != nil {
		for i := 0; i < cats.Len(); i++ {
			r := cats.Row(i)
			if c := r.Int("Category"); c > 0 {
				spellCat[r.Int("SpellID")] = c
			}
		}
	}

	durMs := map[int]int{}
	for i := 0; i < sd.Len(); i++ {
		r := sd.Row(i)
		durMs[r.Int("ID")] = r.Int("Duration")
	}
	spellDur := map[int]float64{}
	for i := 0; i < sm.Len(); i++ {
		r := sm.Row(i)
		if d := durMs[r.Int("DurationIndex")]; d > 0 {
			spellDur[r.Int("SpellID")] = float64(d) / 1000.0
		}
	}
	spellCD := map[int]float64{}
	if sc != nil {
		for i := 0; i < sc.Len(); i++ {
			r := sc.Row(i)
			cd := r.Int("RecoveryTime")
			if catCD := r.Int("CategoryRecoveryTime"); catCD > cd {
				cd = catCD
			}
			if cd > 0 {
				spellCD[r.Int("SpellID")] = float64(cd) / 1000.0
			}
		}
	}
	spellName := map[int]string{}
	if sn != nil {
		for i := 0; i < sn.Len(); i++ {
			r := sn.Row(i)
			spellName[r.Int("ID")] = r.Str("Name_lang")
		}
	}

	type rawEff struct {
		effect  int
		aura    int
		bp      float64
		misc0   int
		trigger int
	}
	effectsBySpell := map[int][]rawEff{}
	for i := 0; i < se.Len(); i++ {
		r := se.Row(i)
		sid := r.Int("SpellID")
		effectsBySpell[sid] = append(effectsBySpell[sid], rawEff{
			effect:  r.Int("Effect"),
			aura:    r.Int("EffectAura"),
			bp:      r.Float("EffectBasePointsF"),
			misc0:   r.Int("EffectMiscValue_0"),
			trigger: r.Int("EffectTriggerSpell"),
		})
	}

	decodeBuffStats := func(spellID int) (map[string]float64, float64) {
		delta := map[string]float64{}
		dmgPct := 0.0
		for _, e := range effectsBySpell[spellID] {
			if e.effect != 6 || e.bp == 0 {
				continue
			}
			switch e.aura {
			case 13: // MOD_DAMAGE_DONE (spell damage)
				if e.misc0&0x7E == 0x7E {
					delta["spDamage"] += e.bp
				} else if e.misc0&(1<<5) != 0 {
					delta["spShadow"] += e.bp
				} else if e.misc0&(1<<2) != 0 {
					delta["spFire"] += e.bp
				} else if e.misc0&(1<<4) != 0 {
					delta["spFrost"] += e.bp
				} else if e.misc0&(1<<3) != 0 {
					delta["spNature"] += e.bp
				} else if e.misc0&(1<<1) != 0 {
					delta["spHoly"] += e.bp
				} else if e.misc0&(1<<6) != 0 {
					delta["spArcane"] += e.bp
				}
			case 135: // MOD_HEALING_DONE
				delta["healing"] += e.bp
			case 99: // MOD_ATTACK_POWER
				delta["meleeAp"] += e.bp
			case 124: // MOD_RANGED_ATTACK_POWER
				delta["rap"] += e.bp
			case 29: // MOD_STAT
				switch e.misc0 {
				case 0:
					delta["str"] += e.bp
				case 1:
					delta["agi"] += e.bp
				case 2:
					delta["sta"] += e.bp
				case 3:
					delta["int"] += e.bp
				case 4:
					delta["spi"] += e.bp
				}
			case 52: // MOD_CRIT
				delta["meleeCrit"] += e.bp
			case 57, 71: // MOD_SPELL_CRIT
				delta["spellCrit"] += e.bp
			case 290: // MOD_CRIT_ALL
				delta["crit"] += e.bp
			case 65: // MOD_CASTING_SPEED_NOT_STACK (negative = faster)
				if e.bp < 0 {
					delta["haste"] += -e.bp
				} else {
					delta["haste"] += e.bp
				}
			case 342: // MOD_MELEE_RANGED_HASTE
				delta["meleeHaste"] += e.bp
			case 79: // MOD_DAMAGE_PERCENT_DONE
				dmgPct += e.bp
			case 85: // MOD_POWER_REGEN (mp5)
				delta["mp5"] += e.bp
			}
		}
		return delta, dmgPct
	}

	type effectRec struct {
		spellID     int
		triggerType int
		cdMs        int
		category    int
	}
	ieByID := map[int]effectRec{}
	for i := 0; i < ie.Len(); i++ {
		r := ie.Row(i)
		cd := r.Int("CoolDownMSec")
		if catCD := r.Int("CategoryCoolDownMSec"); catCD > cd {
			cd = catCD
		}
		ieByID[r.Int("ID")] = effectRec{
			spellID:     r.Int("SpellID"),
			triggerType: r.Int("TriggerType"),
			cdMs:        cd,
			category:    r.Int("SpellCategoryID"),
		}
	}

	for i := 0; i < ix.Len(); i++ {
		r := ix.Row(i)
		itemID := r.Int("ItemID")
		eff, ok := ieByID[r.Int("ItemEffectID")]
		if !ok || eff.spellID <= 0 {
			continue
		}
		switch eff.triggerType {
		case 0: // On Use
			dur := spellDur[eff.spellID]
			cd := float64(eff.cdMs) / 1000.0
			if cd <= 0 {
				cd = spellCD[eff.spellID]
			}
			if dur <= 0 || cd <= 0 {
				continue
			}
			if sitDown[eff.category] || sitDown[spellCat[eff.spellID]] {
				continue
			}
			delta, dmgPct := decodeBuffStats(eff.spellID)
			if cats == nil {
				// Without the categories a drink cannot be told from a buff, and a drink's regeneration
				// is ten times a trinket's: leave the regeneration out.
				delete(delta, "mp5")
			}
			if len(delta) == 0 && dmgPct == 0 {
				continue
			}
			cat.OnUse[itemID] = append(cat.OnUse[itemID], engine.OnUseEffect{
				Name:          spellName[eff.spellID],
				SpellID:       eff.spellID,
				CooldownSec:   cd,
				DurationSec:   dur,
				StatDelta:     delta,
				DamagePct:     dmgPct,
				SharedLockout: true,
			})
		case 1: // On Equip (check for Aura 42 proc trigger spell)
			for _, e := range effectsBySpell[eff.spellID] {
				if e.effect != 6 || e.aura != 42 || e.trigger <= 0 {
					continue
				}
				dur := spellDur[e.trigger]
				if dur > 0 {
					delta, dmgPct := decodeBuffStats(e.trigger)
					if len(delta) == 0 && dmgPct == 0 {
						continue
					}
					trig := engine.TriggerSpellHit
					if delta["meleeAp"] > 0 || delta["str"] > 0 || delta["meleeHaste"] > 0 {
						trig = engine.TriggerMeleeHit
					}
					cat.Procs[itemID] = append(cat.Procs[itemID], engine.ProcEffect{
						Name:        spellName[e.trigger],
						SpellID:     e.trigger,
						Trigger:     trig,
						ChancePct:   10,
						ICDSec:      45,
						DurationSec: dur,
						StatDelta:   delta,
						DamagePct:   dmgPct,
					})
				}
			}
		}
	}

	cat.applyCurated()

	trinketMu.Lock()
	trinketMemo[key] = cat
	trinketMu.Unlock()
	return cat
}
