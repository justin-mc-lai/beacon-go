package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/verifymap"
)

type verifyMapFixture struct {
	proj, dir, root, feature, leaf, fingerprint string
}

func newVerifyMapFixture(t *testing.T) verifyMapFixture {
	t.Helper()
	proj := treeTestEnv(t)
	mustRun(t, "plan", "init", "--project", proj, "--title", "root", "--intent", "root", "--json")
	root := parseDoc(t, mustRun(t, "plan", "tree", "--project", proj, "--json"))["root_id"].(string)
	apply := func(parent string, child map[string]any) string {
		t.Helper()
		doc := parseDoc(t, mustRun(t, "plan", "apply", "--project", proj, "--node", parent, "--proposal",
			writeJSON(t, map[string]any{"children": []any{child}}), "--json"))
		return doc["nodes"].([]any)[0].(map[string]any)["id"].(string)
	}
	module := apply(root, map[string]any{"kind": "module", "title": "Messages"})
	feature := apply(module, map[string]any{"kind": "feature", "title": "Accept messages"})
	leaf := apply(feature, map[string]any{
		"kind": "touchpoint", "title": "Reject empty messages", "slug": "reject-empty",
		"acs":          []any{map[string]any{"id": "AC-001", "text": "Empty input is rejected"}},
		"verification": map[string]any{"type": "test", "spec": "go test ./... -run TestAccept"},
	})
	dir := filepath.Join(proj, "docs", "beacon", "v0.1.0", "tree")
	doc, err := verifymap.Plan(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	fp := doc.TreeContractFingerprint
	return verifyMapFixture{proj: proj, dir: dir, root: root, feature: feature, leaf: leaf, fingerprint: fp}
}

func (f verifyMapFixture) entry() map[string]any {
	entry := map[string]any{
		"node_id": f.leaf,
		"purpose": "An empty message is rejected before it reaches the store.",
		"sub_features": []any{
			map[string]any{"id": "reject-empty", "statement": "Empty input shows the validation error."},
		},
		"entry_points": []any{map[string]any{"surface": "cli", "path": "messages send"}},
		"drive": map[string]any{
			"harness":       "go test",
			"preconditions": []any{"an empty message body"},
			"steps": []any{map[string]any{
				"action": "send an empty message", "command": "go test ./... -run TestAccept", "expected": "exit 1 and the validation error",
			}},
		},
		"evidence": map[string]any{
			"standards": []any{"capture the action and the resulting state"},
			"artifacts": []any{map[string]any{"kind": "stdout", "path": "artifacts/reject-empty.log", "required": true}},
		},
		"gotchas": []any{"the seed body is shared with the accept case"},
	}
	raw, _ := json.Marshal(entry)
	var typed verifymap.Entry
	_ = json.Unmarshal(raw, &typed)
	result, err := verifymap.Record(f.proj, f.dir, nil, typed)
	if err != nil {
		panic(err)
	}
	entry["derived_from"] = result.Map.Entries[0].DerivedFrom
	return entry

}

func (f verifyMapFixture) write(t *testing.T, entries []any, derivedFrom string) string {
	t.Helper()
	if derivedFrom != f.fingerprint {
		for _, e := range entries {
			e.(map[string]any)["derived_from"] = derivedFrom
		}
	}
	raw, err := json.Marshal(map[string]any{
		"schema": "beacon-verify-map.v2", "version": "v0.1.0",
		"derived_from": derivedFrom, "entries": entries,
	})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "map.json")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVerifyMapLintInSyncOnACompleteMap(t *testing.T) {
	f := newVerifyMapFixture(t)
	mapPath := f.write(t, []any{f.entry()}, f.fingerprint)
	doc := parseDoc(t, mustRun(t, "verify", "map", "lint", "--project", f.proj, "--map", mapPath, "--json"))
	if doc["state"] != "in_sync" {
		t.Fatalf("complete map must be in_sync: %v", doc)
	}
	if doc["covered_touchpoints"] != float64(1) || doc["touchpoints"] != float64(1) {
		t.Fatalf("coverage: %v", doc)
	}
}

func TestVerifyMapLintStates(t *testing.T) {
	f := newVerifyMapFixture(t)
	broken := f.entry()
	broken["drive"] = map[string]any{"steps": []any{map[string]any{"command": "go test", "expected": ""}}}
	absolute := f.entry()
	absolute["evidence"] = map[string]any{"standards": []string{"capture output"}, "artifacts": []any{map[string]any{"kind": "stdout", "path": "/tmp/x.log"}}}
	runtime := f.entry()
	runtime["evidence"] = map[string]any{"artifacts": []any{map[string]any{"kind": "stdout", "path": ".beacon/x.log"}}}
	blank := f.entry()
	blank["purpose"] = " "

	cases := []struct {
		name     string
		entries  []any
		derived  string
		state    string
		wantCode string
		fails    bool
	}{
		{"stale", []any{f.entry()}, strings.Repeat("0", 64), "stale", "verify_map_derived_stale", false},
		{"incomplete", nil, f.fingerprint, "incomplete", "verify_map_coverage_missing", false},
		{"orphan", []any{map[string]any{"node_id": "n_missing", "purpose": "x", "drive": map[string]any{"steps": []any{map[string]any{"command": "x", "expected": "y"}}}}}, f.fingerprint, "orphan", "verify_map_node_missing", true},
		{"invalid-step", []any{broken}, f.fingerprint, "invalid", "verify_map_step_invalid", true},
		{"invalid-absolute-artifact", []any{absolute}, f.fingerprint, "invalid", "verify_map_artifact_invalid", true},
		{"invalid-runtime-artifact", []any{runtime}, f.fingerprint, "invalid", "verify_map_artifact_invalid", true},
		{"invalid-blank-purpose", []any{blank}, f.fingerprint, "invalid", "verify_map_entry_invalid", true},
		{"invalid-duplicate", []any{f.entry(), f.entry()}, f.fingerprint, "invalid", "verify_map_duplicate_node", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mapPath := f.write(t, tc.entries, tc.derived)
			out, err := runCLI(t, "verify", "map", "lint", "--project", f.proj, "--map", mapPath, "--json")
			doc := parseDoc(t, out)
			if doc["state"] != tc.state {
				t.Fatalf("state = %v, want %s (%v)", doc["state"], tc.state, doc)
			}
			if !findingsContain(doc, tc.wantCode) {
				t.Fatalf("missing finding %s: %v", tc.wantCode, doc["findings"])
			}
			if tc.fails && err == nil {
				t.Fatalf("%s must fail the command", tc.name)
			}
			if !tc.fails && err != nil {
				t.Fatalf("%s must stay reportable: %v", tc.name, err)
			}
		})
	}
}

