package verifymap

import (
	"encoding/json"
	"os"
	"sort"
	"strings"

	"beacon-go/internal/core"
	"beacon-go/internal/intenttree"
)

// RecordResult is the folded map plus the lint of the result. The kernel
// validates and re-derives; the host still owns the wording and the drive.
type RecordResult struct {
	Map    Map    `json:"map"`
	Report Report `json:"report"`
}

// LoadEntry reads one candidate entry. Unknown fields are rejected so a host
// that invents a section learns it was dropped instead of silently losing it.
func LoadEntry(path string) (Entry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Entry{}, err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var e Entry
	if err := dec.Decode(&e); err != nil {
		return Entry{}, core.NewError(ReasonEntryInvalid, "verifymap.LoadEntry", err.Error())
	}
	return e, nil
}

// Record folds one validated entry into the map and re-derives derived_from
// from the current tree contract. It never invents an entry, never removes one
// the host did not replace, and never writes a file.
func Record(projectRoot, treeDir string, current *Map, entry Entry) (RecordResult, error) {
	idx, err := intenttree.ReadIndex(treeDir)
	if err != nil {
		return RecordResult{}, err
	}
	root, err := intenttree.ReadNode(treeDir, idx.RootID)
	if err != nil {
		return RecordResult{}, err
	}
	fingerprint, err := intenttree.ContractFingerprint(root)
	if err != nil {
		return RecordResult{}, err
	}
	byID := map[string]intenttree.IndexEntry{}
	for _, e := range idx.Nodes {
		byID[e.ID] = e
	}
	node, ok := byID[entry.NodeID]
	if strings.TrimSpace(entry.NodeID) == "" || !ok {
		return RecordResult{}, core.NewError(ReasonNodeMissing, "verifymap.Record",
			"node does not exist in the tree: "+strings.TrimSpace(entry.NodeID))
	}
	if node.Kind != intenttree.KindFeature && node.Kind != intenttree.KindTouchpoint {
		return RecordResult{}, core.NewError(ReasonKindInvalid, "verifymap.Record",
			"entries cover feature or touchpoint, got "+string(node.Kind))
	}
	if findings := checkEntry(projectRoot, entry, "entry"); len(findings) > 0 {
		return RecordResult{}, core.NewError(findings[0].Code, "verifymap.Record", joinFindings(findings))
	}

	merged := Map{Schema: Schema, Version: idx.Version, DerivedFrom: fingerprint}
	if current != nil {
		if strings.TrimSpace(current.Schema) != "" && current.Schema != Schema {
			return RecordResult{}, core.NewError(ReasonSchemaUnknown, "verifymap.Record",
				"existing map schema is "+current.Schema+", want "+Schema)
		}
		if strings.TrimSpace(current.Version) != "" {
			merged.Version = current.Version
		}
		for _, existing := range current.Entries {
			if existing.NodeID == entry.NodeID {
				continue
			}
			merged.Entries = append(merged.Entries, existing)
		}
	}
	merged.Entries = append(merged.Entries, entry)
	sort.SliceStable(merged.Entries, func(i, j int) bool {
		return byID[merged.Entries[i].NodeID].Path < byID[merged.Entries[j].NodeID].Path
	})

	rep, err := Lint(projectRoot, treeDir, merged)
	if err != nil {
		return RecordResult{}, err
	}
	SortFindings(rep.Findings)
	return RecordResult{Map: merged, Report: rep}, nil
}

func joinFindings(findings []Finding) string {
	parts := make([]string, 0, len(findings))
	for i, f := range findings {
		if i == 3 {
			parts = append(parts, "...")
			break
		}
		parts = append(parts, f.Detail)
	}
	return strings.Join(parts, "; ")
}
