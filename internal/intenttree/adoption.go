package intenttree

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"beacon-go/internal/core"
)

// AdoptionSchema is the canonical production-adoption sidecar format. It
// records a human's "this existing production behaviour is delivered" fact. It
// is NOT verification evidence: it never changes Node.Status and never
// creates capture/QA evidence. It does not itself authorize a release: gates
// consume it only for an unchanged baseline under the approved coverage
// policy, and release still needs the gate plus human approval.
const AdoptionSchema = "beacon-production-adoption-v1"

// AdoptionMember is one covered node pinned at its contract fingerprint.
type AdoptionMember struct {
	ID                  string `json:"id"`
	ContractFingerprint string `json:"contract_fingerprint"`
}

// AdoptionRecord is one append-only production-adoption fact.
type AdoptionRecord struct {
	Schema        string           `json:"schema"`
	ID            string           `json:"id"`
	Version       string           `json:"version"`
	Scope         string           `json:"scope"` // project | module | feature | touchpoint
	NodeID        string           `json:"node_id,omitempty"`
	Claim         string           `json:"claim"` // existing_production_delivery
	Members       []AdoptionMember `json:"members"`
	DeclaredBy    string           `json:"declared_by"`
	DeclaredAt    string           `json:"declared_at"`
	ProductionRef string           `json:"production_ref,omitempty"`
	Limitations   string           `json:"limitations,omitempty"`
	Supersedes    string           `json:"supersedes,omitempty"`
	Withdraws     string           `json:"withdraws,omitempty"`
}

func adoptionDir(dir string) string { return filepath.Join(dir, "adoption") }

// AdoptionPath is the canonical location of one adoption record.
func AdoptionPath(dir, id string) string { return filepath.Join(adoptionDir(dir), id+".json") }

// ListAdoptions reads all adoption records in id order.
func ListAdoptions(dir string) ([]AdoptionRecord, error) {
	entries, err := os.ReadDir(adoptionDir(dir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []AdoptionRecord
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(adoptionDir(dir), e.Name()))
		if err != nil {
			return nil, err
		}
		var rec AdoptionRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, err
		}
		if rec.Schema != AdoptionSchema {
			return nil, core.NewError("adoption_schema_unknown", "intenttree.ListAdoptions", "unknown adoption schema: "+rec.Schema)
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DeclaredAt < out[j].DeclaredAt })
	return out, nil
}

