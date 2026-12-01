package cli

import (
	"beacon-go/internal/intenttree"
	"strings"
	"testing"
)

func TestAuditMapChild(t *testing.T) {
	f := newVerifyMapFixture(t)
	m := f.write(t, []any{f.entry()}, f.fingerprint)
	n, err := intenttree.ReadNode(f.dir, f.leaf)
	if err != nil {
		t.Fatal(err)
	}
	n.ACs[0].Text = "NEW CONTRACT: accept empty input"
	n, err = intenttree.Stamp(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := intenttree.WriteNode(f.dir, n); err != nil {
		t.Fatal(err)
	}
	doc := parseDoc(t, auditMapLint(t, f.proj, m))
	t.Logf("changed child AC: %v", doc)
	if doc["state"] == "in_sync" {
		t.Error("child drift missed")
	}
	e := f.entry()
	e["node_id"] = f.feature
	e["covered_touchpoints"] = []string{f.leaf}
	recorded := parseDoc(t, mustRun(t, "verify", "map", "record", "--project", f.proj, "--map", m, "--entry", writeJSON(t, e), "--json"))
	if recorded["report"].(map[string]any)["state"] != "stale" {
		t.Fatalf("changed child restamped by another entry: %v", recorded)
	}
}
func TestAuditRecord(t *testing.T) {
	f := newVerifyMapFixture(t)
	m := f.write(t, []any{f.entry()}, strings.Repeat("0", 64))
	entry := f.entry()
	entry["node_id"] = f.feature
	entry["covered_touchpoints"] = []string{f.leaf}
	doc := parseDoc(t, mustRun(t, "verify", "map", "record", "--project", f.proj, "--map", m, "--entry", writeJSON(t, entry), "--json"))
	t.Logf("retained stale leaf: %v", doc["report"])
	if doc["report"].(map[string]any)["state"] == "in_sync" {
		t.Error("stale entry restamped")
	}
}
func TestAuditFeature(t *testing.T) {
	f := newVerifyMapFixture(t)
	e := map[string]any{"node_id": f.feature, "purpose": "unrelated behavior", "drive": map[string]any{"steps": []any{map[string]any{"command": "echo unrelated", "expected": "unrelated"}}}}
	m := f.write(t, []any{e}, f.fingerprint)
	doc := parseDoc(t, auditMapLint(t, f.proj, m))
	plan := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--map", m, "--json"))
	t.Logf("lint=%v plan=%v", doc, plan)
	if doc["state"] == "in_sync" {
		t.Error("feature falsely covers leaf")
	}
}

func auditMapLint(t *testing.T, project, path string) string {
	t.Helper()
	out, _ := runCLI(t, "verify", "map", "lint", "--project", project, "--map", path, "--json")
	return out
}
