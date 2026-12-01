package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/architecture"
)

func TestTreeHTMLIsOneStaticMapWithArchitecture(t *testing.T) {
	proj := treeTestEnv(t)
	mustRun(t, "plan", "init", "--project", proj, "--title", "演示总盘", "--intent", "统一入口", "--json")
	report := parseDoc(t, mustRun(t, "plan", "tree", "--project", proj, "--json"))
	version := report["version"].(string)
	rootID := report["root_id"].(string)

	model := architecture.Model{
		Schema: architecture.Schema, Version: version,
		Entities: []architecture.Entity{{ID: "svc", Kind: "service", Name: "测试组件", Source: "src/main.go", State: architecture.Observed}},
		Mappings: []architecture.Mapping{{EntityID: "svc", NodeID: rootID, State: architecture.Observed}},
	}
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	modelPath := filepath.Join(t.TempDir(), "architecture.json")
	if err := os.WriteFile(modelPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "truth", "architecture", "set", "--project", proj, "--version", version, "--file", modelPath, "--json")

	mustRun(t, "truth", "tree", "--project", proj, "--version", version, "--format", "html")
	artifacts := filepath.Join(proj, ".beacon", "artifacts", "tree", version)
	page, err := os.ReadFile(filepath.Join(artifacts, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	for _, want := range []string{"需求地图", "项目由这些部分组成", "它是怎么组成的", "测试组件", "统一入口", "index-tree.html"} {
		if !strings.Contains(html, want) {
			t.Fatalf("static map missing %q", want)
		}
	}
	detail, err := os.ReadFile(filepath.Join(artifacts, "index-tree.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"需求工作台", "tree-pane", "detail-pane", "fsm-pane", "← 需求地图", `href="index.html"`} {
		if !strings.Contains(string(detail), want) {
			t.Fatalf("detail tree missing %q", want)
		}
	}
	if strings.Contains(html, "127.0.0.1") || strings.Contains(html, "localhost") ||
		strings.Contains(string(detail), "127.0.0.1") || strings.Contains(string(detail), "localhost") {
		t.Fatal("static pages must not depend on a local server")
	}

	outside := filepath.Join(t.TempDir(), "review.html")
	mustRun(t, "truth", "tree", "--project", proj, "--version", version, "--format", "html", "--out", outside)
	for _, p := range []string{outside, filepath.Join(filepath.Dir(outside), "review-tree.html")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("companion render missing: %v", err)
		}
	}
	review, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(review), "review-tree.html") {
		t.Fatal("--out map must link its sibling full tree")
	}
}
