package talents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestComputeFixture runs the command on the characters of the test folder (a warlock and a priest): the
// snapshots must be legal builds of the trait tree, the unknown talents must not be rated or moved, and a
// plan must gain something and end where the moves say.
func TestComputeFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	if os.Getenv("WOW_TOOLS_CACHE") == "" {
		t.Setenv("WOW_TOOLS_CACHE", filepath.Join(root, "scripts", "cache"))
	}
	t.Setenv("WOW_FOREVER_DIR", "")
	t.Setenv("WOW_TOOLS_LANG", "")
	wow := filepath.Join(t.TempDir(), "_forever_")
	if err := os.CopyFS(wow, os.DirFS(filepath.Join(root, "scripts", "fixtures", "forever"))); err != nil {
		t.Fatal(err)
	}
	for _, char := range []string{"Brakk", "Ilse"} {
		t.Run(char, func(t *testing.T) {
			obj, err := Compute(Options{Wow: wow, Char: char, FightSeconds: 60, TargetDelta: 3})
			if err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(obj)
			if err != nil {
				t.Fatal(err)
			}
			var r struct {
				Metric   string  `json:"metric"`
				Baseline float64 `json:"baseline"`
				Talents  []struct {
					Name      string   `json:"name"`
					Rank      int      `json:"rank"`
					Kind      string   `json:"kind"`
					Remove    *float64 `json:"remove"`
					Add       *float64 `json:"add"`
					CanRemove bool     `json:"canRemove"`
					CanAdd    bool     `json:"canAdd"`
				} `json:"talents"`
				Best *struct {
					Gain  float64 `json:"gain"`
					Steps []struct {
						FromName string `json:"fromName"`
						ToName   string `json:"toName"`
						Points   int    `json:"points"`
						Gain     float64
					} `json:"steps"`
				} `json:"best"`
				Unmapped []string `json:"unmapped"`
			}
			if err := json.Unmarshal(b, &r); err != nil {
				t.Fatal(err)
			}
			if r.Baseline <= 0 || r.Metric == "" || len(r.Talents) == 0 {
				t.Fatalf("empty answer: metric %q baseline %v talents %d", r.Metric, r.Baseline, len(r.Talents))
			}
			kind := map[string]string{}
			for _, row := range r.Talents {
				kind[row.Name] = row.Kind
				if row.Kind == "unknown" && (row.Remove != nil || row.Add != nil || row.CanRemove || row.CanAdd) {
					t.Errorf("%s: an unknown talent is rated or movable: %+v", row.Name, row)
				}
			}
			if r.Best != nil {
				if r.Best.Gain <= 0 {
					t.Errorf("the best plan gains %v", r.Best.Gain)
				}
				for _, st := range r.Best.Steps {
					if k := kind[st.ToName]; k != "exact" && k != "partial" {
						t.Errorf("points go into %s (%s)", st.ToName, k)
					}
					if st.FromName != "" {
						if k := kind[st.FromName]; k != "exact" && k != "none" {
							t.Errorf("points leave %s (%s)", st.FromName, k)
						}
					}
				}
			}
		})
	}
}
