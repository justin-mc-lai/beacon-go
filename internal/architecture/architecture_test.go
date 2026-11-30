package architecture

import (
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/intenttree"
)

func testIndex() intenttree.Index {
	return intenttree.Index{Schema: intenttree.Schema, Version: "v0.0.1", RootID: "root",
		Nodes: []intenttree.IndexEntry{{ID: "root"}, {ID: "f"}, {ID: "t1"}}}
}

func baseModel() Model {
	return Model{
		Schema: Schema,
		Entities: []Entity{
			{ID: "svc", Kind: "service", Name: "svc", State: Observed},
			{ID: "db", Kind: "store", Name: "db", State: Inferred},
		},
		Relations: []Relation{{From: "svc", To: "db", Kind: "reads", State: Observed}},
		Mappings:  []Mapping{{EntityID: "svc", NodeID: "t1", State: Proposed}},
	}
}

func TestValidateAndSaveRoundTrip(t *testing.T) {
	m := baseModel()
	if f := Validate(m, testIndex()); len(f) != 0 {
		t.Fatalf("valid model findings: %v", f)
	}
	treeDir := filepath.Join(t.TempDir(), "docs/beacon/v0.0.1/tree")
	h1, err := Save(treeDir, m)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := Load(treeDir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	h2, _ := got.Hash()
	if h1 != h2 {
		t.Fatalf("hash changed: %s != %s", h1, h2)
	}
}

func TestValidateRejectsDanglingReferences(t *testing.T) {
	m := baseModel()
	m.Entities = append(m.Entities, Entity{ID: "svc", Kind: "app", Name: "dup", State: Observed})
	m.Relations = append(m.Relations, Relation{From: "svc", To: "ghost", Kind: "calls", State: Observed})
	m.Mappings = append(m.Mappings, Mapping{EntityID: "svc", NodeID: "missing", State: Observed})
	f := Validate(m, testIndex())
	if len(f) < 3 {
		t.Fatalf("expected duplicate + dangling findings, got %v", f)
	}
}

func TestRenderHTMLDrillDown(t *testing.T) {
	got := string(RenderHTML(baseModel(), RenderOptions{Version: "v0.0.1", Hash: "abc123", TreeHref: "../tree/index.html", HomeHref: "/"}))
	if !strings.Contains(got, `id="entity-svc"`) || !strings.Contains(got, `href="../tree/index.html#t1"`) {
		t.Fatalf("render missing entity/drill-down: %s", got)
	}
	if !strings.Contains(got, "abc123") {
		t.Fatal("render missing source hash")
	}
	if !strings.Contains(got, `href="/"`) || !strings.Contains(got, "需求树视图") {
		t.Fatal("render missing workbench switch link")
	}
}

func TestValidateRejectsNonHexFingerprint(t *testing.T) {
	m := baseModel()
	m.Mappings[0].ContractFingerprint = strings.Repeat("z", 64)
	f := ValidateStructure(m)
	found := false
	for _, item := range f {
		if strings.Contains(item, "must be hex") {
			found = true
		}
	}
	if !found {
		t.Fatalf("non-hex fingerprint accepted: %v", f)
	}
}
