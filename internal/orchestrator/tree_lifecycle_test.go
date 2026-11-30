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
	// implement -> verify is gated by T3c, with a precise reason.
	if v, err := eng.TickBy(ctx, run.ID, "host"); err != nil || !v.Blocked || v.ReasonCode != "tree_verify_gate_not_supported" {
		t.Fatalf("implement->verify must defer to T3c: %+v %v", v, err)
	}
	// A stale revision fails the compare-and-swap.
	if _, err := st.AdvanceTreeRun(run.ID, 999, StagePlan, StageTruth, "x"); err == nil {
		t.Fatal("stale runtime revision accepted")
	}
}
