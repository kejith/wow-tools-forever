package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func runI18n(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(`Usage:
  wowdev i18n check   [--root DIR] [--catalog all|sim|app|renderer]
  wowdev i18n missing [--root DIR] [--catalog all|sim|app|renderer]
  wowdev i18n add     --catalog <sim|app|renderer> [--section SEC] --en "English" --de "Deutsch" [--root DIR]
  wowdev i18n prune   --catalog <sim|app|renderer> [--root DIR]
`)
		return nil
	}
	sub := args[0]
	fs := flag.NewFlagSet("i18n "+sub, flag.ContinueOnError)
	root := fs.String("root", findRepoRoot(), "Repository root")
	catalog := fs.String("catalog", "all", "Catalog: all, sim, app, renderer")
	section := fs.String("section", "app_bridge.py, shared", "Section in sim/internal/i18n/locale_de.json (for add)")
	enText := fs.String("en", "", "English source key")
	deText := fs.String("de", "", "German translation value")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	switch sub {
	case "check":
		return i18nCheck(*root, *catalog, false)
	case "missing":
		return i18nCheck(*root, *catalog, true)
	case "add":
		if *enText == "" || *deText == "" {
			return fmt.Errorf("i18n add requires --en and --de")
		}
		return i18nAdd(*root, *catalog, *section, *enText, *deText)
	case "prune":
		return i18nPrune(*root, *catalog)
	default:
		return fmt.Errorf("unknown i18n subcommand %q (expected: check, missing, add, prune)", sub)
	}
}

type catalogStatus struct {
	Name    string
	Missing []string
	Unused  []string
}

func i18nCheck(root, target string, onlyMissing bool) error {
	cats := []string{"sim", "app", "renderer"}
	if target != "all" {
		cats = []string{target}
	}
	failed := false
	for _, name := range cats {
		st, err := inspectCatalog(root, name)
		if err != nil {
			return err
		}
		if onlyMissing {
			if len(st.Missing) > 0 {
				fmt.Printf("[%s] missing (%d):\n", st.Name, len(st.Missing))
				for _, k := range st.Missing {
					fmt.Printf("  %s\n", strconv.Quote(k))
				}
			}
			continue
		}
		if len(st.Missing) == 0 && len(st.Unused) == 0 {
			fmt.Printf("i18n %-8s OK\n", st.Name)
			continue
		}
		failed = true
		fmt.Printf("i18n %-8s FAIL (missing=%d, unused=%d)\n", st.Name, len(st.Missing), len(st.Unused))
		for _, k := range st.Missing {
			fmt.Printf("  MISSING: %s\n", strconv.Quote(k))
		}
		for _, k := range st.Unused {
			fmt.Printf("  UNUSED:  %s\n", strconv.Quote(k))
		}
	}
	if failed {
		return fmt.Errorf("i18n parity check failed")
	}
	return nil
}

func inspectCatalog(root, name string) (catalogStatus, error) {
	switch name {
	case "sim":
		used, err := collectGoI18nKeys(filepath.Join(root, "sim"), true)
		if err != nil {
			return catalogStatus{}, err
		}
		de, err := loadSimCatalog(filepath.Join(root, "sim", "internal", "i18n", "locale_de.json"))
		if err != nil {
			return catalogStatus{}, err
		}
		return diffKeys("sim", used, de), nil
	case "app":
		used, err := collectGoI18nKeys(filepath.Join(root, "app"), false)
		if err != nil {
			return catalogStatus{}, err
		}
		de, err := loadAppGoCatalog(filepath.Join(root, "app", "locale_de.go"))
		if err != nil {
			return catalogStatus{}, err
		}
		return diffKeys("app", used, de), nil
	case "renderer":
		used, err := collectRendererKeys(filepath.Join(root, "app", "renderer"))
		if err != nil {
			return catalogStatus{}, err
		}
		de, err := loadRendererCatalog(filepath.Join(root, "app", "renderer", "locales", "de.js"))
		if err != nil {
			return catalogStatus{}, err
		}
		return diffKeys("renderer", used, de), nil
	default:
		return catalogStatus{}, fmt.Errorf("unknown catalog %q (expected: sim, app, renderer)", name)
	}
}

