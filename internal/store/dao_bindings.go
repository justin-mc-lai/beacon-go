package store

import (
	"database/sql"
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
	for name, v := range map[string]string{
		"run_id": b.RunID, "project_version_id": b.ProjectVersionID,
		"node_id": b.NodeID, "scope_hash": b.ScopeHash,
		"contract_fingerprint": b.ContractFingerprint, "authorized_by": b.AuthorizedBy,
	} {
		if strings.TrimSpace(v) == "" {
			return RunBinding{}, core.NewError("run_binding_invalid", "store.RunBinding.Insert", name+" is required")
		}
	}
	if b.ID == "" {
		b.ID = newID("bind_")
	}
	if b.CreatedAt == "" {
		b.CreatedAt = nowUTC()
	}
	_, err := d.q.Exec(`INSERT INTO run_bindings
		(id, run_id, generation, project_version_id, node_id, scope_hash,
		 contract_fingerprint, scope_contract_hash, candidate_sha256, authorized_by,
		 supersedes_generation, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		b.ID, b.RunID, b.Generation, b.ProjectVersionID, b.NodeID, b.ScopeHash,
		b.ContractFingerprint, b.ScopeContractHash, b.CandidateSHA256, b.AuthorizedBy,
		b.SupersedesGeneration, b.CreatedAt)
	if err != nil {
		return RunBinding{}, err
	}
	return b, nil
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
