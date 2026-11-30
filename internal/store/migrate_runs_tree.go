package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"beacon-go/internal/core"
)

type migrationConnection struct{ *sql.Conn }

func (c migrationConnection) Exec(query string, args ...any) (sql.Result, error) {
	return c.ExecContext(context.Background(), query, args...)
}
func (c migrationConnection) Query(query string, args ...any) (*sql.Rows, error) {
	return c.QueryContext(context.Background(), query, args...)
}
func (c migrationConnection) QueryRow(query string, args ...any) *sql.Row {
	return c.QueryRowContext(context.Background(), query, args...)
}

type copySpec struct {
	cols  []string
	exprs []string
}

// rebuildTable recreates a table from the target schemaDDL, copies rowid +
// the selected columns, then renames it back. Probes fire around each
// destructive step so a failed migration can be proven to roll back whole.
func rebuildTable(tx migrationConnection, table string, spec copySpec, probe func(string) error) error {
	var definition string
	for _, ddl := range schemaDDL() {
		if strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS "+table+" (") {
			definition = strings.Replace(ddl, "CREATE TABLE IF NOT EXISTS "+table, "CREATE TABLE "+table+"_tree_new", 1)
			break
		}
	}
	if definition == "" {
		return fmt.Errorf("no target DDL for table %s", table)
	}
	if _, err := tx.Exec(definition); err != nil {
		return err
	}
	insert := "INSERT INTO " + table + "_tree_new(rowid," + strings.Join(spec.cols, ",") + ") SELECT rowid," + strings.Join(spec.exprs, ",") + " FROM " + table
	if _, err := tx.Exec(insert); err != nil {
		return err
	}
	if probe != nil {
		if err := probe(table + ":copied"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DROP TABLE " + table); err != nil {
		return err
	}
	if probe != nil {
		if err := probe(table + ":dropped"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("ALTER TABLE " + table + "_tree_new RENAME TO " + table); err != nil {
		return err
	}
	if probe != nil {
		if err := probe(table + ":renamed"); err != nil {
			return err
		}
	}
	return nil
}

type columnDef struct {
	name string
	def  string
}

// ensureColumns adds any missing columns with a constant default. It is used
// for the artifact table, whose shape change is additive (no CHECK rebuild).
func ensureColumns(tx migrationConnection, table string, cols []columnDef) error {
	rows, err := tx.Query(fmt.Sprintf(`SELECT name FROM pragma_table_info('%s')`, table))
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		have[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range cols {
		if have[c.name] {
			continue
		}
		if _, err := tx.Exec("ALTER TABLE " + table + " ADD COLUMN " + c.name + " " + c.def); err != nil {
			return err
		}
	}
	return nil
}

func runsCopySpec(version int) copySpec {
	base := []string{"id", "feature_id", "run_kind", "status", "iteration", "started_at", "ended_at", "metadata_json"}
	if version <= 2 {
		// Pre-v3 runs were flat package runs; they become history.
		return copySpec{
			cols:  append(append([]string{}, base...), "record_origin"),
			exprs: append(append([]string{}, base...), "'history'"),
		}
	}
	// v3/v4 runs are already tree-aware; preserve record_origin and scope.
	extra := []string{"record_origin", "project_version_id", "node_id", "contract_fingerprint", "scope_hash"}
	return copySpec{
		cols:  append(append([]string{}, base...), extra...),
		exprs: append(append([]string{}, base...), extra...),
	}
}

// migrateTreeRuns upgrades any older ledger (v1..v4) to the current schema.
// Package/history rows stay package/history; tree rows keep their scope. v5
// adds binding_generation/runtime_revision to runs, relaxes the tree CHECK to
// allow unbound investigation runs, and gives gate_results a feature-or-tree
// shape. FKs are toggled outside the transaction (one connection) and every
// step rolls back as a unit.
func (s *Store) migrateTreeRuns(probe func(string) error) (resultErr error) {
	conn, err := s.db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	tx := migrationConnection{conn}
	if _, err := tx.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		return err
	}
	defer func() {
		_, restoreErr := tx.Exec(`PRAGMA foreign_keys=ON`)
		var enabled int
		checkErr := tx.QueryRow(`PRAGMA foreign_keys`).Scan(&enabled)
		resultErr = errors.Join(resultErr, restoreErr, checkErr)
		if enabled != 1 {
			resultErr = errors.Join(resultErr, fmt.Errorf("failed to restore foreign key enforcement"))
		}
	}()
	if _, err := tx.Exec(`BEGIN IMMEDIATE`); err != nil {
		return err
	}
	defer tx.Exec(`ROLLBACK`)

	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > SchemaVersion {
		return core.NewError(ReasonDowngradeForbidden, "store.migrateTreeRuns", "unsupported schema")
	}
	if version == SchemaVersion {
		_, err := tx.Exec(`COMMIT`)
		return err
	}
	if version == 0 {
		var tables int
		if err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`).Scan(&tables); err != nil {
			return err
		}
		if tables != 0 {
			return core.NewError(ReasonSchemaContractDrift, "store.migrateTreeRuns", "unversioned database is not empty")
		}
		return commitFreshSchema(tx, s, probe)
	}

	var owner string
	if err := tx.QueryRow(`SELECT value FROM store_meta WHERE key='writer_track'`).Scan(&owner); err != nil || owner != s.Track {
		return core.NewError(ReasonDualTrackWriter, "store.migrateTreeRuns", "writer track required before migration")
	}
	oldContract := make(map[string][]string, len(SchemaContract))
	for table, columns := range SchemaContract {
		oldContract[table] = append([]string(nil), columns...)
	}
	// run_bindings exists from v4; release_approvals from v6.
	if version < 4 {
		delete(oldContract, "run_bindings")
	}
	delete(oldContract, "release_approvals")
	switch {
	case version == 1:
		oldContract["runs"] = oldContract["runs"][:8]
		oldContract["artifact_refs"] = oldContract["artifact_refs"][:7]
		oldContract["gate_results"] = oldContract["gate_results"][:6]
	case version <= 2:
		oldContract["runs"] = oldContract["runs"][:8]
		oldContract["artifact_refs"] = oldContract["artifact_refs"][:9]
		oldContract["gate_results"] = oldContract["gate_results"][:6]
	case version <= 4: // v3, v4
		oldContract["runs"] = oldContract["runs"][:13]
		oldContract["artifact_refs"] = oldContract["artifact_refs"][:9]
		oldContract["gate_results"] = oldContract["gate_results"][:6]
	}
	if err := verifySchemaContract(tx, oldContract, false); err != nil {
		return err
	}
	if version == 1 {
		if err := migrateArtifactScope(tx); err != nil {
			return err
		}
		if probe != nil {
			if err := probe("artifact-scope-upgraded"); err != nil {
				return err
			}
		}
	}

	if version < 5 {
		for _, table := range []string{"runs", "lifecycle_events", "gate_results"} {
			var spec copySpec
			switch table {
			case "runs":
				spec = runsCopySpec(version)
			case "lifecycle_events":
				spec = copySpec{
					cols:  []string{"id", "feature_id", "run_id", "event_type", "payload_json", "created_at"},
					exprs: []string{"id", "feature_id", "run_id", "event_type", "payload_json", "created_at"},
				}
			case "gate_results":
				spec = copySpec{
					cols:  []string{"id", "feature_id", "gate_type", "verdict", "reason_codes_json", "evaluated_at"},
					exprs: []string{"id", "feature_id", "gate_type", "verdict", "reason_codes_json", "evaluated_at"},
				}
			}
			if err := rebuildTable(tx, table, spec, probe); err != nil {
				return err
			}
		}
	}
	if err := ensureColumns(tx, "artifact_refs", []columnDef{
		{"binding_generation", "INTEGER NOT NULL DEFAULT 0"},
		{"candidate_sha256", "TEXT NOT NULL DEFAULT ''"},
	}); err != nil {
		return err
	}
	if probe != nil {
		if err := probe("artifact-refs:upgraded"); err != nil {
			return err
		}
	}

	for _, ddl := range schemaDDL() {
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("tree schema: %w", err)
		}
	}
	if probe != nil {
		if err := probe("triggers-created"); err != nil {
			return err
		}
	}
	if err := verifySchemaContract(tx, SchemaContract, true); err != nil {
		return err
	}
	return commitMigrated(tx, s, probe)
}

// commitFreshSchema creates the current schema on an empty DB.
func commitFreshSchema(tx migrationConnection, s *Store, probe func(string) error) error {
	for _, ddl := range schemaDDL() {
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("tree schema: %w", err)
		}
	}
	if err := verifySchemaContract(tx, SchemaContract, true); err != nil {
		return err
	}
	return commitMigrated(tx, s, probe)
}

// commitMigrated runs the final FK/integrity checks, stamps the version and
// commits. Shared by the fresh and upgrade paths.
func commitMigrated(tx migrationConnection, s *Store, probe func(string) error) error {
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	broken := rows.Next()
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if broken {
		return core.NewError(ReasonSchemaContractDrift, "store.migrateTreeRuns", "foreign key violation")
	}
	var integrity string
	if err := tx.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		return core.NewError(ReasonSchemaContractDrift, "store.migrateTreeRuns", "integrity check failed")
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO store_meta(key,value) VALUES('writer_track',?)`, s.Track); err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version=%d`, SchemaVersion)); err != nil {
		return err
	}
	if probe != nil {
		if err := probe("before-commit"); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`COMMIT`)
	return err
}
