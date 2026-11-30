package intenttree

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"beacon-go/internal/core"
)

// FrozenScope is the immutable contract binding consumed by tree-native runs.
type FrozenScope struct {
	Version             string          `json:"version"`
	BaselineSnapshot    string          `json:"baseline_snapshot"`
	NodeID              string          `json:"node_id"`
	ContractFingerprint string          `json:"contract_fingerprint"`
	ScopeHash           string          `json:"scope_hash"`
	Nodes               []ScopeContract `json:"nodes"`
}

type ScopeContract struct {
	NodeID      string `json:"node_id"`
	Fingerprint string `json:"contract_fingerprint"`
}

func ResolveFrozenScope(dir, version, nodeID, snapshotID string) (FrozenScope, error) {
	bad := func(detail string) (FrozenScope, error) {
		return FrozenScope{}, core.NewError("tree_run_scope_invalid", "intenttree.ResolveFrozenScope", detail)
	}
	if strings.TrimSpace(version) == "" || version != strings.TrimSpace(version) || strings.TrimSpace(nodeID) == "" || nodeID != strings.TrimSpace(nodeID) {
		return bad("explicit canonical version and node required")
	}
	if strings.TrimSpace(snapshotID) == "" || snapshotID != strings.TrimSpace(snapshotID) || filepath.Base(snapshotID) != snapshotID || snapshotID == "latest" || snapshotID == "." || snapshotID == ".." {
		return bad("explicit frozen snapshot required, never implicit latest")
	}
	var err error
	dir, err = resolveTreePath(dir)
	if err != nil {
		return FrozenScope{}, err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return FrozenScope{}, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return FrozenScope{}, err
	}
	for _, name := range []string{"index.json", "nodes"} {
		expected := filepath.Join(dir, name)
		real, err := filepath.EvalSymlinks(expected)
		if err != nil || real != expected {
			return bad("index/nodes must be inside the canonical tree, not external links")
		}
	}
	snapshotRoot := filepath.Join(dir, "snapshots")
	for _, name := range []string{snapshotRoot, filepath.Join(snapshotRoot, snapshotID), filepath.Join(snapshotRoot, snapshotID, "snapshot.json")} {
		real, err := filepath.EvalSymlinks(name)
		if err != nil || real != name {
			return bad("snapshot envelope must remain inside canonical history")
		}
	}
	envelope, err := os.ReadFile(filepath.Join(snapshotRoot, snapshotID, "snapshot.json"))
	if err != nil {
		return FrozenScope{}, err
	}
	if err := uniqueJSONKeys(json.NewDecoder(bytes.NewReader(envelope)), true); err != nil {
		return bad(err.Error())
	}
	baseline, snapshotDir, err := readSnapshotEnvelope(dir, snapshotID)
	if err != nil {
		return FrozenScope{}, err
	}
	if baseline.ID != snapshotID || baseline.Version != version {
		return bad("snapshot scope mismatch")
	}
	baselineEntries := map[string]SnapshotEntry{}
	baselineIndex := Index{Schema: Schema, Version: baseline.Version, RootID: baseline.RootID}
	for _, en := range baseline.Nodes {
		if baselineEntries[en.ID].ID != "" {
			return bad("duplicate snapshot node")
		}
		baselineEntries[en.ID] = en
		baselineIndex.Nodes = append(baselineIndex.Nodes, IndexEntry{ID: en.ID, ParentID: en.ParentID, Kind: en.Kind, Status: en.Status,
			Title: en.Title, Path: en.Path, TruthPath: en.TruthPath, Constraint: en.Constraint, Fingerprint: en.Fingerprint, FingerprintAlg: en.FingerprintAlg})
		real, err := filepath.EvalSymlinks(filepath.Join(snapshotDir, en.NodeRef))
		if err != nil {
			return FrozenScope{}, err
		}
		rel, err := filepath.Rel(filepath.Join(dir, "snapshots"), real)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return bad("snapshot body outside immutable history")
		}
		body, err := os.ReadFile(real)
		if err != nil {
			return FrozenScope{}, err
		}
		if err := uniqueJSONKeys(json.NewDecoder(bytes.NewReader(body)), true); err != nil {
			return bad(err.Error())
		}
	}
	if SourceHash(baselineIndex) != baseline.SourceHash || len(ValidateIndex(baselineIndex)) != 0 {
		return bad("invalid baseline index or source hash")
	}
	baseRoot, ok := findEntry(baselineIndex, baseline.RootID)
	if !ok || (baseRoot.Status != StatusFrozen && baseRoot.Status != StatusImplemented && baseRoot.Status != StatusVerified && baseRoot.Status != StatusDelivered) {
		return bad("snapshot must have a frozen root")
	}
	baselineBodies, err := readSnapshotBodies(snapshotDir, baseline)
	if err != nil {
		return FrozenScope{}, err
	}
	raw, err := os.ReadFile(IndexPath(dir))
	if err != nil {
		return FrozenScope{}, err
	}
	if err := uniqueJSONKeys(json.NewDecoder(bytes.NewReader(raw)), true); err != nil {
		return bad(err.Error())
	}
	idx, err := ReadIndex(dir)
	if err != nil {
		return FrozenScope{}, err
	}
	if idx.Version != version {
		return bad("tree version does not match explicit version")
	}
	if idx.RootID != baseline.RootID {
		return bad("tree root differs from baseline")
	}
	if findings := ValidateIndex(idx); len(findings) != 0 {
		return bad(strings.Join(findings, "; "))
	}
	byID := map[string]IndexEntry{}
	paths := map[string]bool{}
	for _, en := range idx.Nodes {
		if en.ID == "" || en.ID != strings.TrimSpace(en.ID) || strings.ContainsAny(en.ID, "/\\.\n\r\t") || strings.TrimSpace(en.Path) == "" || en.Path != strings.TrimSpace(en.Path) || path.IsAbs(en.Path) || path.Clean(en.Path) != en.Path || en.Path == "." || en.Path == ".." || strings.HasPrefix(en.Path, "../") || strings.Contains(en.Path, "\\") || paths[en.Path] {
			return bad("noncanonical or duplicate node identity/path")
		}
		byID[en.ID], paths[en.Path] = en, true
	}
	for _, en := range idx.Nodes {
		seen := map[string]bool{}
		for current := en; ; current = byID[current.ParentID] {
			if seen[current.ID] || (current.ParentID == "" && current.ID != idx.RootID) {
				return bad("node is cyclic or detached from root: " + en.ID)
			}
			seen[current.ID] = true
			if current.ID == idx.RootID {
				break
			}
		}
	}
	entry, found := findEntry(idx, nodeID)
	if !found {
		return bad("node does not belong to this tree")
	}
	children := map[string][]IndexEntry{}
	for _, child := range SortedIndex(idx).Nodes {
		children[child.ParentID] = append(children[child.ParentID], child)
	}
	out := FrozenScope{Version: version, NodeID: nodeID, BaselineSnapshot: snapshotID}
	leaves := 0
	var visit func(IndexEntry) error
	visit = func(en IndexEntry) error {
		path := NodePath(dir, en.ID)
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		nodesDir, err := filepath.EvalSymlinks(filepath.Join(dir, "nodes"))
		if err != nil || filepath.Dir(real) != nodesDir {
			return core.NewError(ReasonInvalidIndex, "intenttree.ResolveFrozenScope", "node file outside canonical nodes directory")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := uniqueJSONKeys(json.NewDecoder(bytes.NewReader(raw)), true); err != nil {
			return err
		}
		n, err := ReadNode(dir, en.ID)
		if err != nil {
			return err
		}
		if en != compatibleProjectionEntry(n, en) {
			return core.NewError(ReasonInvalidIndex, "intenttree.ResolveFrozenScope", "index/body mismatch: "+en.ID)
		}
		base, ok := baselineBodies[n.ID]
		if !ok {
			return core.NewError(ReasonChangeBaseMismatch, "intenttree.ResolveFrozenScope", "node absent from frozen baseline: "+n.ID)
		}
		baseContract, err := ContractFingerprint(base)
		if err != nil {
			return err
		}
		currentContract, err := ContractFingerprint(n)
		if err != nil || baseContract != currentContract {
			return core.NewError(ReasonChangeBaseMismatch, "intenttree.ResolveFrozenScope", "contract differs from explicit baseline: "+n.ID)
		}
		storedBase := baselineEntries[n.ID]
		baseEntry := IndexEntry{ID: storedBase.ID, ParentID: storedBase.ParentID, Kind: storedBase.Kind, Title: storedBase.Title, Path: storedBase.Path, Status: storedBase.Status, Fingerprint: storedBase.Fingerprint, FingerprintAlg: storedBase.FingerprintAlg, TruthPath: storedBase.TruthPath, Constraint: storedBase.Constraint}
		if baseEntry != compatibleProjectionEntry(base, baseEntry) {
			return core.NewError(ReasonInvalidIndex, "intenttree.ResolveFrozenScope", "snapshot projection differs")
		}
		if n.Status == StatusDeprecated {
			if base.Status != StatusDeprecated {
				return core.NewError(ReasonChangeBaseMismatch, "intenttree.ResolveFrozenScope", "deprecation requires a new baseline")
			}
			return nil
		}
		switch n.Status {
		case StatusFrozen, StatusImplemented, StatusVerified, StatusDelivered:
		default:
			return core.NewError("tree_run_scope_not_frozen", "intenttree.ResolveFrozenScope", en.ID+" is "+string(n.Status))
		}
		switch base.Status {
		case StatusFrozen, StatusImplemented, StatusVerified, StatusDelivered:
		default:
			return core.NewError(ReasonChangeBaseMismatch, "intenttree.ResolveFrozenScope", "baseline node was not frozen")
		}
		var bound []string
		var baseChildren []SnapshotEntry
		for _, child := range baseline.Nodes {
			if child.ParentID == n.ID {
				baseChildren = append(baseChildren, child)
			}
		}
		sort.Slice(baseChildren, func(i, j int) bool { return baseChildren[i].Path < baseChildren[j].Path })
		if len(baseChildren) != len(children[n.ID]) {
			return core.NewError(ReasonChangeBaseMismatch, "intenttree.ResolveFrozenScope", "baseline membership differs: "+n.ID)
		}
		for _, child := range children[n.ID] {
			if err := visit(child); err != nil {
				return err
			}
			baseChild, ok := baselineBodies[child.ID]
			if !ok || baseChild.ParentID != n.ID {
				return core.NewError(ReasonChangeBaseMismatch, "intenttree.ResolveFrozenScope", "baseline membership differs")
			}
			bound = append(bound, baseChild.Fingerprint)
		}
		if len(bound) != len(n.ChildFingerprints) || len(bound) != len(base.ChildFingerprints) {
			return core.NewError(ReasonStateConflict, "intenttree.ResolveFrozenScope", "frozen child bindings differ: "+n.ID)
		}
		for i, child := range children[n.ID] {
			if baseChildren[i].ID != child.ID || base.ChildFingerprints[i] != bound[i] || n.ChildFingerprints[i] != base.ChildFingerprints[i] {
				return core.NewError(ReasonStateConflict, "intenttree.ResolveFrozenScope", "frozen baseline binding differs: "+child.ID)
			}
		}
		if n.Kind == KindTouchpoint {
			if len(bound) != 0 || len(n.ACs) == 0 || n.Verification == nil || strings.TrimSpace(n.Verification.Spec) == "" {
				return core.NewError(ReasonVerificationMissing, "intenttree.ResolveFrozenScope", "executable leaf required: "+n.ID)
			}
			leaves++
		}
		out.Nodes = append(out.Nodes, ScopeContract{NodeID: n.ID, Fingerprint: currentContract})
		if n.ID == nodeID {
			out.ContractFingerprint = currentContract
		}
		return nil
	}
	if err := visit(entry); err != nil {
		return FrozenScope{}, err
	}
	if leaves == 0 {
		return bad("scope must contain at least one active executable leaf")
	}
	sort.Slice(out.Nodes, func(i, j int) bool { return out.Nodes[i].NodeID < out.Nodes[j].NodeID })
	raw, err = json.Marshal(out)
	if err != nil {
		return FrozenScope{}, err
	}
	hash := sha256.Sum256(raw)
	out.ScopeHash = hex.EncodeToString(hash[:])
	return out, nil
}
