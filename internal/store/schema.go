// Runtime-table schema contract (AC-067..075 + intent-tree tables) and its drift check (AC-161).
package store

import (
	"fmt"
	"sort"
	"strings"

	"beacon-go/internal/core"
)

// SchemaVersion is the current PRAGMA user_version (migration skeleton,
// AC-080). Bumping it requires a migration step in Open.
const SchemaVersion = 6

// SchemaContract is the frozen column contract per table, in DDL order.
var SchemaContract = map[string][]string{
	"projects":          {"id", "root_path", "name", "registered_at"},
	"project_versions":  {"id", "project_id", "version", "docs_root", "is_current"},
	"feature_packages":  {"id", "project_version_id", "slug", "truth_path", "tests_path", "status"},
	"feature_lifecycle": {"feature_id", "stage", "status", "reason_codes_json", "updated_at"},
	"runs":              {"id", "feature_id", "run_kind", "status", "iteration", "started_at", "ended_at", "metadata_json", "record_origin", "project_version_id", "node_id", "contract_fingerprint", "scope_hash", "binding_generation", "runtime_revision"},
	"lifecycle_events":  {"id", "feature_id", "run_id", "event_type", "payload_json", "created_at"},
	"gate_results":      {"id", "feature_id", "gate_type", "verdict", "reason_codes_json", "evaluated_at", "run_id", "project_version_id", "binding_generation", "scope_hash", "candidate_sha256"},
	"artifact_refs":     {"id", "run_id", "kind", "abs_path", "content_hash", "size_bytes", "created_at", "scope_kind", "scope_id", "binding_generation", "candidate_sha256"},
	"checkpoints":       {"id", "run_id", "iteration", "state_json", "created_at"},
	"tree_nodes": {"id", "project_version_id", "parent_id", "kind", "path", "status",
		"title", "fingerprint", "fingerprint_alg", "doc_path", "created_at", "updated_at"},
	"tree_migrations": {"id", "project_version_id", "source", "snapshot_path", "node_count", "created_at"},
	"run_bindings": {"id", "run_id", "generation", "project_version_id", "node_id", "scope_hash",
		"contract_fingerprint", "scope_contract_hash", "candidate_sha256", "authorized_by",
		"supersedes_generation", "created_at"},
	"release_approvals": {"id", "run_id", "generation", "project_version_id", "scope_hash",
		"candidate_sha256", "evidence_set_hash", "approved_by", "created_at"},
}

// internalTables are bookkeeping tables excluded from the nine-table
// contract comparison (writer-track metadata + SQLite internals).
var internalTables = map[string]bool{"store_meta": true, "sqlite_sequence": true}

func runStatusCheckList() string {
	parts := make([]string, 0, 12)
	for _, s := range core.AllRunStatuses() {
		parts = append(parts, "'"+s.String()+"'")
	}
	return strings.Join(parts, ", ")
}

