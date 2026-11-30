package orchestrator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/store"
)

func TestTreeStageMachineBindingGate(t *testing.T) {
	root := t.TempDir()
	st, err := store.Open(filepath.Join(t.TempDir(), "beacon.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	proj, err := st.Projects().Register(store.Project{RootPath: root, Name: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Projects().AddVersion(store.ProjectVersion{ProjectID: proj.ID, Version: "v0.0.1", DocsRoot: "docs/beacon/v0.0.1", IsCurrent: true}); err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(st)
	run, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, By: "host"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if v, err := eng.Status(run.ID); err != nil || v.CurrentStage != StagePlan {
		t.Fatalf("initial stage: %+v %v", v, err)
	}
	// plan -> truth needs no binding.
	if v, err := eng.TickBy(ctx, run.ID, "host"); err != nil || v.CurrentStage != StageTruth {
		t.Fatalf("plan->truth: %+v %v", v, err)
	}
	// truth -> implement requires a bound contract.
	if v, err := eng.TickBy(ctx, run.ID, "host"); err != nil || !v.Blocked || v.ReasonCode != "tree_binding_required" {
		t.Fatalf("truth->implement must require binding: %+v %v", v, err)
	}
	if _, err := eng.InstallRunBinding(InstallBindingOptions{
		RunID: run.ID, NodeID: "n", ScopeHash: strings.Repeat("b", 64),
		ContractFingerprint: strings.Repeat("a", 64), By: "owner",
	}); err != nil {
		t.Fatalf("install binding: %v", err)
	}
	if v, err := eng.TickBy(ctx, run.ID, "host"); err != nil || v.CurrentStage != StageImplement {
		t.Fatalf("truth->implement after binding: %+v %v", v, err)
	}
	// implement -> verify needs a passing verify gate bound to the binding.
	if v, err := eng.TickBy(ctx, run.ID, "host"); err != nil || !v.Blocked || v.ReasonCode != "tree_verify_gate_missing" {
		t.Fatalf("implement->verify must require a verify gate: %+v %v", v, err)
	}
	// A stale revision fails the compare-and-swap.
	if _, err := st.AdvanceTreeRun(run.ID, 999, StagePlan, StageTruth, "x"); err == nil {
		t.Fatal("stale runtime revision accepted")
	}
}

func TestTreeCompleteRequiresGateAndApproval(t *testing.T) {
	root := t.TempDir()
	st, err := store.Open(filepath.Join(t.TempDir(), "beacon.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	proj, err := st.Projects().Register(store.Project{RootPath: root, Name: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Projects().AddVersion(store.ProjectVersion{ProjectID: proj.ID, Version: "v0.0.1", DocsRoot: "docs/beacon/v0.0.1", IsCurrent: true}); err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(st)
	run, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, By: "host"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope, fp, cand := strings.Repeat("b", 64), strings.Repeat("a", 64), strings.Repeat("c", 64)

	mustTick := func(want string) {
		t.Helper()
		v, err := eng.TickBy(ctx, run.ID, "host")
		if err != nil || v.CurrentStage != want {
			t.Fatalf("tick to %s: %+v %v", want, v, err)
		}
	}

	mustTick(StageTruth)
	if _, err := eng.InstallRunBinding(InstallBindingOptions{RunID: run.ID, NodeID: "n", ScopeHash: scope, ContractFingerprint: fp, CandidateSHA256: cand, By: "owner"}); err != nil {
		t.Fatalf("bind: %v", err)
	}
	mustTick(StageImplement)

	// verify gate required
	if v, err := eng.TickBy(ctx, run.ID, "host"); err != nil || !v.Blocked || v.ReasonCode != "tree_verify_gate_missing" {
		t.Fatalf("verify gate required: %+v %v", v, err)
	}
	if _, err := eng.RecordTreeGate(RecordTreeGateOptions{RunID: run.ID, GateType: "verify", Verdict: "pass", By: "verifier"}); err != nil {
		t.Fatalf("record verify gate: %v", err)
	}
	mustTick(StageQA)

	// release gate required
	if v, err := eng.TickBy(ctx, run.ID, "host"); err != nil || !v.Blocked || v.ReasonCode != "tree_release_gate_missing" {
		t.Fatalf("release gate required: %+v %v", v, err)
	}
	// completing before release is refused
	if _, err := eng.CompleteTreeRun(run.ID, "human"); err == nil {
		t.Fatal("completed before release stage")
	}
	if _, err := eng.RecordTreeGate(RecordTreeGateOptions{RunID: run.ID, GateType: "release", Verdict: "pass", By: "verifier"}); err != nil {
		t.Fatalf("record release gate: %v", err)
	}
	mustTick(StageRelease)

	// approval required, then must match approver
	if _, err := eng.CompleteTreeRun(run.ID, "human"); err == nil {
		t.Fatal("completed without release approval")
	}
	if _, err := eng.RecordReleaseApproval(RecordReleaseApprovalOptions{RunID: run.ID, ApprovedBy: "human"}); err != nil {
		t.Fatalf("record approval: %v", err)
	}
	if _, err := eng.CompleteTreeRun(run.ID, "someone-else"); err == nil {
		t.Fatal("completed with a mismatched approver")
	}
	v, err := eng.CompleteTreeRun(run.ID, "human")
	if err != nil || v.Status != "completed" {
		t.Fatalf("complete: %+v %v", v, err)
	}
}
