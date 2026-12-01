package skills

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExecutorLockPinsAndDetectsDrift(t *testing.T) {
	root := executorFixture(t, false)
	lock, err := BuildExecutorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	if lock.Schema != ExecutorLockSchema || lock.Version != "9.9.9" || lock.ContentSHA256 == "" {
		t.Fatalf("lock identity: %+v", lock)
	}
	if lock.Surfaces["skills"] != 1 || lock.Surfaces["agents"] != 1 {
		t.Fatalf("lock surfaces: %+v", lock.Surfaces)
	}

	match, err := VerifyExecutorLock(root, lock)
	if err != nil {
		t.Fatal(err)
	}
	if !match.Match || len(match.Changes) != 0 {
		t.Fatalf("unchanged checkout must match: %+v", match.Changes)
	}

	// An edit inside a skill body is drift even when the version is unchanged.
	if err := os.WriteFile(filepath.Join(root, "skills", "alpha", "references", "guide.md"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drift, err := VerifyExecutorLock(root, lock)
	if err != nil {
		t.Fatal(err)
	}
	if drift.Match || !hasLockChange(drift, LockContentChanged) {
		t.Fatalf("content drift not detected: %+v", drift.Changes)
	}
	if hasLockChange(drift, LockVersionChanged) {
		t.Fatalf("an edit must not be reported as a version change: %+v", drift.Changes)
	}
}

func TestExecutorLockReportsVersionAndAbsence(t *testing.T) {
	root := executorFixture(t, false)
	lock, err := BuildExecutorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "VERSION"), []byte("10.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drift, err := VerifyExecutorLock(root, lock)
	if err != nil {
		t.Fatal(err)
	}
	if drift.Match || !hasLockChange(drift, LockVersionChanged) {
		t.Fatalf("version drift not detected: %+v", drift.Changes)
	}

	absent, err := VerifyExecutorLock(filepath.Join(t.TempDir(), "gone"), lock)
	if err != nil {
		t.Fatal(err)
	}
	if absent.Match || !hasLockChange(absent, LockAbsent) {
		t.Fatalf("missing checkout must not match a lock: %+v", absent.Changes)
	}

	if _, err := BuildExecutorLock(t.TempDir()); err == nil {
		t.Fatal("a directory with no surfaces produced a lock")
	}
}

func TestExecutorLockRoundTripsThroughDisk(t *testing.T) {
	root := executorFixture(t, false)
	lock, err := BuildExecutorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "executor.lock.json")
	if err := WriteExecutorLock(path, lock); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadExecutorLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ContentSHA256 != lock.ContentSHA256 || loaded.Version != lock.Version {
		t.Fatalf("round trip lost fields: %+v", loaded)
	}
	if err := os.WriteFile(path, []byte(`{"schema":"beacon-executor-lock.v1","extra":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadExecutorLock(path); err == nil {
		t.Fatal("unknown lock field accepted")
	}
}

func hasLockChange(check LockCheck, reason string) bool {
	for _, c := range check.Changes {
		if c.Reason == reason {
			return true
		}
	}
	return false
}

func TestExecutorLockCoversCheckoutFiles(t *testing.T) {
	for _, name := range []string{"opencode/index.js", ".claude-plugin/plugin.json", "models.json", "LICENSE", "src/main.ts", "hooks.json", "node_modules/pkg/index.js", "__pycache__/runtime.pyc", ".cache/generated", ".turbo/runtime"} {
		t.Run(name, func(t *testing.T) {
			root := executorFixture(t, false)
			writeFile(t, filepath.Join(root, name), "before")
			lock, err := BuildExecutorLock(root)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(root, name), "after")
			check, err := VerifyExecutorLock(root, lock)
			if err != nil || check.Match {
				t.Fatalf("file edit escaped lock: %s check=%+v err=%v", name, check, err)
			}
		})
	}
}

func TestExecutorLockRejectsLinksAndEmptyRoot(t *testing.T) {
	if _, err := BuildExecutorLock(" "); err == nil {
		t.Fatal("blank root accepted")
	}
	root := executorFixture(t, false)
	target := filepath.Join(t.TempDir(), "target.md")
	writeFile(t, target, "outside")
	if err := os.Symlink(target, filepath.Join(root, "skills", "alpha", "linked.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildExecutorLock(root); err == nil {
		t.Fatal("symlink accepted by lock")
	}
	if rep := DetectExecutor(root); rep.Verdict == "ready" {
		t.Fatal("symlink checkout reported ready")
	}
}

func TestExecutorLockBoundaryCases(t *testing.T) {
	root := executorFixture(t, false)
	lock, err := BuildExecutorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{filepath.Join(root, "."), root + string(filepath.Separator)} {
		check, err := VerifyExecutorLock(alias, lock)
		if err != nil || !check.Match {
			t.Fatalf("alias drift: %+v %v", check, err)
		}
	}
	if out, err := exec.Command("git", "init", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s %v", out, err)
	}
	writeFile(t, filepath.Join(root, ".git/audit"), "ignored")
	check, err := VerifyExecutorLock(root, lock)
	if err != nil || !check.Match {
		t.Fatalf("cache drift: %+v %v", check, err)
	}
	path := filepath.Join(t.TempDir(), "lock.json")
	for _, body := range []string{`{}`, `{"schema":"unknown"}`, `{"schema":"beacon-executor-lock.v2"} {}`, `{"schema":"beacon-executor-lock.v2","extra":1}`} {
		writeFile(t, path, body)
		if _, err := LoadExecutorLock(path); err == nil {
			t.Fatalf("invalid lock accepted: %s", body)
		}
	}
	writeFile(t, filepath.Join(root, "skills/alpha/SKILL.md"), "[escape](../../../outside.md)")
	if rep := DetectExecutor(root); rep.Verdict == "ready" {
		t.Fatal("outside reference reported ready")
	}
}

func TestExecutorLockRejectsLinkedRootAndSurface(t *testing.T) {
	for _, directory := range []bool{false, true} {
		t.Run(map[bool]string{false: "file", true: "directory"}[directory], func(t *testing.T) {
			root := executorFixture(t, false)
			target := filepath.Join(t.TempDir(), "target")
			if directory {
				if err := os.Mkdir(target, 0o755); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFile(t, target, "body")
			}
			if err := os.Symlink(target, filepath.Join(root, "linked")); err != nil {
				t.Fatal(err)
			}
			if _, err := BuildExecutorLock(root); err == nil {
				t.Fatal("link accepted")
			}
		})
	}
	root := executorFixture(t, false)
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildExecutorLock(alias); err == nil {
		t.Fatal("linked root accepted")
	}
}

func TestExecutorLockIncludesCheckoutOutsidePlugin(t *testing.T) {
	checkout := executorFixture(t, false)
	// A local repository proves that a nested plugin cannot omit repository entrypoints.
	for _, args := range [][]string{{"init", checkout}, {"-C", checkout, "add", "."}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git fixture: %s %v", out, err)
		}
	}
	plugin := filepath.Join(checkout, "plugins/pstack")
	writeFile(t, filepath.Join(plugin, "skills/a/SKILL.md"), "skill")
	lock, err := BuildExecutorLock(plugin)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(checkout, "opencode/index.js"), "changed entrypoint")
	check, err := VerifyExecutorLock(plugin, lock)
	if err != nil || check.Match {
		t.Fatalf("repository entrypoint escaped: %+v %v", check, err)
	}
	if len(lock.Licenses) != 1 {
		t.Fatalf("repository license omitted: %+v", lock)
	}
}
