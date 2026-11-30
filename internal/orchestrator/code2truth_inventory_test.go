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
	inv := collectCode2TruthInventory(root)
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
