package orchestrator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCode2TruthInventoryRecordsSymlinksAndOversized(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc Hello(){}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "main.go"), filepath.Join(root, "link.go")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	big := filepath.Join(root, "big.go")
	if err := os.WriteFile(big, []byte("package main\n"+strings.Repeat("// padding\n", 60000)), 0o600); err != nil {
		t.Fatal(err)
	}
	inv := collectCode2TruthInventory(root, 500)
	for _, f := range inv.Files {
		if f.Path == "link.go" {
			t.Fatalf("symlink entered the inventory: %v", inv.Files)
		}
	}
	joined := strings.Join(inv.Skipped, ",")
	if !strings.Contains(joined, "symlink:link.go") {
		t.Fatalf("symlink not recorded as skipped: %v", inv.Skipped)
	}
	if len(inv.Oversized) != 1 || inv.Oversized[0] != "big.go" {
		t.Fatalf("oversized not recorded: %v", inv.Oversized)
	}
}

func TestSourceEpochChangesWithContent(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "main.go")
	if err := os.WriteFile(p, []byte("package main\nfunc A(){}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e1 := collectCode2TruthInventory(root, 500).SourceEpoch
	if e1 == "" {
		t.Fatal("empty source epoch")
	}
	if err := os.WriteFile(p, []byte("package main\nfunc A(){}\nfunc B(){}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e2 := collectCode2TruthInventory(root, 500).SourceEpoch
	if e1 == e2 {
		t.Fatalf("source epoch did not change after edit: %s", e1)
	}
}

func TestValidateIntakeCoverage(t *testing.T) {
	inv := Code2TruthInventory{Files: []Code2TruthFile{{Path: "a.go"}}}
	if err := validateIntakeCoverage(inv, []Code2TruthClaim{{ID: "C1", SourceRefs: []string{"a.go:1"}}}); err != nil {
		t.Fatalf("valid ref rejected: %v", err)
	}
	if err := validateIntakeCoverage(inv, []Code2TruthClaim{{ID: "C2", SourceRefs: []string{"b.go:1"}}}); err == nil {
		t.Fatal("non-inventoried source accepted")
	}
	if err := validateIntakeCoverage(inv, []Code2TruthClaim{{ID: "C3"}}); err == nil {
		t.Fatal("claim without refs accepted")
	}
}

func TestInventoryMaxFilesCapAndUnlimited(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.go", "b.go", "c.go"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package main\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	capped := collectCode2TruthInventory(root, 2)
	if !capped.Truncated || len(capped.Files) != 2 || capped.TotalCandidates != 3 {
		t.Fatalf("capped: truncated=%v files=%d total=%d", capped.Truncated, len(capped.Files), capped.TotalCandidates)
	}
	all := collectCode2TruthInventory(root, 0)
	if all.Truncated || len(all.Files) != 3 || all.TotalCandidates != 3 {
		t.Fatalf("unlimited: truncated=%v files=%d total=%d", all.Truncated, len(all.Files), all.TotalCandidates)
	}
}
