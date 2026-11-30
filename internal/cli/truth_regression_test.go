package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTruthRegressionRecordList(t *testing.T) {
	proj := treeTestEnv(t)
	seedFreezeTree(t, proj, false)
	for _, id := range []string{"t1", "t2", "f"} {
		if _, err := freeze(t, proj, id); err != nil {
			t.Fatalf("freeze %s: %v", id, err)
		}
	}
	art := filepath.Join(proj, "regression.log")
	if err := os.WriteFile(art, []byte("regression ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := parseDoc(t, mustRun(t, "truth", "regression", "record", "--project", proj, "--node", "t1", "--artifact", art, "--by", "qa", "--json"))
	if rec["node_id"] != "t1" || rec["recorded_by"] != "qa" {
		t.Fatalf("record: %v", rec)
	}
	view := parseDoc(t, mustRun(t, "truth", "regression", "list", "--project", proj, "--json"))
	active, _ := view["active"].(map[string]any)
	if _, ok := active["t1"]; !ok {
		t.Fatalf("active regression missing t1: %v", view)
	}
}
