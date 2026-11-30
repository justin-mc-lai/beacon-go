package intenttree

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"beacon-go/internal/core"
)

// RegressionSchema is the canonical current-regression sidecar. It records that
// an unchanged requirement contract was re-checked by running a current
// regression (not a development Red/Green). It never changes Node.Status and
// never creates capture/QA evidence; a gate may consume it only while the
// node's ContractFingerprint still matches.
const RegressionSchema = "beacon-current-regression-v1"

type RegressionRecord struct {
	Schema              string `json:"schema"`
	ID                  string `json:"id"`
	Version             string `json:"version"`
	NodeID              string `json:"node_id"`
	ContractFingerprint string `json:"contract_fingerprint"`
	ArtifactPath        string `json:"artifact_path"` // repo-relative
	ArtifactSHA256      string `json:"artifact_sha256"`
	RecordedBy          string `json:"recorded_by"`
	RecordedAt          string `json:"recorded_at"`
}

func regressionDir(dir string) string { return filepath.Join(dir, "regression") }

// RegressionPath is the canonical location of one regression record.
func RegressionPath(dir, id string) string {
	return filepath.Join(regressionDir(dir), id+".json")
}

func WriteRegression(dir string, rec RegressionRecord) (RegressionRecord, error) {
	rec.Schema = RegressionSchema
	if strings.TrimSpace(rec.NodeID) == "" || strings.TrimSpace(rec.RecordedBy) == "" ||
		len(rec.ContractFingerprint) != 64 || len(rec.ArtifactSHA256) != 64 {
		return RegressionRecord{}, core.NewError("regression_invalid", "intenttree.WriteRegression", "node, recorder and 64-hex fingerprints are required")
	}
	if rec.RecordedAt == "" {
		rec.RecordedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if rec.ID == "" {
		rec.ID = shortID("reg_", rec.Version, rec.NodeID, rec.RecordedAt)
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return RegressionRecord{}, err
	}
	raw = append(raw, '\n')
	path := RegressionPath(dir, rec.ID)
	if existing, rerr := os.ReadFile(path); rerr == nil {
		if string(existing) == string(raw) {
			return rec, nil
		}
		return RegressionRecord{}, core.NewError("regression_append_only", "intenttree.WriteRegression", "regression record already exists with different bytes: "+rec.ID)
	} else if !errors.Is(rerr, os.ErrNotExist) {
		return RegressionRecord{}, rerr
	}
	if err := atomicWrite(path, raw); err != nil {
		return RegressionRecord{}, err
	}
	return rec, nil
}

func ListRegressions(dir string) ([]RegressionRecord, error) {
	entries, err := os.ReadDir(regressionDir(dir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []RegressionRecord
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(regressionDir(dir), e.Name()))
		if err != nil {
			return nil, err
		}
		var rec RegressionRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, err
		}
		if rec.Schema != RegressionSchema {
			return nil, core.NewError("regression_schema_unknown", "intenttree.ListRegressions", "unknown regression schema: "+rec.Schema)
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RecordedAt != out[j].RecordedAt {
			return out[i].RecordedAt < out[j].RecordedAt
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// ActiveRegressionCoverage returns the latest regression record per node.
func ActiveRegressionCoverage(dir string) (map[string]RegressionRecord, error) {
	recs, err := ListRegressions(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]RegressionRecord{}
	for _, r := range recs {
		out[r.NodeID] = r
	}
	return out, nil
}

// BuildRegression records current-regression evidence for a frozen-or-later
// node at its current contract fingerprint. The artifact must live inside the
// project; its SHA-256 is stored (repo-relative path) and re-hashed at gate
// time.
func BuildRegression(projectRoot, treeDir, version, nodeID, artifactPath, by string) (RegressionRecord, error) {
	idx, err := ReadIndex(treeDir)
	if err != nil {
		return RegressionRecord{}, err
	}
	entry, ok := findEntry(idx, nodeID)
	if !ok {
		return RegressionRecord{}, core.NewError(ReasonNodeNotFound, "intenttree.BuildRegression", "node not found: "+nodeID)
	}
	switch entry.Status {
	case StatusFrozen, StatusImplemented, StatusVerified, StatusDelivered:
	default:
		return RegressionRecord{}, core.NewError("regression_requires_frozen", "intenttree.BuildRegression",
			"regression applies to frozen-or-later nodes: "+nodeID+" is "+string(entry.Status))
	}
	n, err := ReadNode(treeDir, nodeID)
	if err != nil {
		return RegressionRecord{}, err
	}
	cf, err := ContractFingerprint(n)
	if err != nil {
		return RegressionRecord{}, err
	}
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return RegressionRecord{}, err
	}
	if real, rerr := filepath.EvalSymlinks(root); rerr == nil {
		root = real
	}
	abs := artifactPath
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, abs)
	}
	abs, err = filepath.Abs(abs)
	if err != nil {
		return RegressionRecord{}, err
	}
	if real, rerr := filepath.EvalSymlinks(abs); rerr == nil {
		abs = real
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return RegressionRecord{}, core.NewError("regression_artifact_outside_repo", "intenttree.BuildRegression", "artifact must live inside the project: "+artifactPath)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return RegressionRecord{}, core.NewError("regression_artifact_missing", "intenttree.BuildRegression", "artifact unreadable: "+artifactPath)
	}
	sum := sha256.Sum256(raw)
	return WriteRegression(treeDir, RegressionRecord{
		Version: version, NodeID: nodeID, ContractFingerprint: cf,
		ArtifactPath: filepath.ToSlash(rel), ArtifactSHA256: hex.EncodeToString(sum[:]), RecordedBy: by,
	})
}
