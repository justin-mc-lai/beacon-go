package cli

import "testing"

func TestTruthAdoptAndList(t *testing.T) {
	proj := treeTestEnv(t)
	seedFreezeTree(t, proj, false)
	for _, id := range []string{"t1", "t2", "f"} {
		if _, err := freeze(t, proj, id); err != nil {
			t.Fatalf("freeze %s: %v", id, err)
		}
	}

	rec := parseDoc(t, mustRun(t, "truth", "adopt", "--project", proj, "--node", "f", "--by", "human", "--production-ref", "prod-1", "--json"))
	if rec["scope"] != "feature" || rec["declared_by"] != "human" {
		t.Fatalf("adopt: %v", rec)
	}
	if members, _ := rec["members"].([]any); len(members) != 3 {
		t.Fatalf("members: %v", rec["members"])
	}
	view := parseDoc(t, mustRun(t, "truth", "adoption", "--project", proj, "--json"))
	cov, _ := view["coverage"].(map[string]any)
	if _, ok := cov["t1"]; !ok {
		t.Fatalf("coverage missing t1: %v", view)
	}
}
