package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/intenttree"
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

func hasReason(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestEvaluateTreeGateRejectsHashOnlyEvidence(t *testing.T) {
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
	ver, err := st.Projects().AddVersion(store.ProjectVersion{ProjectID: proj.ID, Version: "v0.0.1", DocsRoot: "docs/beacon/v0.0.1", IsCurrent: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := intenttree.TreeDir(root, ver.DocsRoot)
	verif := &intenttree.Verification{Type: "test", Spec: "go test ./..."}
	nodes := []intenttree.Node{
		{ID: "root", Kind: intenttree.KindIntent, Path: "root", Status: intenttree.StatusFrozen},
		{ID: "m", Kind: intenttree.KindModule, ParentID: "root", Path: "m", Status: intenttree.StatusFrozen},
		{ID: "f", Kind: intenttree.KindFeature, ParentID: "m", Path: "m/f", Status: intenttree.StatusFrozen},
		{ID: "t1", Kind: intenttree.KindTouchpoint, ParentID: "f", Path: "m/f/t1", Status: intenttree.StatusFrozen,
			ACs: []intenttree.AC{{ID: "a1", Text: "x"}}, Verification: verif},
	}
	write := func(ns []intenttree.Node) {
		idx := intenttree.Index{Schema: intenttree.Schema, Version: ver.Version, RootID: "root"}
		for i := range ns {
			n, err := intenttree.Stamp(ns[i])
			if err != nil {
				t.Fatal(err)
			}
			ns[i] = n
			if err := intenttree.WriteNode(dir, n); err != nil {
				t.Fatal(err)
			}
			idx.Nodes = append(idx.Nodes, intenttree.IndexEntry{ID: n.ID, ParentID: n.ParentID, Kind: n.Kind,
				Status: n.Status, Title: n.Title, Path: n.Path, Fingerprint: n.Fingerprint, FingerprintAlg: n.FingerprintAlg})
		}
		if err := intenttree.WriteIndex(dir, idx); err != nil {
			t.Fatal(err)
		}
	}
	write(nodes)
	eng := NewEngine(st)
	run, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, NodeID: "t1", By: "host"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.InstallRunBinding(InstallBindingOptions{RunID: run.ID, NodeID: "t1",
		ScopeHash: strings.Repeat("b", 64), ContractFingerprint: strings.Repeat("a", 64), By: "owner"}); err != nil {
		t.Fatal(err)
	}
	proof := filepath.Join(root, "proof.txt")
	if err := os.WriteFile(proof, []byte("evidence-v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := eng.RegisterScopedArtifact("node", "t1", "test_result", proof, "qa")
	if err != nil {
		t.Fatal(err)
	}
	for i := range nodes {
		if nodes[i].ID == "t1" {
			nodes[i].Status = intenttree.StatusVerified
			nodes[i].VerificationEvidence = &intenttree.EvidenceRef{ArtifactID: reg.Artifact.ID, ContentHash: reg.Artifact.ContentHash, By: "qa", At: "now"}
		}
	}
	write(nodes)
	// A registered artifact + hash is NOT the full capture-delivery chain; the
	// gate must replay the receipt and reject it.
	rec, err := eng.EvaluateTreeGate(run.ID, "verify", "host")
	if err != nil || rec.Verdict != "blocked" || !hasReason(rec.ReasonCodes, "tree_leaf_evidence_invalid:t1") {
		t.Fatalf("hash-only evidence must fail the full chain: %+v %v", rec, err)
	}
}

func TestEvaluateTreeGateConsumesAdoptionOnlyWhenUnchanged(t *testing.T) {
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
	ver, err := st.Projects().AddVersion(store.ProjectVersion{ProjectID: proj.ID, Version: "v0.0.1", DocsRoot: "docs/beacon/v0.0.1", IsCurrent: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := intenttree.TreeDir(root, ver.DocsRoot)
	verif := &intenttree.Verification{Type: "test", Spec: "go test ./..."}
	nodes := []intenttree.Node{
		{ID: "root", Kind: intenttree.KindIntent, Path: "root", Status: intenttree.StatusFrozen},
		{ID: "m", Kind: intenttree.KindModule, ParentID: "root", Path: "m", Status: intenttree.StatusFrozen},
		{ID: "f", Kind: intenttree.KindFeature, ParentID: "m", Path: "m/f", Status: intenttree.StatusFrozen},
		{ID: "t1", Kind: intenttree.KindTouchpoint, ParentID: "f", Path: "m/f/t1", Status: intenttree.StatusFrozen,
			ACs: []intenttree.AC{{ID: "a1", Text: "x"}}, Verification: verif},
	}
	write := func(ns []intenttree.Node) {
		idx := intenttree.Index{Schema: intenttree.Schema, Version: ver.Version, RootID: "root"}
		for i := range ns {
			n, err := intenttree.Stamp(ns[i])
			if err != nil {
				t.Fatal(err)
			}
			ns[i] = n
			if err := intenttree.WriteNode(dir, n); err != nil {
				t.Fatal(err)
			}
			idx.Nodes = append(idx.Nodes, intenttree.IndexEntry{ID: n.ID, ParentID: n.ParentID, Kind: n.Kind,
				Status: n.Status, Title: n.Title, Path: n.Path, Fingerprint: n.Fingerprint, FingerprintAlg: n.FingerprintAlg})
		}
		if err := intenttree.WriteIndex(dir, idx); err != nil {
			t.Fatal(err)
		}
	}
	write(nodes)
	// The leaf is NOT verified; production adoption covers it at its current contract.
	if _, err := intenttree.BuildAdoption(dir, ver.Version, "t1", "human", "prod-1", "", "", ""); err != nil {
		t.Fatalf("adopt: %v", err)
	}
	eng := NewEngine(st)
	run, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, NodeID: "t1", By: "host"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.InstallRunBinding(InstallBindingOptions{RunID: run.ID, NodeID: "t1",
		ScopeHash: strings.Repeat("b", 64), ContractFingerprint: strings.Repeat("a", 64), By: "owner"}); err != nil {
		t.Fatal(err)
	}
	rec, err := eng.EvaluateTreeGate(run.ID, "verify", "host")
	if err != nil || rec.Verdict != "pass" {
		t.Fatalf("unchanged adoption should satisfy the gate: %+v %v", rec, err)
	}

	// Changing the leaf contract invalidates the adoption; it must re-verify.
	nodes2 := nodes
	for i := range nodes2 {
		if nodes2[i].ID == "t1" {
			nodes2[i].ACs = append(nodes2[i].ACs, intenttree.AC{ID: "a2", Text: "changed"})
			nodes2[i].Fingerprint = ""
			nodes2[i].FingerprintAlg = ""
		}
	}
	write(nodes2)
	bad, err := eng.EvaluateTreeGate(run.ID, "verify", "host")
	if err != nil || bad.Verdict != "blocked" || !hasReason(bad.ReasonCodes, "tree_leaf_unverified:t1") {
		t.Fatalf("changed contract must not inherit adoption: %+v %v", bad, err)
	}
}

func TestCompleteTreeRejectsDefaultConfirmIdentity(t *testing.T) {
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
	if _, err := eng.Complete(run.ID, CompleteOptions{HumanConfirmed: true, ConfirmedBy: "cli"}); err == nil || !strings.Contains(err.Error(), "explicit --confirmed-by") {
		t.Fatalf("tree complete accepted the CLI default identity: %v", err)
	}
}

func TestAdvanceTreeRunConcurrentCAS(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "beacon.db")
	root := t.TempDir()
	s1, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s1.Close()
	proj, err := s1.Projects().Register(store.Project{RootPath: root, Name: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s1.Projects().AddVersion(store.ProjectVersion{ProjectID: proj.ID, Version: "v0.0.1", DocsRoot: "docs/beacon/v0.0.1", IsCurrent: true}); err != nil {
		t.Fatal(err)
	}
	run, err := NewEngine(s1).CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, By: "host"})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, s := range []*store.Store{s1, s2} {
		go func(s *store.Store) {
			<-start
			_, err := s.AdvanceTreeRun(run.ID, 0, StagePlan, StageTruth, "host")
			results <- err
		}(s)
	}
	close(start)
	var ok, conflict int
	for i := 0; i < 2; i++ {
		if err := <-results; err == nil {
			ok++
		} else if strings.Contains(err.Error(), "tree_runtime_revision_conflict") {
			conflict++
		} else {
			t.Fatalf("unexpected concurrent advance error: %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("want exactly one winner and one CAS conflict, got ok=%d conflict=%d", ok, conflict)
	}
	info, err := s1.Runs().GetTreeInfo(run.ID)
	if err != nil || info.RuntimeRevision != 1 {
		t.Fatalf("revision = %d, want 1: %v", info.RuntimeRevision, err)
	}
	stage, err := s1.Runs().LatestTreeStage(run.ID)
	if err != nil || stage != StageTruth {
		t.Fatalf("stage = %q, want %q: %v", stage, StageTruth, err)
	}
}

func TestEvaluateTreeGateConsumesCurrentRegression(t *testing.T) {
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
	ver, err := st.Projects().AddVersion(store.ProjectVersion{ProjectID: proj.ID, Version: "v0.0.1", DocsRoot: "docs/beacon/v0.0.1", IsCurrent: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := intenttree.TreeDir(root, ver.DocsRoot)
	verif := &intenttree.Verification{Type: "test", Spec: "go test ./..."}
	nodes := []intenttree.Node{
		{ID: "root", Kind: intenttree.KindIntent, Path: "root", Status: intenttree.StatusFrozen},
		{ID: "m", Kind: intenttree.KindModule, ParentID: "root", Path: "m", Status: intenttree.StatusFrozen},
		{ID: "f", Kind: intenttree.KindFeature, ParentID: "m", Path: "m/f", Status: intenttree.StatusFrozen},
		{ID: "t1", Kind: intenttree.KindTouchpoint, ParentID: "f", Path: "m/f/t1", Status: intenttree.StatusFrozen,
			ACs: []intenttree.AC{{ID: "a1", Text: "x"}}, Verification: verif},
	}
	write := func(ns []intenttree.Node) {
		idx := intenttree.Index{Schema: intenttree.Schema, Version: ver.Version, RootID: "root"}
		for i := range ns {
			n, err := intenttree.Stamp(ns[i])
			if err != nil {
				t.Fatal(err)
			}
			ns[i] = n
			if err := intenttree.WriteNode(dir, n); err != nil {
				t.Fatal(err)
			}
			idx.Nodes = append(idx.Nodes, intenttree.IndexEntry{ID: n.ID, ParentID: n.ParentID, Kind: n.Kind,
				Status: n.Status, Title: n.Title, Path: n.Path, Fingerprint: n.Fingerprint, FingerprintAlg: n.FingerprintAlg})
		}
		if err := intenttree.WriteIndex(dir, idx); err != nil {
			t.Fatal(err)
		}
	}
	write(nodes)
	hist := filepath.Join(root, "regression.log")
	if err := os.WriteFile(hist, []byte("regression ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := intenttree.BuildRegression(root, dir, ver.Version, "t1", hist, "qa"); err != nil {
		t.Fatalf("record regression: %v", err)
	}
	eng := NewEngine(st)
	run, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, NodeID: "t1", By: "host"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.InstallRunBinding(InstallBindingOptions{RunID: run.ID, NodeID: "t1",
		ScopeHash: strings.Repeat("b", 64), ContractFingerprint: strings.Repeat("a", 64), By: "owner"}); err != nil {
		t.Fatal(err)
	}
	rec, err := eng.EvaluateTreeGate(run.ID, "verify", "host")
	if err != nil || rec.Verdict != "pass" || !hasReason(rec.ReasonCodes, "current_regression_passed:t1") {
		t.Fatalf("regression should satisfy verify: %+v %v", rec, err)
	}
	// Tampering invalidates the regression artifact; the leaf must re-verify.
	if err := os.WriteFile(hist, []byte("tampered\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad, err := eng.EvaluateTreeGate(run.ID, "verify", "host")
	if err != nil || bad.Verdict != "blocked" || !hasReason(bad.ReasonCodes, "tree_leaf_unverified:t1") {
		t.Fatalf("tampered regression accepted: %+v %v", bad, err)
	}
}
