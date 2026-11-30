package store

import (
	"database/sql"
	"encoding/json"
	"strings"

	"beacon-go/internal/core"
)

// TreeGateRecord is one tree-native gate verdict bound to a binding generation,
// scope and candidate. It is stored in the shared gate_results table with a
// null feature_id and the run/generation binding columns.
type TreeGateRecord struct {
	ID                string   `json:"id"`
	RunID             string   `json:"run_id"`
	GateType          string   `json:"gate_type"`
	Verdict           string   `json:"verdict"`
	ReasonCodes       []string `json:"reason_codes,omitempty"`
	ProjectVersionID  string   `json:"project_version_id"`
	ScopeHash         string   `json:"scope_hash"`
	CandidateSHA256   string   `json:"candidate_sha256,omitempty"`
	BindingGeneration int      `json:"binding_generation"`
	EvaluatedAt       string   `json:"evaluated_at"`
}

// RecordTree writes one tree gate verdict (feature_id NULL).
func (d *GateDao) RecordTree(g TreeGateRecord) (TreeGateRecord, error) {
	if err := writable(d.s, d.inTx); err != nil {
		return TreeGateRecord{}, err
	}
	if strings.TrimSpace(g.RunID) == "" || strings.TrimSpace(g.GateType) == "" || g.BindingGeneration <= 0 {
		return TreeGateRecord{}, core.NewError("tree_gate_invalid", "GateDao.RecordTree", "run_id, gate_type and binding_generation required")
	}
	if g.Verdict == "blocked" && len(orEmptyCodes(g.ReasonCodes)) == 0 {
		return TreeGateRecord{}, core.NewError(core.ReasonBlockedMissingReasons, "GateDao.RecordTree", "blocked gate verdict requires reason_codes")
	}
	if g.ID == "" {
		g.ID = newID("gate_")
	}
	g.EvaluatedAt = orNow(g.EvaluatedAt)
	codes, err := json.Marshal(orEmptyCodes(g.ReasonCodes))
	if err != nil {
		return TreeGateRecord{}, err
	}
	_, err = d.q.Exec(`INSERT INTO gate_results
		(id, feature_id, gate_type, verdict, reason_codes_json, evaluated_at, run_id, project_version_id, binding_generation, scope_hash, candidate_sha256)
		VALUES(?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.GateType, g.Verdict, string(codes), g.EvaluatedAt, g.RunID, g.ProjectVersionID, g.BindingGeneration, g.ScopeHash, g.CandidateSHA256)
	if err != nil {
		return TreeGateRecord{}, err
	}
	return g, nil
}

// LatestTree returns the newest tree gate of (run, gate_type).
func (d *GateDao) LatestTree(runID, gateType string) (TreeGateRecord, error) {
	var g TreeGateRecord
	var codes string
	err := d.q.QueryRow(`SELECT id, run_id, gate_type, verdict, reason_codes_json,
		COALESCE(project_version_id,''), COALESCE(scope_hash,''), COALESCE(candidate_sha256,''),
		binding_generation, evaluated_at
		FROM gate_results WHERE run_id = ? AND gate_type = ? ORDER BY evaluated_at DESC, rowid DESC LIMIT 1`, runID, gateType).
		Scan(&g.ID, &g.RunID, &g.GateType, &g.Verdict, &codes, &g.ProjectVersionID, &g.ScopeHash, &g.CandidateSHA256, &g.BindingGeneration, &g.EvaluatedAt)
	if err == sql.ErrNoRows {
		return TreeGateRecord{}, err
	}
	if err != nil {
		return TreeGateRecord{}, err
	}
	if codes != "" {
		_ = json.Unmarshal([]byte(codes), &g.ReasonCodes)
	}
	return g, nil
}
