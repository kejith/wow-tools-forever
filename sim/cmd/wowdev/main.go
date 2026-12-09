// Command wowdev is a developer and agent diagnostic CLI for WoW Tools Forever.
// It replaces ad-hoc Python/shell scripts for DB2 queries, SavedVariables
// inspection, combat-engine explain/audit/diff runs, and i18n catalog updates.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "wowdev: %v\n", err)
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}
	switch args[0] {
	case "-h", "--help", "help":
		printUsage()
		return nil
	case "db2":
		return runDB2(args[1:])
	case "sv":
		return runSV(args[1:])
	case "sim":
		return runSim(args[1:])
	case "i18n":
		return runI18n(args[1:])
	default:
		return fmt.Errorf("unknown subcommand %q (expected: db2, sv, sim, i18n)", args[0])
	}
}

func printUsage() {
	fmt.Print(`wowdev — developer diagnostic CLI for WoW Tools Forever

Usage:
  wowdev db2  tables | spell | talent | item | set <query> [--build B] [--locale L] [--limit N] [--json]
  wowdev sv   <path|auctionator|wtf|gph> [--wow DIR] [--var NAME] [--key a.b.c] [--depth N] [--summary] [--json]
  wowdev sim  audit | explain | snapshot | diff [flags]
  wowdev i18n check | missing | add | prune [flags]

Run "wowdev <subcommand> --help" for details.
`)
}

func findRepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "justfile")); err == nil {
			return dir
		}
		if _, err := os.Stat(filepath.Join(dir, "sim", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
