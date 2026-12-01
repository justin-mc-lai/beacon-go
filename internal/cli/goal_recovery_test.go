package cli

import (
	"os"
	"path/filepath"
	"testing"

	"beacon-go/internal/intenttree"
	"beacon-go/internal/orchestrator"
	"beacon-go/internal/store"
)

func TestGoalRecoveryRereadsEvidenceAndStaysReadOnly(t *testing.T) {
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
		RunID: run.ID, NodeID: "t1", ScopeHash: scope,
		ContractFingerprint: contract.Nodes[0].ContractFingerprint, CandidateSHA256: candidate, By: "owner",
	}); err != nil {
		st.Close()
		t.Fatal(err)
	}
	st.Close()

	rec := parseDoc(t, mustRun(t, "goal", "recovery", "--run-id", run.ID, "--json"))
	if rec["schema"] != "beacon-goal-recovery.v1" {
		t.Fatalf("schema: %v", rec["schema"])
	}
	if rec["binding"].(map[string]any)["generation"] != float64(1) {
		t.Fatalf("binding: %v", rec["binding"])
	}
	if node := rec["node"].(map[string]any); node["id"] != "t1" || node["contract_fingerprint"] == "" {
		t.Fatalf("node: %v", node)
	}
	if ev := rec["evidence"].(map[string]any); ev["verdict"] != "pass" {
		t.Fatalf("evidence should hold: %v", ev)
	}
	if next := rec["next"].(map[string]any); next["action"] != "evaluate_gate" {
		t.Fatalf("next: %v", next)
	}
	// The fixture project is not a git repo: the view must say unknown, not guess.
	if repo := rec["repo"].(map[string]any); repo["known"] != false || repo["reason"] == "" {
		t.Fatalf("repo must degrade honestly: %v", repo)
	}
	if approval := rec["approval"].(map[string]any); approval["present"] != false {
		t.Fatalf("approval: %v", approval)
	}

	// Reading twice records no gate: the recovery view is not an evaluation.
	mustRun(t, "goal", "recovery", "--run-id", run.ID, "--json")
	if _, err := runCLI(t, "goal", "gate", "status-tree", "--run-id", run.ID, "--type", "verify", "--json"); err == nil {
		t.Fatal("recovery recorded a gate")
	}

	// A source change makes the recorded evidence stale, and the view says so.
	if err := os.WriteFile(filepath.Join(proj, "behavior.go"),
		[]byte("package capturefixture\nfunc Ready() bool{return true}\n// changed after verification\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := parseDoc(t, mustRun(t, "goal", "recovery", "--run-id", run.ID, "--json"))
	if ev := stale["evidence"].(map[string]any); ev["verdict"] != "blocked" {
		t.Fatalf("stale evidence must not pass: %v", ev)
	}
	if next := stale["next"].(map[string]any); next["action"] != "satisfy_evidence" || next["safe_to_retry"] != false {
		t.Fatalf("next after a source change: %v", next)
	}
}
