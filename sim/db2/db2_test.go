package db2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPath(t *testing.T) {
	if got := Path("/cache", "SpellEffect", "1.60.1.71139", "deDE"); got != filepath.Join("/cache", "SpellEffect-1.60.1.71139.csv") {
		t.Fatalf("non-localized path = %q", got)
	}
	if got := Path("/cache", "SpellName", "1.60.1.71139", "deDE"); got != filepath.Join("/cache", "SpellName-1.60.1.71139-deDE.csv") {
		t.Fatalf("localized path = %q", got)
	}
	if got := Path("/cache", "SpellName", "1.60.1.71139", ""); got != filepath.Join("/cache", "SpellName-1.60.1.71139.csv") {
		t.Fatalf("empty-locale path = %q", got)
	}
}

func TestReadAndAccessors(t *testing.T) {
	src := "ID,Name,Val,Mask\n10,Fireball,12.5,-1\n20,Frostbolt,bad,4294967295\n"
	tab, err := Read("Test", strings.NewReader(src))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if tab.Len() != 2 {
		t.Fatalf("Len = %d, want 2", tab.Len())
	}
	if err := tab.RequireCols("ID", "Name", "Mask"); err != nil {
		t.Fatalf("RequireCols failed: %v", err)
	}
	if err := tab.RequireCols("ID", "MissingCol"); err == nil {
		t.Fatal("expected error for missing required column")
	}

	r0 := tab.Row(0)
	if r0.IntAt(tab.Col("ID")) != 10 || r0.StrAt(tab.Col("Name")) != "Fireball" {
		t.Fatalf("unexpected row 0: id=%d name=%q", r0.IntAt(tab.Col("ID")), r0.StrAt(tab.Col("Name")))
	}
	if r0.FloatAt(tab.Col("Val")) != 12.5 {
		t.Fatalf("FloatAt = %v, want 12.5", r0.FloatAt(tab.Col("Val")))
	}
	if r0.Uint32At(tab.Col("Mask")) != ^uint32(0) {
		t.Fatalf("signed -1 Uint32At = %d, want max uint32", r0.Uint32At(tab.Col("Mask")))
	}
	r1 := tab.Row(1)
	if r1.FloatAt(tab.Col("Val")) != 0 || r1.Uint32At(tab.Col("Mask")) != ^uint32(0) {
		t.Fatalf("unexpected row 1 values")
	}
	if r0.StrAt(-1) != "" || r0.IntAt(99) != 0 {
		t.Fatalf("out-of-bounds cell should return zero values")
	}
}

func TestLoadMemoInvalidatesOnMtime(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "SpellEffect-9.0.0.1.csv")
	if err := os.WriteFile(p, []byte("ID,Val\n1,10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t1, err := Load(dir, "SpellEffect", "9.0.0.1", "")
	if err != nil || t1.Len() != 1 {
		t.Fatalf("first Load: tab=%v err=%v", t1, err)
	}
	// Rewrite with a newer mtime and additional row.
	if err := os.WriteFile(p, []byte("ID,Val\n1,10\n2,20\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(p, future, future)

	t2, err := Load(dir, "SpellEffect", "9.0.0.1", "")
	if err != nil || t2.Len() != 2 {
		t.Fatalf("second Load after mtime change: len=%d err=%v", t2.Len(), err)
	}
}
