package main

// Configurable shopping lists for Consumables and AH Upgrades, synchronized bidirectionally between
// the desktop app (settings.json -> AppData.lua) and the WoWToolsForever addon (WoWToolsForever_Account.shopping).
//
// Stored in settings.json as:
//   - shoppingLists: map[charKey]map[listKey]ShoppingListConfig
//     where listKey is "consumables" or "upgrades".
//
// Conflict resolution uses monotonic unix timestamps (Updated): whichever side (App or Addon) has the
// newer Updated timestamp wins.

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kejith/wow-tools-forever/sim/tools/ingame"
)

const (
	maxShoppingQty = 999
)

// ShoppingListConfig is a single character+list shopping list configuration.
type ShoppingListConfig struct {
	Mode    string      `json:"mode"`            // "auto" or "custom"
	Items   map[int]int `json:"items,omitempty"` // itemID -> target quantity (>= 1); upgrades always use 1
	Updated int64       `json:"updated"`         // unix seconds of last explicit modification
}

// ShoppingListsState is returned to the UI by GetShoppingLists and mutation methods.
type ShoppingListsState struct {
	Lists         map[string]map[string]ShoppingListConfig `json:"lists"`
	ResolvedItems map[int]ExcludedItemInfo                 `json:"resolvedItems"`
}

func isKnownShoppingList(listKey string) bool {
	return listKey == "consumables" || listKey == "upgrades"
}

func normalizeShoppingItems(listKey string, raw any) map[int]int {
	out := map[int]int{}
	add := func(id int, qty int) {
		if id <= 0 || qty <= 0 {
			return
		}
		if listKey == "upgrades" {
			qty = 1
		} else if qty > maxShoppingQty {
			qty = maxShoppingQty
		}
		out[id] = qty
	}
	switch m := raw.(type) {
	case map[int]int:
		for id, qty := range m {
			add(id, qty)
		}
	case map[string]int:
		for k, qty := range m {
			if id, err := strconv.Atoi(strings.TrimSpace(k)); err == nil {
				add(id, qty)
			}
		}
	case map[string]any:
		for k, v := range m {
			id, err := strconv.Atoi(strings.TrimSpace(k))
			if err != nil || id <= 0 {
				continue
			}
			if n, ok := jsNumber(v); ok && !math.IsInf(n, 0) {
				add(id, int(jsRound(n)))
			}
		}
	}
	return out
}

func parseShoppingConfig(listKey string, raw any) (ShoppingListConfig, bool) {
	switch c := raw.(type) {
	case ShoppingListConfig:
		mode := c.Mode
		if mode != "custom" {
			mode = "auto"
		}
		var items map[int]int
		if mode == "custom" {
			items = normalizeShoppingItems(listKey, c.Items)
		}
		if mode == "auto" && c.Updated <= 0 {
			return ShoppingListConfig{}, false
		}
		return ShoppingListConfig{Mode: mode, Items: items, Updated: c.Updated}, true
	case map[string]any:
		mode, _ := c["mode"].(string)
		if mode != "custom" {
			mode = "auto"
		}
		var updated int64
		if n, ok := jsNumber(c["updated"]); ok && n > 0 && !math.IsInf(n, 0) {
			updated = int64(n)
		}
		var items map[int]int
		if mode == "custom" {
			items = normalizeShoppingItems(listKey, c["items"])
		}
		if mode == "auto" && updated <= 0 {
			return ShoppingListConfig{}, false
		}
		return ShoppingListConfig{Mode: mode, Items: items, Updated: updated}, true
	}
	return ShoppingListConfig{}, false
}

func parseShoppingLists(raw any) map[string]map[string]ShoppingListConfig {
	out := map[string]map[string]ShoppingListConfig{}
	addChar := func(ch string, perList any) {
		ch = strings.TrimSpace(ch)
		if ch == "" {
			return
		}
		parsed := map[string]ShoppingListConfig{}
		switch m := perList.(type) {
		case map[string]ShoppingListConfig:
			for lk, v := range m {
				lk = strings.ToLower(strings.TrimSpace(lk))
				if !isKnownShoppingList(lk) {
					continue
				}
				if cfg, ok := parseShoppingConfig(lk, v); ok {
					parsed[lk] = cfg
				}
			}
		case map[string]any:
			for lk, v := range m {
				lk = strings.ToLower(strings.TrimSpace(lk))
				if !isKnownShoppingList(lk) {
					continue
				}
				if cfg, ok := parseShoppingConfig(lk, v); ok {
					parsed[lk] = cfg
				}
			}
		}
		if len(parsed) > 0 {
			out[ch] = parsed
		}
	}
	switch m := raw.(type) {
	case map[string]map[string]ShoppingListConfig:
		for ch, perList := range m {
			addChar(ch, perList)
		}
	case map[string]any:
		for ch, perList := range m {
			addChar(ch, perList)
		}
	}
	return out
}

func (a *App) shoppingListsLocked() map[string]map[string]ShoppingListConfig {
	return parseShoppingLists(a.settings["shoppingLists"])
}

func (a *App) shoppingLists() map[string]map[string]ShoppingListConfig {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.shoppingListsLocked()
}

func nextShoppingTimestamp(prev int64) int64 {
	now := time.Now().Unix()
	if prev+1 > now {
		return prev + 1
	}
	return now
}

