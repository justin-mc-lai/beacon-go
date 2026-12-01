package orchestrator

import (
	"beacon-go/internal/intenttree"
	"beacon-go/internal/store"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditHistoricalPassAcceptedWithoutTree(t *testing.T) {
	root := t.TempDir()
	st, err := store.Open(filepath.Join(t.TempDir(), "audit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	proj, err := st.Projects().Register(store.Project{RootPath: root, Name: "audit"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Projects().AddVersion(store.ProjectVersion{ProjectID: proj.ID, Version: "0.0.1", DocsRoot: "docs/beacon/0.0.1", IsCurrent: true})
	if err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(st)
	run, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, By: "host"})
	if err != nil {
		t.Fatal(err)
	}
	eng.TickBy(context.Background(), run.ID, "host")
	b, err := eng.InstallRunBinding(InstallBindingOptions{RunID: run.ID, NodeID: "missing", ScopeHash: strings.Repeat("b", 64), ContractFingerprint: strings.Repeat("a", 64), By: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	eng.TickBy(context.Background(), run.ID, "host")
	g, err := st.Gates().RecordTree(store.TreeGateRecord{RunID: run.ID, GateType: "verify", Verdict: "pass", ProjectVersionID: b.ProjectVersionID, ScopeHash: b.ScopeHash, BindingGeneration: b.Generation})
	if err != nil {
		t.Fatal(err)
	}
	v, err := eng.TickBy(context.Background(), run.ID, "host")
	if err != nil || !v.Blocked || v.CurrentStage == StageQA {
		t.Fatalf("%+v %v", v, err)
	}
	t.Logf("historical gate refused: gate=%s stage=%s", g.ID, v.CurrentStage)
}

func TestAuditRegressionEmptyArtifactAndChangedSource(t *testing.T) {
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
	if err := os.WriteFile(hist, []byte(""), 0o600); err != nil {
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
	contract, err := intenttree.BuildScopedContract(dir, "t1", "")
	if err != nil {
		t.Fatal(err)
	}
	scope, _ := contract.Hash()
	candidate, err := intenttree.CaptureSourceHash(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.InstallRunBinding(InstallBindingOptions{RunID: run.ID, NodeID: "t1",
		ScopeHash: scope, ContractFingerprint: contract.Nodes[0].ContractFingerprint, CandidateSHA256: candidate, By: "owner"}); err != nil {
		t.Fatal(err)
	}
	rec, err := eng.EvaluateTreeGate(run.ID, "verify", "host")
	if err != nil || rec.Verdict != "blocked" {
		t.Fatalf("untrusted regression must not satisfy verify: %+v %v", rec, err)
	}
	if err := os.WriteFile(filepath.Join(root, "broken.go"), []byte("not valid Go source"), 0600); err != nil {
		t.Fatal(err)
	}
	rec, err = eng.EvaluateTreeGate(run.ID, "verify", "host")
	if err != nil || rec.Verdict != "blocked" {
		t.Fatalf("%+v %v", rec, err)
	}
	t.Logf("EMPTY regression artifact plus CHANGED invalid source accepted: %+v", rec)
}
