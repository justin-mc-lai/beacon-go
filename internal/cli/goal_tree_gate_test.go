package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/intenttree"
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
	if _, err := runCLI(t, "goal", "bind-candidate", "--run-id", run.ID, "--scope-hash", strings.Repeat("b", 64), "--by", "host", "--json"); err == nil {
		t.Fatal("native candidate entry accepted an investigation run")
	}
	if out := mustRun(t, "goal", "bind-candidate", "--help"); !strings.Contains(out, "invalidating all prior gates and release approvals") {
		t.Fatalf("candidate binding help omits invalidation contract: %s", out)
	}

	// record-tree is gone: a tree gate pass can only come from evaluate-tree
	// replaying real leaf evidence, never from a host-attested flag set.
	if _, err := runCLI(t, "goal", "gate", "record-tree", "--run-id", run.ID, "--type", "verify", "--verdict", "pass", "--by", "qa"); err == nil {
		t.Fatal("record-tree still wrote a host-attested verdict")
	}
	if _, err := runCLI(t, "goal", "gate", "status-tree", "--run-id", run.ID, "--type", "verify", "--json"); err == nil {
		t.Fatal("status-tree reported a gate that was never evaluated")
	}
	if _, err := runCLI(t, "goal", "approve-release", "--run-id", run.ID, "--approved-by", "human", "--json"); err == nil {
		t.Fatal("approved release without current evaluated gate")
	}

	// evaluate-tree is the only pass source, and it refuses a bad type and a
	// run with no canonical tree.
	if _, err := runCLI(t, "goal", "gate", "evaluate-tree", "--run-id", run.ID, "--type", "nope", "--by", "qa"); err == nil {
		t.Fatal("invalid gate type accepted")
	}
	if _, err := runCLI(t, "goal", "gate", "evaluate-tree", "--run-id", run.ID, "--type", "verify", "--by", "qa"); err == nil {
		t.Fatal("evaluate-tree accepted a run with no canonical tree")
	}
}

func TestGoalTreeGateEvaluateReplaysCaptureChain(t *testing.T) {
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
	done := parseDoc(t, mustRun(t, "goal", "complete", "--run-id", run.ID, "--human-confirmed", "--confirmed-by", "human", "--json"))
	if done["status"] != "completed" {
		t.Fatalf("complete: %v", done)
	}
}
