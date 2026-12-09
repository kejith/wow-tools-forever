package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/internal/game"
	"github.com/kejith/wow-tools-forever/sim/internal/sv"
)

func runSV(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(`Usage:
  wowdev sv <path|auctionator|wtf|gph> [--wow DIR] [--char NAME] [--var NAME] [--key a.b.c] [--depth 2] [--summary] [--json]
`)
		return nil
	}
	target := args[0]
	fs := flag.NewFlagSet("sv", flag.ContinueOnError)
	wowDir := fs.String("wow", game.DefaultWow(), "WoW Forever directory")
	charName := fs.String("char", "", "Character name (when target is wtf)")
	varName := fs.String("var", "", "Top-level SavedVariables name")
	keyPath := fs.String("key", "", "Dot-separated nested key path")
	depth := fs.Int("depth", 2, "Max print depth")
	summary := fs.Bool("summary", false, "Print compact top-level summary")
	asJSON := fs.Bool("json", false, "Emit JSON output")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	path, err := resolveSVPath(target, *wowDir, *charName)
	if err != nil {
		return err
	}

	if strings.EqualFold(target, "auctionator") && *varName == "" && *keyPath == "" {
		realms, _, err := sv.AllRealmPrices(path)
		if err != nil {
			return err
		}
		var names []string
		for r := range realms {
			names = append(names, r)
		}
		sort.Strings(names)
		fmt.Printf("Auctionator: %s (%d realm(s))\n", path, len(names))
		for _, r := range names {
			t := realms[r]
			dateStr := "unknown"
			if dt, ok := sv.ScanDate(t); ok {
				dateStr = dt.Format("2006-01-02")
			}
			fmt.Printf("  %-32s entries=%d lastScan=%s\n", r, t.Len(), dateStr)
		}
		return nil
	}

	file, err := sv.ReadFile(path)
	if err != nil {
		return err
	}

	if *summary || (*varName == "" && *keyPath == "") {
		names := append([]string(nil), file.Names()...)
		sort.Strings(names)
		fmt.Printf("SavedVariables: %s (%d top-level vars)\n", path, len(names))
		for _, k := range names {
			v := file.Get(k)
			if tab, ok := v.(*sv.Table); ok {
				fmt.Printf("  %-32s table(%d keys)\n", k, tab.Len())
			} else {
				fmt.Printf("  %-32s %T = %v\n", k, v, truncate(fmt.Sprint(v), 80))
			}
		}
		return nil
	}

	var cur any
	if *varName != "" {
		cur = file.Get(*varName)
		if cur == nil {
			return fmt.Errorf("variable %q not found in %s", *varName, path)
		}
	} else {
		names := file.Names()
		if len(names) > 0 {
			cur = file.Get(names[0])
		}
	}
	if *keyPath != "" {
		for _, seg := range strings.Split(*keyPath, ".") {
			tab, ok := cur.(*sv.Table)
			if !ok {
				return fmt.Errorf("cannot descend into %q: not a table (%T)", seg, cur)
			}
			if v := tab.Get(seg); v != nil {
				cur = v
				continue
			}
			if idx, err := strconv.ParseInt(seg, 10, 64); err == nil {
				if v := tab.Get(idx); v != nil {
					cur = v
					continue
				}
			}
			return fmt.Errorf("key %q not found at segment %q", *keyPath, seg)
		}
	}
	if *asJSON {
		return printJSON(svToPlain(cur, *depth))
	}
	printSV(cur, 0, *depth)
	return nil
}

func resolveSVPath(target, wowDir, charName string) (string, error) {
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	switch strings.ToLower(target) {
	case "auctionator":
		p := game.FindAuctionator(wowDir)
		if p == "" {
			return "", fmt.Errorf("Auctionator.lua not found under %s", wowDir)
		}
		return p, nil
	case "gph", "goldperhour":
		files := game.AccountFiles(wowDir, "GoldPerHour.lua")
		if len(files) == 0 {
			return "", fmt.Errorf("GoldPerHour.lua not found under %s", wowDir)
		}
		return files[0], nil
	case "wtf", "wowtoolsforever":
		if charName != "" {
			files := game.FindChars(wowDir, charName)
			if len(files) == 0 {
				return "", fmt.Errorf("no WoWToolsForever.lua found for character %q under %s", charName, wowDir)
			}
			return files[0], nil
		}
		files := game.AccountFiles(wowDir, "WoWToolsForever.lua")
		if len(files) == 0 {
			return "", fmt.Errorf("account WoWToolsForever.lua not found under %s", wowDir)
		}
		return files[0], nil
	default:
		return "", fmt.Errorf("file not found: %s", target)
	}
}

func svToPlain(v any, depth int) any {
	tab, ok := v.(*sv.Table)
	if !ok {
		return v
	}
	if depth <= 0 {
		return fmt.Sprintf("table(%d)", tab.Len())
	}
	m := map[string]any{}
	keys := tab.Keys()
	vals := tab.Values()
	for i, k := range keys {
		if i >= 50 {
			m["..."] = fmt.Sprintf("%d more keys", len(keys)-50)
			break
		}
		m[sv.KeyString(k)] = svToPlain(vals[i], depth-1)
	}
	return m
}

func printSV(v any, indent, maxDepth int) {
	pad := strings.Repeat("  ", indent)
	tab, ok := v.(*sv.Table)
	if !ok {
		fmt.Printf("%s%v\n", pad, truncate(fmt.Sprint(v), 120))
		return
	}
	if indent >= maxDepth {
		fmt.Printf("%stable(%d keys)\n", pad, tab.Len())
		return
	}
	keys := tab.Keys()
	vals := tab.Values()
	limit := 40
	for i, k := range keys {
		if i >= limit {
			fmt.Printf("%s... (%d more keys)\n", pad, len(keys)-limit)
			break
		}
		ks := sv.KeyString(k)
		if sub, ok := vals[i].(*sv.Table); ok {
			if indent+1 >= maxDepth {
				fmt.Printf("%s%s: table(%d)\n", pad, ks, sub.Len())
			} else {
				fmt.Printf("%s%s:\n", pad, ks)
				printSV(sub, indent+1, maxDepth)
			}
		} else {
			fmt.Printf("%s%s: %s\n", pad, ks, truncate(fmt.Sprint(vals[i]), 100))
		}
	}
}
