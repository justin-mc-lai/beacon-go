// Package verifymap projects the canonical intent tree into a host-readable
// verification map and lints it deterministically.
//
// A map is a derived view. It never becomes a second requirement authority:
// the canonical tree stays the only truth, and the map only answers "how is
// this feature reached, driven and proven". The linter therefore reports state
// and never writes, freezes, verifies or promotes anything.
package verifymap

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beacon-go/internal/core"
	"beacon-go/internal/intenttree"
)

// Schema is the map format. MapLintSchema stamps the report.
const (
	Schema         = "beacon-verify-map.v1"
	MapLintSchema  = "beacon-verify-map-lint.v1"
	DefaultMapPath = "verifymap/map.json"
)

// Report states, ordered by severity for the final verdict.
const (
	StateInSync     = "in_sync"
	StateStale      = "stale"
	StateIncomplete = "incomplete"
	StateOrphan     = "orphan"
	StateInvalid    = "invalid"
)

// Reason codes.
const (
	ReasonSchemaUnknown   = "verify_map_schema_unknown"
	ReasonEntryInvalid    = "verify_map_entry_invalid"
	ReasonNodeMissing     = "verify_map_node_missing"
	ReasonKindInvalid     = "verify_map_kind_invalid"
	ReasonDuplicateNode   = "verify_map_duplicate_node"
	ReasonStepInvalid     = "verify_map_step_invalid"
	ReasonArtifactInvalid = "verify_map_artifact_invalid"
	ReasonDerivedStale    = "verify_map_derived_stale"
	ReasonCoverageMissing = "verify_map_coverage_missing"
)

// SubFeature is one stable slug plus the user-visible behaviour it names.
type SubFeature struct {
	ID        string `json:"id"`
	Statement string `json:"statement"`
}

// EntryPoint is one user path into the feature.
type EntryPoint struct {
	Surface string `json:"surface"` // ui | cli | api | desktop | mobile
	Path    string `json:"path"`
}

// Step pairs a user action with the exact command and the observable result.
type Step struct {
	Action   string `json:"action,omitempty"`
	Command  string `json:"command"`
	Expected string `json:"expected"`
}

// Drive is the recipe a host follows to exercise the feature.
type Drive struct {
	Harness       string   `json:"harness,omitempty"`
	Preconditions []string `json:"preconditions,omitempty"`
	Steps         []Step   `json:"steps"`
}

// Artifact is one proof the drive must capture.
type Artifact struct {
	Kind     string `json:"kind"` // screenshot | aria | stdout | exit_code | db_read
	Path     string `json:"path"`
	Required bool   `json:"required"`
}

// Evidence states the proof standard rather than a verdict.
type Evidence struct {
	Standards []string   `json:"standards,omitempty"`
	Artifacts []Artifact `json:"artifacts,omitempty"`
}

// Entry is one node's verification projection.
type Entry struct {
	NodeID      string       `json:"node_id"`
	Purpose     string       `json:"purpose"`
	SubFeatures []SubFeature `json:"sub_features,omitempty"`
	EntryPoints []EntryPoint `json:"entry_points,omitempty"`
	Drive       Drive        `json:"drive"`
	Evidence    Evidence     `json:"evidence,omitempty"`
	Gotchas     []string     `json:"gotchas,omitempty"`
}

// Map is the on-disk projection.
type Map struct {
	Schema      string  `json:"schema"`
	Version     string  `json:"version,omitempty"`
	DerivedFrom string  `json:"derived_from"`
	Entries     []Entry `json:"entries"`
}

// Finding is one lint result. Findings carry a reason code, never a verdict.
type Finding struct {
	Code   string `json:"code"`
	NodeID string `json:"node_id,omitempty"`
	Detail string `json:"detail"`
}

// Report is the lint outcome.
type Report struct {
	Schema      string    `json:"schema"`
	State       string    `json:"state"`
	DerivedFrom string    `json:"derived_from"`
	Current     string    `json:"current_contract_fingerprint"`
	Entries     int       `json:"entries"`
	Covered     int       `json:"covered_touchpoints"`
	Touchpoints int       `json:"touchpoints"`
	Findings    []Finding `json:"findings,omitempty"`
}

// Load reads one map file. Unknown fields are rejected so a drifting producer
// fails loudly instead of silently losing a section.
func Load(path string) (Map, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Map{}, err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var m Map
	if err := dec.Decode(&m); err != nil {
		return Map{}, core.NewError(ReasonEntryInvalid, "verifymap.Load", err.Error())
	}
	return m, nil
}

// Path resolves the default map location next to the tree for one version.
func Path(projectRoot, docsVersion string) string {
	return filepath.Join(projectRoot, "docs", "beacon", docsVersion, filepath.FromSlash(DefaultMapPath))
}

