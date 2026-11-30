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

	"beacon-go/internal/core"
)

// Scoped contract snapshots bind one explicit execution range without
// requiring the whole tree to be frozen. The existing whole-tree snapshot
// (snapshot.go) keeps its frozen-root rule; this is a separate schema that
// callers choose explicitly, never a silent fallback.
const ScopedSchema = "beacon-scoped-contract-snapshot-v1"

// Reason codes owned by scoped contract snapshots.
const (
	ReasonScopedNotFound     = "tree_scoped_not_found"
	ReasonScopedDraft        = "tree_scoped_draft_in_closure"
	ReasonScopedNoLeaf       = "tree_scoped_no_executable_leaf"
	ReasonScopedImmutable    = "tree_scoped_immutable"
	ReasonScopedInvalidIndex = "tree_scoped_invalid_index"
)

// ScopeNode is one contract member: stable id, kind, and the lifecycle-free
// contract fingerprint. Status, implementation and evidence are excluded by
// ContractFingerprint, so normal execution and rollup do not change it.
type ScopeNode struct {
	ID                  string `json:"id"`
	Kind                Kind   `json:"kind"`
	ContractFingerprint string `json:"contract_fingerprint"`
}

// ScopeEdge records ordered membership inside the scope so moving, adding or
// removing a child invalidates the contract even though the parent's own
// fingerprint excludes child bindings.
type ScopeEdge struct {
	Parent   string   `json:"parent"`
	Children []string `json:"children"`
}

// ScopedContract is the immutable execution contract for one subtree.
type ScopedContract struct {
	Schema          string      `json:"schema"`
	Version         string      `json:"version"`
	DeliveryVersion string      `json:"delivery_version,omitempty"`
	ScopeRootID     string      `json:"scope_root_id"`
	Nodes           []ScopeNode `json:"nodes"`
	Edges           []ScopeEdge `json:"edges"`
	// IntegrationACs and DependencyScope are declared here so later stages
	// bind them into the same identity; this first slice leaves them empty.
	IntegrationACs  []string `json:"integration_acs,omitempty"`
	DependencyScope []string `json:"dependency_scope,omitempty"`
}

func scopedDir(dir string) string { return filepath.Join(dir, "scoped") }

// ScopedPath is the content-addressed location of one scoped contract.
func ScopedPath(dir, hash string) string {
	return filepath.Join(scopedDir(dir), hash+".json")
}

func (c ScopedContract) normalized() ScopedContract {
	out := c
	out.Schema = ScopedSchema
	out.Nodes = append([]ScopeNode(nil), c.Nodes...)
	sort.Slice(out.Nodes, func(i, j int) bool { return out.Nodes[i].ID < out.Nodes[j].ID })
	out.Edges = append([]ScopeEdge(nil), c.Edges...)
	for i := range out.Edges {
		out.Edges[i].Children = append([]string(nil), out.Edges[i].Children...)
	}
	sort.Slice(out.Edges, func(i, j int) bool { return out.Edges[i].Parent < out.Edges[j].Parent })
	out.IntegrationACs = append([]string(nil), c.IntegrationACs...)
	out.DependencyScope = append([]string(nil), c.DependencyScope...)
	sort.Strings(out.IntegrationACs)
	sort.Strings(out.DependencyScope)
	return out
}

