package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"beacon-go/internal/intenttree"
)

func TestVerifyMapRequiredFieldsMatchPlan(t *testing.T) {
	f := newVerifyMapFixture(t)
	doc := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--json"))
	for _, field := range ordersOf(doc)[0]["required_fields"].([]any) {
		t.Run(field.(string), func(t *testing.T) {
			e := f.entry()
			switch field {
			case "purpose":
				e["purpose"] = " "
			case "entry_points":
				e["entry_points"] = []any{}
			case "drive.steps":
				e["drive"] = map[string]any{"steps": []any{}}
			case "evidence.standards":
				e["evidence"] = map[string]any{"standards": []string{" "}}
			default:
				t.Fatalf("missing probe for required field %s", field)
			}
			path := f.write(t, []any{e}, f.fingerprint)
			out, err := runCLI(t, "verify", "map", "lint", "--project", f.proj, "--map", path, "--json")
			if err == nil || parseDoc(t, out)["state"] != "invalid" {
				t.Fatalf("lint accepted missing %s: %s %v", field, out, err)
			}
			plan := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--map", path, "--json"))
			if len(ordersOf(plan)) != 1 {
				t.Fatalf("invalid entry hides work: %v", plan)
			}
			if _, err := runCLI(t, "verify", "map", "record", "--project", f.proj, "--entry", writeJSON(t, e)); err == nil {
				t.Fatal("record accepted missing field")
			}
		})
	}
}

func TestVerifyMapExplicitCoverageBoundaries(t *testing.T) {
	f := newVerifyMapFixture(t)
	for _, ids := range [][]string{nil, {}, {" "}, {f.root}, {"n_missing"}, {f.leaf, f.leaf}} {
		e := f.entry()
		e["node_id"] = f.feature
		e["covered_touchpoints"] = ids
		if _, err := runCLI(t, "verify", "map", "record", "--project", f.proj, "--entry", writeJSON(t, e)); err == nil {
			t.Fatalf("accepted coverage %v", ids)
		}
	}
	other := parseDoc(t, mustRun(t, "plan", "apply", "--project", f.proj, "--node", f.feature, "--proposal", writeJSON(t, map[string]any{"children": []any{map[string]any{"kind": "touchpoint", "title": "Accept valid", "slug": "accept-valid", "acs": []any{map[string]any{"id": "AC-002", "text": "Valid accepted"}}, "verification": map[string]any{"type": "test", "spec": "go test"}}}}), "--json"))["nodes"].([]any)[0].(map[string]any)["id"].(string)
	e := f.entry()
	e["node_id"] = f.feature
	e["covered_touchpoints"] = []string{f.leaf}
	path := filepath.Join(t.TempDir(), "partial.json")
	doc := parseDoc(t, mustRun(t, "verify", "map", "record", "--project", f.proj, "--entry", writeJSON(t, e), "--out", path, "--json"))
	if doc["report"].(map[string]any)["state"] != "incomplete" {
		t.Fatalf("partial record should remain usable but incomplete: %v", doc)
	}
	plan := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--map", path, "--json"))
	if orders := ordersOf(plan); len(orders) != 1 || orders[0]["node_id"] != other {
		t.Fatalf("implicit feature coverage: %v", plan)
	}
	// A touchpoint entry is independent of its sibling's contract.
	leafPath := filepath.Join(t.TempDir(), "leaf.json")
	mustRun(t, "verify", "map", "record", "--project", f.proj, "--entry", writeJSON(t, f.entry()), "--out", leafPath, "--json")
	n, err := intenttree.ReadNode(f.dir, other)
	if err != nil {
		t.Fatal(err)
	}
	n.ACs[0].Text = "Reject valid input instead"
	n, err = intenttree.Stamp(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := intenttree.WriteNode(f.dir, n); err != nil {
		t.Fatal(err)
	}
	plan = parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--map", leafPath, "--json"))
	if orders := ordersOf(plan); len(orders) != 1 || orders[0]["node_id"] != other || orders[0]["reason"] != "missing_entry" {
		t.Fatalf("unrelated leaf was invalidated: %v", plan)
	}
}

func TestVerifyMapJSONBoundaries(t *testing.T) {
	f := newVerifyMapFixture(t)
	raw, _ := json.Marshal(f.entry())
	for name, body := range map[string]string{
		"duplicate":            `{"node_id":"bad","node_id":"` + f.leaf + `"}`,
		"nested-duplicate":     `{"drive":{"steps":[],"steps":[]}}`,
		"escaped-duplicate":    `{"node_id":"bad","node_\u0069d":"bad"}`,
		"case-alias-duplicate": `{"node_id":"bad","NODE_ID":"bad"}`,
		"unknown":              `{"drive":{"unknown":true}}`,
		"trailing":             string(raw) + ` {}`,
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "entry.json")
			if err := os.WriteFile(p, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := runCLI(t, "verify", "map", "record", "--project", f.proj, "--entry", p); err == nil {
				t.Fatal("entry parser accepted malformed input")
			}
			if err := os.WriteFile(p, []byte(`{"schema":"beacon-verify-map.v2","entries":[`+body+`]}`), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := runCLI(t, "verify", "map", "plan", "--project", f.proj, "--map", p); err == nil {
				t.Fatal("map parser accepted malformed input")
			}
		})
	}
}

