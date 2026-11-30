package orchestrator

import (
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/store"
)

func TestCreateInvestigationRunAndBind(t *testing.T) {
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
	eng := NewEngine(st)

	run, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, NodeID: "n", By: "host", Utterance: "look at refunds"})
	if err != nil {
		t.Fatalf("create investigation run: %v", err)
	}
	if run.Origin != "tree" || run.ProjectVersionID != ver.ID || run.ContractFingerprint != "" || run.ScopeHash != "" {
		t.Fatalf("run is not an unbound tree run: %+v", run)
	}

	b, err := eng.InstallRunBinding(InstallBindingOptions{
		RunID: run.ID, NodeID: "n", ScopeHash: strings.Repeat("b", 64),
		ContractFingerprint: strings.Repeat("a", 64), By: "owner",
	})
	if err != nil {
		t.Fatalf("install binding: %v", err)
	}
	if b.Generation != 1 {
		t.Fatalf("generation = %d, want 1", b.Generation)
	}
	if _, err := eng.CreateInvestigationRun(InvestigationRunOptions{ProjectRoot: root, Version: "latest"}); err == nil {
		t.Fatal("implicit latest version accepted")
	}
}
