package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlanInitializeCLI(t *testing.T) {
	proj := treeTestEnv(t)
	if err := os.WriteFile(filepath.Join(proj, "go.mod"), []byte("module demo\n\ngo 1.23\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "main.go"), []byte("package main\n\nfunc Hello() string { return \"hi\" }\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	arch := filepath.Join(t.TempDir(), "arch.json")
	if err := os.WriteFile(arch, []byte(`{"schema":"beacon-architecture-v1","entities":[{"id":"svc","kind":"service","name":"svc","state":"observed"}],"relations":[],"mappings":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out := parseDoc(t, mustRun(t, "plan", "initialize", "--project", proj, "--feature", "demo", "--target", proj, "--architecture-file", arch, "--by", "host", "--json"))
	steps, _ := out["steps"].([]any)
	status := map[string]string{}
	for _, s := range steps {
		sm := s.(map[string]any)
		status[sm["name"].(string)] = sm["status"].(string)
	}
	if status["intake"] != "done" || status["architecture"] != "done" || status["candidate_tree"] != "pending" {
		t.Fatalf("steps: %v", status)
	}
	// Re-run is idempotent.
	mustRun(t, "plan", "initialize", "--project", proj, "--feature", "demo", "--target", proj, "--by", "host", "--json")

	// local-only keeps the SDD state out of git and flips the project mode.
	mustRun(t, "plan", "initialize", "--project", proj, "--feature", "demo", "--target", proj, "--by", "host", "--local-only", "--json")
	if !localOnlyMode(proj) {
		t.Fatal("local-only mode not set")
	}
}
