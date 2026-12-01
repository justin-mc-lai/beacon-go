package reqmap

import (
	"strings"
	"testing"

	"beacon-go/internal/architecture"
	"beacon-go/internal/intenttree"
)

func fixture() (intenttree.Index, map[string]intenttree.Node, architecture.Model) {
	idx := intenttree.Index{
		Schema: intenttree.Schema, Version: "v0.0.1", RootID: "root",
		Nodes: []intenttree.IndexEntry{
			{ID: "root", Kind: intenttree.KindIntent, Status: intenttree.StatusDraft, Title: "portfolio 总盘", Path: "root"},
			{ID: "mod", ParentID: "root", Kind: intenttree.KindModule, Status: intenttree.StatusDraft, Title: "状态快照", Path: "root/status"},
			{ID: "feat", ParentID: "mod", Kind: intenttree.KindFeature, Status: intenttree.StatusDraft, Title: "生成工件", Path: "root/status/gen"},
			{ID: "tp", ParentID: "feat", Kind: intenttree.KindTouchpoint, Status: intenttree.StatusDraft, Title: "三件套", Path: "root/status/gen/tp", Fingerprint: strings.Repeat("a", 64)},
		},
	}
	bodies := map[string]intenttree.Node{
		"root": {ID: "root", Kind: intenttree.KindIntent, Title: "portfolio 总盘", Intent: "跨项目事实入口"},
		"mod":  {ID: "mod", Kind: intenttree.KindModule, Title: "状态快照", Intent: "一眼看到所有项目状态"},
		"feat": {ID: "feat", Kind: intenttree.KindFeature, Title: "生成工件", Doc: "一次读取，生成三份工件。后续说明。"},
		"tp":   {ID: "tp", Kind: intenttree.KindTouchpoint, Title: "三件套", Intent: "状态文件齐全", ACs: []intenttree.AC{{ID: "AC-1", Text: "生成 latest.json 与 latest.md"}}, Verification: &intenttree.Verification{Type: "test", Spec: "go test ./..."}},
	}
	model := architecture.Model{
		Schema: architecture.Schema, Version: "v0.0.1",
		Entities: []architecture.Entity{
			{ID: "app", Kind: "app", Name: "总盘", Source: "README.md", State: architecture.Observed},
			{ID: "svc", Kind: "service", Name: "状态快照", Source: "scripts/status.sh", State: architecture.Observed},
			{ID: "db", Kind: "store", Name: "状态工件", Source: "status/", State: architecture.Observed},
			{ID: "ext", Kind: "external", Name: "内核", Source: "beacon-go", State: architecture.Inferred},
		},
		Relations: []architecture.Relation{{From: "svc", To: "db", Kind: "writes", State: architecture.Observed}},
		Mappings:  []architecture.Mapping{{EntityID: "svc", NodeID: "tp", State: architecture.Observed}},
	}
	return idx, bodies, model
}

func TestRenderHumanMapHidesEngineeringDetails(t *testing.T) {
	idx, bodies, model := fixture()
	out := string(Render(idx, bodies, Options{Version: "v0.0.1", SourceHash: "sourcehash123", Architecture: &model}))
	for _, want := range []string{"需求地图", "项目由这些部分组成", "它是怎么组成的", "状态快照", "验收点", "生成 latest.json"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q", want)
		}
	}
	beforeAudit := strings.SplitN(out, `<details class="audit">`, 2)[0]
	for _, banned := range []string{"来源哈希", "指纹", "sha256", "source hash", "relation", "fingerprint"} {
		if strings.Contains(strings.ToLower(beforeAudit), strings.ToLower(banned)) {
			t.Fatalf("default layer leaks %q", banned)
		}
	}
	if !strings.Contains(out, "sourcehash123") || !strings.Contains(out, "系统详情（工程与审计）") {
		t.Fatal("audit must carry the source hash")
	}
	if !strings.Contains(out, `aria-pressed="false"`) || !strings.Contains(out, "data-node") {
		t.Fatal("architecture filter interaction missing")
	}
	if !strings.Contains(out, "location.hash") {
		t.Fatal("deep-link interaction missing")
	}
}

func TestRenderWithoutArchitectureStillReadable(t *testing.T) {
	idx, bodies, _ := fixture()
	out := string(Render(idx, bodies, Options{Version: "v0.0.1", SourceHash: "h"}))
	if strings.Contains(out, "它是怎么组成的") {
		t.Fatal("architecture section must be absent when no model")
	}
	if !strings.Contains(out, "项目由这些部分组成") || !strings.Contains(out, "验收点") {
		t.Fatal("requirement map must still render")
	}
}

func TestRenderCapsArchitectureButAuditKeepsAll(t *testing.T) {
	idx, bodies, model := fixture()
	for i := 0; i < 8; i++ {
		id := "svc" + string(rune('a'+i))
		model.Entities = append(model.Entities, architecture.Entity{ID: id, Kind: "service", Name: "组件" + string(rune('A'+i)), State: architecture.Observed})
	}
	out := string(Render(idx, bodies, Options{Version: "v0.0.1", SourceHash: "h", Architecture: &model}))
	if !strings.Contains(out, "另有") {
		t.Fatal("expected collapsed architecture count")
	}
	audit := strings.SplitN(out, `<details class="audit">`, 2)[1]
	if !strings.Contains(audit, "组件H") {
		t.Fatal("audit must keep all components")
	}
}

func TestMapLinksToDetailTree(t *testing.T) {
	idx, bodies, model := fixture()
	out := string(Render(idx, bodies, Options{Version: "v0.0.1", SourceHash: "h", Architecture: &model, TreeHref: "index-tree.html"}))
	for _, want := range []string{`href="index-tree.html"`, `href="index-tree.html#tp"`, "细节三栏"} {
		if !strings.Contains(out, want) {
			t.Fatalf("map missing detail-tree link %q", want)
		}
	}
}
