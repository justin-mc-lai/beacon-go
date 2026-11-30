package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyPackageWritesRefusedWhenCanonicalTreeExists(t *testing.T) {
	proj := treeTestEnv(t)
	mustRun(t, "plan", "init", "--project", proj, "--title", "root", "--intent", "root", "--json")
	for _, args := range [][]string{
		{"truth", "create", "--project", proj, "--slug", "legacy", "--json"},
		{"truth", "freeze", "--project", proj, "--feature", "legacy", "--json"},
		{"truth", "refreeze", "--project", proj, "--feature", "legacy", "--json"},
		{"change", "legacy", "--project", proj, "--feature", "legacy", "--summary", "x", "--json"},
	} {
		out, err := runCLI(t, args...)
		if err == nil || !strings.Contains(out+err.Error(), ReasonLegacyTreeConflict) {
			t.Fatalf("%v must be refused by the tree guard: %s %v", args, out, err)
		}
	}
	if _, err := os.Stat(filepath.Join(proj, "docs", "beacon", "v0.1.0", "features", "legacy", "truth.md")); !os.IsNotExist(err) {
		t.Fatalf("legacy package was written despite guard: %v", err)
	}
}
