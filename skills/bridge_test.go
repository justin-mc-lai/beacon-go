package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func executorFixture(t *testing.T, broken bool) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "VERSION"), "9.9.9\n")
	writeFile(t, filepath.Join(root, "LICENSE"), "fixture license\n")
	writeFile(t, filepath.Join(root, "skills", "alpha", "SKILL.md"),
		"# alpha\n\nRead [the guide](references/guide.md) before acting.\n"+
			"Also see [external](https://example.test/x.md) and [anchored](#section).\n")
	writeFile(t, filepath.Join(root, "skills", "alpha", "references", "guide.md"), "guide\n")
	if broken {
		writeFile(t, filepath.Join(root, "skills", "beta", "SKILL.md"),
			"# beta\n\nRead [missing](references/gone.md) first.\n")
	}
	writeFile(t, filepath.Join(root, "agents", "reviewer.md"), "agent\n")
	writeFile(t, filepath.Join(root, "playbooks", "ship.md"), "playbook\n")
	writeFile(t, filepath.Join(root, "hooks", "hooks.json"), "{}\n")
	return root
}

func TestDetectExecutorReportsRealSurfaces(t *testing.T) {
	rep := DetectExecutor(executorFixture(t, false))
	if rep.Version != "9.9.9" {
		t.Fatalf("version not read from the checkout: %+v", rep)
	}
	if len(rep.Licenses) != 1 || rep.Licenses[0] != "LICENSE" {
		t.Fatalf("license not reported: %+v", rep)
	}
	if rep.Verdict != "ready" || len(rep.Missing) != 0 || len(rep.Broken) != 0 {
		t.Fatalf("complete checkout must be ready: %+v", rep)
	}
	counts := map[string]int{}
	for _, s := range rep.Surfaces {
		counts[s.Kind] = s.Count
	}
	if counts["skills"] != 1 || counts["agents"] != 1 || counts["playbooks"] != 1 || counts["hooks"] != 1 {
		t.Fatalf("surface counts wrong: %+v", counts)
	}
}

func TestDetectExecutorFailsClosed(t *testing.T) {
	absent := DetectExecutor(filepath.Join(t.TempDir(), "nope"))
	if absent.Verdict != "absent" || !hasCode(absent.ReasonCodes, ReasonBridgeExecutorAbsent) {
		t.Fatalf("missing checkout must be absent: %+v", absent)
	}
	partial := DetectExecutor(executorFixture(t, true))
	if partial.Verdict != "partial" || !hasCode(partial.ReasonCodes, ReasonBridgeReferenceBroken) {
		t.Fatalf("broken reference must not report ready: %+v", partial)
	}
	if len(partial.Broken) != 1 || partial.Broken[0].Ref != "references/gone.md" {
		t.Fatalf("broken reference set wrong: %+v", partial.Broken)
	}
}

func TestDetectBridgeLaneSplitAndVerbatimContract(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "opencode", "skills", "beacon-go", "SKILL.md"), "router\n")
	writeFile(t, filepath.Join(home, ".config", "opencode", "skills", "beacon-go-plan", "SKILL.md"), "plan\n")

	rep, err := DetectBridge("opencode", home, executorFixture(t, false))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Verdict != "ready" || len(rep.Beacon) != 2 {
		t.Fatalf("ready bridge expected: %+v", rep)
	}
	for _, want := range []string{
		"beacon-go owns the confirmed requirement baseline",
		"executor owns planning",
		"never calls a model",
		"reported as unverified",
	} {
		if !strings.Contains(rep.Contract, want) {
			t.Fatalf("bridge rule missing %q:\n%s", want, rep.Contract)
		}
	}

	absent, err := DetectBridge("opencode", home, "")
	if err != nil {
		t.Fatal(err)
	}
	if absent.Verdict != "absent" || !hasCode(absent.ReasonCodes, ReasonBridgeExecutorAbsent) {
		t.Fatalf("an unset executor root must be absent, never guessed: %+v", absent)
	}

	empty, err := DetectBridge("opencode", t.TempDir(), executorFixture(t, false))
	if err != nil {
		t.Fatal(err)
	}
	if empty.Verdict != "partial" || !hasCode(empty.ReasonCodes, ReasonBridgeHostSkillsAbsent) {
		t.Fatalf("a host without beacon skills must be partial: %+v", empty)
	}
}

func hasCode(codes []string, want string) bool {
	for _, c := range codes {
		if c == want {
			return true
		}
	}
	return false
}
