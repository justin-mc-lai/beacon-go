package store

import (
	"database/sql"
	"encoding/json"
	"strings"

	"beacon-go/internal/core"
)

// RunBinding is one immutable contract-binding generation of a run. A run may
// install successive generations; each row names the generation it supersedes
// (0 for the first). Rows are insert-only (schema triggers enforce it).
type RunBinding struct {
	ID                   string `json:"id"`
	RunID                string `json:"run_id"`
	Generation           int    `json:"generation"`
	ProjectVersionID     string `json:"project_version_id"`
	NodeID               string `json:"node_id"`
	ScopeHash            string `json:"scope_hash"`
	ContractFingerprint  string `json:"contract_fingerprint"`
	ScopeContractHash    string `json:"scope_contract_hash,omitempty"`
	CandidateSHA256      string `json:"candidate_sha256,omitempty"`
	AuthorizedBy         string `json:"authorized_by"`
	SupersedesGeneration int    `json:"supersedes_generation"`
	CreatedAt            string `json:"created_at"`
}

// RunBindings returns the run-binding DAO.
func (s *Store) RunBindings() *RunBindingDao { return &RunBindingDao{s: s, q: s.db} }

// RunBindingDao reads and appends immutable binding records.
type RunBindingDao struct {
	s *Store
	q dbtx
}

// Insert appends one binding generation. It validates that the generation is
// positive, supersedes an earlier generation, and the run/version/node are
// present; the DB triggers and UNIQUE(run_id, generation) enforce the rest.
func (d *RunBindingDao) Insert(b RunBinding) (RunBinding, error) {
	if err := d.s.checkWritable(); err != nil {
		return RunBinding{}, err
	}
	if b.Generation <= 0 {
		return RunBinding{}, core.NewError("run_binding_invalid", "store.RunBinding.Insert", "generation must be positive")
	}
	if b.SupersedesGeneration < 0 || b.SupersedesGeneration >= b.Generation {
		return RunBinding{}, core.NewError("run_binding_invalid", "store.RunBinding.Insert",
			"supersedes_generation must be 0 or an earlier generation")
	}
	if err := prepareRunBinding(&b); err != nil {
		return RunBinding{}, err
	}
	_, err := d.q.Exec(bindingInsertSQL,
		b.ID, b.RunID, b.Generation, b.ProjectVersionID, b.NodeID, b.ScopeHash,
		b.ContractFingerprint, b.ScopeContractHash, b.CandidateSHA256, b.AuthorizedBy,
		b.SupersedesGeneration, b.CreatedAt)
	if err != nil {
		return RunBinding{}, err
	}
	return b, nil
}

const bindingInsertSQL = `INSERT INTO run_bindings
	(id, run_id, generation, project_version_id, node_id, scope_hash,
	 contract_fingerprint, scope_contract_hash, candidate_sha256, authorized_by,
	 supersedes_generation, created_at)
	VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`

// prepareRunBinding validates the required identity fields and stamps id and
// created_at. Scope hash and contract fingerprint are 64-char SHA-256 hex.
func prepareRunBinding(b *RunBinding) error {
	for name, v := range map[string]string{
		"run_id": b.RunID, "project_version_id": b.ProjectVersionID,
		"node_id": b.NodeID, "scope_hash": b.ScopeHash,
		"contract_fingerprint": b.ContractFingerprint, "authorized_by": b.AuthorizedBy,
	} {
		if strings.TrimSpace(v) == "" {
			return core.NewError("run_binding_invalid", "store.RunBinding", name+" is required")
		}
	}
	if len(b.ScopeHash) != 64 || len(b.ContractFingerprint) != 64 {
		return core.NewError("run_binding_invalid", "store.RunBinding", "scope_hash and contract_fingerprint must be 64 hex chars")
	}
	if b.ID == "" {
		b.ID = newID("bind_")
	}
	if b.CreatedAt == "" {
		b.CreatedAt = nowUTC()
	}
	return nil
}

