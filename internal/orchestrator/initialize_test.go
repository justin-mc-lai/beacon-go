package orchestrator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/store"
)

func TestInitializeProjectResumable(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module demo\n\ngo 1.23\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc Hello() string { return \"hi\" }\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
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
	arch := filepath.Join(t.TempDir(), "arch.json")
	if err := os.WriteFile(arch, []byte(`{"schema":"beacon-architecture-v1","entities":[{"id":"svc","kind":"service","name":"svc","state":"observed"}],"relations":[],"mappings":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(st)

	step := func(m InitManifest, name string) InitStep {
		for _, s := range m.Steps {
			if s.Name == name {
				return s
			}
		}
		t.Fatalf("missing step %s: %+v", name, m.Steps)
		return InitStep{}
	}

	m, err := eng.InitializeProject(InitializeOptions{ProjectRoot: root, Feature: "demo", Target: root, ArchitectureFile: arch, By: "host"})
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if step(m, "intake").Status != "done" || step(m, "architecture").Status != "done" {
		t.Fatalf("intake/architecture not done: %+v", m.Steps)
	}
	if step(m, "candidate_tree").Status != "pending" {
		t.Fatalf("candidate tree must stay pending: %+v", m.Steps)
	}
	if _, err := os.Stat(filepath.Join(root, ".beacon", "init", "demo", "manifest.json")); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}

	// Adoption without a tree is reported pending, not fabricated.
	m2, err := eng.InitializeProject(InitializeOptions{ProjectRoot: root, Feature: "demo", Target: root, ArchitectureFile: arch, Adopt: true, By: "human"})
	if err != nil {
		t.Fatalf("initialize adopt: %v", err)
	}
	if d := step(m2, "adoption").Detail; !strings.Contains(d, "needs_tree") {
		t.Fatalf("adoption without tree: %q", d)
	}

	// Idempotent re-run: intake is reused, no error.
	m3, err := eng.InitializeProject(InitializeOptions{ProjectRoot: root, Feature: "demo", Target: root, ArchitectureFile: arch, By: "host"})
	if err != nil {
		t.Fatalf("re-initialize: %v", err)
	}
	if step(m3, "intake").Status != "done" {
		t.Fatalf("intake not reused: %+v", m3.Steps)
	}
	if m3.SourceSig == "" {
		t.Fatal("manifest missing source_sig")
	}

	// A source change must change the signature (intake re-runs, not reused).
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc Hello() string { return \"changed\" }\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m4, err := eng.InitializeProject(InitializeOptions{ProjectRoot: root, Feature: "demo", Target: root, ArchitectureFile: arch, By: "host"})
	if err != nil {
		t.Fatalf("re-initialize after source change: %v", err)
	}
	if m4.SourceSig == m3.SourceSig {
		t.Fatal("source signature did not change after edit")
	}
	if step(m4, "intake").Status != "done" {
		t.Fatalf("intake not re-run after drift: %+v", m4.Steps)
	}
}
