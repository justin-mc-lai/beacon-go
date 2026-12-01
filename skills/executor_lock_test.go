package skills

import (
	"os"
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
