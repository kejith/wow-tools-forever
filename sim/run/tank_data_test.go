package run

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/kejith/wow-tools-forever/sim/catalog"
	"github.com/kejith/wow-tools-forever/sim/data"
	"github.com/kejith/wow-tools-forever/sim/talents"
)

// threat.json's stance multipliers are the client's aura 10 (MOD_THREAT) and
// Defiance comes from the trait tables: checked against the real tables.
func TestThreatDataMatchesTheClientTables(t *testing.T) {
	cache, build := realCacheBuild(t)
	// Righteous Fury's threat changed from 33% to 80% in build 71346: threat.json follows the newest client, so
	// the older tables (CI holds the build of its test folder) cannot be compared.
	if n, _ := strconv.Atoi(build[strings.LastIndex(build, ".")+1:]); n < 71346 {
		t.Skipf("build %s predates the Righteous Fury threat change", build)
	}
	var tt struct {
		Stances map[string]struct {
			Multiplier     float64 `json:"multiplier"`
			HolyMultiplier float64 `json:"holyMultiplier"`
		} `json:"stanceMultipliers"`
	}
	if err := json.Unmarshal(data.Threat, &tt); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Build(cache, build, "enUS", "WARRIOR")
	if err != nil {
		t.Fatal(err)
	}
	threat := func(spell, misc0 int) float64 {
		for _, a := range cat.Auras[spell] {
			if a.Aura == 10 && a.Misc0 == misc0 {
				return a.BP
			}
		}
		t.Fatalf("spell %d has no aura 10 with school mask %d", spell, misc0)
		return 0
	}
	for class, want := range map[string]float64{
		"WARRIOR": 1 + threat(7376, 127)/100,  // Defensive Stance Passive
		"DRUID":   1 + threat(21178, 127)/100, // Bear Form (Passive2)
		"PALADIN": 1 + threat(25780, 127)/100, // Righteous Fury, every school
	} {
		if got := tt.Stances[class].Multiplier; got != want {
			t.Errorf("%s: threat.json %.2f, client %.2f", class, got, want)
		}
	}
	if got, want := tt.Stances["PALADIN"].HolyMultiplier, 1+threat(25780, 2)/100; got != want {
		t.Errorf("Righteous Fury Holy: threat.json %.2f, client %.2f", got, want)
	}

	// Defiance, 3 of 3 points: 20% from the trait tables.
	mods, _, err := talents.Decode(cat, map[int]int{12792: 3, 20925: 1})
	if err != nil {
		t.Fatal(err)
	}
	if mods.ThreatPct != 20 {
		t.Errorf("Defiance 3/3: threat %g%%, want 20", mods.ThreatPct)
	}
	if mods.TalentRanks[20925] != 1 {
		t.Errorf("talent ranks: %v", mods.TalentRanks)
	}
}
