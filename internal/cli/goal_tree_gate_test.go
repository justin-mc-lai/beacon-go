package cli

import (
	"strings"
	"testing"

	"beacon-go/internal/orchestrator"
	"beacon-go/internal/store"
)

func TestGoalTreeGateAndApproveReleaseCLI(t *testing.T) {
	proj := treeTestEnv(t)
	st, err := store.Open(storePathFromEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	eng := orchestrator.NewEngine(st)
	run, err := eng.CreateInvestigationRun(orchestrator.InvestigationRunOptions{ProjectRoot: proj, By: "host"})
	if err != nil {
		st.Close()
		t.Fatal(err)
	}
	if _, err := eng.InstallRunBinding(orchestrator.InstallBindingOptions{
		RunID: run.ID, NodeID: "n", ScopeHash: strings.Repeat("b", 64),
		ContractFingerprint: strings.Repeat("a", 64), CandidateSHA256: strings.Repeat("c", 64), By: "owner",
	}); err != nil {
		st.Close()
		t.Fatal(err)
	}
	st.Close()

	rec := parseDoc(t, mustRun(t, "goal", "gate", "record-tree", "--run-id", run.ID, "--type", "verify", "--verdict", "pass", "--by", "qa", "--json"))
	if rec["gate_type"] != "verify" || rec["verdict"] != "pass" || rec["binding_generation"] != float64(1) {
		t.Fatalf("record-tree: %v", rec)
	}
	status := parseDoc(t, mustRun(t, "goal", "gate", "status-tree", "--run-id", run.ID, "--type", "verify", "--json"))
	if status["verdict"] != "pass" {
		t.Fatalf("status-tree: %v", status)
	}
	appr := parseDoc(t, mustRun(t, "goal", "approve-release", "--run-id", run.ID, "--approved-by", "human", "--json"))
	if appr["approved_by"] != "human" || appr["generation"] != float64(1) {
		t.Fatalf("approve-release: %v", appr)
	}
	if _, err := runCLI(t, "goal", "gate", "record-tree", "--run-id", run.ID, "--type", "nope", "--verdict", "pass", "--by", "qa"); err == nil {
		t.Fatal("invalid gate type accepted")
	}
	// evaluate-tree is wired but must refuse when no canonical tree exists.
	if _, err := runCLI(t, "goal", "gate", "evaluate-tree", "--run-id", run.ID, "--type", "verify", "--by", "qa"); err == nil {
		t.Fatal("evaluate-tree accepted a run with no canonical tree")
	}
}
