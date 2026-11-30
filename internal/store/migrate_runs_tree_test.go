package store

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"beacon-go/internal/core"
)

const oldRunDDL = `CREATE TABLE runs (
 id TEXT PRIMARY KEY, feature_id TEXT NOT NULL REFERENCES feature_packages(id),
 run_kind TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN (%s)), iteration INTEGER NOT NULL DEFAULT 0,
 started_at TEXT NOT NULL, ended_at TEXT, metadata_json TEXT NOT NULL DEFAULT '{}')`

const oldV3RunsDDL = `CREATE TABLE runs (
 id TEXT PRIMARY KEY, feature_id TEXT REFERENCES feature_packages(id),
 run_kind TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN (%s)), iteration INTEGER NOT NULL DEFAULT 0,
 started_at TEXT NOT NULL, ended_at TEXT, metadata_json TEXT NOT NULL DEFAULT '{}',
 record_origin TEXT NOT NULL DEFAULT 'package', project_version_id TEXT REFERENCES project_versions(id),
 node_id TEXT, contract_fingerprint TEXT, scope_hash TEXT,
 CHECK (
  (record_origin IN ('package','history') AND feature_id IS NOT NULL
   AND project_version_id IS NULL AND node_id IS NULL AND contract_fingerprint IS NULL AND scope_hash IS NULL)
  OR (record_origin='tree' AND feature_id IS NULL AND project_version_id IS NOT NULL
   AND node_id IS NOT NULL AND length(trim(node_id))>0
   AND contract_fingerprint IS NOT NULL AND length(contract_fingerprint)=64
   AND scope_hash IS NOT NULL AND length(scope_hash)=64)))`

const oldGateDDL = `CREATE TABLE gate_results (
 id TEXT PRIMARY KEY, feature_id TEXT NOT NULL REFERENCES feature_packages(id),
 gate_type TEXT NOT NULL, verdict TEXT NOT NULL, reason_codes_json TEXT NOT NULL DEFAULT '[]',
 evaluated_at TEXT NOT NULL)`

const oldArtifactDDL = `CREATE TABLE artifact_refs (
 id TEXT PRIMARY KEY, run_id TEXT NOT NULL, kind TEXT NOT NULL, abs_path TEXT NOT NULL,
 content_hash TEXT NOT NULL, size_bytes INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL,
 scope_kind TEXT NOT NULL DEFAULT 'feature', scope_id TEXT NOT NULL DEFAULT '')`

