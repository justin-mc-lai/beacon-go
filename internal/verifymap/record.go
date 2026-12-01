package verifymap

import (
	"fmt"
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
	var e Entry
	if err := decodeStrict(raw, &e); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// Record stamps only the submitted recipe. Retained entries keep their source.
func Record(projectRoot, treeDir string, current *Map, entry Entry) (RecordResult, error) {
	c, err := readContracts(treeDir)
	if err != nil {
		return RecordResult{}, err
	}
	idx := c.index
	fingerprint := c.fingerprint(idx.RootID)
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
	if _, findings := c.coverage(entry); len(findings) > 0 {
		return RecordResult{}, core.NewError(findings[0].Code, "verifymap.Record", joinFindings(findings))
	}
	entry.DerivedFrom = c.entryFingerprint(entry)

	merged := Map{Schema: Schema, Version: idx.Version, DerivedFrom: fingerprint}
	if current != nil {
		if current.Schema != "beacon-verify-map.v1" && current.Schema != Schema {
			return RecordResult{}, core.NewError(ReasonSchemaUnknown, "verifymap.Record",
				"existing map schema is "+current.Schema+", want "+Schema)
		}
		if strings.TrimSpace(current.Version) != "" {
			merged.Version = current.Version
		}
		seen := map[string]bool{}
		for _, existing := range current.Entries {
			if seen[existing.NodeID] {
				return RecordResult{}, core.NewError(ReasonDuplicateNode, "verifymap.Record", "existing map repeats node: "+existing.NodeID)
			}
			seen[existing.NodeID] = true
			if existing.NodeID == entry.NodeID {
				continue
			}
			if current.Schema != Schema {
				existing.DerivedFrom = ""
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
	if rep.State == StateInvalid || rep.State == StateOrphan {
		var structural []Finding
		for _, f := range rep.Findings {
			if f.Code != ReasonDerivedStale && f.Code != ReasonCoverageMissing {
				f.Detail = fmt.Sprintf("%s: %s", f.NodeID, f.Detail)
				structural = append(structural, f)
			}
		}
		return RecordResult{}, core.NewError(structural[0].Code, "verifymap.Record",
			"merged map is "+rep.State+"; re-record the named entry explicitly before retaining it: "+joinFindings(structural))
	}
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
