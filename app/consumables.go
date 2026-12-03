package main

// Consumable preferences: excluded consumables for the optimal setup, and per-character/per-metric
// custom active consumable selections (toggling individual consumables on and off).
// Stored in settings.json as:
//   - excludedConsumableIds: []int (item IDs only, consistent across EN/DE clients)
//   - consumableSelections: map[charKey]map[metric][]int (metric present = custom selection; absent = optimal)

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/tools/consumables"
)

// ConsumablePrefs is what GetConsumablePrefs and its mutation methods return to the UI.
type ConsumablePrefs struct {
	ExcludedIDs   []int                       `json:"excludedIds"`
	ExcludedItems []ExcludedItemInfo          `json:"excludedItems"`
	Selections    map[string]map[string][]int `json:"selections"`
}

func isKnownConsumableMetric(m string) bool {
	switch m {
	case "dps", "hps", "ttoom", "ehp", "tps":
		return true
	}
	return false
}

func parseMetricSelections(v any) map[string][]int {
	out := map[string][]int{}
	switch raw := v.(type) {
	case map[string][]int:
		for m, ids := range raw {
			k := strings.ToLower(strings.TrimSpace(m))
			if isKnownConsumableMetric(k) {
				out[k] = parseIntList(ids)
			}
		}
	case map[string]any:
		for m, ids := range raw {
			k := strings.ToLower(strings.TrimSpace(m))
			if isKnownConsumableMetric(k) {
				out[k] = parseIntList(ids)
			}
		}
	}
	return out
}

func parseConsumableSelections(v any) map[string]map[string][]int {
	out := map[string]map[string][]int{}
	switch raw := v.(type) {
	case map[string]map[string][]int:
		for ch, perMetric := range raw {
			ch = strings.TrimSpace(ch)
			if ch == "" {
				continue
			}
			parsed := parseMetricSelections(perMetric)
			if len(parsed) > 0 {
				out[ch] = parsed
			}
		}
	case map[string]any:
		for ch, perMetric := range raw {
			ch = strings.TrimSpace(ch)
			if ch == "" {
				continue
			}
			parsed := parseMetricSelections(perMetric)
			if len(parsed) > 0 {
				out[ch] = parsed
			}
		}
	}
	return out
}

func (a *App) excludedConsumableIDsLocked() []int {
	return parseIntList(a.settings["excludedConsumableIds"])
}

func (a *App) excludedConsumableIDs() []int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.excludedConsumableIDsLocked()
}

func (a *App) consumableSelectionsLocked() map[string]map[string][]int {
	return parseConsumableSelections(a.settings["consumableSelections"])
}

func (a *App) consumableSelections() map[string]map[string][]int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.consumableSelectionsLocked()
}

func (a *App) consumableSelectionFor(charKey string) map[string][]int {
	charKey = strings.TrimSpace(charKey)
	if charKey == "" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	all := a.consumableSelectionsLocked()
	sel, ok := all[charKey]
	if !ok || len(sel) == 0 {
		return nil
	}
	cp := make(map[string][]int, len(sel))
	for m, ids := range sel {
		cp[m] = append([]int{}, ids...)
	}
	return cp
}

func (a *App) resolveExcludedConsumableDetails(ids []int) []ExcludedItemInfo {
	out := a.resolveExcludedItemDetails(ids)
	if len(out) == 0 {
		return out
	}
	var cat *consumables.Catalog
	catLoaded := false
	for i, info := range out {
		if info.Name != fmt.Sprintf("Item #%d", info.ID) {
			continue
		}
		if !catLoaded {
			catLoaded = true
			cat = consumables.LoadCachedCatalog(a.cacheDir(), activeItemLocale(a.wowDir()))
		}
		if cat != nil {
			if it, ok := cat.Items.Get(strconv.Itoa(info.ID)); ok && it != nil {
				if it.Name != "" {
					out[i].Name = it.Name
				}
				if it.Quality >= 0 {
					out[i].Quality = int(it.Quality)
				}
			}
		}
	}
	return out
}

// GetConsumablePrefs returns the excluded consumables (with localized names and icons) and per-character
// custom active consumable selections.
func (a *App) GetConsumablePrefs() ConsumablePrefs {
	ids := a.excludedConsumableIDs()
	sels := a.consumableSelections()
	return ConsumablePrefs{
		ExcludedIDs:   ids,
		ExcludedItems: a.resolveExcludedConsumableDetails(ids),
		Selections:    sels,
	}
}

