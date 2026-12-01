package verifymap

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"beacon-go/internal/intenttree"
)

type contracts struct {
	index  intenttree.Index
	nodes  map[string]intenttree.IndexEntry
	hashes map[string]string
}

func readContracts(treeDir string) (contracts, error) {
	idx, err := intenttree.ReadIndex(treeDir)
	if err != nil {
		return contracts{}, err
	}
	c := contracts{index: idx, nodes: map[string]intenttree.IndexEntry{}, hashes: map[string]string{}}
	for _, e := range idx.Nodes {
		n, err := intenttree.ReadNode(treeDir, e.ID)
		if err != nil {
			return contracts{}, err
		}
		fp, err := intenttree.ContractFingerprint(n)
		if err != nil {
			return contracts{}, err
		}
		c.nodes[e.ID], c.hashes[e.ID] = e, fp
	}
	return c, nil
}

func (c contracts) descendant(id, parent string) bool {
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		if id == parent {
			return true
		}
		seen[id] = true
		id = c.nodes[id].ParentID
	}
	return false
}

// Scope includes ancestors because their intent constrains this recipe too.
func (c contracts) fingerprint(id string) string {
	type binding struct{ ID, Contract string }
	var bindings []binding
	for node, fp := range c.hashes {
		if c.descendant(node, id) || c.descendant(id, node) {
			bindings = append(bindings, binding{node, fp})
		}
	}
	sort.Slice(bindings, func(i, j int) bool { return bindings[i].ID < bindings[j].ID })
	raw, _ := json.Marshal(struct {
		Schema   string
		NodeID   string
		Bindings []binding
	}{Schema + "/contract-scope", id, bindings})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (c contracts) entryFingerprint(e Entry) string {
	coverage := append([]string{}, e.CoveredTouchpoints...)
	sort.Strings(coverage)
	raw, _ := json.Marshal(struct {
		Schema             string
		NodeID             string
		CoveredTouchpoints []string
		Scope              string
	}{Schema + "/entry-source", e.NodeID, coverage, c.fingerprint(e.NodeID)})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (c contracts) coverage(entry Entry) ([]string, []Finding) {
	n := c.nodes[entry.NodeID]
	if n.Kind == intenttree.KindTouchpoint && len(entry.CoveredTouchpoints) == 0 {
		return []string{n.ID}, nil
	}
	var out []Finding
	add := func(detail string) {
		out = append(out, Finding{Code: ReasonEntryInvalid, NodeID: entry.NodeID, Detail: detail})
	}
	if len(entry.CoveredTouchpoints) == 0 {
		add("feature requires nonempty covered_touchpoints")
	}
	seen := map[string]bool{}
	for _, id := range entry.CoveredTouchpoints {
		leaf := c.nodes[id]
		if seen[id] || leaf.Kind != intenttree.KindTouchpoint || !c.descendant(id, n.ID) {
			add("covered_touchpoints must name unique touchpoint members of the entry subtree: " + id)
		}
		seen[id] = true
	}
	return entry.CoveredTouchpoints, out
}

func (c contracts) stale(m Map, e Entry) bool {
	return m.Schema != Schema || e.DerivedFrom == "" || e.DerivedFrom != c.entryFingerprint(e)
}