// Lint checks a map against the canonical tree. It is read-only: no file is
// written, no node is stamped, and no gate consumes the result.
func Lint(projectRoot, treeDir string, m Map) (Report, error) {
	rep := Report{Schema: MapLintSchema, DerivedFrom: m.DerivedFrom, Entries: len(m.Entries)}
	add := func(code, node, detail string) {
		rep.Findings = append(rep.Findings, Finding{Code: code, NodeID: node, Detail: detail})
	}
	if m.Schema != Schema {
		add(ReasonSchemaUnknown, "", "want "+Schema+", got "+m.Schema)
		rep.State = StateInvalid
		return rep, nil
	}
	idx, err := intenttree.ReadIndex(treeDir)
	if err != nil {
		return Report{}, err
	}
	root, err := intenttree.ReadNode(treeDir, idx.RootID)
	if err != nil {
		return Report{}, err
	}
	rep.Current, err = intenttree.ContractFingerprint(root)
	if err != nil {
		return Report{}, err
	}
	byID := map[string]intenttree.IndexEntry{}
	children := map[string][]string{}
	touchpoints := map[string]bool{}
	for _, e := range idx.Nodes {
		byID[e.ID] = e
		children[e.ParentID] = append(children[e.ParentID], e.ID)
		if e.Kind == intenttree.KindTouchpoint && e.Status != intenttree.StatusDeprecated {
			touchpoints[e.ID] = true
		}
	}
	rep.Touchpoints = len(touchpoints)

	seen := map[string]bool{}
	covered := map[string]bool{}
	for i, entry := range m.Entries {
		where := fmt.Sprintf("entries[%d]", i)
		if strings.TrimSpace(entry.NodeID) == "" {
			add(ReasonEntryInvalid, "", where+": node_id is required")
			continue
		}
		node := byID[entry.NodeID]
		if node.ID == "" {
			add(ReasonNodeMissing, entry.NodeID, where+": node does not exist in the tree")
			continue
		}
		if seen[entry.NodeID] {
			add(ReasonDuplicateNode, entry.NodeID, where+": node repeated")
			continue
		}
		seen[entry.NodeID] = true
		if node.Kind != intenttree.KindFeature && node.Kind != intenttree.KindTouchpoint {
			add(ReasonKindInvalid, entry.NodeID, where+": entries cover feature or touchpoint, got "+string(node.Kind))
			continue
		}
		for _, f := range checkEntry(projectRoot, entry, where) {
			rep.Findings = append(rep.Findings, f)
		}
		markCovered(children, entry.NodeID, covered)
	}

	for id := range touchpoints {
		if !covered[id] {
			add(ReasonCoverageMissing, id, "touchpoint has no verification entry")
		}
	}
	rep.Covered = 0
	for id := range touchpoints {
		if covered[id] {
			rep.Covered++
		}
	}
	if m.DerivedFrom != rep.Current {
		add(ReasonDerivedStale, "", "derived_from does not match the current tree contract fingerprint")
	}
	rep.State = stateOf(rep.Findings)
	return rep, nil
}

// checkEntry validates one entry's own shape. Node identity and kind are the
// caller's job; this is the part that must hold for every recorded entry.
func checkEntry(projectRoot string, entry Entry, where string) []Finding {
	var out []Finding
	add := func(code, node, detail string) {
		out = append(out, Finding{Code: code, NodeID: node, Detail: detail})
	}
	if strings.TrimSpace(entry.Purpose) == "" {
		add(ReasonEntryInvalid, entry.NodeID, where+": purpose is required")
	}
	checkSubFeatures(entry, where, add)
	if len(entry.Drive.Steps) == 0 {
		add(ReasonStepInvalid, entry.NodeID, where+": drive needs at least one step")
	}
	for j, step := range entry.Drive.Steps {
		if strings.TrimSpace(step.Command) == "" || strings.TrimSpace(step.Expected) == "" {
			add(ReasonStepInvalid, entry.NodeID, fmt.Sprintf("%s.drive.steps[%d]: command and expected are required", where, j))
		}
	}
	for j, art := range entry.Evidence.Artifacts {
		if !validArtifactPath(projectRoot, art.Path) {
			add(ReasonArtifactInvalid, entry.NodeID, fmt.Sprintf("%s.evidence.artifacts[%d]: %q must be a repo-relative path outside .beacon", where, j, art.Path))
		}
	}
	return out
}

func checkSubFeatures(entry Entry, where string, add func(code, node, detail string)) {
	seen := map[string]bool{}
	for j, sf := range entry.SubFeatures {
		switch {
		case strings.TrimSpace(sf.ID) == "":
			add(ReasonEntryInvalid, entry.NodeID, fmt.Sprintf("%s.sub_features[%d]: id is required", where, j))
		case seen[sf.ID]:
			add(ReasonEntryInvalid, entry.NodeID, fmt.Sprintf("%s.sub_features[%d]: duplicate id %q", where, j, sf.ID))
		case strings.TrimSpace(sf.Statement) == "":
			add(ReasonEntryInvalid, entry.NodeID, fmt.Sprintf("%s.sub_features[%d]: statement is required", where, j))
		}
		seen[sf.ID] = true
	}
}

// validArtifactPath accepts only a path a reviewer can check out: relative,
// inside the repository, and outside the runtime state directory.
func validArtifactPath(projectRoot, path string) bool {
	p := strings.TrimSpace(path)
	if p == "" || filepath.IsAbs(p) {
		return false
	}
	clean := filepath.Clean(filepath.FromSlash(p))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return false
	}
	if clean == ".beacon" || strings.HasPrefix(clean, ".beacon"+string(filepath.Separator)) {
		return false
	}
	abs := filepath.Join(projectRoot, clean)
	rel, err := filepath.Rel(projectRoot, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

func markCovered(children map[string][]string, id string, covered map[string]bool) {
	if covered[id] {
		return
	}
	covered[id] = true
	for _, ch := range children[id] {
		markCovered(children, ch, covered)
	}
}

// stateOf picks the most severe state. Structural damage outranks coverage,
// and coverage outranks a stale derivation.
func stateOf(findings []Finding) string {
	state := StateInSync
	rank := map[string]int{StateInSync: 0, StateStale: 1, StateIncomplete: 2, StateOrphan: 3, StateInvalid: 4}
	for _, f := range findings {
		next := StateInvalid
		switch f.Code {
		case ReasonDerivedStale:
			next = StateStale
		case ReasonCoverageMissing:
			next = StateIncomplete
		case ReasonNodeMissing:
			next = StateOrphan
		}
		if rank[next] > rank[state] {
			state = next
		}
	}
	return state
}

// SortFindings orders findings for stable output.
func SortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		return findings[i].NodeID < findings[j].NodeID
	})
}
