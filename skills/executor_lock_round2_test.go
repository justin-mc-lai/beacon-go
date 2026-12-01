package skills

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExecutorLockRejectsGitDiscoveryFailures(t *testing.T) {
	for _, mode := range []string{"corrupt-config", "dangling-git", "missing-git"} {
		t.Run(mode, func(t *testing.T) {
			root := executorFixture(t, false)
			plugin := filepath.Join(root, "plugins/p")
			writeFile(t, filepath.Join(plugin, "skills/a/SKILL.md"), "skill")
			switch mode {
			case "corrupt-config":
				if out, err := exec.Command("git", "init", root).CombinedOutput(); err != nil {
					t.Fatalf("git init: %s %v", out, err)
				}
				writeFile(t, filepath.Join(root, ".git/config"), "[broken")
			case "dangling-git":
				if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), filepath.Join(root, ".git")); err != nil {
					t.Fatal(err)
				}
			case "missing-git":
				t.Setenv("PATH", t.TempDir())
			}
			if _, err := BuildExecutorLock(plugin); err == nil {
				t.Fatal("unsafe Git discovery produced a lock")
			}
			if rep := DetectExecutor(plugin); rep.Verdict == "ready" {
				t.Fatal("unsafe Git discovery reported ready")
			}
		})
	}
}

func TestExecutorLockRejectsOutputInsideCheckout(t *testing.T) {
	for _, mode := range []string{"absolute", "relative", "ancestor-link", "file-link"} {
		t.Run(mode, func(t *testing.T) {
			root := executorFixture(t, false)
			lock, err := BuildExecutorLock(root)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, "new-dir/lock.json")
			switch mode {
			case "relative":
				cwd, err := os.Getwd()
				if err != nil {
					t.Fatal(err)
				}
				path, err = filepath.Rel(cwd, path)
				if err != nil {
					t.Fatal(err)
				}
			case "ancestor-link":
				alias := filepath.Join(t.TempDir(), "alias")
				if err := os.Symlink(root, alias); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(alias, "new-dir/lock.json")
			case "file-link":
				target := filepath.Join(root, "existing.json")
				writeFile(t, target, "original")
				path = filepath.Join(t.TempDir(), "alias.json")
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			}
			if err := WriteExecutorLock(path, lock); err == nil {
				t.Fatal("lock output inside hashed checkout accepted")
			}
			if _, err := os.Stat(filepath.Join(root, "new-dir")); !os.IsNotExist(err) {
				t.Fatalf("rejected output left a directory: %v", err)
			}
			if mode == "file-link" {
				raw, err := os.ReadFile(filepath.Join(root, "existing.json"))
				if err != nil || string(raw) != "original" {
					t.Fatalf("existing target changed: %q %v", raw, err)
				}
			}
		})
	}
}

func TestExecutorLockRejectsLinkedDependency(t *testing.T) {
	root := executorFixture(t, false)
	dir := filepath.Join(root, "node_modules")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "pkg")); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildExecutorLock(root); err == nil {
		t.Fatal("linked runtime dependency produced a lock")
	}
	if rep := DetectExecutor(root); rep.Verdict == "ready" {
		t.Fatal("linked runtime dependency reported ready")
	}
}
