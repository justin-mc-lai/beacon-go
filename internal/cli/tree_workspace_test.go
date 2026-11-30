package cli

import (
	"io"
	"strings"
	"testing"

	"beacon-go/internal/architecture"
)

func TestTreeWorkspaceArchitectureView(t *testing.T) {
	_, dir, server, _ := bindingFixture(t)
	m := architecture.Model{Schema: architecture.Schema,
		Entities: []architecture.Entity{{ID: "svc", Kind: "service", Name: "svc", State: architecture.Observed}},
		Mappings: []architecture.Mapping{{EntityID: "svc", NodeID: "t1", State: architecture.Observed}}}
	if _, err := architecture.Save(dir, m); err != nil {
		t.Fatal(err)
	}
	get := func(path string) string {
		t.Helper()
		resp, err := server.Client().Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s status %d", path, resp.StatusCode)
		}
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	arch := get("/architecture")
	if !strings.Contains(arch, `id="entity-svc"`) || !strings.Contains(arch, `href="/#t1"`) || !strings.Contains(arch, "需求树视图") {
		t.Fatalf("architecture view missing drill-down/switch")
	}
	tree := get("/")
	if !strings.Contains(tree, `href="/architecture"`) || !strings.Contains(tree, `id="copy-ref"`) || !strings.Contains(tree, `data-version="v0.1.0"`) {
		t.Fatalf("tree view missing switch/copy controls")
	}
	// A mapping to a missing node is structure-valid but tree-invalid; the
	// served architecture view must surface it rather than render a silent
	// dead link.
	bad := architecture.Model{Schema: architecture.Schema,
		Entities: []architecture.Entity{{ID: "svc", Kind: "service", Name: "svc", State: architecture.Observed}},
		Mappings: []architecture.Mapping{{EntityID: "svc", NodeID: "ghost", State: architecture.Observed}}}
	if _, err := architecture.Save(dir, bad); err != nil {
		t.Fatal(err)
	}
	warned := get("/architecture")
	if !strings.Contains(warned, "mapping references missing tree node: ghost") {
		t.Fatalf("stale mapping not surfaced: %s", warned)
	}
}
