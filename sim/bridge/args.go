package bridge

import (
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/internal/game"
	"github.com/kejith/wow-tools-forever/sim/tools/enginebundle"
	"github.com/kejith/wow-tools-forever/sim/tools/upgrades"
)

type int64ListFlag []int64

func (f *int64ListFlag) String() string {
	parts := make([]string, len(*f))
	for i, v := range *f {
		parts[i] = strconv.FormatInt(v, 10)
	}
	return strings.Join(parts, ",")
}

func (f *int64ListFlag) Set(s string) error {
	for _, part := range strings.Split(s, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		v, err := strconv.ParseInt(p, 10, 64)
		if err != nil || v <= 0 {
			return fmt.Errorf("invalid item ID %q", p)
		}
		*f = append(*f, v)
	}
	return nil
}

type stringListFlag []string

func (f *stringListFlag) String() string { return strings.Join(*f, ",") }

func (f *stringListFlag) Set(s string) error {
	for _, part := range strings.Split(s, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p != "" {
			*f = append(*f, p)
		}
	}
	return nil
}

// customConsumablesFlag parses repeatable "--custom-consumables metric:id1,id2" entries (empty ID list
// after ":" means custom mode with zero consumables active for that metric).
type customConsumablesFlag map[string][]int64

func (f *customConsumablesFlag) String() string { return "" }

func (f *customConsumablesFlag) Set(s string) error {
	metric, rest, ok := strings.Cut(s, ":")
	metric = strings.ToLower(strings.TrimSpace(metric))
	if !ok || metric == "" {
		return fmt.Errorf("invalid custom consumables spec %q (want metric:id1,id2)", s)
	}
	if *f == nil {
		*f = map[string][]int64{}
	}
	ids := []int64{}
	for _, part := range strings.Split(rest, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		v, err := strconv.ParseInt(p, 10, 64)
		if err != nil || v <= 0 {
			return fmt.Errorf("invalid consumable ID %q", p)
		}
		ids = append(ids, v)
	}
	(*f)[metric] = ids
	return nil
}

// Args are the options of app_bridge.py, with its defaults.
type Args struct {
	Wow               string
	Char              string
	Top               int
	TopSet            bool
	OwnedAtAHPrice    bool
	MaxPrice          float64
	Preview           int
	LevelMode         string // bis: "current" or "60"
	Sources           string // bis: comma-separated source categories
	ExcludeItems      []int64
	ExcludeCategories []string
	Profile           string
	Sort              string
	Engine            string
	FightSeconds      float64
	TargetDelta       int
	KillsPerMinute    float64
	Targets           int
	RaidBuffs         string
	WorldBuffs        bool
	Movement          float64
	Pet               string
	BossProfile       string
	CustomBuffs       []string
	Adds              int
	AddUptime         float64
	Healer            bool
	Spec              string
	Metric            string
	Method            string
	Iterations        int
	Consumables        bool
	Set                string             // consumables: which set a plan holds, "best", "value", or "custom"
	Budget             float64            // consumables --set value: gold per hour of fighting, 0 = no limit
	ExcludeConsumables   []int64            // consumables: item IDs excluded from the optimal set
	SelectConsumables    []int64            // consumables --set custom: item IDs toggled on
	CustomConsumables    map[string][]int64 // per-metric custom consumable selections (metric -> item IDs)
	ConsumableSelections string             // ingame: JSON map[charKey]map[metric][]int64
	ShoppingLists        string             // ingame: JSON map[charKey]map[listKey]ShoppingListConfig
	Profession           string
	IDs               string
	Write             bool
	File              string
	Lang              string
}

// ItemFilter returns the configured item/category filter, or nil when no exclusions are active.
func (a *Args) ItemFilter() *upgrades.Filter {
	if len(a.ExcludeItems) == 0 && len(a.ExcludeCategories) == 0 {
		return nil
	}
	return upgrades.NewFilter(a.ExcludeItems, a.ExcludeCategories)
}

// choices are the values argparse accepts for an option.
var choices = map[string][]string{
	"profile": {"", "dungeon", "leveling"},
	"sort":    {"gain", "price"},
	"engine":  {"auto", "on", "off"},
	"metric":     {"", "dps", "hps", "ttoom", "ehp", "tps"},
	"method":     {"", "expectation", "montecarlo"},
	"raid-buffs": {"", "none", "dungeon", "raid"},
	"pet":          {"", "none", "imp", "succubus", "felhunter", "sacrifice", "sacrifice-shadow", "sacrifice-fire"},
	"boss-profile": {"", "standard", "heavy", "fast", "magic"},
	"lang":       {"auto", "en", "de"},
	"set":        {"best", "value", "custom"},
	"level-mode": {"current", "60"},
}

