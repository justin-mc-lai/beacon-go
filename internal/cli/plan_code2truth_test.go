package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"beacon-go/internal/intenttree"
)

func TestPlanCode2TruthContinuesWithoutRequirementPackageOrTree(t *testing.T) {
	proj := treeTestEnv(t)
	source := filepath.Join(proj, "src")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"main.go":      "package main\n\nfunc Accept(text string) bool { return text != \"\" }\n",
		"main_test.go": "package main\nimport \"testing\"\nfunc TestAccept(t *testing.T) { if Accept(\"\") || !Accept(\"hello\") { t.Fatal(\"bad intake\") } }\n",
	} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// An old QA-only directory must not force the user to write a package first.
	partial := filepath.Join(proj, "docs/beacon/v0.1.0/features/intake/qa")
	if err := os.MkdirAll(partial, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(partial, "existing.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"plan", "code2truth", "--project", proj, "--version", "v0.1.0", "--feature", "intake", "--target", source, "--by", "host", "--json"}
	doc := parseDoc(t, mustRun(t, args...))
	if doc["status"] != "candidate" || doc["package_created"] != false || doc["truth_authority"] != false {
		t.Fatalf("plan intake must stay evidence-only: %v", doc)
	}
	planning := doc["planning"].(map[string]any)
	if planning["next_skill"] != "beacon-go-plan" || planning["candidate_tree_required"] != true || planning["user_review_required"] != true || planning["auto_freeze"] != false {
		t.Fatalf("missing source-to-tree continuation: %v", planning)
	}
	inv := doc["source_inventory"].(map[string]any)
	if inv["counts"].(map[string]any)["test"] != float64(1) {
		t.Fatalf("Go tests not detected: %v", inv)
	}
	for _, raw := range doc["candidate_claims"].([]any) {
		claim := raw.(map[string]any)
		if claim["authority"] != "candidate_only" || len(claim["source_refs"].([]any)) == 0 {
			t.Fatalf("claim lacks provenance: %v", claim)
		}
	}
	mustRun(t, args...) // Repeat intake, without duplicating a feature or tree.
	if raw, err := os.ReadFile(sentinel); err != nil || string(raw) != "keep" {
		t.Fatalf("partial package changed: %q, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(partial), "truth.md")); !os.IsNotExist(err) {
		t.Fatalf("plan unexpectedly created a legacy package: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, "docs/beacon/v0.1.0/tree/index.json")); !os.IsNotExist(err) {
		t.Fatalf("static intake unexpectedly created a semantic tree: %v", err)
	}

	// The host translates behavior into proposals; the kernel only validates/persists.
	root := parseDoc(t, mustRun(t, "plan", "init", "--project", proj, "--title", "Intake", "--intent", "Accept nonempty messages", "--json"))["root"].(map[string]any)["id"].(string)
	apply := func(parent, body string) string {
		t.Helper()
		p := filepath.Join(proj, "proposal.json")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		mustRun(t, "plan", "expand", "--project", proj, "--node", parent, "--children", p, "--json")
		out := parseDoc(t, mustRun(t, "plan", "apply", "--project", proj, "--node", parent, "--proposal", p, "--json"))
		return out["nodes"].([]any)[0].(map[string]any)["id"].(string)
	}
	module := apply(root, `{"children":[{"kind":"module","title":"Messages"}]}`)
	feature := apply(module, `{"children":[{"kind":"feature","title":"Accept messages","intent":"Accept nonempty input; reject empty input. source: src/main.go:3"}],"provenance":{"skill":"beacon-go-plan","by":"host","sources":["src/main.go:3","src/main_test.go:3"]}}`)
	leaf := apply(feature, `{"children":[{"kind":"touchpoint","title":"Reject empty messages","acs":[{"id":"AC-001","text":"Empty input is rejected and nonempty input is accepted; source: src/main.go:3"}],"verification":{"type":"test","spec":"go test ./src -run TestAccept -count=1"}}]}`)
	treeBefore := mustRun(t, "plan", "tree", "--project", proj, "--json")
	for _, raw := range parseDoc(t, treeBefore)["nodes"].([]any) {
		if raw.(map[string]any)["status"] != "draft" {
			t.Fatalf("intake promoted an unapproved node: %s", treeBefore)
		}
	}
	// Scanning an inherited tree must leave its IDs and statuses unchanged.
	mustRun(t, args...)
	if after := mustRun(t, "plan", "tree", "--project", proj, "--json"); after != treeBefore {
		t.Fatal("repeat intake rewrote the existing tree")
	}
	html := filepath.Join(proj, "review.html")
	mustRun(t, "truth", "tree", "--project", proj, "--format", "html", "--out", html)
	if raw, err := os.ReadFile(html); err != nil || !strings.Contains(string(raw), "Reject empty messages") {
		t.Fatalf("review HTML missing reconstructed behavior: %v", err)
	}
	// Investigation cannot silently mark behavior verified.
	if _, err := runCLI(t, "verify", "leaf", "--project", proj, "--node", leaf, "--by", "host", "--kind", "evidence", "--artifact", sentinel, "--json"); err == nil {
		t.Fatal("unfrozen/unexecuted candidate was accepted as verified")
	}
}

func TestPlanCode2TruthRejectsEmptySourcesAndNormalizesAliases(t *testing.T) {
	proj := treeTestEnv(t)
	src := filepath.Join(proj, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(mustGetwd(t), src)
	if err != nil {
		t.Fatal(err)
	}
	for _, targets := range [][]string{nil, {" "}, {filepath.Join(proj, "absent")}, {t.TempDir()}} {
		args := []string{"plan", "code2truth", "--project", proj, "--feature", "rejected", "--json"}
		for _, target := range targets {
			args = append(args, "--target", target)
		}
		if _, err := runCLI(t, args...); err == nil || !strings.Contains(err.Error(), "code2truth_") {
			t.Fatalf("bad intake %v was not refused: %v", targets, err)
		}
	}
	doc := parseDoc(t, mustRun(t, "plan", "code2truth", "--project", proj, "--feature", "aliases", "--target", src, "--target", rel, "--json"))
	canonical, err := filepath.EvalSymlinks(src)
	if err != nil {
		t.Fatal(err)
	}
	if doc["target_project_root"] != canonical || doc["slug"] != "aliases" {
		t.Fatalf("same source was scanned as separate regions: %v", doc)
	}
	if _, err := os.Stat(filepath.Join(proj, ".beacon/code2truth/rejected/intake.json")); !os.IsNotExist(err) {
		t.Fatalf("rejected intake wrote artifacts: %v", err)
	}
}

func TestPlanReconstructedProposalsRejectAmbiguityBeforeWriting(t *testing.T) {
	proj := treeTestEnv(t)
	root := parseDoc(t, mustRun(t, "plan", "init", "--project", proj, "--title", "Existing", "--intent", "Reconstruct", "--json"))["root"].(map[string]any)["id"].(string)
	dir := filepath.Join(proj, "docs/beacon/v0.1.0/tree")
	for name, raw := range map[string]string{
		"duplicate-key":      `{"children":[{"kind":"module","title":"A","title":"B"}]}`,
		"aliased-title":      `{"children":[{"kind":"module","title":"A","Title":"B"}]}`,
		"aliased-kind":       `{"children":[{"kind":"feature","Kind":"module","title":"B"}]}`,
		"unicode-field":      `{"children":[{"kind":"feature","Kind":"module","title":"B"}]}`,
		"aliased-root":       `{"children":[],"Children":[{"kind":"module","title":"B"}]}`,
		"aliased-provenance": `{"children":[{"kind":"module","title":"B"}],"provenance":{"by":"original","By":"replacement"}}`,
		"duplicate-children": `{"children":[{"kind":"module","title":"Messages"},{"kind":"module","title":"Messages"}]}`,
		"reverse-kind":       `{"children":[{"kind":"feature","title":"Skip module"}]}`,
		"empty":              `{"children":[]}`,
		"blank":              `{"children":[{"kind":"module","title":" "}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(proj, "bad.json")
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			before := hashTreeFiles(t, dir)
			for _, command := range []string{"expand", "apply"} {
				flag := "--children"
				if command == "apply" {
					flag = "--proposal"
				}
				if _, err := runCLI(t, "plan", command, "--project", proj, "--node", root, flag, path, "--json"); err == nil {
					t.Fatalf("%s accepted ambiguous proposal", command)
				}
				if after := hashTreeFiles(t, dir); after != before {
					t.Fatalf("%s changed tree on rejection", command)
				}
			}
		})
	}
}

func TestPlanExpansionPreservesFrozenSameTitleChild(t *testing.T) {
	proj := treeTestEnv(t)
	feature, _ := seedFeatureNode(t, proj, "Feature", "feature")
	child := func(slug, text string) string {
		return writeJSON(t, map[string]any{"children": []any{map[string]any{
			"kind": "touchpoint", "title": "Same visible title", "slug": slug,
			"acs":          []any{map[string]any{"id": "AC-001", "text": text}},
			"verification": map[string]any{"type": "test", "spec": "go test ./..."},
		}}})
	}
	firstPath := child("first", "Original behavior")
	first := parseDoc(t, mustRun(t, "plan", "apply", "--project", proj, "--node", feature, "--proposal", firstPath, "--json"))["nodes"].([]any)[0].(map[string]any)["id"].(string)
	if _, err := freeze(t, proj, first); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(proj, "docs/beacon/v0.1.0/tree")
	before, err := os.ReadFile(intenttree.NodePath(dir, first))
	if err != nil {
		t.Fatal(err)
	}
	secondPath := child("second", "Different behavior")
	mustRun(t, "plan", "expand", "--project", proj, "--node", feature, "--children", secondPath, "--json")
	second := parseDoc(t, mustRun(t, "plan", "apply", "--project", proj, "--node", feature, "--proposal", secondPath, "--json"))["nodes"].([]any)[0].(map[string]any)["id"].(string)
	if first == second {
		t.Fatal("distinct canonical paths share a node ID")
	}
	if after, err := os.ReadFile(intenttree.NodePath(dir, first)); err != nil || string(after) != string(before) {
		t.Fatalf("expansion changed a frozen sibling: %v", err)
	}
	for _, spec := range []struct{ action, flag string }{{"expand", "--children"}, {"apply", "--proposal"}} {
		treeBefore := hashTreeFiles(t, dir)
		if _, err := runCLI(t, "plan", spec.action, "--project", proj, "--node", feature, spec.flag, firstPath, "--json"); err == nil {
			t.Fatal("repeated canonical path was accepted")
		}
		if treeBefore != hashTreeFiles(t, dir) {
			t.Fatal("rejected duplicate changed tree files")
		}
	}
}

func TestPlanExpansionRecoversAfterIndexWriteFailure(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permission failure fixture requires POSIX permissions and a non-root user")
	}
	proj := treeTestEnv(t)
	root := parseDoc(t, mustRun(t, "plan", "init", "--project", proj, "--title", "Recover", "--intent", "source reconstruction", "--json"))["root"].(map[string]any)["id"].(string)
	dir := filepath.Join(proj, "docs/beacon/v0.1.0/tree")
	path := writeJSON(t, map[string]any{"children": []any{map[string]any{"kind": "module", "title": "Messages"}}})
	before := hashTreeFiles(t, dir)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := runCLI(t, "plan", "apply", "--project", proj, "--node", root, "--proposal", path, "--json"); err == nil {
		t.Fatal("fixture expected an index write failure")
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if before != hashTreeFiles(t, dir) {
		t.Fatal("failed expansion retained new canonical files")
	}
	mustRun(t, "plan", "apply", "--project", proj, "--node", root, "--proposal", path, "--json")
	tree := parseDoc(t, mustRun(t, "plan", "tree", "--project", proj, "--json"))
	if tree["node_count"] != float64(2) {
		t.Fatalf("retry did not recover one clean expansion: %v", tree)
	}
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
