package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// ExecutorLockSchema is the version stamp of a pinned executor dependency.
//
// The lock is the composer.lock of this bridge, not a package manager: it
// records the inspected local checkout, not a runtime compatibility verdict, so an
// upgrade is a visible diff instead of a silent drift. Installing and upgrading
// stay with the upstream's own installer; beacon never copies or rewrites the
// tree.
const ExecutorLockSchema = "beacon-executor-lock.v2"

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
	CheckoutRoot  string         `json:"checkout_root"`
	Scope         string         `json:"scope"`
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

// BuildExecutorLock pins the checkout as it is now.
func BuildExecutorLock(root string) (ExecutorLock, error) {
	rep := DetectExecutor(root)
	if rep.Verdict == "absent" {
		return ExecutorLock{}, errors.New(ReasonBridgeExecutorAbsent + ": no executor surfaces under " + rep.Root)
	}
	checkout, err := executorCheckoutRoot(rep.Root)
	if err != nil {
		return ExecutorLock{}, err
	}
	content, err := executorContentHash(checkout)
	if err != nil {
		return ExecutorLock{}, err
	}
	lock := ExecutorLock{
		CheckoutRoot: checkout, Scope: "checkout-regular-files.v2",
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
	if err := validateExecutorLock(lock); err != nil {
		return LockCheck{}, err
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
	if installed.Scope != lock.Scope || installed.Name != lock.Name || strings.Join(installed.Licenses, "\x00") != strings.Join(lock.Licenses, "\x00") {
		add(LockContentChanged, "lock identity or coverage changed")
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
	if err := dec.Decode(new(any)); err != io.EOF {
		return ExecutorLock{}, errors.New("lock must contain one JSON document")
	}
	if err := validateExecutorLock(lock); err != nil {
		return ExecutorLock{}, err
	}
	return lock, nil
}

// WriteExecutorLock persists a lock as committed project state.
func WriteExecutorLock(path string, lock ExecutorLock) error {
	if err := validateExecutorLock(lock); err != nil {
		return err
	}
	output, err := executorOutputPath(path)
	if err != nil {
		return err
	}
	checkout, err := filepath.EvalSymlinks(lock.CheckoutRoot)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(checkout, output)
	if err != nil {
		return err
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("executor lock output must be outside the executor checkout")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// executorOutputPath resolves existing ancestors without creating missing ones.
func executorOutputPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(abs); err == nil {
		return filepath.EvalSymlinks(abs)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	parent, err := executorOutputPath(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(abs)), nil
}

// executorContentHash covers checkout files, including executable bits. Git
// metadata is excluded. Dependencies, caches and build outputs are included
// because hosts may execute them. Links and special files outside Git metadata
// are rejected; Git discovery separately rejects linked .git markers.
func executorContentHash(root string) (string, error) {
	sum := sha256.New()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			if !d.IsDir() && !d.Type().IsRegular() {
				return fmt.Errorf("unsupported Git metadata marker: %s", path)
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsupported executor file (links are not accepted): %s", path)
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return "", err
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
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(sum, "%s\x00%o\x00%x\n", filepath.ToSlash(rel), info.Mode().Perm()&0o111, fileSum)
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

func executorCheckoutRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("executor root must not be blank")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", errors.New("executor root must be a regular directory, not a link")
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	gitMarker := false
	for dir := abs; ; dir = filepath.Dir(dir) {
		marker, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil {
			if !marker.IsDir() && !marker.Mode().IsRegular() {
				return "", fmt.Errorf("unsupported Git metadata marker: %s", filepath.Join(dir, ".git"))
			}
			gitMarker = true
			break
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	cmd := exec.Command("git", "-C", abs, "rev-parse", "--show-toplevel")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err == nil {
		return filepath.EvalSymlinks(strings.TrimSpace(string(out)))
	}
	var exit *exec.ExitError
	if !gitMarker && errors.As(err, &exit) && exit.ExitCode() == 128 && strings.HasPrefix(string(exit.Stderr), "fatal: not a git repository (or any of the parent directories): .git") {
		return abs, nil
	}
	return "", fmt.Errorf("cannot establish executor checkout root: %w", err)
}

func validateExecutorLock(lock ExecutorLock) error {
	if lock.Schema != ExecutorLockSchema {
		return fmt.Errorf("unknown lock schema %q; regenerate the lock", lock.Schema)
	}
	if strings.TrimSpace(lock.Name) == "" || lock.Scope != "checkout-regular-files.v2" || !filepath.IsAbs(lock.CheckoutRoot) || len(lock.Surfaces) == 0 {
		return errors.New("incomplete executor lock")
	}
	raw, err := hex.DecodeString(lock.ContentSHA256)
	if err != nil || len(raw) != sha256.Size {
		return errors.New("invalid executor content hash")
	}
	for kind, count := range lock.Surfaces {
		if count <= 0 {
			return errors.New("invalid surface count")
		}
		switch kind {
		case "skills", "agents", "hooks", "playbooks":
		default:
			return fmt.Errorf("unknown surface %q", kind)
		}
	}
	return nil
}
