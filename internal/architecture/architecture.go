// Package architecture is a source-bearing support model for a project's
// technical shape: entities (apps/services/components/stores), typed relations,
// and mappings to canonical requirement nodes. It is NOT a second requirement
// authority: the intent tree stays the only truth.
package architecture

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
	"beacon-go/internal/intenttree"
)

const Schema = "beacon-architecture-v1"

// State classifies how solid one fact is.
type State string

const (
	Observed State = "observed"
	Inferred State = "inferred"
	Proposed State = "proposed"
	Unknown  State = "unknown"
)

type Entity struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // app | service | component | store | external
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`
	State  State  `json:"state"`
}

type Relation struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Kind  string `json:"kind"` // calls | depends_on | reads | writes | publishes
	State State  `json:"state"`
}

type Mapping struct {
	EntityID            string `json:"entity_id"`
	NodeID              string `json:"node_id"`
	ContractFingerprint string `json:"contract_fingerprint,omitempty"`
	State               State  `json:"state"`
}

type Model struct {
	Schema       string     `json:"schema"`
	Version      string     `json:"version"`
	SourceCommit string     `json:"source_commit,omitempty"`
	Entities     []Entity   `json:"entities"`
	Relations    []Relation `json:"relations"`
	Mappings     []Mapping  `json:"mappings"`
}

// Dir is the architecture support directory next to the tree dir.
func Dir(treeDir string) string { return filepath.Join(filepath.Dir(treeDir), "architecture") }

func modelPath(treeDir string) string { return filepath.Join(Dir(treeDir), "architecture.json") }

func validState(s State) bool {
	switch s {
	case Observed, Inferred, Proposed, Unknown:
		return true
	}
	return false
}

func (m Model) normalized() Model {
	out := m
	out.Schema = Schema
	out.Entities = append([]Entity(nil), m.Entities...)
	sort.Slice(out.Entities, func(i, j int) bool { return out.Entities[i].ID < out.Entities[j].ID })
	out.Relations = append([]Relation(nil), m.Relations...)
	sort.Slice(out.Relations, func(i, j int) bool {
		a, b := out.Relations[i], out.Relations[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.To != b.To {
			return a.To < b.To
		}
		return a.Kind < b.Kind
	})
	out.Mappings = append([]Mapping(nil), m.Mappings...)
	sort.Slice(out.Mappings, func(i, j int) bool {
		if out.Mappings[i].EntityID != out.Mappings[j].EntityID {
			return out.Mappings[i].EntityID < out.Mappings[j].EntityID
		}
		return out.Mappings[i].NodeID < out.Mappings[j].NodeID
	})
	return out
}

// Hash is the stable support-model identity.
func (m Model) Hash() (string, error) {
	raw, err := json.Marshal(m.normalized())
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// ValidateStructure checks self-consistency without the tree.
func ValidateStructure(m Model) []string {
	var f []string
	seen := map[string]bool{}
	for _, e := range m.Entities {
		if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.Kind) == "" || strings.TrimSpace(e.Name) == "" {
			f = append(f, "entity missing id/kind/name")
			continue
		}
		if seen[e.ID] {
			f = append(f, "duplicate entity id: "+e.ID)
		}
		seen[e.ID] = true
		if !validState(e.State) {
			f = append(f, "entity state invalid: "+e.ID)
		}
	}
	relSeen := map[string]bool{}
	for _, r := range m.Relations {
		for _, id := range []string{r.From, r.To} {
			if !seen[id] {
				f = append(f, "relation references unknown entity: "+id)
			}
		}
		key := r.From + "|" + r.To + "|" + r.Kind
		if relSeen[key] {
			f = append(f, "duplicate relation: "+key)
		}
		relSeen[key] = true
		if !validState(r.State) {
			f = append(f, "relation state invalid: "+key)
		}
	}
	mapSeen := map[string]bool{}
	for _, mp := range m.Mappings {
		if !seen[mp.EntityID] {
			f = append(f, "mapping references unknown entity: "+mp.EntityID)
		}
		if strings.TrimSpace(mp.NodeID) == "" {
			f = append(f, "mapping missing node id")
		}
		if fp := strings.TrimSpace(mp.ContractFingerprint); fp != "" {
			if len(fp) != 64 {
				f = append(f, "mapping contract fingerprint must be 64 hex: "+mp.NodeID)
			} else if _, err := hex.DecodeString(fp); err != nil {
				f = append(f, "mapping contract fingerprint must be hex: "+mp.NodeID)
			}
		}
		key := mp.EntityID + "|" + mp.NodeID
		if mapSeen[key] {
			f = append(f, "duplicate mapping: "+key)
		}
		mapSeen[key] = true
		if !validState(mp.State) {
			f = append(f, "mapping state invalid: "+key)
		}
	}
	return f
}

// Validate also checks requirement-node references against the current tree.
func Validate(m Model, idx intenttree.Index) []string {
	f := ValidateStructure(m)
	known := map[string]bool{}
	for _, e := range idx.Nodes {
		known[e.ID] = true
	}
	for _, mp := range m.Mappings {
		if mp.NodeID != "" && !known[mp.NodeID] {
			f = append(f, "mapping references missing tree node: "+mp.NodeID)
		}
	}
	return f
}

// Save validates structure, writes the support model atomically and returns its
// hash. It never writes the canonical intent tree.
func Save(treeDir string, m Model) (string, error) {
	if f := ValidateStructure(m); len(f) > 0 {
		return "", core.NewError("architecture_invalid", "architecture.Save", strings.Join(f, "; "))
	}
	m = m.normalized()
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	path := modelPath(treeDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".arch-*")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(name, path); err != nil {
		return "", err
	}
	return m.Hash()
}

// Load reads the support model; a missing file is an empty model.
func Load(treeDir string) (Model, error) {
	raw, err := os.ReadFile(modelPath(treeDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Model{Schema: Schema}, nil
		}
		return Model{}, err
	}
	var m Model
	if err := json.Unmarshal(raw, &m); err != nil {
		return Model{}, err
	}
	if m.Schema != Schema {
		return Model{}, core.NewError("architecture_schema_unknown", "architecture.Load", "unknown schema: "+m.Schema)
	}
	return m, nil
}