func diffKeys(name string, used, catalog map[string]bool) catalogStatus {
	var missing, unused []string
	for k := range used {
		if !catalog[k] {
			missing = append(missing, k)
		}
	}
	for k := range catalog {
		if !used[k] {
			unused = append(unused, k)
		}
	}
	sort.Strings(missing)
	sort.Strings(unused)
	return catalogStatus{Name: name, Missing: missing, Unused: unused}
}

func astStringLit(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(x.Value)
		return s, err == nil
	case *ast.ParenExpr:
		return astStringLit(x.X)
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return "", false
		}
		a, ok1 := astStringLit(x.X)
		b, ok2 := astStringLit(x.Y)
		return a + b, ok1 && ok2
	}
	return "", false
}

func collectGoI18nKeys(dir string, isSim bool) (map[string]bool, error) {
	out := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || d.Name() == "renderer" || d.Name() == "build" || d.Name() == "captures" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if isSim && filepath.Dir(path) == filepath.Join(dir, "internal", "i18n") {
			return nil
		}
		if !isSim && filepath.Base(path) == "locale_de.go" {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if isSim {
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != "i18n" || (sel.Sel.Name != "T" && sel.Sel.Name != "Mark") {
					return true
				}
			} else {
				id, ok := call.Fun.(*ast.Ident)
				if !ok || (id.Name != "t" && id.Name != "mark") {
					return true
				}
			}
			if s, ok := astStringLit(call.Args[0]); ok {
				out[s] = true
			}
			return true
		})
		return nil
	})
	return out, err
}

func loadSimCatalog(path string) (map[string]bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var secs map[string]map[string]string
	if err := json.Unmarshal(raw, &secs); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, entries := range secs {
		for k := range entries {
			out[k] = true
		}
	}
	return out, nil
}

func loadAppGoCatalog(path string) (map[string]bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		if k, ok := astStringLit(kv.Key); ok {
			out[k] = true
		}
		return true
	})
	return out, nil
}

var (
	jsCallRx       = regexp.MustCompile(`\b(?:t|mark)\(\s*('(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*")`)
	htmlAttrRx     = regexp.MustCompile(`data-i18n(?:-[a-z]+)?="([^"]+)"`)
	deJSEntryRx    = regexp.MustCompile(`^\s*('(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*")\s*:\s*('(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*")\s*,?\s*$`)
	deJSAnyKeyRx   = regexp.MustCompile(`(?m)^\s*('(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*")\s*:`)
)

func unquoteJS(lit string) string {
	if len(lit) < 2 {
		return lit
	}
	q := lit[0]
	inner := lit[1 : len(lit)-1]
	inner = strings.ReplaceAll(inner, `\\`, "\x00")
	if q == '\'' {
		inner = strings.ReplaceAll(inner, `\'`, `'`)
	} else {
		inner = strings.ReplaceAll(inner, `\"`, `"`)
	}
	inner = strings.ReplaceAll(inner, `\n`, "\n")
	return strings.ReplaceAll(inner, "\x00", `\`)
}

func quoteJS(s string) string {
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		return strconv.Quote(s)
	}
	esc := strings.ReplaceAll(s, `\`, `\\`)
	esc = strings.ReplaceAll(esc, `'`, `\'`)
	esc = strings.ReplaceAll(esc, "\n", `\n`)
	return "'" + esc + "'"
}

func collectRendererKeys(dir string) (map[string]bool, error) {
	out := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.IsDir() && d.Name() == "locales" {
				return filepath.SkipDir
			}
			return err
		}
		if strings.HasSuffix(path, ".js") {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range jsCallRx.FindAllStringSubmatch(string(raw), -1) {
				out[unquoteJS(m[1])] = true
			}
		} else if strings.HasSuffix(path, ".html") {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range htmlAttrRx.FindAllStringSubmatch(string(raw), -1) {
				out[m[1]] = true
			}
		}
		return nil
	})
	return out, err
}

func loadRendererCatalog(path string) (map[string]bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, m := range deJSAnyKeyRx.FindAllStringSubmatch(string(raw), -1) {
		out[unquoteJS(m[1])] = true
	}
	return out, nil
}

