package intenttree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func frozenRunScopeFixture(t *testing.T) (string, map[string]Node) {
	t.Helper()
	dir := t.TempDir()
	nodes := map[string]Node{
		"root": {ID: "root", Kind: KindIntent, Title: "project", Path: "root", Status: StatusFrozen},
		"m":    {ID: "m", Kind: KindModule, ParentID: "root", Title: "module", Path: "root/m", Status: StatusFrozen},
		"f":    {ID: "f", Kind: KindFeature, ParentID: "m", Title: "feature", Path: "root/m/f", Status: StatusFrozen},
		"t": {ID: "t", Kind: KindTouchpoint, ParentID: "f", Title: "observable result", Path: "root/m/f/t", Status: StatusFrozen,
			ACs: []AC{{ID: "AC-1", Text: "observable result"}}, Verification: &Verification{Type: "test", Spec: "test selector"}},
	}
	writeRunScopeFixture(t, dir, nodes)
	if _, _, err := createSnapshot(dir, "v0.0.1", "baseline"); err != nil {
		t.Fatal(err)
	}
	return dir, nodes
}

func writeRunScopeFixture(t *testing.T, dir string, nodes map[string]Node) {
	t.Helper()
	idx := Index{Schema: Schema, Version: "v0.0.1", RootID: "root"}
	for _, id := range []string{"t", "f", "m", "root"} {
		n := nodes[id]
		n.ChildFingerprints = nil
		for _, child := range []string{"t", "f", "m"} {
			if nodes[child].ParentID == id {
				n.ChildFingerprints = append(n.ChildFingerprints, nodes[child].Fingerprint)
			}
		}
		var err error
		n, err = Stamp(n)
		if err != nil {
			t.Fatal(err)
		}
		nodes[id] = n
		if err := WriteNode(dir, n); err != nil {
			t.Fatal(err)
		}
		idx.Nodes = append(idx.Nodes, IndexEntry{ID: id, ParentID: n.ParentID, Kind: n.Kind, Status: n.Status,
			Title: n.Title, Path: n.Path, Fingerprint: n.Fingerprint, FingerprintAlg: n.FingerprintAlg})
	}
	if err := WriteIndex(dir, idx); err != nil {
		t.Fatal(err)
	}
}

func TestFrozenRunScopeBindsTreeWithoutPackages(t *testing.T) {
	dir, nodes := frozenRunScopeFixture(t)
	before, err := os.ReadFile(IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	scope, err := ResolveFrozenScope(dir, "v0.0.1", "m", "baseline")
	if err != nil || scope.NodeID != "m" || len(scope.Nodes) != 3 || len(scope.ScopeHash) != 64 || len(scope.ContractFingerprint) != 64 {
		t.Fatalf("scope = %+v, err = %v", scope, err)
	}
	after, _ := os.ReadFile(IndexPath(dir))
	if string(before) != string(after) {
		t.Fatal("read-only scope resolution changed index")
	}
	n := nodes["t"]
	n.Status = StatusImplemented
	n.Implementation = &ImplementationRecord{By: "maker", Outcome: "done", ArtifactHash: "new evidence"}
	n, err = Stamp(n)
	if err != nil {
		t.Fatal(err)
	}
	nodes["t"] = n
	if err := WriteNode(dir, n); err != nil {
		t.Fatal(err)
	}
	idx, err := ReadIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range idx.Nodes {
		if idx.Nodes[i].ID == "t" {
			idx.Nodes[i] = projectionEntry(n)
		}
	}
	if err := WriteIndex(dir, idx); err != nil {
		t.Fatal(err)
	}
	progressed, err := ResolveFrozenScope(dir, "v0.0.1", "m", "baseline")
	if err != nil || !reflect.DeepEqual(scope, progressed) {
		t.Fatalf("execution evidence changed requirement scope: %+v, %v", progressed, err)
	}
	n = nodes["t"]
	n.ACs[0].Text = "changed requirement"
	nodes["t"] = n
	writeRunScopeFixture(t, dir, nodes)
	if _, err := ResolveFrozenScope(dir, "v0.0.1", "m", "baseline"); err == nil {
		t.Fatal("descendant contract drift accepted against old baseline")
	}
}

func TestFrozenRunScopeRejectsMissingWrongAndPendingInputs(t *testing.T) {
	for _, tc := range []struct{ name, version, node string }{
		{"blank-version", " ", "m"}, {"implicit-node", "v0.0.1", ""},
		{"wrong-version", "v0.0.2", "m"}, {"unknown-node", "v0.0.1", "missing"},
		{"node-path-traversal", "v0.0.1", "../m"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := frozenRunScopeFixture(t)
			if _, err := ResolveFrozenScope(dir, tc.version, tc.node, "baseline"); err == nil {
				t.Fatal("invalid explicit scope accepted")
			}
		})
	}
	for _, status := range []Status{StatusDraft, StatusChangePending, StatusDeprecated} {
		t.Run(string(status), func(t *testing.T) {
			dir, nodes := frozenRunScopeFixture(t)
			n := nodes["t"]
			n.Status = status
			nodes["t"] = n
			writeRunScopeFixture(t, dir, nodes)
			if _, err := ResolveFrozenScope(dir, "v0.0.1", "m", "baseline"); err == nil {
				t.Fatal("unfrozen or zero-leaf scope accepted")
			}
		})
	}
	if _, err := ResolveFrozenScope(t.TempDir(), "v0.0.1", "m", "baseline"); err == nil {
		t.Fatal("missing tree accepted")
	}
	dir, nodes := frozenRunScopeFixture(t)
	n := nodes["t"]
	n.Title = "body does not match index"
	n, _ = Stamp(n)
	if err := WriteNode(dir, n); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveFrozenScope(dir, "v0.0.1", "m", "baseline"); err == nil || !strings.Contains(err.Error(), "tree_") {
		t.Fatalf("index/body mismatch accepted: %v", err)
	}
}

