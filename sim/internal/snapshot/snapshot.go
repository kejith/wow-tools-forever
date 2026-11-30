// Package snapshot holds shared character-snapshot, vendor, class-bitmask, and
// client build/locale helpers reused across sim/tools/* packages.
package snapshot

import (
	"strconv"

	"github.com/kejith/wow-tools-forever/sim/internal/game"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyfmt"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
	"github.com/kejith/wow-tools-forever/sim/internal/tables"
)

// ClassBit maps WoW classFile names to the AllowableClass bitmask in ItemSparse.
var ClassBit = map[string]int64{
	"WARRIOR": 1 << 0,
	"PALADIN": 1 << 1,
	"HUNTER":  1 << 2,
	"ROGUE":   1 << 3,
	"PRIEST":  1 << 4,
	"SHAMAN":  1 << 6,
	"MAGE":    1 << 7,
	"WARLOCK": 1 << 8,
	"DRUID":   1 << 10,
}

// ClassAllowed reports whether an ItemSparse AllowableClass bitmask allows classFile.
// Zero or negative masks mean unrestricted.
func ClassAllowed(mask int64, classFile string) bool {
	if mask <= 0 {
		return true
	}
	bit := ClassBit[classFile]
	if bit == 0 {
		return true
	}
	return mask&bit != 0
}

// LoadVendor merges WoWToolsForever_Account.vendor tables across all accounts in wow.
// If strict is true, a Lua parse error is returned; otherwise unreadable files are skipped.
func LoadVendor(wow string, strict bool) (*sv.Table, error) {
	vendor := sv.NewTable()
	for _, path := range game.AccountFiles(wow, "WoWToolsForever.lua") {
		acct, err := sv.LoadTable(path, "WoWToolsForever_Account")
		if err != nil {
			if strict {
				return nil, err
			}
			continue
		}
		if acct == nil {
			continue
		}
		if v, ok := acct.Get("vendor").(*sv.Table); ok {
			for i, k := range v.Keys() {
				vendor.Set(k, v.Values()[i])
			}
		}
	}
	return vendor, nil
}

// ClientBuildLocale extracts the full WoW client build ("version.build", e.g. "1.60.1.70938")
// and client locale from a character snapshot, falling back to tables.ClientBuild(wow) and
// i18n.ClientLocale(wow) / fallbackLocale / tables.DefaultLocale.
func ClientBuildLocale(c *sv.Table, wow, fallbackLocale string) (build, locale string) {
	if c != nil {
		cl := c.Tab("client")
		ver, bld := cl.Get("version"), cl.Get("build")
		if sv.Truthy(ver) && sv.Truthy(bld) {
			if n, ok := sv.Num(bld); ok {
				build = pyfmt.Str(ver) + "." + strconv.FormatInt(int64(n), 10)
			} else if n, err := strconv.ParseInt(pyfmt.Str(bld), 10, 64); err == nil {
				build = pyfmt.Str(ver) + "." + strconv.FormatInt(n, 10)
			} else {
				build = pyfmt.Str(ver) + "." + pyfmt.Str(bld)
			}
		}
		if v := cl.Get("locale"); sv.Truthy(v) {
			locale = pyfmt.Str(v)
		}
	}
	if build == "" && wow != "" {
		build = tables.ClientBuild(wow)
	}
	if locale == "" && wow != "" {
		locale = i18n.ClientLocale(wow)
	}
	if locale == "" {
		if fallbackLocale != "" {
			locale = fallbackLocale
		} else {
			locale = tables.DefaultLocale
		}
	}
	return build, locale
}