// InstallRunBinding atomically appends the next binding generation and projects
// it onto the run (node/scope/fingerprint/binding_generation), then records a
// binding_installed event — all in one transaction. The caller-supplied
// generation/supersedes fields are ignored: the next generation is derived
// from the current maximum, and the runs immutability trigger only accepts the
// projection when this matching binding row exists.
func (s *Store) InstallRunBinding(b RunBinding) (RunBinding, error) {
	var stored RunBinding
	err := s.WithTx(func(tx *Tx) error {
		var origin, versionID string
		if err := tx.tx.QueryRow(`SELECT record_origin, COALESCE(project_version_id,'') FROM runs WHERE id=?`, b.RunID).Scan(&origin, &versionID); err != nil {
			return err
		}
		if origin != "tree" {
			return core.NewError("run_binding_invalid", "store.InstallRunBinding", "only tree runs carry contract bindings")
		}
		if strings.TrimSpace(b.ProjectVersionID) == "" {
			b.ProjectVersionID = versionID
		}
		if versionID == "" || b.ProjectVersionID != versionID {
			return core.NewError("run_binding_invalid", "store.InstallRunBinding", "project version mismatch")
		}
		var maxGen int
		if err := tx.tx.QueryRow(`SELECT COALESCE(MAX(generation),0) FROM run_bindings WHERE run_id=?`, b.RunID).Scan(&maxGen); err != nil {
			return err
		}
		b.Generation = maxGen + 1
		b.SupersedesGeneration = maxGen
		if err := prepareRunBinding(&b); err != nil {
			return err
		}
		if _, err := tx.tx.Exec(bindingInsertSQL,
			b.ID, b.RunID, b.Generation, b.ProjectVersionID, b.NodeID, b.ScopeHash,
			b.ContractFingerprint, b.ScopeContractHash, b.CandidateSHA256, b.AuthorizedBy,
			b.SupersedesGeneration, b.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.tx.Exec(`UPDATE runs SET node_id=?, contract_fingerprint=?, scope_hash=?, binding_generation=?, runtime_revision=runtime_revision+1 WHERE id=?`,
			b.NodeID, b.ContractFingerprint, b.ScopeHash, b.Generation, b.RunID); err != nil {
			return err
		}
		payload, err := json.Marshal(map[string]any{"generation": b.Generation, "node_id": b.NodeID, "scope_hash": b.ScopeHash})
		if err != nil {
			return err
		}
		if _, err := s.appendEvent(tx.tx, true, LifecycleEvent{
			RunID: sql.NullString{String: b.RunID, Valid: true}, EventType: "binding_installed", Payload: payload,
		}); err != nil {
			return err
		}
		stored = b
		return nil
	})
	return stored, err
}

// List returns a run's bindings in generation order.
func (d *RunBindingDao) List(runID string) ([]RunBinding, error) {
	rows, err := d.q.Query(`SELECT id, run_id, generation, project_version_id, node_id, scope_hash,
		contract_fingerprint, COALESCE(scope_contract_hash,''), COALESCE(candidate_sha256,''),
		authorized_by, supersedes_generation, created_at
		FROM run_bindings WHERE run_id = ? ORDER BY generation`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunBinding
	for rows.Next() {
		b, err := scanRunBinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Current returns the highest installed generation for a run.
func (d *RunBindingDao) Current(runID string) (RunBinding, error) {
	row := d.q.QueryRow(`SELECT id, run_id, generation, project_version_id, node_id, scope_hash,
		contract_fingerprint, COALESCE(scope_contract_hash,''), COALESCE(candidate_sha256,''),
		authorized_by, supersedes_generation, created_at
		FROM run_bindings WHERE run_id = ? ORDER BY generation DESC LIMIT 1`, runID)
	return scanRunBinding(row)
}

type rowScanner interface{ Scan(...any) error }

func scanRunBinding(row rowScanner) (RunBinding, error) {
	var b RunBinding
	err := row.Scan(&b.ID, &b.RunID, &b.Generation, &b.ProjectVersionID, &b.NodeID, &b.ScopeHash,
		&b.ContractFingerprint, &b.ScopeContractHash, &b.CandidateSHA256, &b.AuthorizedBy,
		&b.SupersedesGeneration, &b.CreatedAt)
	if err == sql.ErrNoRows {
		return RunBinding{}, err
	}
	return b, err
}