func TestVerifyMapLintStrictAndDefaultPath(t *testing.T) {
	f := newVerifyMapFixture(t)
	mapPath := f.write(t, []any{f.entry()}, strings.Repeat("1", 64))
	if _, err := runCLI(t, "verify", "map", "lint", "--project", f.proj, "--map", mapPath, "--strict"); err == nil ||
		!strings.Contains(err.Error(), "verify_map_derived_stale") {
		t.Fatalf("--strict must fail a stale map: %v", err)
	}
	def := filepath.Join(f.proj, "docs", "beacon", "v0.1.0", "verifymap")
	if err := os.MkdirAll(def, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{
		"schema": "beacon-verify-map.v2", "version": "v0.1.0",
		"derived_from": f.fingerprint, "entries": []any{f.entry()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(def, "map.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	doc := parseDoc(t, mustRun(t, "verify", "map", "lint", "--project", f.proj, "--json"))
	if doc["state"] != "in_sync" {
		t.Fatalf("default map path: %v", doc)
	}
	if _, err := runCLI(t, "verify", "map", "lint", "--project", f.proj, "--map", filepath.Join(t.TempDir(), "absent.json")); err == nil {
		t.Fatal("a missing map must fail")
	}
}

func TestVerifyMapLoadRejectsUnknownFields(t *testing.T) {
	f := newVerifyMapFixture(t)
	raw, err := json.Marshal(map[string]any{
		"schema": "beacon-verify-map.v2", "derived_from": f.fingerprint,
		"entries": []any{}, "extra": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "map.json")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "verify", "map", "lint", "--project", f.proj, "--map", p); err == nil {
		t.Fatal("unknown top-level field accepted")
	}
}

func TestVerifyMapRecordFoldsAndRederives(t *testing.T) {
	f := newVerifyMapFixture(t)
	entryPath := filepath.Join(t.TempDir(), "entry.json")
	raw, err := json.Marshal(f.entry())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entryPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	// A stale map must not survive the fold: derived_from is recomputed.
	stale := f.write(t, []any{}, strings.Repeat("3", 64))
	out := filepath.Join(t.TempDir(), "map.json")
	doc := parseDoc(t, mustRun(t, "verify", "map", "record", "--project", f.proj,
		"--map", stale, "--entry", entryPath, "--out", out, "--json"))
	folded := doc["map"].(map[string]any)
	if folded["derived_from"] != f.fingerprint {
		t.Fatalf("derived_from was not re-derived: %v", folded)
	}
	if len(folded["entries"].([]any)) != 1 {
		t.Fatalf("entry not folded in: %v", folded)
	}
	if doc["report"].(map[string]any)["state"] != "in_sync" {
		t.Fatalf("folded map should lint in_sync: %v", doc["report"])
	}
	// The written map is the artifact a host keeps; it must lint clean.
	if got := parseDoc(t, mustRun(t, "verify", "map", "lint", "--project", f.proj, "--map", out, "--json")); got["state"] != "in_sync" {
		t.Fatalf("written map does not lint: %v", got)
	}
	// Recording the same node again replaces instead of duplicating.
	again := parseDoc(t, mustRun(t, "verify", "map", "record", "--project", f.proj,
		"--map", out, "--entry", entryPath, "--json"))
	if n := len(again["map"].(map[string]any)["entries"].([]any)); n != 1 {
		t.Fatalf("record duplicated the entry: %d", n)
	}
}

func TestVerifyMapRecordRefusesBadEntries(t *testing.T) {
	f := newVerifyMapFixture(t)
	blank := f.entry()
	blank["purpose"] = " "
	absolute := f.entry()
	absolute["evidence"] = map[string]any{"standards": []string{"capture output"}, "artifacts": []any{map[string]any{"kind": "stdout", "path": "../escape.log"}}}
	unknown := f.entry()
	unknown["notes"] = "not part of the schema"
	missingNode := f.entry()
	missingNode["node_id"] = "n_missing"
	wrongKind := f.entry()
	wrongKind["node_id"] = f.root

	cases := []struct {
		name string
		body any
		code string
	}{
		{"blank-purpose", blank, "verify_map_entry_invalid"},
		{"escaping-artifact", absolute, "verify_map_artifact_invalid"},
		{"unknown-field", unknown, "verify_map_entry_invalid"},
		{"missing-node", missingNode, "verify_map_node_missing"},
		{"wrong-kind", wrongKind, "verify_map_kind_invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "entry.json")
			raw, err := json.Marshal(tc.body)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "map.json")
			if _, err := runCLI(t, "verify", "map", "record", "--project", f.proj, "--entry", p, "--out", out); err == nil ||
				!strings.Contains(err.Error(), tc.code) {
				t.Fatalf("want %s, got %v", tc.code, err)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("a refused entry still wrote a map")
			}
		})
	}
	// Valid input without --out stays in memory.
	if _, err := os.Stat(filepath.Join(f.proj, "docs/beacon/v0.1.0/verifymap/map.json")); !os.IsNotExist(err) {
		t.Fatal("record wrote the default map without --out")
	}
}

func findingsContain(doc map[string]any, code string) bool {
	raw, _ := doc["findings"].([]any)
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok && m["code"] == code {
			return true
		}
	}
	return false
}

func ordersOf(doc map[string]any) []map[string]any {
	raw, _ := doc["orders"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestVerifyMapPlanWithoutAnyMap(t *testing.T) {
	f := newVerifyMapFixture(t)
	doc := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--json"))
	if doc["state"] != "incomplete" || doc["touchpoints"] != float64(1) || doc["covered_touchpoints"] != float64(0) {
		t.Fatalf("unplanned tree: %v", doc)
	}
	orders := ordersOf(doc)
	if len(orders) != 1 {
		t.Fatalf("want one order: %v", orders)
	}
	o := orders[0]
	if o["node_id"] != f.leaf || o["reason"] != "missing_entry" || o["kind"] != "touchpoint" {
		t.Fatalf("order identity: %v", o)
	}
	acs, _ := o["acs"].([]any)
	if len(acs) != 1 || !strings.Contains(acs[0].(string), "AC-001") {
		t.Fatalf("order must carry the acceptance criterion: %v", o)
	}
	if o["verification"] == "" || o["verification"] == nil {
		t.Fatalf("order must carry the frozen verification spec: %v", o)
	}
	fields, _ := o["required_fields"].([]any)
	if len(fields) == 0 {
		t.Fatalf("order must name the map fields to fill: %v", o)
	}
}

func TestVerifyMapPlanCoversAndGoesStale(t *testing.T) {
	f := newVerifyMapFixture(t)
	fresh := f.write(t, []any{f.entry()}, f.fingerprint)
	doc := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--map", fresh, "--json"))
	if doc["state"] != "in_sync" || len(ordersOf(doc)) != 0 {
		t.Fatalf("covered map must produce no orders: %v", doc)
	}
	if doc["covered_touchpoints"] != float64(1) {
		t.Fatalf("coverage: %v", doc)
	}

	// A feature-level entry covers its subtree without repeating each leaf.
	featureEntry := f.entry()
	featureEntry["node_id"] = f.feature
	featureEntry["covered_touchpoints"] = []string{f.leaf}
	raw, _ := json.Marshal(featureEntry)
	var typed verifymap.Entry
	_ = json.Unmarshal(raw, &typed)
	res, err := verifymap.Record(f.proj, f.dir, nil, typed)
	if err != nil {
		t.Fatal(err)
	}
	featureEntry["derived_from"] = res.Map.Entries[0].DerivedFrom
	covered := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj,
		"--map", f.write(t, []any{featureEntry}, f.fingerprint), "--json"))
	if covered["covered_touchpoints"] != float64(1) || len(ordersOf(covered)) != 0 {
		t.Fatalf("feature entry must cover its leaves: %v", covered)
	}

	stale := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj,
		"--map", f.write(t, []any{f.entry()}, strings.Repeat("2", 64)), "--json"))
	if stale["state"] != "stale" {
		t.Fatalf("stale derivation: %v", stale)
	}
	orders := ordersOf(stale)
	if len(orders) != 1 || orders[0]["reason"] != "stale_entry" {
		t.Fatalf("stale map must ask for the entry again: %v", orders)
	}
	if stale["map_derived_from"] != strings.Repeat("2", 64) {
		t.Fatalf("map fingerprint must be reported: %v", stale)
	}
}

func TestVerifyMapPlanWritesWorkOrders(t *testing.T) {
	f := newVerifyMapFixture(t)
	out := filepath.Join(t.TempDir(), "orders.json")
	mustRun(t, "verify", "map", "plan", "--project", f.proj, "--out", out)
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Schema string           `json:"schema"`
		Orders []map[string]any `json:"orders"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Schema != "beacon-verify-map-plan.v1" || len(doc.Orders) != 1 {
		t.Fatalf("written plan: %s", raw)
	}
}
