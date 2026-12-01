package verifymap

import (
	"sort"
	"strings"

	"beacon-go/internal/intenttree"
)

// PlanSchema stamps the work-order document.
const PlanSchema = "beacon-verify-map-plan.v1"

// Order reasons.
const (
	OrderMissingEntry = "missing_entry"
	OrderStaleEntry   = "stale_entry"
)

// WorkOrder is one host task: a leaf that still needs a verification entry, or
// one whose entry predates the current requirement contract.
type WorkOrder struct {
	NodeID         string   `json:"node_id"`
	Kind           string   `json:"kind"`
	Title          string   `json:"title"`
	Path           string   `json:"path"`
	Reason         string   `json:"reason"`
	ACs            []string `json:"acs,omitempty"`
	Verification   string   `json:"verification,omitempty"`
	RequiredFields []string `json:"required_fields"`
	Instruction    string   `json:"instruction"`
}

// PlanDoc is the deterministic work list. It is not a schedule, a claim or a
// gate input: the host decides order and cost, and the kernel never runs it.
type PlanDoc struct {
	Schema                  string      `json:"schema"`
	State                   string      `json:"state"`
	TreeContractFingerprint string      `json:"tree_contract_fingerprint"`
	MapDerivedFrom          string      `json:"map_derived_from,omitempty"`
	CoveredTouchpoints      int         `json:"covered_touchpoints"`
	Touchpoints             int         `json:"touchpoints"`
	Orders                  []WorkOrder `json:"orders"`
}

// requiredMapFields is the map surface a host must fill for one leaf. Kept in
// one place so the lint and the plan cannot disagree about the shape.
var requiredMapFields = []string{
	"purpose",
	"entry_points",
	"drive.steps",
	"evidence.standards",
}

const orderInstruction = "Drive the leaf live as a user, capture the action and the resulting state, then add the entry. " +
	"A passing lint is coherence, not proof; source reading is not verification."

// Plan lists the leaves that still need work. A nil map is a valid input: it
// means nothing has been mapped yet, and every touchpoint gets an order.
func Plan(treeDir string, m *Map) (PlanDoc, error) {
	idx, err := intenttree.ReadIndex(treeDir)
	if err != nil {
		return PlanDoc{}, err
	}
	root, err := intenttree.ReadNode(treeDir, idx.RootID)
	if err != nil {
		return PlanDoc{}, err
	}
	current, err := intenttree.ContractFingerprint(root)
	if err != nil {
		return PlanDoc{}, err
	}
	doc := PlanDoc{Schema: PlanSchema, TreeContractFingerprint: current, Orders: []WorkOrder{}}
	if m != nil {
		doc.MapDerivedFrom = m.DerivedFrom
	}
	covered := map[string]bool{}
	if m != nil {
		for _, entry := range m.Entries {
			if strings.TrimSpace(entry.NodeID) != "" {
				covered[entry.NodeID] = true
			}
		}
	}
	stale := m != nil && m.DerivedFrom != current

	children := map[string][]string{}
	for _, e := range idx.Nodes {
		children[e.ParentID] = append(children[e.ParentID], e.ID)
	}
	entries := map[string]bool{}
	if m != nil {
		for _, entry := range m.Entries {
			entries[entry.NodeID] = true
		}
	}

	byID := map[string]intenttree.IndexEntry{}
	for _, e := range idx.Nodes {
		byID[e.ID] = e
	}
	leaves := make([]intenttree.IndexEntry, 0, len(idx.Nodes))
	for _, e := range idx.Nodes {
		if e.Kind == intenttree.KindTouchpoint && e.Status != intenttree.StatusDeprecated {
			leaves = append(leaves, e)
		}
	}
	sort.Slice(leaves, func(i, j int) bool { return leaves[i].Path < leaves[j].Path })
	doc.Touchpoints = len(leaves)

	for _, leaf := range leaves {
		covers := coveredEntryOf(byID, children, entries, leaf.ID)
		if covers != "" && !stale {
			doc.CoveredTouchpoints++
			continue
		}
		n, err := intenttree.ReadNode(treeDir, leaf.ID)
		if err != nil {
			return PlanDoc{}, err
		}
		order := WorkOrder{
			NodeID: leaf.ID, Kind: string(leaf.Kind), Title: leaf.Title, Path: leaf.Path,
			RequiredFields: append([]string{}, requiredMapFields...),
			Instruction:    orderInstruction,
		}
		if covers != "" {
			order.Reason = OrderStaleEntry
			doc.CoveredTouchpoints++
		} else {
			order.Reason = OrderMissingEntry
		}
		for _, ac := range n.ACs {
			order.ACs = append(order.ACs, ac.ID+": "+ac.Text)
		}
		if n.Verification != nil {
			order.Verification = n.Verification.Spec
		}
		doc.Orders = append(doc.Orders, order)
	}
	doc.State = planState(doc)
	return doc, nil
}

// coveredEntryOf walks ancestors to find the entry that covers this leaf.
// An entry on a feature covers its whole subtree, so editing one place keeps
// the map small.
func coveredEntryOf(byID map[string]intenttree.IndexEntry, _ map[string][]string, entries map[string]bool, id string) string {
	for cur := id; cur != ""; {
		if entries[cur] {
			return cur
		}
		cur = byID[cur].ParentID
	}
	return ""
}

func planState(doc PlanDoc) string {
	switch {
	case doc.Touchpoints == 0:
		return StateIncomplete
	case len(doc.Orders) == 0:
		return StateInSync
	case doc.MapDerivedFrom != "" && doc.MapDerivedFrom != doc.TreeContractFingerprint:
		return StateStale
	default:
		return StateIncomplete
	}
}