func TestFrozenRunScopeRejectsMalformedTreeAndDuplicateKeys(t *testing.T) {
	for _, scenario := range []string{"empty", "detached", "cycle", "duplicate-path", "unsafe-id", "duplicate-index-key", "duplicate-node-key", "stale-child-binding", "node-symlink", "nodes-directory-symlink", "index-symlink", "constraint-drift", "truth-link-drift", "blank-path", "dot-path", "absolute-path", "parent-path"} {
		t.Run(scenario, func(t *testing.T) {
			dir, nodes := frozenRunScopeFixture(t)
			idx, err := ReadIndex(dir)
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "empty":
				idx.Nodes = nil
			case "detached":
				idx.Nodes = append(idx.Nodes, IndexEntry{ID: "detached", Kind: KindModule, Path: "detached"})
			case "cycle":
				idx.Nodes = append(idx.Nodes,
					IndexEntry{ID: "cycle-one", Kind: KindModule, ParentID: "cycle-two", Path: "cycle-one"},
					IndexEntry{ID: "cycle-two", Kind: KindModule, ParentID: "cycle-one", Path: "cycle-two"})
			case "duplicate-path":
				idx.Nodes[1].Path = idx.Nodes[0].Path
			case "constraint-drift", "truth-link-drift":
				for i := range idx.Nodes {
					if idx.Nodes[i].ID == "f" {
						if scenario == "constraint-drift" {
							idx.Nodes[i].Constraint = true
						} else {
							idx.Nodes[i].TruthPath = "docs/other/truth.md"
						}
					}
				}
			case "blank-path", "dot-path", "absolute-path", "parent-path":
				n := nodes["t"]
				n.Path = map[string]string{"blank-path": " ", "dot-path": "root/m/f/./t", "absolute-path": "/root/m/f/t", "parent-path": "root/m/f/other/../t"}[scenario]
				nodes["t"] = n
				writeRunScopeFixture(t, dir, nodes)
				idx, err = ReadIndex(dir)
				if err != nil {
					t.Fatal(err)
				}
			case "unsafe-id":
				idx.Nodes = append(idx.Nodes, IndexEntry{ID: "../escape", Kind: KindModule, ParentID: "root", Path: "escape"})
			case "stale-child-binding":
				n := nodes["f"]
				n.ChildFingerprints = nil
				n, _ = Stamp(n)
				if err := WriteNode(dir, n); err != nil {
					t.Fatal(err)
				}
				for i := range idx.Nodes {
					if idx.Nodes[i].ID == n.ID {
						idx.Nodes[i].Fingerprint = n.Fingerprint
					}
				}
			}
			if err := WriteIndex(dir, idx); err != nil {
				t.Fatal(err)
			}
			if scenario == "duplicate-index-key" || scenario == "duplicate-node-key" {
				path := IndexPath(dir)
				if scenario == "duplicate-node-key" {
					path = NodePath(dir, "t")
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				raw = []byte(strings.Replace(string(raw), "{", "{\"duplicated\":1,\"duplicated\":2,", 1))
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "node-symlink" {
				path := NodePath(dir, "t")
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				external := filepath.Join(t.TempDir(), "external.json")
				if err := os.WriteFile(external, raw, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(external, path); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "nodes-directory-symlink" {
				external := filepath.Join(t.TempDir(), "nodes")
				if err := os.Rename(filepath.Join(dir, "nodes"), external); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(external, filepath.Join(dir, "nodes")); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "index-symlink" {
				external := filepath.Join(t.TempDir(), "index.json")
				if err := os.Rename(IndexPath(dir), external); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(external, IndexPath(dir)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := ResolveFrozenScope(dir, "v0.0.1", "m", "baseline"); err == nil {
				t.Fatal("malformed scope accepted")
			}
		})
	}
}

func TestFrozenRunScopeKeepsIntermediateExecutionBindings(t *testing.T) {
	dir, nodes := frozenRunScopeFixture(t)
	n := nodes["t"]
	n.Status = StatusVerified
	n.Implementation = &ImplementationRecord{By: "maker", Outcome: "done"}
	n.VerificationEvidence = &EvidenceRef{}
	nodes["t"] = n
	writeRunScopeFixture(t, dir, nodes)
	if _, _, err := createSnapshot(dir, "v0.0.1", "verified-baseline"); err != nil {
		t.Fatal(err)
	}
	before, err := ResolveFrozenScope(dir, "v0.0.1", "m", "verified-baseline")
	if err != nil {
		t.Fatal(err)
	}
	n = nodes["t"]
	n.Status = StatusDelivered
	n, err = Stamp(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteNode(dir, n); err != nil {
		t.Fatal(err)
	}
	idx, err := ReadIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range idx.Nodes {
		if idx.Nodes[i].ID == n.ID {
			idx.Nodes[i] = projectionEntry(n)
		}
	}
	if err := WriteIndex(dir, idx); err != nil {
		t.Fatal(err)
	}
	after, err := ResolveFrozenScope(dir, "v0.0.1", "m", "verified-baseline")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("execution transition invalidated bound contract: %+v, %v", after, err)
	}
	for _, snapshot := range []string{"", " ", "latest", "../baseline", "missing"} {
		if _, err := ResolveFrozenScope(dir, "v0.0.1", "m", snapshot); err == nil {
			t.Fatalf("invalid explicit snapshot accepted: %q", snapshot)
		}
	}
}

func TestFrozenRunScopeRejectsSelfConsistentSnapshotProjectionDrift(t *testing.T) {
	dir, _ := frozenRunScopeFixture(t)
	file := filepath.Join(dir, "snapshots", "baseline", "snapshot.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	idx := Index{Schema: Schema, Version: snap.Version, RootID: snap.RootID}
	for i := range snap.Nodes {
		n := &snap.Nodes[i]
		if n.ID == "m" {
			n.Title = "different snapshot projection"
		}
		idx.Nodes = append(idx.Nodes, IndexEntry{ID: n.ID, ParentID: n.ParentID, Kind: n.Kind, Status: n.Status, Title: n.Title, Path: n.Path,
			TruthPath: n.TruthPath, Constraint: n.Constraint, Fingerprint: n.Fingerprint, FingerprintAlg: n.FingerprintAlg})
	}
	snap.SourceHash = SourceHash(idx)
	raw, err = json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveFrozenScope(dir, "v0.0.1", "m", "baseline"); err == nil {
		t.Fatal("self-consistent snapshot envelope/body mismatch accepted")
	}
}