// WriteAdoption persists one record. Records are append-only: an occupied id
// is never overwritten with different bytes.
func WriteAdoption(dir string, rec AdoptionRecord) (AdoptionRecord, error) {
	rec.Schema = AdoptionSchema
	if rec.Claim == "" {
		rec.Claim = "existing_production_delivery"
	}
	if strings.TrimSpace(rec.DeclaredBy) == "" {
		return AdoptionRecord{}, core.NewError("adoption_invalid", "intenttree.WriteAdoption", "declared_by is required")
	}
	if len(rec.Members) == 0 {
		return AdoptionRecord{}, core.NewError("adoption_invalid", "intenttree.WriteAdoption", "at least one member is required")
	}
	rec.Members = append([]AdoptionMember(nil), rec.Members...)
	sort.Slice(rec.Members, func(i, j int) bool { return rec.Members[i].ID < rec.Members[j].ID })
	for _, m := range rec.Members {
		if strings.TrimSpace(m.ID) == "" || len(m.ContractFingerprint) != 64 {
			return AdoptionRecord{}, core.NewError("adoption_invalid", "intenttree.WriteAdoption", "member id and 64-hex contract fingerprint are required")
		}
	}
	if rec.DeclaredAt == "" {
		rec.DeclaredAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if rec.ID == "" {
		rec.ID = shortID("adopt_", rec.Version, rec.Scope, rec.NodeID, rec.DeclaredAt)
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return AdoptionRecord{}, err
	}
	raw = append(raw, '\n')
	path := AdoptionPath(dir, rec.ID)
	if existing, rerr := os.ReadFile(path); rerr == nil {
		if string(existing) == string(raw) {
			return rec, nil
		}
		return AdoptionRecord{}, core.NewError("adoption_append_only", "intenttree.WriteAdoption", "adoption record already exists with different bytes: "+rec.ID)
	} else if !errors.Is(rerr, os.ErrNotExist) {
		return AdoptionRecord{}, rerr
	}
	if err := atomicWrite(path, raw); err != nil {
		return AdoptionRecord{}, err
	}
	return rec, nil
}

// BuildAdoption snapshots the explicit scope (the node subtree, or the whole
// project when nodeID is empty) at its current contract fingerprints. Future
// nodes added later are NOT covered by this record.
func BuildAdoption(dir, version, nodeID, declaredBy, productionRef, limitations, supersedes, withdraws string) (AdoptionRecord, error) {
	idx, err := ReadIndex(dir)
	if err != nil {
		return AdoptionRecord{}, err
	}
	if findings := ValidateIndex(idx); len(findings) > 0 {
		return AdoptionRecord{}, core.NewError(ReasonInvalidIndex, "intenttree.BuildAdoption", strings.Join(findings, "; "))
	}
	rootID := idx.RootID
	scope := "project"
	if strings.TrimSpace(nodeID) != "" {
		entry, ok := findEntry(idx, nodeID)
		if !ok {
			return AdoptionRecord{}, core.NewError(ReasonNodeNotFound, "intenttree.BuildAdoption", "node not found: "+nodeID)
		}
		rootID = nodeID
		scope = string(entry.Kind)
	}
	children := map[string][]IndexEntry{}
	for _, e := range SortedIndex(idx).Nodes {
		children[e.ParentID] = append(children[e.ParentID], e)
	}
	var members []AdoptionMember
	var walk func(string) error
	walk = func(id string) error {
		e, ok := findEntry(idx, id)
		if !ok {
			return core.NewError(ReasonNodeNotFound, "intenttree.BuildAdoption", "node not found: "+id)
		}
		if e.Status == StatusDeprecated {
			return nil
		}
		switch e.Status {
		case StatusFrozen, StatusImplemented, StatusVerified, StatusDelivered:
		default:
			return core.NewError("adoption_requires_frozen", "intenttree.BuildAdoption",
				"adoption scope must be frozen-or-later: "+id+" is "+string(e.Status))
		}
		n, err := ReadNode(dir, id)
		if err != nil {
			return err
		}
		cf, err := ContractFingerprint(n)
		if err != nil {
			return err
		}
		members = append(members, AdoptionMember{ID: id, ContractFingerprint: cf})
		for _, ch := range children[id] {
			if err := walk(ch.ID); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(rootID); err != nil {
		return AdoptionRecord{}, err
	}
	if len(members) == 0 {
		return AdoptionRecord{}, core.NewError("adoption_invalid", "intenttree.BuildAdoption", "scope has no active members")
	}
	rec := AdoptionRecord{
		Version: version, Scope: scope, NodeID: strings.TrimSpace(nodeID), Members: members,
		DeclaredBy: declaredBy, ProductionRef: productionRef, Limitations: limitations,
		Supersedes: supersedes, Withdraws: withdraws,
	}
	return WriteAdoption(dir, rec)
}

// ActiveAdoptionCoverage derives the covered node -> member map from records,
// honouring withdraws/supersedes. It is a derived view, never stored.
func ActiveAdoptionCoverage(dir string) (map[string]AdoptionMember, error) {
	recs, err := ListAdoptions(dir)
	if err != nil {
		return nil, err
	}
	suppressed := map[string]bool{}
	for _, r := range recs {
		if r.Withdraws != "" {
			suppressed[r.Withdraws] = true
		}
		if r.Supersedes != "" {
			suppressed[r.Supersedes] = true
		}
	}
	coverage := map[string]AdoptionMember{}
	for _, r := range recs {
		if suppressed[r.ID] {
			continue
		}
		for _, m := range r.Members {
			coverage[m.ID] = m
		}
	}
	return coverage, nil
}