// importAddonShoppingLists reads WoWToolsForever_Account.shopping from SavedVariables and merges any
// per-character/per-list configuration whose Updated timestamp is newer than the app's copy.
// Returns true if the app's settings were updated.
func (a *App) importAddonShoppingLists() bool {
	wow := a.wowDir()
	if wow == "" || a.capture {
		return false
	}
	raw := ingame.ReadAddonShoppingLists(wow)
	if len(raw) == 0 {
		return false
	}

	a.mu.Lock()
	current := a.shoppingListsLocked()
	changed := false
	for ch, perList := range raw {
		for lk, inc := range perList {
			cur := current[ch][lk]
			if inc.Updated > cur.Updated {
				var items map[int]int
				if inc.Mode == "custom" {
					items = make(map[int]int, len(inc.Items))
					for id, qty := range inc.Items {
						if id > 0 && qty > 0 {
							items[int(id)] = qty
						}
					}
				}
				if current[ch] == nil {
					current[ch] = map[string]ShoppingListConfig{}
				}
				current[ch][lk] = ShoppingListConfig{
					Mode:    inc.Mode,
					Items:   items,
					Updated: inc.Updated,
				}
				changed = true
			}
		}
	}
	if changed {
		a.settings["shoppingLists"] = current
		a.saveSettingsLocked()
	}
	a.mu.Unlock()
	return changed
}

func (a *App) buildShoppingListsState(lists map[string]map[string]ShoppingListConfig) ShoppingListsState {
	idSet := map[int]bool{}
	for _, perList := range lists {
		for _, cfg := range perList {
			if cfg.Mode == "custom" {
				for id, qty := range cfg.Items {
					if id > 0 && qty > 0 {
						idSet[id] = true
					}
				}
			}
		}
	}
	ids := make([]int, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	resolved := map[int]ExcludedItemInfo{}
	for _, info := range a.resolveExcludedConsumableDetails(ids) {
		resolved[info.ID] = info
	}
	return ShoppingListsState{
		Lists:         lists,
		ResolvedItems: resolved,
	}
}

// GetShoppingLists imports any newer addon edits from SavedVariables and returns all shopping lists.
func (a *App) GetShoppingLists() ShoppingListsState {
	a.importAddonShoppingLists()
	return a.buildShoppingListsState(a.shoppingLists())
}

// SetShoppingList saves a custom shopping list for charKey and listKey ("consumables" or "upgrades").
func (a *App) SetShoppingList(charKey, listKey string, items map[string]any) ShoppingListsState {
	charKey = strings.TrimSpace(charKey)
	listKey = strings.ToLower(strings.TrimSpace(listKey))
	if charKey == "" || !isKnownShoppingList(listKey) {
		return a.GetShoppingLists()
	}
	cleaned := normalizeShoppingItems(listKey, items)
	a.mu.Lock()
	lists := a.shoppingListsLocked()
	if lists[charKey] == nil {
		lists[charKey] = map[string]ShoppingListConfig{}
	}
	prev := lists[charKey][listKey]
	lists[charKey][listKey] = ShoppingListConfig{
		Mode:    "custom",
		Items:   cleaned,
		Updated: nextShoppingTimestamp(prev.Updated),
	}
	a.settings["shoppingLists"] = lists
	a.saveSettingsLocked()
	a.mu.Unlock()
	a.notifyFiltersChanged()
	return a.buildShoppingListsState(lists)
}

// ResetShoppingList resets charKey's listKey back to automatic recommendations and propagates the reset to the addon.
func (a *App) ResetShoppingList(charKey, listKey string) ShoppingListsState {
	charKey = strings.TrimSpace(charKey)
	listKey = strings.ToLower(strings.TrimSpace(listKey))
	if charKey == "" || !isKnownShoppingList(listKey) {
		return a.GetShoppingLists()
	}
	a.mu.Lock()
	lists := a.shoppingListsLocked()
	if lists[charKey] == nil {
		lists[charKey] = map[string]ShoppingListConfig{}
	}
	prev := lists[charKey][listKey]
	lists[charKey][listKey] = ShoppingListConfig{
		Mode:    "auto",
		Updated: nextShoppingTimestamp(prev.Updated),
	}
	a.settings["shoppingLists"] = lists
	a.saveSettingsLocked()
	a.mu.Unlock()
	a.notifyFiltersChanged()
	return a.buildShoppingListsState(lists)
}

// setShoppingListsToSend stores what the page shows as the lists of charKey ({upgrades: {mode, items},
// consumables: {mode, items}}) and bumps Updated, so the addon adopts them. Unknown lists are left out.
func (a *App) setShoppingListsToSend(charKey string, sent map[string]any) {
	charKey = strings.TrimSpace(charKey)
	if charKey == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	lists := a.shoppingListsLocked()
	if lists[charKey] == nil {
		lists[charKey] = map[string]ShoppingListConfig{}
	}
	for listKey, raw := range sent {
		list, ok := raw.(map[string]any)
		if !isKnownShoppingList(listKey) || !ok {
			continue
		}
		cfg := ShoppingListConfig{Mode: "auto", Updated: nextShoppingTimestamp(lists[charKey][listKey].Updated)}
		if list["mode"] == "custom" {
			cfg.Mode = "custom"
			cfg.Items = normalizeShoppingItems(listKey, list["items"])
		}
		lists[charKey][listKey] = cfg
	}
	a.settings["shoppingLists"] = lists
	a.saveSettingsLocked()
}

// SendShoppingLists saves both shopping lists of charKey and writes AppData.lua once, immediately.
func (a *App) SendShoppingLists(charKey string, lists map[string]any) map[string]any {
	a.setShoppingListsToSend(charKey, lists)
	gameData := a.SendGameData()
	return map[string]any{
		"gameData":      gameData,
		"shoppingLists": a.buildShoppingListsState(a.shoppingLists()),
	}
}
