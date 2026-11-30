package intenttree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegressionRecordAndCoverage(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs/beacon/v0.0.1/tree")
	writeScopedTree(t, dir, baseScopedNodes())
	artifact := filepath.Join(root, "regression.log")
	if err := os.WriteFile(artifact, []byte("ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, err := BuildRegression(root, dir, "v0.0.1", "t1", artifact, "qa")
	if err != nil {
		t.Fatalf("build regression: %v", err)
	}
	cov, err := ActiveRegressionCoverage(dir)
	if err != nil || cov["t1"].ID != rec.ID {
		t.Fatalf("coverage: %+v %v", cov, err)
	}
	// Append-only.
	rec.RecordedBy = "other"
	if _, err := WriteRegression(dir, rec); err == nil {
		t.Fatal("overwriting a regression record accepted")
	}
	// Missing / outside artifacts and draft nodes are refused.
	if _, err := BuildRegression(root, dir, "v0.0.1", "t1", filepath.Join(root, "nope.log"), "qa"); err == nil {
		t.Fatal("missing artifact accepted")
	}
	outside := filepath.Join(t.TempDir(), "x.log")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildRegression(root, dir, "v0.0.1", "t1", outside, "qa"); err == nil {
		t.Fatal("artifact outside the project accepted")
	}
	if _, err := BuildRegression(root, dir, "v0.0.1", "dm", artifact, "qa"); err == nil {
		t.Fatal("regression on a draft node accepted")
	}
}
