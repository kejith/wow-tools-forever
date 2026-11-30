package game

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMoney(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0s 00c"},
		{4502, "45s 02c"},
		{10500, "1g 05s"},
		{-10500, "-1g 05s"},
		{123456, "12g 34s"},
	}
	for _, tc := range cases {
		if got := Money(tc.in); got != tc.want {
			t.Errorf("Money(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFindCharsAndAccountFiles(t *testing.T) {
	wow := t.TempDir()
	accSV := filepath.Join(wow, "WTF", "Account", "ACCT1", "SavedVariables")
	char1SV := filepath.Join(wow, "WTF", "Account", "ACCT1", "PvP", "Alpha", "SavedVariables")
	char2SV := filepath.Join(wow, "WTF", "Account", "ACCT1", "PvP", "Beta", "SavedVariables")
	for _, d := range []string{accSV, char1SV, char2SV} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Account-wide file must NOT appear in FindChars.
	if err := os.WriteFile(filepath.Join(accSV, "WoWToolsForever.lua"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accSV, "Auctionator.lua"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	p1 := filepath.Join(char1SV, "WoWToolsForever.lua")
	p2 := filepath.Join(char2SV, "WoWToolsForever.lua")
	_ = os.WriteFile(p1, []byte(""), 0o644)
	_ = os.WriteFile(p2, []byte(""), 0o644)
	tOld := time.Now().Add(-10 * time.Second)
	tNew := time.Now()
	_ = os.Chtimes(p1, tOld, tOld)
	_ = os.Chtimes(p2, tNew, tNew)

	chars := FindChars(wow, "")
	if len(chars) != 2 {
		t.Fatalf("FindChars returned %d files, want 2: %v", len(chars), chars)
	}
	if CharKey(chars[0]) != "Beta" || CharKey(chars[1]) != "Alpha" {
		t.Fatalf("unexpected ordering: %v", chars)
	}
	if filtered := FindChars(wow, "alpha"); len(filtered) != 1 || CharKey(filtered[0]) != "Alpha" {
		t.Fatalf("filtered FindChars = %v", filtered)
	}
	if ah := FindAuctionator(wow); ah != filepath.Join(accSV, "Auctionator.lua") {
		t.Fatalf("FindAuctionator = %q", ah)
	}
}