// ExcludeConsumable adds itemID to the optimal-setup exclusion list and removes it from active custom selections.
func (a *App) ExcludeConsumable(itemID int) ConsumablePrefs {
	if itemID <= 0 {
		return a.GetConsumablePrefs()
	}
	a.mu.Lock()
	ids := a.excludedConsumableIDsLocked()
	changed := true
	for _, id := range ids {
		if id == itemID {
			changed = false
			break
		}
	}
	if changed {
		ids = append(ids, itemID)
		sort.Ints(ids)
		a.settings["excludedConsumableIds"] = ids
	}
	// Also remove from any active custom selection so excluding an active row takes effect immediately.
	sels := a.consumableSelectionsLocked()
	selsChanged := false
	for ch, perMetric := range sels {
		for m, list := range perMetric {
			next := make([]int, 0, len(list))
			removed := false
			for _, id := range list {
				if id == itemID {
					removed = true
					continue
				}
				next = append(next, id)
			}
			if removed {
				perMetric[m] = next
				sels[ch] = perMetric
				selsChanged = true
			}
		}
	}
	if selsChanged {
		a.settings["consumableSelections"] = sels
		changed = true
	}
	if changed {
		a.saveSettingsLocked()
	}
	a.mu.Unlock()
	if changed {
		a.notifyFiltersChanged()
	}
	return a.GetConsumablePrefs()
}

// IncludeConsumable removes itemID from the optimal-setup exclusion list.
func (a *App) IncludeConsumable(itemID int) ConsumablePrefs {
	if itemID <= 0 {
		return a.GetConsumablePrefs()
	}
	a.mu.Lock()
	ids := a.excludedConsumableIDsLocked()
	next := make([]int, 0, len(ids))
	changed := false
	for _, id := range ids {
		if id == itemID {
			changed = true
			continue
		}
		next = append(next, id)
	}
	if changed {
		a.settings["excludedConsumableIds"] = next
		a.saveSettingsLocked()
	}
	a.mu.Unlock()
	if changed {
		a.notifyFiltersChanged()
	}
	return a.GetConsumablePrefs()
}

// ResetExcludedConsumables clears all excluded consumable IDs.
func (a *App) ResetExcludedConsumables() ConsumablePrefs {
	a.mu.Lock()
	ids := a.excludedConsumableIDsLocked()
	changed := len(ids) > 0
	if changed {
		a.settings["excludedConsumableIds"] = []int{}
		a.saveSettingsLocked()
	}
	a.mu.Unlock()
	if changed {
		a.notifyFiltersChanged()
	}
	return a.GetConsumablePrefs()
}

// SetConsumableSelection saves a custom active consumable selection for a character and metric.
// Passing an empty slice keeps custom mode active with zero consumables enabled.
func (a *App) SetConsumableSelection(charKey, metric string, itemIDs []int) ConsumablePrefs {
	charKey = strings.TrimSpace(charKey)
	metric = strings.ToLower(strings.TrimSpace(metric))
	if charKey == "" || !isKnownConsumableMetric(metric) {
		return a.GetConsumablePrefs()
	}
	cleaned := parseIntList(itemIDs)
	a.mu.Lock()
	sels := a.consumableSelectionsLocked()
	if sels[charKey] == nil {
		sels[charKey] = map[string][]int{}
	}
	sels[charKey][metric] = cleaned
	a.settings["consumableSelections"] = sels
	a.saveSettingsLocked()
	a.mu.Unlock()
	a.notifyFiltersChanged()
	return a.GetConsumablePrefs()
}

// ClearConsumableSelection removes the custom selection for a character and metric (or all metrics when metric
// is empty), returning to the optimal setup.
func (a *App) ClearConsumableSelection(charKey, metric string) ConsumablePrefs {
	charKey = strings.TrimSpace(charKey)
	metric = strings.ToLower(strings.TrimSpace(metric))
	if charKey == "" {
		return a.GetConsumablePrefs()
	}
	a.mu.Lock()
	sels := a.consumableSelectionsLocked()
	changed := false
	if perMetric, ok := sels[charKey]; ok {
		if metric == "" {
			delete(sels, charKey)
			changed = true
		} else if _, exists := perMetric[metric]; exists {
			delete(perMetric, metric)
			if len(perMetric) == 0 {
				delete(sels, charKey)
			}
			changed = true
		}
	}
	if changed {
		a.settings["consumableSelections"] = sels
		a.saveSettingsLocked()
	}
	a.mu.Unlock()
	if changed {
		a.notifyFiltersChanged()
	}
	return a.GetConsumablePrefs()
}
