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

func TestTreeGateIntegrity(t *testing.T) {
	root := t.TempDir()
	st, err := store.Open(filepath.Join(t.TempDir(), "gate.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p, err := st.Projects().Register(store.Project{RootPath: root, Name: "gate"})
	if err != nil {
		t.Fatal(err)
	}
	ver, err := st.Projects().AddVersion(store.ProjectVersion{ProjectID: p.ID, Version: "0.0.1", DocsRoot: "docs/beacon/0.0.1", IsCurrent: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := intenttree.TreeDir(root, ver.DocsRoot)
	n, err := intenttree.Stamp(intenttree.Node{ID: "leaf", ParentID: "f", Kind: intenttree.KindTouchpoint, Path: "m/f/leaf", Status: intenttree.StatusFrozen, ACs: []intenttree.AC{{ID: "ac", Text: "works"}}, Verification: &intenttree.Verification{Type: "test", Spec: "go test ./..."}})
	if err != nil {
		t.Fatal(err)
	}
	if err := intenttree.WriteNode(dir, n); err != nil {
		t.Fatal(err)
	}
	idx := intenttree.Index{Schema: intenttree.Schema, Version: ver.Version, RootID: "root"}
	for _, parent := range []intenttree.Node{{ID: "root", Kind: intenttree.KindIntent, Path: "root", Status: intenttree.StatusFrozen}, {ID: "m", ParentID: "root", Kind: intenttree.KindModule, Path: "m", Status: intenttree.StatusFrozen}, {ID: "f", ParentID: "m", Kind: intenttree.KindFeature, Path: "m/f", Status: intenttree.StatusFrozen}, n} {
		stamped, err := intenttree.Stamp(parent)
		if err != nil {
			t.Fatal(err)
		}
		if err := intenttree.WriteNode(dir, stamped); err != nil {
			t.Fatal(err)
		}
		idx.Nodes = append(idx.Nodes, intenttree.IndexEntry{ID: stamped.ID, ParentID: stamped.ParentID, Kind: stamped.Kind, Path: stamped.Path, Status: stamped.Status, Fingerprint: stamped.Fingerprint, FingerprintAlg: stamped.FingerprintAlg})
	}
	if err := intenttree.WriteIndex(dir, idx); err != nil {
		t.Fatal(err)
	}
	if _, err := intenttree.BuildAdoption(dir, ver.Version, n.ID, "human", "prod", "", "", ""); err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(st)
	run, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, NodeID: n.ID, By: "host"})
	if err != nil {
		t.Fatal(err)
	}
	contract, err := intenttree.BuildScopedContract(dir, n.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	scope, _ := contract.Hash()
	fp, _ := intenttree.ContractFingerprint(n)
	candidate, _ := intenttree.CaptureSourceHash(root)
	bind := func(cand, hash string) store.RunBinding {
		t.Helper()
		b, err := eng.InstallRunBinding(InstallBindingOptions{RunID: run.ID, NodeID: n.ID, ScopeHash: hash, ContractFingerprint: fp, CandidateSHA256: cand, By: "human"})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, cand := range []string{"", " ", strings.Repeat("a", 64)} {
		bind(cand, scope)
		g, err := eng.EvaluateTreeGate(run.ID, "verify", "host")
		if err != nil || g.Verdict != "blocked" || !hasReason(g.ReasonCodes, "tree_candidate_mismatch") {
			t.Fatalf("candidate %q accepted: %+v %v", cand, g, err)
		}
	}
	bind(candidate, strings.Repeat("b", 64))
	g, err := eng.EvaluateTreeGate(run.ID, "verify", "host")
	if err != nil || g.Verdict != "blocked" || !hasReason(g.ReasonCodes, "tree_binding_contract_mismatch") {
		t.Fatalf("wrong contract accepted: %+v %v", g, err)
	}
	b := bind(candidate, scope)
	if _, err := st.Gates().RecordTree(store.TreeGateRecord{RunID: run.ID, GateType: "verify", Verdict: "pass", ProjectVersionID: b.ProjectVersionID, ScopeHash: scope, CandidateSHA256: candidate, BindingGeneration: b.Generation}); err != nil {
		t.Fatal(err)
	}
	if ok, reason := eng.treeGatePasses(run.ID, "verify"); ok || reason != "tree_verify_gate_untrusted" {
		t.Fatalf("historical gate with valid current evidence accepted: %v %s", ok, reason)
	}
	for _, stage := range []string{StageTruth, StageImplement} {
		v, err := eng.TickBy(context.Background(), run.ID, "host")
		if err != nil || v.CurrentStage != stage {
			t.Fatalf("stage %s: %+v %v", stage, v, err)
		}
	}
	mustEval := func(typ string) {
		t.Helper()
		g, err := eng.EvaluateTreeGate(run.ID, typ, "host")
		if err != nil || g.Verdict != "pass" {
			t.Fatalf("evaluate %s: %+v %v", typ, g, err)
		}
	}
	mustEval("verify")
	if _, err := eng.TickBy(context.Background(), run.ID, "host"); err != nil {
		t.Fatal(err)
	}
	mustEval("release")
	if _, err := eng.TickBy(context.Background(), run.ID, "host"); err != nil {
		t.Fatal(err)
	}
	approval, err := eng.RecordReleaseApproval(RecordReleaseApprovalOptions{RunID: run.ID, ApprovedBy: "human"})
	if err != nil || approval.EvidenceSetHash == "" {
		t.Fatalf("approval: %+v %v", approval, err)
	}
	// Change evidence state without changing contract or source. Re-evaluation is
	// permitted, but the old approval must not authorize this new evidence set.
	n.Status = intenttree.StatusDelivered
	n.Fingerprint = ""
	n.FingerprintAlg = ""
	n, err = intenttree.Stamp(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := intenttree.WriteNode(dir, n); err != nil {
		t.Fatal(err)
	}
	mustEval("verify")
	mustEval("release")
	if _, err := eng.CompleteTreeRun(run.ID, "human"); err == nil {
		t.Fatal("old approval consumed after evidence changed")
	}
	rec, err := eng.Recovery(run.ID)
	if err != nil || rec.Approval.MatchesBinding || rec.Next.Action != RecoveryWaitForHuman {
		t.Fatalf("old approval reported current: %+v %v", rec, err)
	}
	before, _ := st.ListEventsByRun(run.ID)
	if _, err := eng.Recovery(run.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := st.ListEventsByRun(run.ID)
	if len(before) != len(after) {
		t.Fatal("recovery wrote events")
	}
	if err := os.WriteFile(filepath.Join(root, "source.go"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	rec, err = eng.Recovery(run.ID)
	if err != nil || rec.Next.Action != RecoverySatisfyEvidence || rec.Next.SafeToRetry {
		t.Fatalf("unsafe recovery: %+v %v", rec, err)
	}
}

func TestRecoveryNextPriorities(t *testing.T) {
	view := RunView{CurrentStage: StageRelease, Status: "running"}
	rec := Recovery{Evidence: TreeEval{Verdict: "blocked"}, Gates: []RecoveryGate{{GateType: "verify", Current: true}, {GateType: "release", Current: true}}, Approval: RecoveryApproval{Present: true, MatchesBinding: true}}
	next := recoveryNext(view, rec)
	if next.Action != RecoverySatisfyEvidence || next.SafeToRetry {
		t.Fatalf("stale evidence lost priority: %+v", next)
	}
	rec.Evidence.Verdict = "pass"
	rec.Gates[1].Current = false
	next = recoveryNext(view, rec)
	if next.Action != RecoveryEvaluateGate || !next.SafeToRetry {
		t.Fatalf("missing release gate: %+v", next)
	}
	view.Status = "completed"
	if next = recoveryNext(view, rec); next.Action != RecoveryNone {
		t.Fatalf("completed run got work: %+v", next)
	}
}
