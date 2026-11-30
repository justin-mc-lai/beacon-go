package intenttree

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"beacon-go/internal/core"
	"beacon-go/internal/store"
)

// ProposalChild is one child the host agent wants to add. The kernel
// validates it; the model never writes these files directly.
type ProposalChild struct {
	Kind         Kind          `json:"kind"`
	Title        string        `json:"title"`
	Slug         string        `json:"slug,omitempty"`
	Intent       string        `json:"intent,omitempty"`
	Doc          string        `json:"doc,omitempty"`
	Constraint   bool          `json:"constraint,omitempty"`
	ACs          []AC          `json:"acs,omitempty"`
	TestCases    []TestCase    `json:"test_cases,omitempty"`
	DomainFSM    *DomainFSM    `json:"domain_fsm,omitempty"`
	Verification *Verification `json:"verification,omitempty"`
}

// Provenance is the host/LLM record for one expansion. The kernel
// stores it; it never calls the model itself.
type Provenance struct {
	Model      string   `json:"model,omitempty"`
	PromptHash string   `json:"prompt_hash,omitempty"`
	Skill      string   `json:"skill,omitempty"`
	Tokens     int      `json:"tokens,omitempty"`
	CostUSD    float64  `json:"cost_usd,omitempty"`
	By         string   `json:"by,omitempty"`
	Sources    []string `json:"sources,omitempty"`
}

// Proposal is one expansion request for an existing draft parent.
type Proposal struct {
	Children   []ProposalChild `json:"children"`
	Provenance *Provenance     `json:"provenance,omitempty"`
}

func (p *Proposal) UnmarshalJSON(raw []byte) error {
	if err := uniqueJSONKeys(json.NewDecoder(bytes.NewReader(raw)), true); err != nil {
		return err
	}
	type plain Proposal
	var value plain
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*p = Proposal(value)
	return nil
}

// ValidateProposal is the single proposal judgement shared by the
// dry-run `plan expand` and the write path `plan apply`.
func ValidateProposal(parent Kind, p Proposal) error {
	if len(p.Children) == 0 {
		return core.NewError(ReasonInvalidIndex, "intenttree.ValidateProposal", "children must not be empty")
	}
	if len(p.Children) > MaxChildren {
		return core.NewError(ReasonChildLimit, "intenttree.ValidateProposal",
			fmt.Sprintf("%d children proposed (max %d)", len(p.Children), MaxChildren))
	}
	seen := map[string]bool{}
	for _, ch := range p.Children {
		if strings.TrimSpace(ch.Title) == "" {
			return core.NewError(ReasonInvalidIndex, "intenttree.ValidateProposal", "child title is required")
		}
		segment := proposalSegment(ch.Title, ch.Slug)
		if segment == "" {
			return core.NewError(ReasonChildSlugMissing, "intenttree.ValidateProposal",
				"child title has no ASCII slug; set the optional slug: "+ch.Title)
		}
		if !nodeSlugRe.MatchString(segment) {
			return core.NewError(ReasonChildSlugInvalid, "intenttree.ValidateProposal",
				"child slug must match "+nodeSlugRe.String()+": "+segment)
		}
		if seen[segment] {
			return core.NewError(ReasonChildSlugCollision, "intenttree.ValidateProposal", "duplicate child path: "+segment)
		}
		seen[segment] = true
		if err := ValidateChild(parent, ch.Kind); err != nil {
			return err
		}
		if ch.DomainFSM != nil {
			if ch.Kind != KindFeature {
				return core.NewError(ReasonFSMScope, "intenttree.ValidateProposal",
					"domain FSM belongs to feature nodes: "+ch.Title)
			}
			if findings := ValidateDomainFSM(ch.DomainFSM); len(findings) > 0 {
				return core.NewError(ReasonFSMInvalid, "intenttree.ValidateProposal", strings.Join(findings, "; "))
			}
		}
		if len(ch.TestCases) > 0 {
			if ch.Kind != KindTouchpoint && ch.Kind != KindFeature {
				return core.NewError(ReasonTestCaseInvalid, "intenttree.ValidateProposal",
					"test cases belong to touchpoints or features: "+ch.Title)
			}
			if findings := ValidateTestCases(ch.ACs, ch.TestCases); len(findings) > 0 {
				return core.NewError(ReasonTestCaseInvalid, "intenttree.ValidateProposal", strings.Join(findings, "; "))
			}
		}
		if ch.Kind == KindTouchpoint {
			if len(ch.ACs) == 0 {
				return core.NewError(ReasonACMissing, "intenttree.ValidateProposal",
					"touchpoint proposal needs at least one AC: "+ch.Title)
			}
			if ch.Verification == nil || strings.TrimSpace(ch.Verification.Spec) == "" {
				return core.NewError(ReasonVerificationMissing, "intenttree.ValidateProposal",
					"touchpoint proposal needs a verification spec: "+ch.Title)
			}
		}
	}
	return nil
}

