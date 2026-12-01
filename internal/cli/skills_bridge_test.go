package cli

import (
	"beacon-go/skills"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func executorBridgeFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"VERSION":                          "1.2.3\n",
		"skills/alpha/SKILL.md":            "# alpha\n\nRead [guide](references/guide.md).\n",
		"skills/alpha/references/guide.md": "guide\n",
		"agents/reviewer.md":               "agent\n",
		"hooks/hooks.json":                 "{}\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestSkillsBridgeJSONLockDriftFails(t *testing.T) {
	root := executorBridgeFixture(t)
	lock, err := skills.BuildExecutorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "executor.json")
	if err := skills.WriteExecutorLock(path, lock); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "hooks", "hooks.json"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, "skills", "bridge", "--host", "opencode", "--executor-root", root, "--check-lock", path, "--json")
	if err == nil {
		t.Fatal("JSON drift returned success")
	}
	var check skills.LockCheck
	if err := json.Unmarshal([]byte(out), &check); err != nil {
		t.Fatalf("not one JSON document: %s: %v", out, err)
	}
	if check.Match {
		t.Fatal("drift reported match")
	}
}

func TestSkillsBridgeReportsExecutorWithoutInstalling(t *testing.T) {
	root := executorBridgeFixture(t)
	doc := parseDoc(t, mustRun(t, "skills", "bridge", "--host", "claude", "--executor-root", root, "--json"))
	if doc["schema"] != "beacon-host-bridge.v1" {
		t.Fatalf("schema: %v", doc)
	}
	exec := doc["executor"].(map[string]any)
	if doc["runtime_verified"] != false || exec["runtime_verified"] != false || !strings.Contains(doc["verification"].(string), "static") {
		t.Fatalf("static inspection overstated runtime verification: %v", doc)
	}
	if exec["root"] != root || exec["version"] != "1.2.3" {
		t.Fatalf("executor identity not read from the checkout: %v", exec)
	}
	for _, want := range []string{"beacon-go owns the confirmed requirement baseline", "never calls a model"} {
		if !strings.Contains(doc["contract"].(string), want) {
			t.Fatalf("contract missing %q", want)
		}
	}
	// Detection must not mutate the executor checkout.
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("executor checkout changed: %d entries", len(entries))
	}
}

func TestSkillsBridgeFailsClosedWhenStrict(t *testing.T) {
	out := filepath.Join(t.TempDir(), "bridge.md")
	// No --executor-root: the kernel reports absent instead of guessing a path.
	if _, err := runCLI(t, "skills", "bridge", "--host", "claude", "--strict", "--executor-root", ""); err == nil ||
		!strings.Contains(err.Error(), "bridge is absent") {
		t.Fatalf("strict absent bridge: %v", err)
	}
	mustRun(t, "skills", "bridge", "--host", "claude", "--executor-root", executorBridgeFixture(t), "--write", "--out", out)
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "# Beacon bridge rule") {
		t.Fatalf("bridge rule not written: %s", raw)
	}
	if _, err := os.Stat(filepath.Join(".beacon", "bridge")); !os.IsNotExist(err) {
		t.Fatalf("--out must not also write the default path: %v", err)
	}
}