// Hash is the stable identity of the contract. It covers membership,
// contract fingerprints and explicitly bound integration/dependency lists,
// but never lifecycle status or execution evidence.
func (c ScopedContract) Hash() (string, error) {
	raw, err := json.Marshal(c.normalized())
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func scopedFrozenOrLater(s Status) bool {
	switch s {
	case StatusFrozen, StatusImplemented, StatusVerified, StatusDelivered:
		return true
	}
	return false
}

// BuildScopedContract validates and captures the subtree rooted at nodeID.
// A draft/change_pending node inside the closure blocks; a draft node outside
// the closure does not. The scope must contain at least one active executable
// touchpoint (AC + verification spec).
func BuildScopedContract(dir, nodeID, deliveryVersion string) (ScopedContract, error) {
	idx, err := ReadIndex(dir)
	if err != nil {
		return ScopedContract{}, err
	}
	if findings := ValidateIndex(idx); len(findings) > 0 {
		return ScopedContract{}, core.NewError(ReasonScopedInvalidIndex, "intenttree.BuildScopedContract", strings.Join(findings, "; "))
	}
	if _, ok := findEntry(idx, nodeID); !ok {
		return ScopedContract{}, core.NewError(ReasonScopedNotFound, "intenttree.BuildScopedContract", "scope node not found: "+nodeID)
	}
	children := map[string][]IndexEntry{}
	for _, e := range SortedIndex(idx).Nodes {
		children[e.ParentID] = append(children[e.ParentID], e)
	}
	c := ScopedContract{
		Schema: ScopedSchema, Version: idx.Version, DeliveryVersion: deliveryVersion,
		ScopeRootID: nodeID,
	}
	leaves := 0
	var walk func(string) error
	walk = func(id string) error {
		e, ok := findEntry(idx, id)
		if !ok {
			return core.NewError(ReasonScopedNotFound, "intenttree.BuildScopedContract", "node not found: "+id)
		}
		if e.Status == StatusDeprecated {
			return nil
		}
		if !scopedFrozenOrLater(e.Status) {
			return core.NewError(ReasonScopedDraft, "intenttree.BuildScopedContract",
				"scope closure contains non-frozen node: "+id+" is "+string(e.Status))
		}
		n, err := ReadNode(dir, id)
		if err != nil {
			return err
		}
		cf, err := ContractFingerprint(n)
		if err != nil {
			return err
		}
		c.Nodes = append(c.Nodes, ScopeNode{ID: id, Kind: e.Kind, ContractFingerprint: cf})
		var bound []string
		for _, ch := range children[id] {
			if ch.Status == StatusDeprecated {
				continue
			}
			if err := walk(ch.ID); err != nil {
				return err
			}
			bound = append(bound, ch.ID)
		}
		if len(bound) > 0 {
			c.Edges = append(c.Edges, ScopeEdge{Parent: id, Children: bound})
		}
		if e.Kind == KindTouchpoint && len(n.ACs) > 0 && n.Verification != nil && strings.TrimSpace(n.Verification.Spec) != "" {
			leaves++
		}
		return nil
	}
	if err := walk(nodeID); err != nil {
		return ScopedContract{}, err
	}
	if leaves == 0 {
		return ScopedContract{}, core.NewError(ReasonScopedNoLeaf, "intenttree.BuildScopedContract",
			"scope must contain at least one executable touchpoint")
	}
	c = c.normalized()
	return c, nil
}

// WriteScopedContract persists the contract at its content hash. Writing the
// same canonical content twice is idempotent; different bytes at an occupied
// hash are refused. Existing files are never overwritten.
func WriteScopedContract(dir string, c ScopedContract) (string, error) {
	hash, err := c.Hash()
	if err != nil {
		return "", err
	}
	c = c.normalized()
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	path := ScopedPath(dir, hash)
	if existing, err := os.ReadFile(path); err == nil {
		if string(existing) == string(raw) {
			return hash, nil
		}
		return "", core.NewError(ReasonScopedImmutable, "intenttree.WriteScopedContract", "scoped contract already exists with different bytes: "+hash)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := atomicWrite(path, raw); err != nil {
		return "", err
	}
	return hash, nil
}

// ReadScopedContract reads and re-hashes one scoped contract.
func ReadScopedContract(dir, hash string) (ScopedContract, error) {
	raw, err := os.ReadFile(ScopedPath(dir, hash))
	if err != nil {
		return ScopedContract{}, err
	}
	var c ScopedContract
	if err := json.Unmarshal(raw, &c); err != nil {
		return ScopedContract{}, err
	}
	if c.Schema != ScopedSchema {
		return ScopedContract{}, core.NewError(ReasonScopedNotFound, "intenttree.ReadScopedContract", "unknown scoped schema: "+c.Schema)
	}
	got, err := c.Hash()
	if err != nil {
		return ScopedContract{}, err
	}
	if got != hash {
		return ScopedContract{}, core.NewError(ReasonScopedImmutable, "intenttree.ReadScopedContract", "scoped contract hash mismatch")
	}
	return c.normalized(), nil
}

// VerifyScopedAgainstTree reports whether the contract still matches the
// current tree: same members, same contract fingerprints, same ordered edges.
// Status/evidence changes and normal rollup do not affect this check.
func VerifyScopedAgainstTree(dir string, c ScopedContract) error {
	current, err := BuildScopedContract(dir, c.ScopeRootID, c.DeliveryVersion)
	if err != nil {
		return err
	}
	want, err := c.Hash()
	if err != nil {
		return err
	}
	got, err := current.Hash()
	if err != nil {
		return err
	}
	if want != got {
		return core.NewError(ReasonChangeBaseMismatch, "intenttree.VerifyScopedAgainstTree", "scoped contract drifted from the tree")
	}
	return nil
}
