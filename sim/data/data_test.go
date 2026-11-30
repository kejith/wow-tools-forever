package data

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"testing"
)

func TestEmbeddedJSONAssetsValid(t *testing.T) {
	for name, raw := range map[string][]byte{
		"overrides.json":  Overrides,
		"targets.json":    Targets,
		"threat.json":     Threat,
		"procs.json":      Procs,
		"item_names.json": ItemNames,
	} {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Errorf("%s: invalid JSON: %v", name, err)
		}
	}

	var threat struct {
		StanceMultipliers map[string]any `json:"stanceMultipliers"`
		Entries           []struct {
			BaseID int    `json:"baseId"`
			Name   string `json:"name"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(Threat, &threat); err != nil {
		t.Fatalf("threat.json decode: %v", err)
	}
	if len(threat.Entries) == 0 || len(threat.StanceMultipliers) == 0 {
		t.Fatal("threat.json is empty")
	}
	for _, e := range threat.Entries {
		if e.BaseID <= 0 || e.Name == "" {
			t.Errorf("threat.json entry missing baseId or name: %+v", e)
		}
	}

	gz, err := gzip.NewReader(bytes.NewReader(BiSSources))
	if err != nil {
		t.Fatalf("bis_sources.json.gz open: %v", err)
	}
	defer gz.Close()
	var bis struct {
		Items map[string]any `json:"items"`
	}
	if err := json.NewDecoder(gz).Decode(&bis); err != nil {
		t.Fatalf("bis_sources.json.gz decode: %v", err)
	}
	if len(bis.Items) < 100 {
		t.Fatalf("bis_sources.json.gz unexpectedly small: %d items", len(bis.Items))
	}
}
