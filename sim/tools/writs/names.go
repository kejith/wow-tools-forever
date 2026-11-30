package writs

import (
	"encoding/json"
	"strconv"
	"sync"

	"github.com/kejith/wow-tools-forever/sim/data"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
)

var (
	namesOnce sync.Once
	names     map[string]map[string]string
	namesErr  error
)

// loadNames decodes the embedded item_names.json once.
func loadNames() error {
	namesOnce.Do(func() {
		namesErr = json.Unmarshal(data.ItemNames, &names)
	})
	return namesErr
}

// ItemName returns the name of a writ or crate item in the selected language, falling back
// to English or "Item <id>".
func ItemName(id int64) string {
	_ = loadNames()
	key := strconv.FormatInt(id, 10)
	if n := names[i18n.Language()][key]; n != "" {
		return n
	}
	if n := names["en"][key]; n != "" {
		return n
	}
	return "Item " + key
}
