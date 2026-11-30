package intenttree

import (
	"os"
	"testing"

	"beacon-go/internal/core"
)

func verif() *Verification { return &Verification{Type: "test", Spec: "go test ./..."} }

// writeScopedTree stamps and writes a whole small tree, rebuilding the index
// from the nodes so entry fingerprints always match the bodies.
func writeScopedTree(t *testing.T, dir string, nodes []Node) {
	t.Helper()
	idx := Index{Schema: Schema, Version: "v0.0.1"}
	for i := range nodes {
		n, err := Stamp(nodes[i])
		if err != nil {
			t.Fatalf("stamp %s: %v", nodes[i].ID, err)
		}
		nodes[i] = n
		if err := WriteNode(dir, n); err != nil {
			t.Fatalf("write node %s: %v", n.ID, err)
		}
		idx.Nodes = append(idx.Nodes, IndexEntry{
			ID: n.ID, ParentID: n.ParentID, Kind: n.Kind, Status: n.Status,
			Title: n.Title, Path: n.Path, Fingerprint: n.Fingerprint, FingerprintAlg: n.FingerprintAlg,
		})
		if n.ParentID == "" {
			idx.RootID = n.ID
		}
	}
	if err := WriteIndex(dir, idx); err != nil {
		t.Fatalf("write index: %v", err)
	}
}

func baseScopedNodes() []Node {
	return []Node{
		{ID: "root", Kind: KindIntent, Title: "root", Path: "root", Status: StatusFrozen},
		{ID: "m", Kind: KindModule, ParentID: "root", Title: "m", Path: "root/m", Status: StatusFrozen},
		{ID: "f", Kind: KindFeature, ParentID: "m", Title: "f", Path: "root/m/f", Status: StatusFrozen},
		{ID: "t1", Kind: KindTouchpoint, ParentID: "f", Title: "t1", Path: "root/m/f/t1", Status: StatusFrozen,
			ACs: []AC{{ID: "a1", Text: "one"}}, Verification: verif()},
		{ID: "t2", Kind: KindTouchpoint, ParentID: "f", Title: "t2", Path: "root/m/f/t2", Status: StatusFrozen,
			ACs: []AC{{ID: "a2", Text: "two"}}, Verification: verif()},
		// A draft module outside the f closure must not block scoping f.
		{ID: "dm", Kind: KindModule, ParentID: "root", Title: "dm", Path: "root/dm", Status: StatusDraft},
	}
}

func TestBuildScopedContractCapturesClosureOnly(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, baseScopedNodes())

	c, err := BuildScopedContract(dir, "f", "")
	if err != nil {
		t.Fatalf("build scoped contract: %v", err)
	}
	if c.ScopeRootID != "f" || c.Version != "v0.0.1" {
		t.Fatalf("scope identity: %+v", c)
	}
	if len(c.Nodes) != 3 { // f, t1, t2
		t.Fatalf("scope nodes = %d, want 3: %+v", len(c.Nodes), c.Nodes)
	}
	for _, n := range c.Nodes {
		if n.ID == "root" || n.ID == "m" || n.ID == "dm" {
			t.Fatalf("closure leaked an out-of-scope node: %s", n.ID)
		}
	}
	if len(c.Edges) != 1 || c.Edges[0].Parent != "f" || len(c.Edges[0].Children) != 2 {
		t.Fatalf("scope edges: %+v", c.Edges)
	}
	if _, err := c.Hash(); err != nil {
		t.Fatalf("hash: %v", err)
	}
}

func TestBuildScopedContractRejectsDraftInClosure(t *testing.T) {
	dir := t.TempDir()
	nodes := baseScopedNodes()
	nodes = append(nodes, Node{ID: "t3", Kind: KindTouchpoint, ParentID: "f", Title: "t3",
		Path: "root/m/f/t3", Status: StatusDraft, ACs: []AC{{ID: "a3", Text: "three"}}, Verification: verif()})
	writeScopedTree(t, dir, nodes)

	if _, err := BuildScopedContract(dir, "f", ""); err == nil {
		t.Fatal("draft inside closure was accepted")
	} else if code, _ := core.ReasonCodeOf(err); code != ReasonScopedDraft {
		t.Fatalf("reason = %q, want %s (%v)", code, ReasonScopedDraft, err)
	}
}

