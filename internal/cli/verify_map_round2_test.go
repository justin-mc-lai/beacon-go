package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyMapIdentityAndCoverageBindSource(t *testing.T) {
	f := newVerifyMapFixture(t)
	for _, mutation := range []string{"identity", "coverage"} {
		t.Run(mutation, func(t *testing.T) {
			e := f.entry()
			if mutation == "identity" {
				e["node_id"] = f.feature
			}
			e["covered_touchpoints"] = []string{f.leaf}
			p := f.write(t, []any{e}, f.fingerprint)
			out, err := runCLI(t, "verify", "map", "lint", "--project", f.proj, "--map", p, "--strict", "--json")
			if err == nil || parseDoc(t, out)["state"] != "stale" {
				t.Fatalf("reused source accepted after %s change: %s %v", mutation, out, err)
			}
			plan := parseDoc(t, mustRun(t, "verify", "map", "plan", "--project", f.proj, "--map", p, "--json"))
			if orders := ordersOf(plan); len(orders) != 1 || orders[0]["reason"] != "stale_entry" {
				t.Fatalf("source reuse hid work: %v", plan)
			}
			mustRun(t, "verify", "map", "record", "--project", f.proj, "--map", p, "--entry", writeJSON(t, e), "--out", p)
			mustRun(t, "verify", "map", "lint", "--project", f.proj, "--map", p, "--strict")
		})
	}
}

func TestVerifyMapRecordRejectsInvalidMergeWithoutWriting(t *testing.T) {
	f := newVerifyMapFixture(t)
	for _, kind := range []string{"legacy-feature", "invalid", "orphan"} {
		for _, target := range []string{"new", "overwrite", "in-place"} {
			t.Run(kind+"/"+target, func(t *testing.T) {
				retained := f.entry()
				retained["node_id"] = f.feature
				retained["covered_touchpoints"] = []string{f.leaf}
				schema := "beacon-verify-map.v2"
				switch kind {
				case "legacy-feature":
					schema = "beacon-verify-map.v1"
					delete(retained, "covered_touchpoints")
				case "invalid":
					retained["purpose"] = " "
				case "orphan":
					retained["node_id"] = "n_missing"
				}
				p := writeJSON(t, map[string]any{"schema": schema, "entries": []any{retained}})
				original, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				outPath := filepath.Join(t.TempDir(), "map.json")
				var before []byte
				if target == "overwrite" {
					before = []byte("original destination\n")
					if err := os.WriteFile(outPath, before, 0600); err != nil {
						t.Fatal(err)
					}
				} else if target == "in-place" {
					outPath, before = p, original
				}
				_, err = runCLI(t, "verify", "map", "record", "--project", f.proj, "--map", p, "--entry", writeJSON(t, f.entry()), "--out", outPath, "--json")
				if err == nil {
					t.Fatal("invalid/orphan merge returned success")
				}
				if kind == "legacy-feature" && (!strings.Contains(err.Error(), f.feature) || !strings.Contains(err.Error(), "covered_touchpoints")) {
					t.Fatalf("missing actionable upgrade diagnostic: %v", err)
				}
				after, statErr := os.ReadFile(outPath)
				if target == "new" {
					if !os.IsNotExist(statErr) {
						t.Fatalf("rejected record created output: %q %v", after, statErr)
					}
				} else if statErr != nil || !bytes.Equal(before, after) {
					t.Fatalf("rejected record changed output: before=%q after=%q err=%v", before, after, statErr)
				}
				if source, err := os.ReadFile(p); err != nil || !bytes.Equal(source, original) {
					t.Fatal("rejected record changed source")
				}
			})
		}
	}
}

func TestVerifyMapLegacyFeatureUpgradeRequiresAuthoredCoverage(t *testing.T) {
	f := newVerifyMapFixture(t)
	feature := f.entry()
	feature["node_id"] = f.feature
	p := writeJSON(t, map[string]any{"schema": "beacon-verify-map.v1", "entries": []any{feature}})
	feature["covered_touchpoints"] = []string{f.leaf}
	mustRun(t, "verify", "map", "record", "--project", f.proj, "--map", p, "--entry", writeJSON(t, feature), "--out", p)
	mustRun(t, "verify", "map", "lint", "--project", f.proj, "--map", p, "--strict")
	mustRun(t, "verify", "map", "record", "--project", f.proj, "--map", p, "--entry", writeJSON(t, f.entry()), "--out", p)
	doc := parseDoc(t, mustRun(t, "verify", "map", "lint", "--project", f.proj, "--map", p, "--strict", "--json"))
	if doc["entries"] != float64(2) {
		t.Fatalf("legacy recipe lost: %v", doc)
	}
}

func TestVerifyMapCoverageSetOrderAndMembership(t *testing.T) {
	f := newVerifyMapFixture(t)
	other := parseDoc(t, mustRun(t, "plan", "apply", "--project", f.proj, "--node", f.feature, "--proposal", writeJSON(t, map[string]any{"children": []any{map[string]any{"kind": "touchpoint", "title": "Accept valid", "slug": "accept-valid", "acs": []any{map[string]any{"id": "AC-002", "text": "Valid accepted"}}, "verification": map[string]any{"type": "test", "spec": "go test"}}}}), "--json"))["nodes"].([]any)[0].(map[string]any)["id"].(string)
	e := f.entry()
	e["node_id"] = f.feature
	e["covered_touchpoints"] = []string{f.leaf, other}
	p := filepath.Join(t.TempDir(), "map.json")
	mustRun(t, "verify", "map", "record", "--project", f.proj, "--entry", writeJSON(t, e), "--out", p)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	recorded := m["entries"].([]any)[0].(map[string]any)
	recorded["covered_touchpoints"] = []string{other, f.leaf}
	reordered := writeJSON(t, m)
	mustRun(t, "verify", "map", "lint", "--project", f.proj, "--map", reordered, "--strict")
	recorded["covered_touchpoints"] = []string{f.leaf}
	changed := writeJSON(t, m)
	out, err := runCLI(t, "verify", "map", "lint", "--project", f.proj, "--map", changed, "--strict", "--json")
	if err == nil || !findingsContain(parseDoc(t, out), "verify_map_derived_stale") {
		t.Fatalf("coverage membership changed without invalidating source: %s %v", out, err)
	}
}
