package cli

import (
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

func TestSkillsBridgeReportsExecutorWithoutInstalling(t *testing.T) {
	root := executorBridgeFixture(t)
	doc := parseDoc(t, mustRun(t, "skills", "bridge", "--executor-root", root, "--json"))
	if doc["schema"] != "beacon-host-bridge.v1" {
		t.Fatalf("schema: %v", doc)
	}
	exec := doc["executor"].(map[string]any)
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
	if _, err := runCLI(t, "skills", "bridge", "--strict", "--executor-root", ""); err == nil ||
		!strings.Contains(err.Error(), "bridge_executor_absent") {
		t.Fatalf("strict absent bridge: %v", err)
	}
	mustRun(t, "skills", "bridge", "--executor-root", executorBridgeFixture(t), "--write", "--out", out)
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
