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
var requiredMapFields = []struct {
	name    string
	present func(Entry) bool
}{
	{"purpose", func(e Entry) bool { return strings.TrimSpace(e.Purpose) != "" }},
	{"entry_points", func(e Entry) bool { return len(e.EntryPoints) > 0 }},
	{"drive.steps", func(e Entry) bool { return len(e.Drive.Steps) > 0 }},
	{"evidence.standards", func(e Entry) bool { return len(e.Evidence.Standards) > 0 }},
}

const orderInstruction = "Write or review the static recipe against this leaf's contract, then record that entry. " +
	"Live execution and evidence registration are separate; a passing lint is coherence, not proof."

// Plan lists the leaves that still need work. A nil map is a valid input: it
// means nothing has been mapped yet, and every touchpoint gets an order.
func Plan(treeDir string, m *Map) (PlanDoc, error) {
	c, err := readContracts(treeDir)
	if err != nil {
		return PlanDoc{}, err
	}
	idx := c.index
	current := c.fingerprint(idx.RootID)
	doc := PlanDoc{Schema: PlanSchema, TreeContractFingerprint: current, Orders: []WorkOrder{}}
	if m != nil {
		doc.MapDerivedFrom = m.DerivedFrom
	}
	covered := map[string]bool{}
	fresh := map[string]bool{}
	if m != nil {
		counts := map[string]int{}
		for _, entry := range m.Entries {
			counts[entry.NodeID]++
		}
		for _, entry := range m.Entries {
			ids, findings := c.coverage(entry)
			kind := c.nodes[entry.NodeID].Kind
			if counts[entry.NodeID] != 1 || (kind != intenttree.KindFeature && kind != intenttree.KindTouchpoint) || len(findings) != 0 || len(checkEntry(".", entry, "entry")) != 0 {
				continue
			}
			for _, id := range ids {
				covered[id] = true
				if !c.stale(*m, entry) {
					fresh[id] = true
				}
			}
		}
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
		if fresh[leaf.ID] {
			doc.CoveredTouchpoints++
			continue
		}
		n, err := intenttree.ReadNode(treeDir, leaf.ID)
		if err != nil {
			return PlanDoc{}, err
		}
		order := WorkOrder{
			NodeID: leaf.ID, Kind: string(leaf.Kind), Title: leaf.Title, Path: leaf.Path,
			Instruction: orderInstruction,
		}
		for _, field := range requiredMapFields {
			order.RequiredFields = append(order.RequiredFields, field.name)
		}
		if covered[leaf.ID] {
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

func planState(doc PlanDoc) string {
	switch {
	case doc.Touchpoints == 0:
		return StateIncomplete
	case len(doc.Orders) == 0:
		return StateInSync
	case hasStaleOrder(doc):
		return StateStale
	case doc.MapDerivedFrom != "" && doc.MapDerivedFrom != doc.TreeContractFingerprint:
		return StateStale
	default:
		return StateIncomplete
	}
}

func hasStaleOrder(doc PlanDoc) bool {
	for _, o := range doc.Orders {
		if o.Reason == OrderStaleEntry {
			return true
		}
	}
	return false
}