// ParseArgs reads the options after the command. An unknown option or value is an error, as argparse
// stops with one (app_bridge.py then answers no JSON at all).
func ParseArgs(argv []string) (*Args, error) {
	a := &Args{}
	fs := flag.NewFlagSet("bridge", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.Wow, "wow", game.DefaultWow(), "")
	fs.StringVar(&a.Char, "char", "", "")
	fs.IntVar(&a.Top, "top", 3, "")
	fs.BoolVar(&a.OwnedAtAHPrice, "owned-at-ah-price", false, "")
	fs.Float64Var(&a.MaxPrice, "max-price", 0, "")
	fs.IntVar(&a.Preview, "preview", 4, "")
	fs.StringVar(&a.LevelMode, "level-mode", "current", "")
	fs.StringVar(&a.Sources, "sources", "", "")
	fs.Var((*int64ListFlag)(&a.ExcludeItems), "exclude-item", "")
	fs.Var((*stringListFlag)(&a.ExcludeCategories), "exclude-category", "")
	fs.StringVar(&a.Profile, "profile", "", "")
	fs.StringVar(&a.Sort, "sort", "gain", "")
	fs.StringVar(&a.Engine, "engine", "auto", "")
	fs.Float64Var(&a.FightSeconds, "fight-seconds", 60, "")
	fs.IntVar(&a.TargetDelta, "target-delta", -1, "")
	fs.Float64Var(&a.KillsPerMinute, "kills-per-minute", -1, "")
	fs.IntVar(&a.Targets, "targets", 0, "")
	fs.StringVar(&a.RaidBuffs, "raid-buffs", "", "")
	fs.BoolVar(&a.WorldBuffs, "world-buffs", false, "")
	fs.Float64Var(&a.Movement, "movement", 0, "")
	fs.StringVar(&a.Pet, "pet", "", "")
	fs.StringVar(&a.BossProfile, "boss-profile", "", "")
	fs.Var((*stringListFlag)(&a.CustomBuffs), "buffs", "")
	fs.IntVar(&a.Adds, "adds", 0, "")
	fs.Float64Var(&a.AddUptime, "add-uptime", 0, "")
	fs.BoolVar(&a.Healer, "healer", false, "")
	fs.StringVar(&a.Spec, "spec", "", "")
	fs.StringVar(&a.Metric, "metric", "", "")
	fs.StringVar(&a.Method, "method", "", "")
	fs.IntVar(&a.Iterations, "iterations", 0, "")
	fs.BoolVar(&a.Consumables, "consumables", false, "")
	fs.StringVar(&a.Set, "set", "best", "")
	fs.Float64Var(&a.Budget, "budget", 0, "")
	fs.Var((*int64ListFlag)(&a.ExcludeConsumables), "exclude-consumable", "")
	fs.Var((*int64ListFlag)(&a.SelectConsumables), "select-consumable", "")
	fs.Var((*customConsumablesFlag)(&a.CustomConsumables), "custom-consumables", "")
	fs.StringVar(&a.ConsumableSelections, "consumable-selections", "", "")
	fs.StringVar(&a.ShoppingLists, "shopping-lists", "", "")
	fs.StringVar(&a.Profession, "profession", "", "")
	fs.StringVar(&a.IDs, "ids", "", "")
	fs.BoolVar(&a.Write, "write", false, "")
	fs.StringVar(&a.File, "file", "", "")
	fs.StringVar(&a.Lang, "lang", "auto", "")
	if err := fs.Parse(argv); err != nil {
		return nil, err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "top" {
			a.TopSet = true
		}
	})
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	values := map[string]string{"profile": a.Profile, "sort": a.Sort, "engine": a.Engine, "metric": a.Metric,
		"method": a.Method, "raid-buffs": a.RaidBuffs, "pet": a.Pet, "boss-profile": a.BossProfile,
		"lang": a.Lang, "set": a.Set, "level-mode": a.LevelMode}
	for name, v := range values {
		ok := false
		for _, c := range choices[name] {
			ok = ok || c == v
		}
		if !ok {
			return nil, fmt.Errorf("argument --%s: invalid choice: %q", name, v)
		}
	}
	if a.Spec != "" {
		ok := false
		for _, s := range enginebundle.AllSpecs() {
			if s == a.Spec {
				ok = true
				break
			}
		}
		if !ok {
			return nil, fmt.Errorf("argument --spec: invalid choice: %q", a.Spec)
		}
	}
	for _, cat := range a.ExcludeCategories {
		if !upgrades.IsKnownCategory(cat) {
			return nil, fmt.Errorf("argument --exclude-category: invalid choice: %q", cat)
		}
	}
	return a, nil
}