// schemaDDL returns the CREATE statements. The runs.status CHECK list is
// generated from core.AllRunStatuses() so code and DB can never drift
// (AC-031); a cross-package test asserts the same equality from the DB side.
func schemaDDL() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS store_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS projects (
			id TEXT PRIMARY KEY,
			root_path TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			registered_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS project_versions (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id),
			version TEXT NOT NULL,
			docs_root TEXT NOT NULL,
			is_current INTEGER NOT NULL DEFAULT 0
		)`,
		// AC-068: at most one current version per project, enforced by DB.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_project_versions_one_current
			ON project_versions(project_id) WHERE is_current = 1`,
		`CREATE TABLE IF NOT EXISTS feature_packages (
			id TEXT PRIMARY KEY,
			project_version_id TEXT NOT NULL REFERENCES project_versions(id),
			slug TEXT NOT NULL,
			truth_path TEXT NOT NULL,
			tests_path TEXT NOT NULL,
			status TEXT NOT NULL,
			UNIQUE (project_version_id, slug)
		)`,
		`CREATE TABLE IF NOT EXISTS feature_lifecycle (
			feature_id TEXT PRIMARY KEY REFERENCES feature_packages(id),
			stage TEXT NOT NULL,
			status TEXT NOT NULL,
			reason_codes_json TEXT NOT NULL DEFAULT '[]',
			updated_at TEXT NOT NULL
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS runs (
			id TEXT PRIMARY KEY,
			feature_id TEXT REFERENCES feature_packages(id),
			run_kind TEXT NOT NULL,
			status TEXT NOT NULL CHECK (status IN (%s)),
			iteration INTEGER NOT NULL DEFAULT 0,
			started_at TEXT NOT NULL,
			ended_at TEXT,
			metadata_json TEXT NOT NULL DEFAULT '{}',
			record_origin TEXT NOT NULL DEFAULT 'package',
			project_version_id TEXT REFERENCES project_versions(id),
			node_id TEXT,
			contract_fingerprint TEXT,
			scope_hash TEXT,
			binding_generation INTEGER NOT NULL DEFAULT 0,
			runtime_revision INTEGER NOT NULL DEFAULT 0,
			CHECK (
			 (record_origin IN ('package','history') AND feature_id IS NOT NULL
			  AND project_version_id IS NULL AND node_id IS NULL AND contract_fingerprint IS NULL AND scope_hash IS NULL)
			 OR (record_origin='tree' AND feature_id IS NULL AND project_version_id IS NOT NULL
			  AND ((contract_fingerprint IS NULL AND scope_hash IS NULL)
			   OR (node_id IS NOT NULL AND length(trim(node_id))>0
			    AND contract_fingerprint IS NOT NULL AND length(contract_fingerprint)=64
			    AND scope_hash IS NOT NULL AND length(scope_hash)=64))))
		)`, runStatusCheckList()),
		`CREATE INDEX IF NOT EXISTS idx_runs_tree_scope ON runs(project_version_id,node_id,contract_fingerprint,scope_hash) WHERE record_origin='tree'`,
		`CREATE TABLE IF NOT EXISTS run_bindings (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			generation INTEGER NOT NULL CHECK (generation > 0),
			project_version_id TEXT NOT NULL REFERENCES project_versions(id),
			node_id TEXT NOT NULL,
			scope_hash TEXT NOT NULL,
			contract_fingerprint TEXT NOT NULL,
			scope_contract_hash TEXT NOT NULL DEFAULT '',
			candidate_sha256 TEXT NOT NULL DEFAULT '',
			authorized_by TEXT NOT NULL,
			supersedes_generation INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			UNIQUE (run_id, generation)
		)`,
		`CREATE TABLE IF NOT EXISTS release_approvals (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			generation INTEGER NOT NULL CHECK (generation > 0),
			project_version_id TEXT NOT NULL REFERENCES project_versions(id),
			scope_hash TEXT NOT NULL,
			candidate_sha256 TEXT NOT NULL DEFAULT '',
			evidence_set_hash TEXT NOT NULL DEFAULT '',
			approved_by TEXT NOT NULL,
			created_at TEXT NOT NULL,
			UNIQUE (run_id, generation)
		)`,
		`CREATE TABLE IF NOT EXISTS lifecycle_events (
			id TEXT PRIMARY KEY,
			feature_id TEXT,
			run_id TEXT,
			event_type TEXT NOT NULL,
			payload_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL
		)`,
		// AC-012/072: append-only enforced at the DB layer, not by convention.
		`CREATE TRIGGER IF NOT EXISTS trg_lifecycle_events_no_update
			BEFORE UPDATE ON lifecycle_events
			BEGIN SELECT RAISE(ABORT, 'lifecycle_events_append_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_lifecycle_events_no_delete
			BEFORE DELETE ON lifecycle_events
			BEGIN SELECT RAISE(ABORT, 'lifecycle_events_append_only'); END`,
		`CREATE TABLE IF NOT EXISTS gate_results (
			id TEXT PRIMARY KEY,
			feature_id TEXT REFERENCES feature_packages(id),
			gate_type TEXT NOT NULL,
			verdict TEXT NOT NULL,
			reason_codes_json TEXT NOT NULL DEFAULT '[]',
			evaluated_at TEXT NOT NULL,
			run_id TEXT REFERENCES runs(id),
			project_version_id TEXT REFERENCES project_versions(id),
			binding_generation INTEGER NOT NULL DEFAULT 0,
			scope_hash TEXT NOT NULL DEFAULT '',
			candidate_sha256 TEXT NOT NULL DEFAULT '',
			CHECK ((feature_id IS NOT NULL AND run_id IS NULL) OR (feature_id IS NULL AND run_id IS NOT NULL))
		)`,
		`CREATE INDEX IF NOT EXISTS idx_gate_results_run ON gate_results(run_id, gate_type) WHERE run_id IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS artifact_refs (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			abs_path TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			scope_kind TEXT NOT NULL DEFAULT 'feature',
			scope_id TEXT NOT NULL DEFAULT '',
			binding_generation INTEGER NOT NULL DEFAULT 0,
			candidate_sha256 TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_artifact_refs_scope ON artifact_refs(scope_kind, scope_id, abs_path)`,
		`CREATE TABLE IF NOT EXISTS checkpoints (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(id),
			iteration INTEGER NOT NULL,
			state_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			UNIQUE (run_id, iteration)
		)`,
		// Intent-tree index cache (mirrors the repo's canonical JSON; a
		// cache, never the truth source). Bodies stay in Markdown/JSON
		// files, so no truth-body column lives here (AC-005).
		`CREATE TABLE IF NOT EXISTS tree_nodes (
			id TEXT PRIMARY KEY,
			project_version_id TEXT NOT NULL REFERENCES project_versions(id),
			parent_id TEXT,
			kind TEXT NOT NULL,
			path TEXT NOT NULL,
			status TEXT NOT NULL,
			title TEXT NOT NULL,
			fingerprint TEXT NOT NULL,
			fingerprint_alg TEXT NOT NULL,
			doc_path TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_tree_nodes_version ON tree_nodes(project_version_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_tree_nodes_version_path ON tree_nodes(project_version_id, path)`,
		`CREATE TABLE IF NOT EXISTS tree_migrations (
			id TEXT PRIMARY KEY,
			project_version_id TEXT NOT NULL UNIQUE REFERENCES project_versions(id),
			source TEXT NOT NULL,
			snapshot_path TEXT NOT NULL,
			node_count INTEGER NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TRIGGER IF NOT EXISTS trg_runs_history_no_update BEFORE UPDATE ON runs
		 WHEN OLD.record_origin='history' BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_runs_history_no_delete BEFORE DELETE ON runs
		 WHEN OLD.record_origin IN ('history','tree') BEGIN SELECT RAISE(ABORT,'run_binding_immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_runs_history_no_replace BEFORE INSERT ON runs
		 WHEN EXISTS(SELECT 1 FROM runs WHERE id=NEW.id AND record_origin IN ('history','tree'))
		 BEGIN SELECT RAISE(ABORT,'run_binding_immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_runs_binding_immutable BEFORE UPDATE ON runs
		 WHEN OLD.record_origin IS NOT NEW.record_origin OR OLD.feature_id IS NOT NEW.feature_id
		 OR OLD.project_version_id IS NOT NEW.project_version_id
		 OR (OLD.record_origin='tree' AND OLD.metadata_json IS NOT NEW.metadata_json)
		 OR ((OLD.node_id IS NOT NEW.node_id OR OLD.contract_fingerprint IS NOT NEW.contract_fingerprint
		      OR OLD.scope_hash IS NOT NEW.scope_hash OR OLD.binding_generation IS NOT NEW.binding_generation)
		     AND NOT (NEW.record_origin='tree'
		      AND NEW.binding_generation > OLD.binding_generation
		      AND EXISTS(SELECT 1 FROM run_bindings rb WHERE rb.run_id=NEW.id
		       AND rb.generation=NEW.binding_generation AND rb.node_id=NEW.node_id
		       AND rb.scope_hash=NEW.scope_hash AND rb.contract_fingerprint=NEW.contract_fingerprint)))
		 BEGIN SELECT RAISE(ABORT,'run_binding_immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_events_history_no_append BEFORE INSERT ON lifecycle_events
		 WHEN EXISTS(SELECT 1 FROM runs WHERE id=NEW.run_id AND record_origin='history')
		 BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_events_tree_binding BEFORE INSERT ON lifecycle_events
		 WHEN (NEW.feature_id IS NULL AND NOT EXISTS(SELECT 1 FROM runs WHERE id=NEW.run_id AND record_origin='tree'))
		 OR (NEW.feature_id IS NOT NULL AND EXISTS(SELECT 1 FROM runs WHERE id=NEW.run_id AND record_origin='tree'))
		 BEGIN SELECT RAISE(ABORT,'tree_event_run_required'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_events_no_replace BEFORE INSERT ON lifecycle_events
		 WHEN EXISTS(SELECT 1 FROM lifecycle_events WHERE id=NEW.id)
		 BEGIN SELECT RAISE(ABORT,'lifecycle_events_append_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_checkpoint_history_no_append BEFORE INSERT ON checkpoints
		 WHEN EXISTS(SELECT 1 FROM runs WHERE id=NEW.run_id AND record_origin='history')
		 BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_checkpoint_history_no_update BEFORE UPDATE ON checkpoints
		 WHEN EXISTS(SELECT 1 FROM runs WHERE id=OLD.run_id AND record_origin='history')
		 OR EXISTS(SELECT 1 FROM runs WHERE id=NEW.run_id AND record_origin='history')
		 BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_checkpoint_history_no_delete BEFORE DELETE ON checkpoints
		 WHEN EXISTS(SELECT 1 FROM runs WHERE id=OLD.run_id AND record_origin='history')
		 BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_checkpoint_history_no_replace BEFORE INSERT ON checkpoints
		 WHEN EXISTS(SELECT 1 FROM checkpoints c JOIN runs r ON r.id=c.run_id WHERE c.id=NEW.id AND r.record_origin='history')
		 BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_artifact_history_no_insert BEFORE INSERT ON artifact_refs
		 WHEN EXISTS(SELECT 1 FROM runs WHERE id=NEW.run_id AND record_origin='history')
		 OR EXISTS(SELECT 1 FROM artifact_refs a JOIN runs r ON r.id=a.run_id WHERE a.id=NEW.id AND r.record_origin='history')
		 BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_artifact_history_no_update BEFORE UPDATE ON artifact_refs
		 WHEN EXISTS(SELECT 1 FROM runs WHERE id=OLD.run_id AND record_origin='history')
		 OR EXISTS(SELECT 1 FROM runs WHERE id=NEW.run_id AND record_origin='history')
		 BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_artifact_history_no_delete BEFORE DELETE ON artifact_refs
		 WHEN EXISTS(SELECT 1 FROM runs WHERE id=OLD.run_id AND record_origin='history')
		 BEGIN SELECT RAISE(ABORT,'history_read_only'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_run_bindings_no_update BEFORE UPDATE ON run_bindings
		 BEGIN SELECT RAISE(ABORT,'run_bindings_immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_run_bindings_no_delete BEFORE DELETE ON run_bindings
		 BEGIN SELECT RAISE(ABORT,'run_bindings_immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_run_bindings_no_replace BEFORE INSERT ON run_bindings
		 WHEN EXISTS(SELECT 1 FROM run_bindings WHERE id=NEW.id)
		 BEGIN SELECT RAISE(ABORT,'run_bindings_immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_release_approvals_no_update BEFORE UPDATE ON release_approvals
		 BEGIN SELECT RAISE(ABORT,'release_approval_immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_release_approvals_no_delete BEFORE DELETE ON release_approvals
		 BEGIN SELECT RAISE(ABORT,'release_approval_immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS trg_release_approvals_no_replace BEFORE INSERT ON release_approvals
		 WHEN EXISTS(SELECT 1 FROM release_approvals WHERE id=NEW.id OR (run_id=NEW.run_id AND generation=NEW.generation))
		 BEGIN SELECT RAISE(ABORT,'release_approval_immutable'); END`,
	}
}

