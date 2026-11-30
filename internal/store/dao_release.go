package store

import (
	"database/sql"
	"strings"

	"beacon-go/internal/core"
)

// ReleaseApproval is one immutable release approval bound to a run's binding
// generation, scope and candidate. Rows are insert-only (schema triggers).
type ReleaseApproval struct {
	ID               string `json:"id"`
	RunID            string `json:"run_id"`
	Generation       int    `json:"generation"`
	ProjectVersionID string `json:"project_version_id"`
	ScopeHash        string `json:"scope_hash"`
	CandidateSHA256  string `json:"candidate_sha256,omitempty"`
	EvidenceSetHash  string `json:"evidence_set_hash,omitempty"`
	ApprovedBy       string `json:"approved_by"`
	CreatedAt        string `json:"created_at"`
}

// ReleaseApprovals returns the release-approval DAO.
func (s *Store) ReleaseApprovals() *ReleaseApprovalDao { return &ReleaseApprovalDao{s: s, q: s.db} }

// ReleaseApprovalDao reads and appends immutable release approvals.
type ReleaseApprovalDao struct {
	s *Store
	q dbtx
}

// Insert appends one release approval.
func (d *ReleaseApprovalDao) Insert(a ReleaseApproval) (ReleaseApproval, error) {
	if err := d.s.checkWritable(); err != nil {
		return ReleaseApproval{}, err
	}
	if a.Generation <= 0 {
		return ReleaseApproval{}, core.NewError("release_approval_invalid", "store.ReleaseApproval.Insert", "generation must be positive")
	}
	for name, v := range map[string]string{
		"run_id": a.RunID, "project_version_id": a.ProjectVersionID,
		"scope_hash": a.ScopeHash, "approved_by": a.ApprovedBy,
	} {
		if strings.TrimSpace(v) == "" {
			return ReleaseApproval{}, core.NewError("release_approval_invalid", "store.ReleaseApproval.Insert", name+" is required")
		}
	}
	if a.ID == "" {
		a.ID = newID("relapp_")
	}
	if a.CreatedAt == "" {
		a.CreatedAt = nowUTC()
	}
	_, err := d.q.Exec(`INSERT INTO release_approvals
		(id, run_id, generation, project_version_id, scope_hash, candidate_sha256, evidence_set_hash, approved_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		a.ID, a.RunID, a.Generation, a.ProjectVersionID, a.ScopeHash, a.CandidateSHA256, a.EvidenceSetHash, a.ApprovedBy, a.CreatedAt)
	if err != nil {
		return ReleaseApproval{}, err
	}
	return a, nil
}

// Latest returns the newest approval for a run.
func (d *ReleaseApprovalDao) Latest(runID string) (ReleaseApproval, error) {
	var a ReleaseApproval
	err := d.q.QueryRow(`SELECT id, run_id, generation, project_version_id, scope_hash,
		COALESCE(candidate_sha256,''), COALESCE(evidence_set_hash,''), approved_by, created_at
		FROM release_approvals WHERE run_id = ? ORDER BY generation DESC LIMIT 1`, runID).
		Scan(&a.ID, &a.RunID, &a.Generation, &a.ProjectVersionID, &a.ScopeHash, &a.CandidateSHA256, &a.EvidenceSetHash, &a.ApprovedBy, &a.CreatedAt)
	if err == sql.ErrNoRows {
		return ReleaseApproval{}, err
	}
	return a, err
}
