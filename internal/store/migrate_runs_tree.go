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

// migrateTreeRuns keeps the FK switch outside the transaction. Store owns one
// connection, so restoration also applies to every subsequent DAO operation.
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
	} else {
		var owner string
		err := tx.QueryRow(`SELECT value FROM store_meta WHERE key='writer_track'`).Scan(&owner)
		if err != nil || owner != s.Track {
			return core.NewError(ReasonDualTrackWriter, "store.migrateTreeRuns", "writer track required before migration")
		}
		oldContract := make(map[string][]string, len(SchemaContract))
		for table, columns := range SchemaContract {
			oldContract[table] = append([]string(nil), columns...)
		}
		// run_bindings is created by this migration; the pre-state has none.
		delete(oldContract, "run_bindings")
		if version <= 2 {
			oldContract["runs"] = oldContract["runs"][:8]
			if version == 1 {
				oldContract["artifact_refs"] = oldContract["artifact_refs"][:7]
			}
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
		if version <= 2 {
			for _, table := range []string{"runs", "lifecycle_events"} {
				var definition string
				for _, ddl := range schemaDDL() {
					if strings.Contains(ddl, "CREATE TABLE IF NOT EXISTS "+table+" (") {
						definition = strings.Replace(ddl, "CREATE TABLE IF NOT EXISTS "+table, "CREATE TABLE "+table+"_tree_new", 1)
						break
					}
				}
				if _, err := tx.Exec(definition); err != nil {
					return err
				}
				columns := "id,feature_id,run_id,event_type,payload_json,created_at"
				selectColumns := columns
				if table == "runs" {
					columns = "id,feature_id,run_kind,status,iteration,started_at,ended_at,metadata_json,record_origin"
					selectColumns = "id,feature_id,run_kind,status,iteration,started_at,ended_at,metadata_json,'history'"
				}
				if _, err := tx.Exec("INSERT INTO " + table + "_tree_new(rowid," + columns + ") SELECT rowid," + selectColumns + " FROM " + table); err != nil {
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
			}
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
