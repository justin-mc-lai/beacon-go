package intenttree

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"beacon-go/internal/core"
	"beacon-go/internal/store"
)

func newInitTestStore(t *testing.T) (*store.Store, string, store.ProjectVersion, string) {
	t.Helper()
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "beacon.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	proj, err := st.Projects().Register(store.Project{RootPath: root, Name: "demo"})
	if err != nil {
		t.Fatalf("register project: %v", err)
	}
	ver, err := st.Projects().AddVersion(store.ProjectVersion{
		ProjectID: proj.ID, Version: "v0.0.1", DocsRoot: "docs/beacon/v0.0.1", IsCurrent: true,
	})
	if err != nil {
		t.Fatalf("add version: %v", err)
	}
	return st, dbPath, ver, root
}

// A ledger write failure must not leave a canonical index behind: otherwise
// every retry of `plan init` fails with "tree already exists" even though no
// migration was ever recorded.
func TestInitTreeRollsBackWhenLedgerWriteFails(t *testing.T) {
	st, dbPath, ver, root := newInitTestStore(t)
	dir := TreeDir(root, ver.DocsRoot)
	rootID := shortID("nroot_", ver.ID)

	ro, err := store.OpenWithOptions(dbPath, store.OpenOptions{ReadOnly: true})
	if err != nil {
		t.Fatalf("read-only open: %v", err)
	}
	if _, _, err := InitTree(ro, root, ver.DocsRoot, ver.Version, ver.ID, "demo", "run it"); err == nil {
		_ = ro.Close()
		t.Fatalf("init over a read-only ledger must fail")
	}
	_ = ro.Close()

	if HasIndex(dir) {
		t.Fatalf("failed init left index.json behind")
	}
	if _, statErr := os.Stat(NodePath(dir, rootID)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("failed init left the root node behind: %v", statErr)
	}
	if _, statErr := os.Stat(changeJournalPath(root)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("failed init left the journal behind: %v", statErr)
	}

	got, gotDir, err := InitTree(st, root, ver.DocsRoot, ver.Version, ver.ID, "demo", "run it")
	if err != nil {
		t.Fatalf("retry init after rollback: %v", err)
	}
	if got.ID != rootID || gotDir != dir {
		t.Fatalf("retry root = %s dir %s, want %s %s", got.ID, gotDir, rootID, dir)
	}
	if !HasIndex(dir) {
		t.Fatalf("successful retry did not write the index")
	}
	if ok, err := st.Tree().HasTreeMigration(ver.ID); err != nil || !ok {
		t.Fatalf("successful retry did not record the migration: ok=%v err=%v", ok, err)
	}
}

// A crash after the ledger commit but before the journal cleanup must keep the
// finished tree. A retry reports the real state conflict and clears the stale
// journal instead of deleting canonical files.
func TestInitTreeKeepsCommittedTreeWhenJournalIsStale(t *testing.T) {
	st, _, ver, root := newInitTestStore(t)
	dir := TreeDir(root, ver.DocsRoot)

	rootNode, _, err := InitTree(st, root, ver.DocsRoot, ver.Version, ver.ID, "demo", "run it")
	if err != nil {
		t.Fatalf("initial init: %v", err)
	}
	if err := writeInitJournal(root, dir, ver.ID, []string{NodePath(dir, rootNode.ID), IndexPath(dir)}); err != nil {
		t.Fatalf("write stale journal: %v", err)
	}

	_, _, err = InitTree(st, root, ver.DocsRoot, ver.Version, ver.ID, "demo", "run it")
	if err == nil {
		t.Fatalf("re-init over a complete tree must fail")
	}
	if code, ok := core.ReasonCodeOf(err); !ok || code != ReasonStateConflict {
		t.Fatalf("re-init reason = %q (%v), want %s", code, err, ReasonStateConflict)
	}
	if !HasIndex(dir) {
		t.Fatalf("recovery deleted the committed tree")
	}
	if _, err := st.Tree().GetTreeMigration(ver.ID); err != nil {
		t.Fatalf("committed migration lost during recovery: %v", err)
	}
	if _, statErr := os.Stat(changeJournalPath(root)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("stale journal not cleared: %v", statErr)
	}
}

// A custom docs root has a different depth than docs/beacon/<version>, so the
// old "four parents up" guess placed the lock (and journal) outside the
// project. The lock must stay under the explicit project root.
func TestInitTreeLocksUnderExplicitProjectRoot(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "beacon.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	proj, err := st.Projects().Register(store.Project{RootPath: root, Name: "demo"})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	const docsRoot = "custom/requirements"
	ver, err := st.Projects().AddVersion(store.ProjectVersion{
		ProjectID: proj.ID, Version: "v0.0.1", DocsRoot: docsRoot, IsCurrent: true,
	})
	if err != nil {
		t.Fatalf("add version: %v", err)
	}
	if _, _, err := InitTree(st, root, docsRoot, ver.Version, ver.ID, "demo", "x"); err != nil {
		t.Fatalf("init with custom docs root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".beacon", "locks", "tree-change.lock")); err != nil {
		t.Fatalf("lock not under explicit project root: %v", err)
	}
	escaped := filepath.Join(filepath.Dir(root), ".beacon", "locks", "tree-change.lock")
	if _, err := os.Stat(escaped); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock escaped the project root to %s: %v", escaped, err)
	}
}

// A crash after the root/index writes but before the ledger commit leaves the
// journal with no migration record; recovery rolls the files back and the
// retry succeeds with the same deterministic root id.
func TestInitTreeRecoversInterruptedInit(t *testing.T) {
	st, _, ver, root := newInitTestStore(t)
	dir := TreeDir(root, ver.DocsRoot)
	rootID := shortID("nroot_", ver.ID)

	// The journal is written before the files exist, matching a real
	// interrupted init: its "old" content is empty for both paths.
	if err := writeInitJournal(root, dir, ver.ID, []string{NodePath(dir, rootID), IndexPath(dir)}); err != nil {
		t.Fatalf("write init journal: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "nodes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(NodePath(dir, rootID), []byte(`{"partial":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(IndexPath(dir), []byte(`{"partial":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got, _, err := InitTree(st, root, ver.DocsRoot, ver.Version, ver.ID, "demo", "run it")
	if err != nil {
		t.Fatalf("init over an interrupted tree: %v", err)
	}
	if got.ID != rootID {
		t.Fatalf("recovered root id = %s, want %s", got.ID, rootID)
	}
	if _, err := ReadNode(dir, rootID); err != nil {
		t.Fatalf("recovered root node is not canonical: %v", err)
	}
	if _, err := ReadIndex(dir); err != nil {
		t.Fatalf("recovered index is not canonical: %v", err)
	}
}
