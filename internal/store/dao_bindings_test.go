package store

import (
	"strings"
	"testing"

	"beacon-go/internal/core"
)

func seedBindingRun(t *testing.T, s *Store) string {
	t.Helper()
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, stmt := range []string{
		`INSERT INTO projects VALUES('p','/fixture','fixture','now')`,
		`INSERT INTO project_versions VALUES('v','p','v0.0.1','docs/beacon/v0.0.1',1)`,
		`INSERT INTO runs(id,run_kind,status,iteration,started_at,record_origin,project_version_id,node_id,contract_fingerprint,scope_hash)
		 VALUES('r','goal','Running',0,'now','tree','v','node','` + a + `','` + b + `')`,
	} {
		if _, err := s.DB().Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}
	return b
}

func TestRunBindingInsertListCurrent(t *testing.T) {
	s, _ := openTestStore(t)
	scope := seedBindingRun(t, s)

	b1, err := s.RunBindings().Insert(RunBinding{
		RunID: "r", Generation: 1, ProjectVersionID: "v", NodeID: "node",
		ScopeHash: scope, ContractFingerprint: strings.Repeat("a", 64), AuthorizedBy: "owner",
	})
	if err != nil {
		t.Fatalf("insert gen1: %v", err)
	}
	if b1.ID == "" || b1.CreatedAt == "" {
		t.Fatalf("insert did not stamp id/created_at: %+v", b1)
	}
	if _, err := s.RunBindings().Insert(RunBinding{
		RunID: "r", Generation: 2, ProjectVersionID: "v", NodeID: "node",
		ScopeHash: scope, ContractFingerprint: strings.Repeat("a", 64), AuthorizedBy: "owner",
		SupersedesGeneration: 1,
	}); err != nil {
		t.Fatalf("insert gen2: %v", err)
	}
	list, err := s.RunBindings().List("r")
	if err != nil || len(list) != 2 || list[0].Generation != 1 || list[1].Generation != 2 {
		t.Fatalf("list: %+v %v", list, err)
	}
	cur, err := s.RunBindings().Current("r")
	if err != nil || cur.Generation != 2 {
		t.Fatalf("current: %+v %v", cur, err)
	}
}

func TestRunBindingRejectsInvalidAndImmutable(t *testing.T) {
	s, _ := openTestStore(t)
	scope := seedBindingRun(t, s)
	base := RunBinding{RunID: "r", ProjectVersionID: "v", NodeID: "node",
		ScopeHash: scope, ContractFingerprint: strings.Repeat("a", 64), AuthorizedBy: "owner"}

	bad := base
	bad.Generation = 0
	if _, err := s.RunBindings().Insert(bad); err == nil {
		t.Fatal("generation 0 accepted")
	}
	bad = base
	bad.Generation = 1
	bad.SupersedesGeneration = 1
	if _, err := s.RunBindings().Insert(bad); err == nil {
		t.Fatal("supersedes>=generation accepted")
	}
	bad = base
	bad.Generation = 1
	bad.AuthorizedBy = ""
	if _, err := s.RunBindings().Insert(bad); err == nil {
		t.Fatal("blank authorized_by accepted")
	}

	if _, err := s.RunBindings().Insert(func() RunBinding { x := base; x.Generation = 1; return x }()); err != nil {
		t.Fatalf("valid insert: %v", err)
	}
	if _, err := s.RunBindings().Insert(func() RunBinding { x := base; x.Generation = 1; return x }()); err == nil {
		t.Fatal("duplicate (run_id, generation) accepted")
	}
	if _, err := s.DB().Exec(`UPDATE run_bindings SET generation=9 WHERE generation=1`); err == nil {
		t.Fatal("binding update accepted")
	}
	if _, err := s.DB().Exec(`DELETE FROM run_bindings WHERE generation=1`); err == nil {
		t.Fatal("binding delete accepted")
	}
}

func TestInstallRunBindingProjectsAndSupersedes(t *testing.T) {
	s, _ := openTestStore(t)
	seedBindingRun(t, s) // project/version 'p'/'v' plus a bound tree run 'r'
	run, err := s.Runs().CreateRun(Run{Origin: "tree", ProjectVersionID: "v", NodeID: "n", RunKind: "goal", Status: core.RunRunning})
	if err != nil {
		t.Fatalf("create unbound tree run: %v", err)
	}
	scope, fp := strings.Repeat("b", 64), strings.Repeat("a", 64)

	b1, err := s.InstallRunBinding(RunBinding{RunID: run.ID, NodeID: "n", ScopeHash: scope, ContractFingerprint: fp, AuthorizedBy: "owner"})
	if err != nil || b1.Generation != 1 || b1.SupersedesGeneration != 0 {
		t.Fatalf("install gen1: %+v %v", b1, err)
	}
	var node, gotFP, gotScope string
	var bg, rev int
	if err := s.DB().QueryRow(`SELECT node_id,contract_fingerprint,scope_hash,binding_generation,runtime_revision FROM runs WHERE id=?`, run.ID).
		Scan(&node, &gotFP, &gotScope, &bg, &rev); err != nil || node != "n" || gotFP != fp || gotScope != scope || bg != 1 || rev != 1 {
		t.Fatalf("projection gen1: %q %q %q %d %d %v", node, gotFP, gotScope, bg, rev, err)
	}
	b2, err := s.InstallRunBinding(RunBinding{RunID: run.ID, NodeID: "n", ScopeHash: scope, ContractFingerprint: fp, AuthorizedBy: "owner"})
	if err != nil || b2.Generation != 2 || b2.SupersedesGeneration != 1 {
		t.Fatalf("install gen2: %+v %v", b2, err)
	}
	if err := s.DB().QueryRow(`SELECT binding_generation,runtime_revision FROM runs WHERE id=?`, run.ID).Scan(&bg, &rev); err != nil || bg != 2 || rev != 2 {
		t.Fatalf("projection gen2: %d %d %v", bg, rev, err)
	}
	var events int
	if err := s.DB().QueryRow(`SELECT count(*) FROM lifecycle_events WHERE run_id=? AND event_type='binding_installed'`, run.ID).Scan(&events); err != nil || events != 2 {
		t.Fatalf("binding_installed events=%d %v", events, err)
	}
	if _, err := s.InstallRunBinding(RunBinding{RunID: run.ID, NodeID: "n", ScopeHash: "short", ContractFingerprint: fp, AuthorizedBy: "owner"}); err == nil {
		t.Fatal("short scope hash accepted")
	}
	if _, err := s.InstallRunBinding(RunBinding{RunID: "missing", NodeID: "n", ScopeHash: scope, ContractFingerprint: fp, AuthorizedBy: "owner"}); err == nil {
		t.Fatal("binding on a missing run accepted")
	}
}
