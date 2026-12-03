package bridge

import (
	"encoding/json"
	"fmt"

	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/tools/ingame"
)

// ingame is app_bridge's ingame: what the addon shows in the game, and with --write the file it loads.
func init() {
	register("ingame", func(a *Args) (*pyjson.Obj, error) {
		opts := ingame.Options{
			Filter:             a.ItemFilter(),
			ExcludeConsumables: a.ExcludeConsumables,
		}
		if a.ConsumableSelections != "" {
			if err := json.Unmarshal([]byte(a.ConsumableSelections), &opts.ConsumableSelections); err != nil {
				return nil, fmt.Errorf("invalid --consumable-selections: %w", err)
			}
		}
		if a.ShoppingLists != "" {
			if err := json.Unmarshal([]byte(a.ShoppingLists), &opts.ShoppingLists); err != nil {
				return nil, fmt.Errorf("invalid --shopping-lists: %w", err)
			}
		}
		return ingame.SyncWithOptions(a.Wow, a.Char, a.Write, opts)
	})
}
