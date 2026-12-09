package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseBuildNum(t *testing.T) {
	a := parseBuildNum("1.60.1.70959")
	b := parseBuildNum("1.60.1.71309")
	if !(a < b) {
		t.Fatalf("expected %d < %d", a, b)
	}
}

func TestQuoteUnquoteJS(t *testing.T) {
	for _, s := range []string{"Simple", "It's fine", `Say "hi"`, "Line\nBreak"} {
		q := quoteJS(s)
		if got := unquoteJS(q); got != s {
			t.Errorf("round-trip %q -> %s -> %q", s, q, got)
		}
	}
}

func TestI18nCheckMatchesRepo(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "app", "renderer", "locales", "de.js")); err != nil {
		t.Skip("repo layout not found")
	}
	for _, name := range []string{"sim", "app", "renderer"} {
		st, err := inspectCatalog(root, name)
		if err != nil {
			t.Fatalf("inspectCatalog(%s): %v", name, err)
		}
		if len(st.Missing) > 0 || len(st.Unused) > 0 {
			t.Errorf("catalog %s out of sync: missing=%v unused=%v", name, st.Missing, st.Unused)
		}
	}
}

func TestSVFixtureSummary(t *testing.T) {
	fixture := filepath.Join("..", "..", "..", "scripts", "fixtures", "forever")
	if _, err := os.Stat(fixture); err != nil {
		t.Skip("fixture not present")
	}
	if err := runSV([]string{"auctionator", "--wow", fixture}); err != nil {
		t.Fatalf("sv auctionator failed: %v", err)
	}
}
