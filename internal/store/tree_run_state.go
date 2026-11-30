package store

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"beacon-go/internal/core"
)

// TreeRunInfo is the tree-run projection the stage machine reads: contract
// binding state and the runtime revision used for compare-and-swap.
type TreeRunInfo struct {
	ID                  string
	Origin              string
	ProjectVersionID    string
	Status              string
	ContractFingerprint string
	ScopeHash           string
	BindingGeneration   int
	RuntimeRevision     int
}

// GetTreeInfo returns the tree-run projection for one run.
func (d *RunDao) GetTreeInfo(runID string) (TreeRunInfo, error) {
	var info TreeRunInfo
	err := d.q.QueryRow(`SELECT id, record_origin, COALESCE(project_version_id,''), status,
		COALESCE(contract_fingerprint,''), COALESCE(scope_hash,''), binding_generation, runtime_revision
		FROM runs WHERE id=?`, runID).
		Scan(&info.ID, &info.Origin, &info.ProjectVersionID, &info.Status,
			&info.ContractFingerprint, &info.ScopeHash, &info.BindingGeneration, &info.RuntimeRevision)
	return info, err
}

// LatestTreeStage returns the "to" stage of the most recent stage-advance
// event, or "" when the run has never advanced.
func (d *RunDao) LatestTreeStage(runID string) (string, error) {
	var payload string
	err := d.q.QueryRow(`SELECT payload_json FROM lifecycle_events
		WHERE run_id=? AND event_type='tree_stage_advanced' ORDER BY rowid DESC LIMIT 1`, runID).Scan(&payload)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var p struct {
		To string `json:"to"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return "", err
	}
	return p.To, nil
}

// AdvanceTreeRun appends one stage-advance event and bumps runtime_revision
// under a compare-and-swap on the expected revision. A stale revision (another
// executor advanced first) fails closed; only tree runs advance this way.
func (s *Store) AdvanceTreeRun(runID string, expectedRevision int, from, to, by string) (int, error) {
	var newRev int
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		newRev, err = s.advanceTreeRunOnce(runID, expectedRevision, from, to, by)
		if err == nil {
			return newRev, nil
		}
		if !isSQLiteBusy(err) {
			return 0, err
		}
		time.Sleep(time.Duration(10*(attempt+1)) * time.Millisecond)
	}
	return 0, err
}

func isSQLiteBusy(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "database is locked") || strings.Contains(msg, "SQLITE_BUSY")
}

func (s *Store) advanceTreeRunOnce(runID string, expectedRevision int, from, to, by string) (int, error) {
	newRev := 0
	err := s.WithTx(func(tx *Tx) error {
		var origin string
		if err := tx.tx.QueryRow(`SELECT record_origin FROM runs WHERE id=?`, runID).Scan(&origin); err != nil {
			return err
		}
		if origin != "tree" {
			return core.NewError("run_binding_invalid", "store.AdvanceTreeRun", "only tree runs advance this way")
		}
		res, err := tx.tx.Exec(`UPDATE runs SET runtime_revision=runtime_revision+1 WHERE id=? AND runtime_revision=?`, runID, expectedRevision)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return core.NewError("tree_runtime_revision_conflict", "store.AdvanceTreeRun", "runtime revision changed; reload before retrying")
		}
		if err := tx.tx.QueryRow(`SELECT runtime_revision FROM runs WHERE id=?`, runID).Scan(&newRev); err != nil {
			return err
		}
		payload, err := json.Marshal(map[string]any{"from": from, "to": to, "by": by, "runtime_revision": newRev})
		if err != nil {
			return err
		}
		_, err = s.appendEvent(tx.tx, true, LifecycleEvent{
			RunID: sql.NullString{String: runID, Valid: true}, EventType: "tree_stage_advanced", Payload: payload,
		})
		return err
	})
	return newRev, err
}
