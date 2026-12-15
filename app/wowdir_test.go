package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveWowDir(t *testing.T) {
	root := t.TempDir()
	forever := filepath.Join(root, "World of Warcraft", "_forever_")
	for _, d := range []string{filepath.Join(forever, "WTF", "Account"), filepath.Join(forever, "Interface", "AddOns"), filepath.Join(root, "empty")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cases := map[string]string{
		forever:                                  forever,
		filepath.Join(root, "World of Warcraft"): forever, // the parent holds _forever_
		filepath.Join(forever, "Interface", "AddOns"): forever, // a subfolder of the game
		filepath.Join(forever, "WTF", "Account"):      forever,
		filepath.Join(root, "empty"):                  "",
		"":                                            "",
		filepath.Join(root, "does-not-exist", "_forever_"): "",
	}
	for picked, want := range cases {
		if got := resolveWowDir(picked); got != want {
			t.Errorf("resolveWowDir(%q) = %q, want %q", picked, got, want)
		}
	}
}
