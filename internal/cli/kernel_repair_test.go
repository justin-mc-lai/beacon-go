package cli

import (
	"beacon-go/internal/intenttree"
	"beacon-go/internal/orchestrator"
	"beacon-go/internal/store"
	"os"
	"path/filepath"
	"testing"
)

func TestAuditStaleEvidenceStillCompletes(t *testing.T) {
	proj := captureFixture(t, []string{"go", "test", ".", "-run", "^TestBehavior$"})
	impl := filepath.Join(proj, "impl.txt")
	if err := os.WriteFile(impl, []byte("impl evidence\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "implement", "report", "--project", proj, "--node", "t1", "--by", "dev", "--artifact", impl)
	proof := writeCapturedEvidence(t, proj, "t1")
	mustRun(t, "verify", "leaf", "--project", proj, "--node", "t1", "--by", "qa", "--artifact", proof)

	st, err := store.Open(storePathFromEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	eng := orchestrator.NewEngine(st)
	run, err := eng.CreateInvestigationRun(orchestrator.InvestigationRunOptions{ProjectRoot: proj, NodeID: "t1", By: "host"})
	if err != nil {
		st.Close()
		t.Fatal(err)
	}
	contract, err := intenttree.BuildScopedContract(intenttree.TreeDir(proj, "docs/beacon/v0.1.0"), "t1", "")
	if err != nil {
		t.Fatal(err)
	}
	scope, _ := contract.Hash()
	candidate, err := intenttree.CaptureSourceHash(proj)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.InstallRunBinding(orchestrator.InstallBindingOptions{
		RunID: run.ID, NodeID: "t1", ScopeHash: scope, ContractFingerprint: contract.Nodes[0].ContractFingerprint, CandidateSHA256: candidate, By: "owner",
	}); err != nil {
		st.Close()
		t.Fatal(err)
	}
	st.Close()

	out := parseDoc(t, mustRun(t, "goal", "gate", "evaluate-tree", "--run-id", run.ID, "--type", "verify", "--by", "qa", "--json"))
	if out["verdict"] != "pass" {
		t.Fatalf("full capture chain should pass the gate: %v", out)
	}

	// The evidence-backed chain must also carry the run to completion with no
	// host-attested gate shortcut anywhere in the path.
	tick := func(want string) {
		t.Helper()
		v := parseDoc(t, mustRun(t, "goal", "tick", "--run-id", run.ID, "--by", "host", "--json"))
		if v["current_stage"] != want {
			t.Fatalf("tick to %s: %v", want, v)
		}
	}
	tick("truth")
	tick("implement")
	tick("qa")
	rel := parseDoc(t, mustRun(t, "goal", "gate", "evaluate-tree", "--run-id", run.ID, "--type", "release", "--by", "qa", "--json"))
	if rel["verdict"] != "pass" {
		t.Fatalf("release gate should pass on the same evidence: %v", rel)
	}
	tick("release")
	mustRun(t, "goal", "approve-release", "--run-id", run.ID, "--approved-by", "human", "--json")
	if err := os.WriteFile(filepath.Join(proj, "behavior.go"), []byte("package capturefixture\nfunc Ready() bool{return false}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rec := parseDoc(t, mustRun(t, "goal", "recovery", "--run-id", run.ID, "--json"))
	t.Logf("AFTER SOURCE CHANGE recovery=%v", rec)
	if rec["evidence"].(map[string]any)["verdict"] != "blocked" {
		t.Fatal("expected stale evidence")
	}
	if rec["next"].(map[string]any)["action"] != "satisfy_evidence" || rec["next"].(map[string]any)["safe_to_retry"] != false {
		t.Errorf("unsafe recovery suggestion: %v", rec["next"])
	}
	if _, err := runCLI(t, "goal", "complete", "--run-id", run.ID, "--human-confirmed", "--confirmed-by", "human", "--json"); err == nil {
		t.Fatal("stale evidence completed run")
	}
}