func TestBuildScopedContractRequiresExecutableLeaf(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, []Node{
		{ID: "root", Kind: KindIntent, Title: "root", Path: "root", Status: StatusFrozen},
		{ID: "m", Kind: KindModule, ParentID: "root", Title: "m", Path: "root/m", Status: StatusFrozen},
	})
	if _, err := BuildScopedContract(dir, "m", ""); err == nil {
		t.Fatal("module with no executable leaf was accepted")
	} else if code, _ := core.ReasonCodeOf(err); code != ReasonScopedNoLeaf {
		t.Fatalf("reason = %q, want %s", code, ReasonScopedNoLeaf)
	}
}

// Normal execution and rollup change status/evidence but must not change the
// contract identity.
func TestScopedHashStableAcrossExecutionState(t *testing.T) {
	dir := t.TempDir()
	nodes := baseScopedNodes()
	writeScopedTree(t, dir, nodes)
	before, err := BuildScopedContract(dir, "f", "")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	h1, _ := before.Hash()

	nodes = baseScopedNodes()
	for i := range nodes {
		if nodes[i].ID == "t1" {
			nodes[i].Status = StatusImplemented
			nodes[i].Implementation = &ImplementationRecord{By: "dev", Outcome: "done", At: "2026-11-30T00:00:00Z"}
		}
	}
	writeScopedTree(t, dir, nodes)
	after, err := BuildScopedContract(dir, "f", "")
	if err != nil {
		t.Fatalf("rebuild after execution: %v", err)
	}
	h2, _ := after.Hash()
	if h1 != h2 {
		t.Fatalf("execution state changed contract hash: %s != %s", h1, h2)
	}
}

// Changing an acceptance criterion changes the contract identity.
func TestScopedHashChangesOnContractEdit(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, baseScopedNodes())
	before, _ := BuildScopedContract(dir, "f", "")
	h1, _ := before.Hash()

	nodes := baseScopedNodes()
	for i := range nodes {
		if nodes[i].ID == "t1" {
			nodes[i].ACs = append(nodes[i].ACs, AC{ID: "a1b", Text: "one more"})
		}
	}
	writeScopedTree(t, dir, nodes)
	after, err := BuildScopedContract(dir, "f", "")
	if err != nil {
		t.Fatalf("rebuild after edit: %v", err)
	}
	h2, _ := after.Hash()
	if h1 == h2 {
		t.Fatal("contract edit did not change the scoped hash")
	}
}

func TestWriteScopedContractIsImmutable(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, baseScopedNodes())
	c, err := BuildScopedContract(dir, "f", "")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	h1, err := WriteScopedContract(dir, c)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	h2, err := WriteScopedContract(dir, c)
	if err != nil || h1 != h2 {
		t.Fatalf("idempotent write: %s %s %v", h1, h2, err)
	}
	got, err := ReadScopedContract(dir, h1)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if gh, _ := got.Hash(); gh != h1 {
		t.Fatalf("read hash mismatch: %s != %s", gh, h1)
	}
	// Tampering must be detected on read.
	raw, err := os.ReadFile(ScopedPath(dir, h1))
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)/2] ^= 0x01
	if err := os.WriteFile(ScopedPath(dir, h1), tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadScopedContract(dir, h1); err == nil {
		t.Fatal("tampered scoped contract was accepted")
	}
}

func TestVerifyScopedAgainstTreeDetectsDrift(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, baseScopedNodes())
	c, err := BuildScopedContract(dir, "f", "")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := VerifyScopedAgainstTree(dir, c); err != nil {
		t.Fatalf("fresh contract should match: %v", err)
	}
	nodes := baseScopedNodes()
	for i := range nodes {
		if nodes[i].ID == "t2" {
			nodes[i].ACs = append(nodes[i].ACs, AC{ID: "a2b", Text: "changed"})
		}
	}
	writeScopedTree(t, dir, nodes)
	if err := VerifyScopedAgainstTree(dir, c); err == nil {
		t.Fatal("contract drift was not detected")
	}
}
