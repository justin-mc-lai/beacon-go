package store

import (
	"strings"
	"testing"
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