func TestVerifyMapExecutionStatusDoesNotStale(t *testing.T) {
	f := newVerifyMapFixture(t)
	m := f.write(t, []any{f.entry()}, f.fingerprint)
	n, err := intenttree.ReadNode(f.dir, f.leaf)
	if err != nil {
		t.Fatal(err)
	}
	n.Status = intenttree.StatusVerified
	n, err = intenttree.Stamp(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := intenttree.WriteNode(f.dir, n); err != nil {
		t.Fatal(err)
	}
	doc := parseDoc(t, mustRun(t, "verify", "map", "lint", "--project", f.proj, "--map", m, "--strict", "--json"))
	if doc["state"] != "in_sync" {
		t.Fatalf("execution status affected recipe contract: %v", doc)
	}
}

func TestVerifyMapLegacyEntriesRequireExplicitRerecord(t *testing.T) {
	f := newVerifyMapFixture(t)
	e := f.entry()
	path := writeJSON(t, map[string]any{"schema": "beacon-verify-map.v1", "derived_from": f.fingerprint, "entries": []any{e}})
	doc := parseDoc(t, mustRun(t, "verify", "map", "lint", "--project", f.proj, "--map", path, "--json"))
	if doc["state"] != "stale" {
		t.Fatalf("legacy entry falsely certified: %v", doc)
	}
	feature := f.entry()
	feature["node_id"] = f.feature
	feature["covered_touchpoints"] = []string{f.leaf}
	doc = parseDoc(t, mustRun(t, "verify", "map", "record", "--project", f.proj, "--map", path, "--entry", writeJSON(t, feature), "--json"))
	if doc["report"].(map[string]any)["state"] != "stale" {
		t.Fatalf("legacy entry refreshed without recording: %v", doc)
	}
}

func TestVerifyMapEmptyTreeIsNotCoverage(t *testing.T) {
	proj := treeTestEnv(t)
	mustRun(t, "plan", "init", "--project", proj, "--title", "root", "--intent", "root", "--json")
	path := writeJSON(t, map[string]any{"schema": "beacon-verify-map.v2", "entries": []any{}})
	doc := parseDoc(t, mustRun(t, "verify", "map", "lint", "--project", proj, "--map", path, "--json"))
	if doc["state"] != "incomplete" {
		t.Fatalf("empty coverage reported usable: %v", doc)
	}
}

func TestVerifyMapAncestorContractChangesStaleEntry(t *testing.T) {
	f := newVerifyMapFixture(t)
	path := f.write(t, []any{f.entry()}, f.fingerprint)
	n, err := intenttree.ReadNode(f.dir, f.root)
	if err != nil {
		t.Fatal(err)
	}
	n.Intent = "Changed user goal"
	n, err = intenttree.Stamp(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := intenttree.WriteNode(f.dir, n); err != nil {
		t.Fatal(err)
	}
	doc := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--map", path, "--json"))
	if orders := ordersOf(doc); len(orders) != 1 || orders[0]["reason"] != "stale_entry" {
		t.Fatalf("ancestor contract ignored: %v", doc)
	}
}
