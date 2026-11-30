package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeArchFile(t *testing.T, nodeID string) string {
	t.Helper()
	m := map[string]any{
		"schema": "beacon-architecture-v1",
		"entities": []any{
			map[string]any{"id": "svc", "kind": "service", "name": "svc", "state": "observed"},
		},
		"relations": []any{},
		"mappings": []any{
			map[string]any{"entity_id": "svc", "node_id": nodeID, "state": "proposed"},
		},
	}
	raw, _ := json.Marshal(m)
	p := filepath.Join(t.TempDir(), "arch.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTruthArchitectureSetShow(t *testing.T) {
	proj := treeTestEnv(t)
	seedFreezeTree(t, proj, false)
	good := writeArchFile(t, "t1")
	if out := mustRun(t, "truth", "architecture", "set", "--project", proj, "--file", good, "--json"); out == "" {
		t.Fatal("empty set output")
	}
	show := parseDoc(t, mustRun(t, "truth", "architecture", "show", "--project", proj, "--json"))
	if findings, _ := show["findings"].([]any); len(findings) != 0 {
		t.Fatalf("unexpected findings: %v", show)
	}
	bad := writeArchFile(t, "missing-node")
	if _, err := runCLI(t, "truth", "architecture", "set", "--project", proj, "--file", bad, "--json"); err == nil {
		t.Fatal("architecture with a missing node accepted")
	}
}