// PrepareExpansion normalizes identities and validates the entire prospective
// index before any node is written. Preview and persistence consume this result.
func PrepareExpansion(idx Index, parent IndexEntry, p Proposal) ([]Node, Index, error) {
	if parent.Status != StatusDraft {
		return nil, idx, core.NewError(ReasonNodeNotDraft, "intenttree.PrepareExpansion", "only draft parents can expand: "+parent.ID)
	}
	if err := ValidateProposal(parent.Kind, p); err != nil {
		return nil, idx, err
	}
	count := 0
	used := map[string]bool{}
	ids := map[string]bool{}
	for _, entry := range idx.Nodes {
		used[entry.Path] = true
		ids[entry.ID] = true
		if entry.ParentID == parent.ID {
			count++
		}
	}
	if count+len(p.Children) > MaxChildren {
		return nil, idx, core.NewError(ReasonChildLimit, "intenttree.PrepareExpansion", "parent child limit exceeded")
	}
	prospective := idx
	prospective.Nodes = append([]IndexEntry(nil), idx.Nodes...)
	nodes := make([]Node, 0, len(p.Children))
	for _, child := range p.Children {
		path := parent.Path + "/" + proposalSegment(child.Title, child.Slug)
		if used[path] {
			return nil, idx, core.NewError(ReasonChildSlugCollision, "intenttree.PrepareExpansion", "child path already exists: "+path)
		}
		n, err := Stamp(Node{
			ID: shortID("n_", parent.ID, string(child.Kind), path), Kind: child.Kind,
			Title: child.Title, Intent: child.Intent, Doc: child.Doc, Constraint: child.Constraint,
			ParentID: parent.ID, Path: path, Status: StatusDraft, ACs: child.ACs,
			TestCases: child.TestCases, DomainFSM: child.DomainFSM, Verification: child.Verification,
		})
		if err != nil {
			return nil, idx, err
		}
		if ids[n.ID] {
			return nil, idx, core.NewError(ReasonDuplicateID, "intenttree.PrepareExpansion", "child ID already exists: "+n.ID)
		}
		used[path], ids[n.ID] = true, true
		nodes = append(nodes, n)
		prospective.Nodes = append(prospective.Nodes, IndexEntry{
			ID: n.ID, ParentID: n.ParentID, Kind: n.Kind, Status: n.Status, Title: n.Title,
			Path: n.Path, Fingerprint: n.Fingerprint, FingerprintAlg: n.FingerprintAlg,
		})
	}
	if findings := ValidateIndex(prospective); len(findings) > 0 {
		return nil, idx, core.NewError(ReasonInvalidIndex, "intenttree.PrepareExpansion", strings.Join(findings, "; "))
	}
	return nodes, prospective, nil
}

// ApplyProposal validates and persists a draft expansion. All children
// are written before the index, so a failed write leaves the previous
// index authoritative.
func ApplyProposal(st *store.Store, projectRoot, dir, versionID, parentID string, p Proposal) (result []Node, resultErr error) {
	unlock, err := lockTreeChange(projectRoot)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := recoverTreeChange(projectRoot, dir, st); err != nil {
		return nil, err
	}
	idx, _, err := readMutationNode(dir, parentID)
	if err != nil {
		return nil, err
	}
	parent, ok := findEntry(idx, parentID)
	if !ok {
		return nil, core.NewError(ReasonNodeNotFound, "intenttree.ApplyProposal", "parent not found: "+parentID)
	}
	nodes, prospective, err := PrepareExpansion(idx, parent, p)
	if err != nil {
		return nil, err
	}
	for _, node := range nodes {
		if _, err := os.Lstat(NodePath(dir, node.ID)); err == nil {
			return nil, core.NewError(ReasonStateConflict, "intenttree.ApplyProposal", "unindexed node file already exists: "+node.ID)
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	recordPath := filepath.Join(dir, "expansions", shortID("exp_", parentID, now)+".json")
	oldCache, err := st.Tree().ListTreeNodes(versionID)
	if err != nil {
		return nil, err
	}
	// Remove this operation's new files before restoring an unchanged index.
	// If I/O is still unavailable, the journal survives for the next locked call.
	paths := make([]string, 0, len(nodes)+2)
	for _, n := range nodes {
		paths = append(paths, NodePath(dir, n.ID))
	}
	paths = append(paths, IndexPath(dir), recordPath)
	if err := writeMutationJournal(projectRoot, dir, paths, oldCache, nil, versionID); err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			resultErr = errors.Join(resultErr, recoverTreeChange(projectRoot, dir, st))
		}
	}()
	var cache []store.TreeNode
	for _, n := range nodes {
		if err := WriteNode(dir, n); err != nil {
			return nil, err
		}
		cache = append(cache, store.TreeNode{
			ID: n.ID, ProjectVersionID: versionID, ParentID: n.ParentID, Kind: string(n.Kind),
			Path: n.Path, Status: string(n.Status), Title: n.Title, Fingerprint: n.Fingerprint,
			FingerprintAlg: n.FingerprintAlg, DocPath: NodePath(dir, n.ID),
			CreatedAt: now, UpdatedAt: now,
		})
	}
	if err := WriteIndex(dir, prospective); err != nil {
		return nil, err
	}
	if err := st.AppendTreeNodes(versionID, cache); err != nil {
		return nil, err
	}
	record := map[string]any{
		"parent_id": parentID, "at": now, "children": nodes,
	}
	if p.Provenance != nil {
		record["provenance"] = p.Provenance
	}
	raw, err := prettyJSON(record)
	if err != nil {
		return nil, err
	}
	if err := atomicWrite(recordPath, raw); err != nil {
		return nil, err
	}
	if err := os.Remove(changeJournalPath(projectRoot)); err != nil {
		return nil, err
	}
	committed = true
	return nodes, nil
}

var nodeSlugRe = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

func proposalSegment(title, explicit string) string {
	if slug := strings.TrimSpace(explicit); slug != "" {
		return slug
	}
	return Slugify(title)
}

// Slugify keeps ASCII letters, digits, spaces, hyphens, underscores and
// slashes; non-ASCII text is ignored. An empty result means the caller
// must provide an explicit slug.
func Slugify(s string) string {
	var b strings.Builder
	separator := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			separator = false
		case r == ' ' || r == '-' || r == '_' || r == '/':
			if b.Len() > 0 && !separator {
				b.WriteByte('-')
				separator = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}
