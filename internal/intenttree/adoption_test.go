package intenttree

import "testing"

func TestAdoptionSnapshotsScopeAndKeepsStatus(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, baseScopedNodes())

	rec, err := BuildAdoption(dir, "v0.0.1", "f", "human", "prod-1", "", "", "")
	if err != nil {
		t.Fatalf("build adoption: %v", err)
	}
	if rec.Scope != string(KindFeature) || len(rec.Members) != 3 {
		t.Fatalf("record: %+v", rec)
	}
	// Adoption must not change node lifecycle.
	n, err := ReadNode(dir, "t1")
	if err != nil || n.Status != StatusFrozen {
		t.Fatalf("leaf status changed: %v %v", n, err)
	}
	cov, err := ActiveAdoptionCoverage(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"f", "t1", "t2"} {
		if _, ok := cov[id]; !ok {
			t.Fatalf("coverage missing %s: %v", id, cov)
		}
	}
	if _, ok := cov["dm"]; ok {
		t.Fatal("out-of-scope node covered")
	}
}

func TestAdoptionIsAppendOnly(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, baseScopedNodes())
	rec, err := BuildAdoption(dir, "v0.0.1", "f", "human", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	rec.Limitations = "changed after the fact"
	if _, err := WriteAdoption(dir, rec); err == nil {
		t.Fatal("overwriting an existing adoption record was accepted")
	}
}

func TestAdoptionDoesNotCoverFutureChildren(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, baseScopedNodes())
	rec, err := BuildAdoption(dir, "v0.0.1", "f", "human", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	_ = rec
	nodes := baseScopedNodes()
	nodes = append(nodes, Node{ID: "t3", Kind: KindTouchpoint, ParentID: "f", Title: "t3",
		Path: "root/m/f/t3", Status: StatusFrozen, ACs: []AC{{ID: "a3", Text: "three"}}, Verification: verif()})
	writeScopedTree(t, dir, nodes)

	cov, err := ActiveAdoptionCoverage(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cov["t3"]; ok {
		t.Fatal("adoption covered a node added after the record")
	}
	if _, ok := cov["t1"]; !ok {
		t.Fatal("existing coverage lost")
	}
}

func TestAdoptionRequiresFrozenScope(t *testing.T) {
	dir := t.TempDir()
	writeScopedTree(t, dir, baseScopedNodes())
	// "dm" is a draft module in baseScopedNodes.
	if _, err := BuildAdoption(dir, "v0.0.1", "dm", "human", "", "", "", ""); err == nil {
		t.Fatal("adoption of a draft node accepted")
	}
}