func i18nAdd(root, catalog, section, en, de string) error {
	switch catalog {
	case "sim":
		p := filepath.Join(root, "sim", "internal", "i18n", "locale_de.json")
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var secs map[string]map[string]string
		if err := json.Unmarshal(raw, &secs); err != nil {
			return err
		}
		if secs[section] == nil {
			secs[section] = map[string]string{}
		}
		secs[section][en] = de
		out, err := json.MarshalIndent(secs, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(p, append(out, '\n'), 0644); err != nil {
			return err
		}
		fmt.Printf("Added to sim/internal/i18n/locale_de.json [%s]: %s -> %s\n", section, strconv.Quote(en), strconv.Quote(de))
		return nil
	case "app":
		p := filepath.Join(root, "app", "locale_de.go")
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		s := string(raw)
		idx := strings.LastIndex(s, "}")
		if idx < 0 {
			return fmt.Errorf("unexpected format in %s", p)
		}
		entry := fmt.Sprintf("\t%s: %s,\n", strconv.Quote(en), strconv.Quote(de))
		s = s[:idx] + entry + s[idx:]
		if err := os.WriteFile(p, []byte(s), 0644); err != nil {
			return err
		}
		fmt.Printf("Added to app/locale_de.go: %s -> %s\n", strconv.Quote(en), strconv.Quote(de))
		return nil
	case "renderer":
		p := filepath.Join(root, "app", "renderer", "locales", "de.js")
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		s := string(raw)
		idx := strings.LastIndex(s, "};")
		if idx < 0 {
			idx = strings.LastIndex(s, "}")
		}
		if idx < 0 {
			return fmt.Errorf("unexpected format in %s", p)
		}
		entry := fmt.Sprintf("  %s: %s,\n", quoteJS(en), quoteJS(de))
		s = s[:idx] + entry + s[idx:]
		if err := os.WriteFile(p, []byte(s), 0644); err != nil {
			return err
		}
		fmt.Printf("Added to app/renderer/locales/de.js: %s -> %s\n", strconv.Quote(en), strconv.Quote(de))
		return nil
	default:
		return fmt.Errorf("--catalog must be sim, app, or renderer")
	}
}

func i18nPrune(root, catalog string) error {
	st, err := inspectCatalog(root, catalog)
	if err != nil {
		return err
	}
	if len(st.Unused) == 0 {
		fmt.Printf("i18n %s: nothing to prune\n", catalog)
		return nil
	}
	unusedSet := map[string]bool{}
	for _, k := range st.Unused {
		unusedSet[k] = true
	}
	switch catalog {
	case "sim":
		p := filepath.Join(root, "sim", "internal", "i18n", "locale_de.json")
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var secs map[string]map[string]string
		if err := json.Unmarshal(raw, &secs); err != nil {
			return err
		}
		for _, entries := range secs {
			for k := range entries {
				if unusedSet[k] {
					delete(entries, k)
				}
			}
		}
		out, err := json.MarshalIndent(secs, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(p, append(out, '\n'), 0644); err != nil {
			return err
		}
	case "renderer":
		p := filepath.Join(root, "app", "renderer", "locales", "de.js")
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var kept []string
		for _, line := range strings.Split(string(raw), "\n") {
			if m := deJSEntryRx.FindStringSubmatch(line); m != nil && unusedSet[unquoteJS(m[1])] {
				continue
			}
			kept = append(kept, line)
		}
		if err := os.WriteFile(p, []byte(strings.Join(kept, "\n")), 0644); err != nil {
			return err
		}
	case "app":
		p := filepath.Join(root, "app", "locale_de.go")
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var kept []string
		for _, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			skip := false
			for k := range unusedSet {
				if strings.HasPrefix(trimmed, strconv.Quote(k)+":") {
					skip = true
					break
				}
			}
			if !skip {
				kept = append(kept, line)
			}
		}
		if err := os.WriteFile(p, []byte(strings.Join(kept, "\n")), 0644); err != nil {
			return err
		}
	}
	fmt.Printf("Pruned %d unused entry(ies) from %s\n", len(st.Unused), catalog)
	return nil
}
