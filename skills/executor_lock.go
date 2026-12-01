package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ExecutorLockSchema is the version stamp of a pinned executor dependency.
//
// The lock is the composer.lock of this bridge, not a package manager: it
// records exactly which upstream checkout a project was verified against, so an
// upgrade is a visible diff instead of a silent drift. Installing and upgrading
// stay with the upstream's own installer; beacon never copies or rewrites the
// tree.
const ExecutorLockSchema = "beacon-executor-lock.v1"

// LockChangeReason values name what moved between the lock and the checkout.
const (
	LockVersionChanged = "executor_version_changed"
	LockCommitChanged  = "executor_commit_changed"
	LockContentChanged = "executor_content_changed"
	LockSurfaceChanged = "executor_surface_changed"
	LockAbsent         = "executor_absent"
)

// ExecutorLock pins one installed executor checkout.
type ExecutorLock struct {
	Schema        string         `json:"schema"`
	Name          string         `json:"name"`
	Version       string         `json:"version,omitempty"`
	Commit        string         `json:"commit,omitempty"`
	Licenses      []string       `json:"licenses,omitempty"`
	Surfaces      map[string]int `json:"surfaces"`
	ContentSHA256 string         `json:"content_sha256"`
}

// LockChange is one concrete difference between the lock and the checkout.
type LockChange struct {
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

// LockCheck is the verification result. Match is the only pass state.
type LockCheck struct {
	Schema    string       `json:"schema"`
	Match     bool         `json:"match"`
	Changes   []LockChange `json:"changes"`
	Locked    ExecutorLock `json:"locked"`
	Installed ExecutorLock `json:"installed"`
}

// lockSurfaceDirs is the surface set the content hash covers. It matches the
// detector's table, so a lock and a bridge report describe the same tree.
var lockSurfaceDirs = []string{"skills", "agents", "hooks", "playbooks"}

// BuildExecutorLock pins the checkout as it is now.
func BuildExecutorLock(root string) (ExecutorLock, error) {
	rep := DetectExecutor(root)
	if rep.Verdict == "absent" {
		return ExecutorLock{}, errors.New(ReasonBridgeExecutorAbsent + ": no executor surfaces under " + rep.Root)
	}
	content, err := executorContentHash(rep.Root)
	if err != nil {
		return ExecutorLock{}, err
	}
	lock := ExecutorLock{
		Schema: ExecutorLockSchema, Name: filepath.Base(rep.Root),
		Version: rep.Version, Commit: rep.Commit, Licenses: rep.Licenses,
		Surfaces: map[string]int{}, ContentSHA256: content,
	}
	for _, s := range rep.Surfaces {
		lock.Surfaces[s.Kind] = s.Count
	}
	return lock, nil
}

// VerifyExecutorLock compares a pinned lock with the checkout on disk.
func VerifyExecutorLock(root string, lock ExecutorLock) (LockCheck, error) {
	if strings.TrimSpace(lock.Schema) != "" && lock.Schema != ExecutorLockSchema {
		return LockCheck{}, fmt.Errorf("unknown lock schema %q (want %s)", lock.Schema, ExecutorLockSchema)
	}
	check := LockCheck{Schema: ExecutorLockSchema, Locked: lock, Changes: []LockChange{}}
	installed, err := BuildExecutorLock(root)
	if err != nil {
		check.Changes = append(check.Changes, LockChange{Reason: LockAbsent, Detail: err.Error()})
		return check, nil
	}
	check.Installed = installed
	add := func(reason, detail string) {
		check.Changes = append(check.Changes, LockChange{Reason: reason, Detail: detail})
	}
	if installed.Version != lock.Version {
		add(LockVersionChanged, "version "+orDash(lock.Version)+" -> "+orDash(installed.Version))
	}
	if installed.Commit != lock.Commit {
		add(LockCommitChanged, "commit "+shortCommit(lock.Commit)+" -> "+shortCommit(installed.Commit))
	}
	for _, kind := range sortedKeys(lock.Surfaces, installed.Surfaces) {
		if lock.Surfaces[kind] != installed.Surfaces[kind] {
			add(LockSurfaceChanged, fmt.Sprintf("%s %d -> %d", kind, lock.Surfaces[kind], installed.Surfaces[kind]))
		}
	}
	if installed.ContentSHA256 != lock.ContentSHA256 {
		add(LockContentChanged, "content hash "+shortCommit(lock.ContentSHA256)+" -> "+shortCommit(installed.ContentSHA256))
	}
	check.Match = len(check.Changes) == 0
	return check, nil
}

// LoadExecutorLock reads a lock file. Unknown fields are rejected so a lock
// written by another schema generation cannot be silently half-read.
func LoadExecutorLock(path string) (ExecutorLock, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ExecutorLock{}, err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var lock ExecutorLock
	if err := dec.Decode(&lock); err != nil {
		return ExecutorLock{}, err
	}
	return lock, nil
}

// WriteExecutorLock persists a lock as committed project state.
func WriteExecutorLock(path string, lock ExecutorLock) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// executorContentHash hashes every file the executor provides, in a stable
// order. Directory names alone would miss an edit inside a skill body.
func executorContentHash(root string) (string, error) {
	sum := sha256.New()
	var files []string
	for _, surface := range lockSurfaceDirs {
		dir := filepath.Join(root, surface)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			files = append(files, path)
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	sort.Strings(files)
	for _, path := range files {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return "", err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		fileSum := sha256.Sum256(raw)
		fmt.Fprintf(sum, "%s\x00%x\n", filepath.ToSlash(rel), fileSum)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func sortedKeys(a, b map[string]int) []string {
	seen := map[string]bool{}
	for k := range a {
		seen[k] = true
	}
	for k := range b {
		seen[k] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func shortCommit(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	if s == "" {
		return "-"
	}
	return s
}