// VerifySchemaContract compares the live schema against the frozen
// nine-table contract (AC-161). Any missing/extra table or column returns
// a typed error with reason_code=schema_contract_drift.
func (s *Store) VerifySchemaContract() error {
	return verifySchemaContract(s.db, SchemaContract, true)
}

func verifySchemaContract(q dbtx, contract map[string][]string, checkDefinitions bool) error {
	rows, err := q.Query(`SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	live := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		live[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var drift []string
	for table := range live {
		if internalTables[table] || strings.HasPrefix(table, "sqlite_") {
			continue
		}
		if _, ok := contract[table]; !ok {
			drift = append(drift, "unexpected table "+table)
		}
	}
	for table, wantCols := range contract {
		if !live[table] {
			drift = append(drift, "missing table "+table)
			continue
		}
		gotCols, err := tableColumns(q, table)
		if err != nil {
			return err
		}
		if !sameStringSet(gotCols, wantCols) {
			drift = append(drift, fmt.Sprintf("table %s columns live=%v want=%v", table, gotCols, wantCols))
		}
	}
	if checkDefinitions {
		for _, ddl := range schemaDDL() {
			fields := strings.Fields(ddl)
			if len(fields) < 6 || fields[0] != "CREATE" {
				continue
			}
			kind, name := strings.ToLower(fields[1]), fields[5]
			// UNIQUE INDEX has one extra keyword before its name.
			if fields[1] == "UNIQUE" {
				kind, name = "index", fields[6]
			}
			if kind != "trigger" && kind != "index" && name != "runs" && name != "lifecycle_events" {
				continue
			}
			var actual string
			if err := q.QueryRow(`SELECT sql FROM sqlite_master WHERE type=? AND name=?`, kind, name).Scan(&actual); err != nil || normalizeDDL(actual) != normalizeDDL(ddl) {
				drift = append(drift, "missing or changed schema guard "+name)
			}
		}
	}
	if len(drift) > 0 {
		sort.Strings(drift)
		return core.NewError(ReasonSchemaContractDrift, "VerifySchemaContract", strings.Join(drift, "; "))
	}
	return nil
}

// migrateArtifactScope upgrades a v1 artifact table to explicit scope.
// Rows whose run has no feature are refused instead of silently scoped.
func migrateArtifactScope(db dbtx) error {
	var hasKind int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('artifact_refs') WHERE name='scope_kind'`).Scan(&hasKind); err != nil {
		return err
	}
	if hasKind == 0 {
		if _, err := db.Exec(`ALTER TABLE artifact_refs ADD COLUMN scope_kind TEXT NOT NULL DEFAULT 'feature'`); err != nil {
			return err
		}
		if _, err := db.Exec(`ALTER TABLE artifact_refs ADD COLUMN scope_id TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if _, err := db.Exec(`UPDATE artifact_refs SET scope_id = COALESCE((SELECT feature_id FROM runs WHERE runs.id = artifact_refs.run_id), '')
		WHERE scope_id = ''`); err != nil {
		return err
	}
	var missing int
	if err := db.QueryRow(`SELECT COUNT(*) FROM artifact_refs WHERE scope_id = ''`).Scan(&missing); err != nil {
		return err
	}
	if missing > 0 {
		return core.NewError("artifact_scope_backfill_failed", "migrateArtifactScope",
			fmt.Sprintf("%d artifact rows have no resolvable feature scope", missing))
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_artifact_refs_scope ON artifact_refs(scope_kind, scope_id, abs_path)`); err != nil {
		return err
	}
	return nil
}

func (s *Store) tableColumns(table string) ([]string, error) {
	return tableColumns(s.db, table)
}

func normalizeDDL(ddl string) string {
	var out strings.Builder
	var syntax strings.Builder
	flush := func() {
		part := strings.ToLower(syntax.String())
		part = strings.Join(strings.Fields(part), "")
		part = strings.ReplaceAll(part, "ifnotexists", "")
		out.WriteString(strings.ReplaceAll(part, `"`, ""))
		syntax.Reset()
	}
	for i := 0; i < len(ddl); i++ {
		if ddl[i] != '\'' {
			syntax.WriteByte(ddl[i])
			continue
		}
		flush()
		out.WriteByte('\'')
		for i++; i < len(ddl); i++ {
			out.WriteByte(ddl[i])
			if ddl[i] == '\'' {
				if i+1 < len(ddl) && ddl[i+1] == '\'' {
					out.WriteByte(ddl[i+1])
					i++
					continue
				}
				break
			}
		}
	}
	flush()
	return out.String()
}

func tableColumns(q dbtx, table string) ([]string, error) {
	rows, err := q.Query(fmt.Sprintf(`SELECT name FROM pragma_table_info('%s') ORDER BY cid`, table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := map[string]bool{}
	for _, v := range a {
		set[v] = true
	}
	for _, v := range b {
		if !set[v] {
			return false
		}
	}
	return true
}