func treeMigrationFixture(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "v2.db")
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, ddl := range schemaDDL() {
		switch {
		case strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS runs ("):
			ddl = fmt.Sprintf(oldRunDDL, runStatusCheckList())
		case strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS lifecycle_events ("):
			ddl = strings.Replace(ddl, "feature_id TEXT,", "feature_id TEXT NOT NULL,", 1)
		case strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS gate_results ("):
			ddl = oldGateDDL
		case strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS artifact_refs ("):
			ddl = oldArtifactDDL
		}
		if strings.Contains(ddl, "run_bindings") || strings.Contains(ddl, "CREATE TRIGGER") ||
			strings.Contains(ddl, "idx_gate_results_run") || strings.Contains(ddl, "idx_runs_tree_scope") || strings.Contains(ddl, "release_approvals") {
			continue
		}
		if _, err := db.Exec(ddl); err != nil {
			t.Fatalf("fixture DDL: %v\n%s", err, ddl)
		}
	}
	for _, stmt := range []string{
		`INSERT INTO store_meta VALUES('writer_track','track_v2_go')`,
		`INSERT INTO projects VALUES('p','/fixture','fixture','now')`,
		`INSERT INTO project_versions VALUES('v','p','v0.0.1','docs/beacon/v0.0.1',1)`,
		`INSERT INTO feature_packages VALUES('old','v','old','old/truth.md','old/tests.md','verified')`,
		`INSERT INTO runs(rowid,id,feature_id,run_kind,status,iteration,started_at,metadata_json) VALUES(71,'old-run','old','goal','Running',4,'now','{ "old": true }')`,
		`INSERT INTO lifecycle_events(rowid,id,feature_id,run_id,event_type,payload_json,created_at) VALUES(81,'event','old','old-run','old-event','{ "raw": 1 }','now')`,
		`INSERT INTO checkpoints VALUES('checkpoint','old-run',4,'{ "kept": true }','now')`,
		`INSERT INTO gate_results VALUES('gate','old','release','pass','[]','now')`,
		`INSERT INTO artifact_refs VALUES('artifact','old-run','qa_report','/fixture/report','oldhash',3,'now','feature','old')`,
		`PRAGMA user_version=2`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("fixture: %v\n%s", err, stmt)
		}
	}
	return file
}

func TestTreeLedgerMigrationRollsBackEveryDestructiveStep(t *testing.T) {
	for _, step := range []string{"runs:copied", "runs:dropped", "runs:renamed", "lifecycle_events:copied", "lifecycle_events:dropped", "lifecycle_events:renamed", "gate_results:copied", "gate_results:dropped", "gate_results:renamed", "artifact-refs:upgraded", "triggers-created", "before-commit"} {
		t.Run(step, func(t *testing.T) {
			file := treeMigrationFixture(t)
			db, err := sql.Open("sqlite", file+"?_pragma=foreign_keys(1)")
			if err != nil {
				t.Fatal(err)
			}
			db.SetMaxOpenConns(1)
			defer db.Close()
			s := &Store{db: db, Path: file, Track: TrackV2Go, Schema: 2}
			injected := errors.New("injected migration failure")
			err = s.migrateTreeRuns(func(current string) error {
				if step == current {
					return injected
				}
				return nil
			})
			if !errors.Is(err, injected) {
				t.Fatalf("failure not observed: %v", err)
			}
			var version, enabled, temporary int
			if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 2 {
				t.Fatalf("rollback version: %d %v", version, err)
			}
			if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&enabled); err != nil || enabled != 1 {
				t.Fatalf("foreign keys not restored: %d %v", enabled, err)
			}
			if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name LIKE '%_tree_new'`).Scan(&temporary); err != nil || temporary != 0 {
				t.Fatalf("partial schema survived: %d %v", temporary, err)
			}
			var metadata string
			if err := db.QueryRow(`SELECT metadata_json FROM runs WHERE id='old-run'`).Scan(&metadata); err != nil || metadata != `{ "old": true }` {
				t.Fatalf("history not preserved: %q %v", metadata, err)
			}
			if err := s.migrateTreeRuns(nil); err != nil {
				t.Fatalf("retry failed: %v", err)
			}
		})
	}
}

func TestTreeLedgerMigrationWrongTrackAndUnversionedSchemaRefuse(t *testing.T) {
	file := treeMigrationFixture(t)
	if st, err := OpenWithOptions(file, OpenOptions{Track: "other-writer", AllowMigration: true}); err == nil {
		st.Close()
		t.Fatal("wrong writer migrated ledger")
	}
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	err = db.QueryRow(`PRAGMA user_version`).Scan(&version)
	db.Close()
	if err != nil || version != 2 {
		t.Fatalf("track rejection modified schema: %d %v", version, err)
	}
	unknown := filepath.Join(t.TempDir(), "unknown.db")
	db, err = sql.Open("sqlite", unknown)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE customer_data(id TEXT)`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if st, err := Open(unknown); err == nil {
		st.Close()
		t.Fatal("unversioned application database overwritten")
	}
}

func TestTreeLedgerMigrationRejectsDriftBeforeChangingAnything(t *testing.T) {
	for _, table := range []string{"projects", "runs", "lifecycle_events"} {
		t.Run(table, func(t *testing.T) {
			file := treeMigrationFixture(t)
			db, err := sql.Open("sqlite", file)
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN surprise TEXT NOT NULL DEFAULT 'keep-me'")
			db.Close()
			if err != nil {
				t.Fatal(err)
			}
			if st, err := OpenWithOptions(file, OpenOptions{AllowMigration: true}); err == nil {
				st.Close()
				t.Fatal("drifted source migrated")
			}
			db, err = sql.Open("sqlite", file)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var value string
			if err := db.QueryRow("SELECT surprise FROM " + table + " LIMIT 1").Scan(&value); err != nil || value != "keep-me" {
				t.Fatalf("unknown historical column destroyed: %q %v", value, err)
			}
			var version int
			if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 2 {
				t.Fatalf("refusal committed schema: %d %v", version, err)
			}
		})
	}
}

func TestTreeLedgerHistoryGuardsRejectReplaceAndRebinding(t *testing.T) {
	file := treeMigrationFixture(t)
	s, err := OpenWithOptions(file, OpenOptions{AllowMigration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.db.Exec(`INSERT INTO runs(id,feature_id,run_kind,status,started_at) VALUES('live','old','goal','Running','now')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO checkpoints VALUES('live-cp','live',5,'{}','now')`); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT OR REPLACE INTO runs(id,feature_id,run_kind,status,started_at) VALUES('old-run','old','goal','Closed','later')`,
		`INSERT OR REPLACE INTO lifecycle_events(id,feature_id,event_type,created_at) VALUES('event','old','changed','later')`,
		`INSERT OR REPLACE INTO lifecycle_events(rowid,id,feature_id,event_type,created_at) VALUES(81,'different-event','old','changed','later')`,
		`INSERT OR REPLACE INTO checkpoints VALUES('checkpoint','live',9,'{}','now')`,
		`UPDATE checkpoints SET run_id='old-run' WHERE id='live-cp'`,
		`INSERT INTO artifact_refs(id,run_id,kind,abs_path,content_hash,created_at) VALUES('late','old-run','qa','/late','h','now')`,
		`UPDATE artifact_refs SET content_hash='changed' WHERE id='artifact'`,
		`UPDATE artifact_refs SET run_id='live' WHERE id='artifact'`,
		`DELETE FROM artifact_refs WHERE id='artifact'`,
		`INSERT OR REPLACE INTO artifact_refs(id,run_id,kind,abs_path,content_hash,created_at) VALUES('artifact','live','qa','/later','h','now')`,
		`INSERT OR REPLACE INTO artifact_refs(rowid,id,run_id,kind,abs_path,content_hash,created_at) SELECT rowid,'different-artifact','live','qa','/later','h','now' FROM artifact_refs WHERE id='artifact'`,
		`INSERT OR REPLACE INTO checkpoints(rowid,id,run_id,iteration,state_json,created_at) SELECT rowid,'different-cp','live',20,'{}','now' FROM checkpoints WHERE id='checkpoint'`,
	} {
		if _, err := s.db.Exec(statement); err == nil {
			t.Fatalf("historical write accepted: %s", statement)
		}
	}
	if _, err := s.Artifacts().Add(ArtifactRef{RunID: "old-run", Kind: "qa_report", AbsPath: "/fixture/report", ContentHash: "rewritten"}); err == nil {
		t.Fatal("artifact DAO modified history")
	}
}

func TestTreeLedgerReopenChecksUniqueIndexesAndLiteralSemantics(t *testing.T) {
	for _, scenario := range []string{"idx_project_versions_one_current", "idx_tree_nodes_version_path", "uppercase-history", "spaced-history"} {
		t.Run(scenario, func(t *testing.T) {
			s, file := openTestStore(t)
			statement := "DROP INDEX " + scenario
			if strings.Contains(scenario, "history") {
				if _, err := s.db.Exec(`DROP TRIGGER trg_runs_history_no_update`); err != nil {
					t.Fatal(err)
				}
				literal := "HISTORY"
				if scenario == "spaced-history" {
					literal = "his tory"
				}
				statement = "CREATE TRIGGER trg_runs_history_no_update BEFORE UPDATE ON runs WHEN OLD.record_origin='" + literal + "' BEGIN SELECT RAISE(ABORT,'history_read_only'); END"
			}
			if _, err := s.db.Exec(statement); err != nil {
				t.Fatal(err)
			}
			s.Close()
			if other, err := Open(file); err == nil {
				other.Close()
				t.Fatal("schema drift accepted")
			}
		})
	}
}

func TestTreeLedgerDAOUsesTreeScopeWithoutFeature(t *testing.T) {
	s, _ := openTestStore(t)
	p, err := s.Projects().Register(Project{RootPath: t.TempDir(), Name: "tree"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Projects().AddVersion(ProjectVersion{ProjectID: p.ID, Version: "v0.0.1", DocsRoot: "docs/beacon/v0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Runs().CreateRun(Run{Origin: "tree", ProjectVersionID: v.ID, NodeID: "leaf", ContractFingerprint: strings.Repeat("a", 64), ScopeHash: strings.Repeat("b", 64), RunKind: "goal", Status: core.RunRunning})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Runs().GetByID(r.ID)
	if err != nil || got.FeatureID != "" || got.NodeID != "leaf" || got.Origin != "tree" {
		t.Fatalf("tree run: %+v %v", got, err)
	}
	for _, list := range []func() ([]Run, error){s.Runs().ListAll, func() ([]Run, error) { return s.Runs().ListByKind("goal") }} {
		rows, err := list()
		if err != nil || len(rows) != 1 || rows[0].ScopeHash != r.ScopeHash {
			t.Fatalf("tree query: %+v %v", rows, err)
		}
	}
	_, err = s.AppendEvent(LifecycleEvent{RunID: sql.NullString{String: r.ID, Valid: true}, EventType: "tree_created"})
	if err != nil {
		t.Fatal(err)
	}
	events, err := s.ListEventsByRun(r.ID)
	if err != nil || len(events) != 1 || events[0].FeatureID != "" {
		t.Fatalf("tree events: %+v %v", events, err)
	}
	var packages int
	if err := s.db.QueryRow(`SELECT count(*) FROM feature_packages`).Scan(&packages); err != nil || packages != 0 {
		t.Fatalf("tree creation needed packages: %d %v", packages, err)
	}
}

func TestTreeLedgerMigrationConcurrentOpeners(t *testing.T) {
	file := treeMigrationFixture(t)
	ready := make(chan struct{}, 2)
	start := make(chan struct{})
	errors := make(chan error, 2)
	var group sync.WaitGroup
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			ready <- struct{}{}
			<-start
			st, err := OpenWithOptions(file, OpenOptions{AllowMigration: true})
			if err == nil {
				err = st.VerifySchemaContract()
				st.Close()
			}
			errors <- err
		}()
	}
	<-ready
	<-ready
	close(start)
	group.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func treeMigrationV1Fixture(t *testing.T) string {
	t.Helper()
	file := treeMigrationFixture(t)
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`DROP INDEX idx_artifact_refs_scope`,
		`ALTER TABLE artifact_refs DROP COLUMN scope_kind`,
		`ALTER TABLE artifact_refs DROP COLUMN scope_id`,
		`PRAGMA user_version=1`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	return file
}

func TestTreeLedgerV1MigrationAndAtomicFailure(t *testing.T) {
	file := treeMigrationV1Fixture(t)
	s, err := OpenWithOptions(file, OpenOptions{AllowMigration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var kind, id string
	if err := s.db.QueryRow(`SELECT scope_kind,scope_id FROM artifact_refs WHERE id='artifact'`).Scan(&kind, &id); err != nil || kind != "feature" || id != "old" {
		t.Fatalf("scope: %s/%s %v", kind, id, err)
	}
}

func TestTreeLedgerV1FailureRollsBackScopeAndRunsTogether(t *testing.T) {
	for _, step := range []string{"artifact-scope-upgraded", "runs:dropped", "lifecycle_events:dropped", "before-commit"} {
		t.Run(step, func(t *testing.T) {
			file := treeMigrationV1Fixture(t)
			db, err := sql.Open("sqlite", sqliteDSN(file, false))
			if err != nil {
				t.Fatal(err)
			}
			db.SetMaxOpenConns(1)
			defer db.Close()
			s := &Store{db: db, Path: file, Track: TrackV2Go, Schema: 1}
			injected := errors.New("v1 injected failure")
			if err := s.migrateTreeRuns(func(actual string) error {
				if actual == step {
					return injected
				}
				return nil
			}); !errors.Is(err, injected) {
				t.Fatalf("injection: %v", err)
			}
			var version, columns int
			if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 1 {
				t.Fatalf("version %d %v", version, err)
			}
			if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('artifact_refs') WHERE name IN ('scope_kind','scope_id')`).Scan(&columns); err != nil || columns != 0 {
				t.Fatalf("partial scope schema committed %d %v", columns, err)
			}
			var hash string
			if err := db.QueryRow(`SELECT content_hash FROM artifact_refs WHERE id='artifact'`).Scan(&hash); err != nil || hash != "oldhash" {
				t.Fatalf("old evidence changed %q %v", hash, err)
			}
			if err := s.migrateTreeRuns(nil); err != nil {
				t.Fatalf("v1 retry: %v", err)
			}
		})
	}
}

func TestTreeLedgerHistoryProtectionSurvivesConnectionReplacement(t *testing.T) {
	file := treeMigrationFixture(t)
	s, err := OpenWithOptions(file, OpenOptions{AllowMigration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Closing every idle connection forces the next statement onto a new DSN connection.
	s.db.SetMaxIdleConns(0)
	var recursive int
	if err := s.db.QueryRow(`PRAGMA recursive_triggers`).Scan(&recursive); err != nil || recursive != 1 {
		t.Fatalf("replacement connection lost trigger setting: %d %v", recursive, err)
	}
	_, err = s.db.Exec(`INSERT OR REPLACE INTO lifecycle_events(rowid,id,feature_id,event_type,created_at) VALUES(81,'replacement-event','old','changed','later')`)
	if err == nil {
		t.Fatal("replacement connection bypassed append-only guard")
	}
}

func TestTreeLedgerReopenRejectsMissingGuards(t *testing.T) {
	s, file := openTestStore(t)
	if _, err := s.db.Exec(`DROP TRIGGER trg_runs_history_no_update`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if other, err := Open(file); err == nil {
		other.Close()
		t.Fatal("write-open accepted missing history guard")
	}
}

func TestTreeLedgerMigrationRequiresExplicitAuthorization(t *testing.T) {
	file := treeMigrationFixture(t)
	s, err := Open(file)
	if err == nil {
		s.Close()
		t.Fatal("existing v2 ledger upgraded or opened writable without authorization")
	}
	if !strings.Contains(err.Error(), "store_migration_required") {
		t.Fatalf("unexpected refusal: %v", err)
	}
	ro, err := OpenWithOptions(file, OpenOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if version, _ := ro.UserVersion(); version != 2 {
		t.Fatalf("unauthorized open changed version: %d", version)
	}
	if old, err := ro.Runs().GetByID("old-run"); err != nil || old.FeatureID != "old" || string(old.Metadata) != `{ "old": true }` {
		t.Fatalf("old read changed: %+v %v", old, err)
	}
}

func TestTreeLedgerMigrationPreservesHistoryAndAllowsNoPackageRun(t *testing.T) {
	file := treeMigrationFixture(t)
	s, err := OpenWithOptions(file, OpenOptions{AllowMigration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.UserVersion(); v != SchemaVersion {
		t.Fatalf("schema version=%d want %d", v, SchemaVersion)
	}
	if err := s.VerifySchemaContract(); err != nil {
		t.Fatal(err)
	}
	var rowid int
	var metadata, origin string
	if err := s.db.QueryRow(`SELECT rowid,metadata_json,record_origin FROM runs WHERE id='old-run'`).Scan(&rowid, &metadata, &origin); err != nil {
		t.Fatal(err)
	}
	if rowid != 71 || metadata != `{ "old": true }` || origin != "history" {
		t.Fatalf("history altered: %d %q %q", rowid, metadata, origin)
	}
	var payload string
	if err := s.db.QueryRow(`SELECT rowid,payload_json FROM lifecycle_events WHERE id='event'`).Scan(&rowid, &payload); err != nil || rowid != 81 || payload != `{ "raw": 1 }` {
		t.Fatalf("event changed: %d %q %v", rowid, payload, err)
	}
	if _, err := s.db.Exec(`UPDATE runs SET status='Closed' WHERE id='old-run'`); err == nil {
		t.Fatal("historical run remains writable")
	}
	if _, err := s.db.Exec(`INSERT INTO checkpoints VALUES('late','old-run',5,'{}','now')`); err == nil {
		t.Fatal("historical checkpoint accepted")
	}
	if _, err := s.db.Exec(`INSERT INTO runs(id,feature_id,run_kind,status,started_at,record_origin,project_version_id,node_id,contract_fingerprint,scope_hash)
	 VALUES('tree-run',NULL,'goal','Running','now','tree','v','node',?,?)`, strings.Repeat("a", 64), strings.Repeat("b", 64)); err != nil {
		t.Fatalf("tree run required a package: %v", err)
	}
	if _, err := s.db.Exec(`INSERT INTO lifecycle_events(id,feature_id,run_id,event_type,created_at) VALUES('new-event',NULL,'tree-run','created','now')`); err != nil {
		t.Fatalf("tree event required a package: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE runs SET node_id='other' WHERE id='tree-run'`); err == nil {
		t.Fatal("immutable tree scope changed")
	}
	rows, err := s.db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("migration left broken foreign keys")
	}
}

// treeMigrationV3Fixture builds a v3 pre-state (13-col runs, 6-col gates,
// 9-col artifacts, no run_bindings) so the v3->v5 step is exercised directly.
func treeMigrationV3Fixture(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "v3.db")
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, ddl := range schemaDDL() {
		switch {
		case strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS runs ("):
			ddl = fmt.Sprintf(oldV3RunsDDL, runStatusCheckList())
		case strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS gate_results ("):
			ddl = oldGateDDL
		case strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS artifact_refs ("):
			ddl = oldArtifactDDL
		}
		if strings.Contains(ddl, "run_bindings") || strings.Contains(ddl, "CREATE TRIGGER") ||
			strings.Contains(ddl, "idx_gate_results_run") || strings.Contains(ddl, "release_approvals") {
			continue
		}
		if _, err := db.Exec(ddl); err != nil {
			t.Fatalf("fixture DDL: %v\n%s", err, ddl)
		}
	}
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, stmt := range []string{
		`INSERT INTO store_meta VALUES('writer_track','track_v2_go')`,
		`INSERT INTO projects VALUES('p','/fixture','fixture','now')`,
		`INSERT INTO project_versions VALUES('v','p','v0.0.1','docs/beacon/v0.0.1',1)`,
		`INSERT INTO feature_packages VALUES('old','v','old','old/truth.md','old/tests.md','verified')`,
		`INSERT INTO runs(id,feature_id,run_kind,status,iteration,started_at,metadata_json,record_origin) VALUES('old-run','old','goal','Running',4,'now','{ "old": true }','package')`,
		`INSERT INTO runs(id,run_kind,status,iteration,started_at,record_origin,project_version_id,node_id,contract_fingerprint,scope_hash) VALUES('tree-run','goal','Running',0,'now','tree','v','node','` + a + `','` + b + `')`,
		`INSERT INTO lifecycle_events(id,feature_id,run_id,event_type,payload_json,created_at) VALUES('event','old','old-run','old-event','{ "raw": 1 }','now')`,
		`INSERT INTO gate_results VALUES('gate','old','release','pass','[]','now')`,
		`INSERT INTO artifact_refs VALUES('artifact','old-run','qa_report','/fixture/report','oldhash',3,'now','feature','old')`,
		`PRAGMA user_version=3`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("fixture: %v\n%s", err, stmt)
		}
	}
	return file
}

func TestTreeLedgerV3AddsImmutableBindings(t *testing.T) {
	file := treeMigrationV3Fixture(t)
	s, err := OpenWithOptions(file, OpenOptions{AllowMigration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.UserVersion(); v != SchemaVersion {
		t.Fatalf("version=%d want %d", v, SchemaVersion)
	}
	if err := s.VerifySchemaContract(); err != nil {
		t.Fatal(err)
	}
	// A v3 package run keeps its origin; v4 is additive and must not rewrite it.
	var origin, node, fp string
	if err := s.db.QueryRow(`SELECT record_origin FROM runs WHERE id='old-run'`).Scan(&origin); err != nil || origin != "package" {
		t.Fatalf("v3 origin rewritten: %q %v", origin, err)
	}
	if err := s.db.QueryRow(`SELECT node_id,contract_fingerprint FROM runs WHERE id='tree-run'`).Scan(&node, &fp); err != nil || node != "node" {
		t.Fatalf("v3 tree run altered: %q %q %v", node, fp, err)
	}
	var bindings int
	if err := s.db.QueryRow(`SELECT count(*) FROM run_bindings`).Scan(&bindings); err != nil || bindings != 0 {
		t.Fatalf("fresh run_bindings count=%d %v", bindings, err)
	}
	if _, err := s.db.Exec(`INSERT INTO run_bindings(id,run_id,generation,project_version_id,node_id,scope_hash,contract_fingerprint,authorized_by,created_at)
		VALUES('bind1','tree-run',1,'v','node',?,?,'owner','now')`, strings.Repeat("b", 64), strings.Repeat("a", 64)); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	if _, err := s.db.Exec(`INSERT INTO run_bindings(id,run_id,generation,project_version_id,node_id,scope_hash,contract_fingerprint,authorized_by,created_at)
		VALUES('bind2','tree-run',1,'v','node',?,?,'owner','now')`, strings.Repeat("b", 64), strings.Repeat("a", 64)); err == nil {
		t.Fatal("duplicate (run_id, generation) accepted")
	}
	if _, err := s.db.Exec(`UPDATE run_bindings SET generation=2 WHERE id='bind1'`); err == nil {
		t.Fatal("binding update accepted")
	}
	if _, err := s.db.Exec(`DELETE FROM run_bindings WHERE id='bind1'`); err == nil {
		t.Fatal("binding delete accepted")
	}
}

// v5 allows an unbound tree run (no fingerprints), and the run projection may
// carry a binding only when a matching immutable run_bindings row exists at a
// higher generation.
func TestTreeLedgerV5UnboundRunAndBindingProjection(t *testing.T) {
	file := treeMigrationV3Fixture(t)
	s, err := OpenWithOptions(file, OpenOptions{AllowMigration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.DB().Exec(`INSERT INTO runs(id,run_kind,status,iteration,started_at,record_origin,project_version_id)
		VALUES('draft','goal','Running',0,'now','tree','v')`); err != nil {
		t.Fatalf("unbound tree run rejected: %v", err)
	}
	if _, err := s.RunBindings().Insert(RunBinding{
		RunID: "draft", Generation: 1, ProjectVersionID: "v", NodeID: "n",
		ScopeHash: strings.Repeat("b", 64), ContractFingerprint: strings.Repeat("a", 64), AuthorizedBy: "owner",
	}); err != nil {
		t.Fatalf("install binding: %v", err)
	}
	if _, err := s.DB().Exec(`UPDATE runs SET node_id='n', contract_fingerprint=?, scope_hash=?, binding_generation=1 WHERE id='draft'`,
		strings.Repeat("a", 64), strings.Repeat("b", 64)); err != nil {
		t.Fatalf("matching projection update rejected: %v", err)
	}
	if _, err := s.DB().Exec(`UPDATE runs SET binding_generation=2 WHERE id='draft'`); err == nil {
		t.Fatal("projection update without a matching binding row accepted")
	}
}

func treeMigrationV5Fixture(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "v5.db")
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, ddl := range schemaDDL() {
		if strings.Contains(ddl, "release_approvals") || strings.Contains(ddl, "CREATE TRIGGER") {
			continue
		}
		if _, err := db.Exec(ddl); err != nil {
			t.Fatalf("fixture DDL: %v\n%s", err, ddl)
		}
	}
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, stmt := range []string{
		`INSERT INTO store_meta VALUES('writer_track','track_v2_go')`,
		`INSERT INTO projects VALUES('p','/fixture','fixture','now')`,
		`INSERT INTO project_versions VALUES('v','p','v0.0.1','docs/beacon/v0.0.1',1)`,
		`INSERT INTO runs(id,run_kind,status,iteration,started_at,record_origin,project_version_id,node_id,contract_fingerprint,scope_hash,binding_generation)
		 VALUES('tr','goal','Running',0,'now','tree','v','n','` + a + `','` + b + `',1)`,
		`INSERT INTO run_bindings(id,run_id,generation,project_version_id,node_id,scope_hash,contract_fingerprint,authorized_by,created_at)
		 VALUES('bind','tr',1,'v','n','` + b + `','` + a + `','owner','now')`,
		`PRAGMA user_version=5`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("fixture: %v\n%s", err, stmt)
		}
	}
	return file
}

func TestTreeLedgerV5AddsReleaseApprovals(t *testing.T) {
	file := treeMigrationV5Fixture(t)
	s, err := OpenWithOptions(file, OpenOptions{AllowMigration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.UserVersion(); v != SchemaVersion {
		t.Fatalf("version=%d want %d", v, SchemaVersion)
	}
	if err := s.VerifySchemaContract(); err != nil {
		t.Fatal(err)
	}
	var bindings, approvals int
	if err := s.DB().QueryRow(`SELECT count(*) FROM run_bindings`).Scan(&bindings); err != nil || bindings != 1 {
		t.Fatalf("run_bindings preserved=%d %v", bindings, err)
	}
	if err := s.DB().QueryRow(`SELECT count(*) FROM release_approvals`).Scan(&approvals); err != nil || approvals != 0 {
		t.Fatalf("release_approvals count=%d %v", approvals, err)
	}
	if _, err := s.DB().Exec(`INSERT INTO release_approvals(id,run_id,generation,project_version_id,scope_hash,candidate_sha256,evidence_set_hash,approved_by,created_at)
		VALUES('ra','tr',1,'v',?,?,?,'owner','now')`, strings.Repeat("b", 64), strings.Repeat("a", 64), strings.Repeat("c", 64)); err != nil {
		t.Fatalf("insert approval: %v", err)
	}
	if _, err := s.DB().Exec(`UPDATE release_approvals SET approved_by='x' WHERE id='ra'`); err == nil {
		t.Fatal("release approval update accepted")
	}
}
