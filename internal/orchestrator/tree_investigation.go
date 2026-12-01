package orchestrator

import (
	"encoding/json"
	"strings"

	"beacon-go/internal/core"
	"beacon-go/internal/intenttree"
	"beacon-go/internal/store"
)

// InvestigationRunOptions creates a tree-native run that is not yet bound to a
// frozen contract. Truth approval later installs a binding generation.
type InvestigationRunOptions struct {
	ProjectRoot string
	Version     string // explicit, or empty/current; latest/auto are refused
	NodeID      string // optional target node; empty = whole-project investigation
	By          string
	Utterance   string
}

// CreateInvestigationRun creates an unbound (binding_generation=0) tree run.
// It writes no canonical tree files: this is the "draft investigation" state
// the schema v5 CHECK now permits.
func (e *Engine) CreateInvestigationRun(opts InvestigationRunOptions) (store.Run, error) {
	root := store.ResolveRootPath(opts.ProjectRoot)
	proj, err := e.store.Projects().GetByRootPath(root)
	if err != nil {
		return store.Run{}, core.NewError(ReasonProjectNotRegistered, "goal.CreateInvestigationRun", "project not registered: "+root)
	}
	ver, err := e.investigationVersion(proj.ID, opts.Version)
	if err != nil {
		return store.Run{}, err
	}
	meta := map[string]any{"investigation": true, "by": strings.TrimSpace(opts.By), "version": ver.Version}
	if u := strings.TrimSpace(opts.Utterance); u != "" {
		meta["utterance"] = u
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return store.Run{}, err
	}
	run, err := e.store.Runs().CreateRun(store.Run{
		Origin: "tree", ProjectVersionID: ver.ID, NodeID: strings.TrimSpace(opts.NodeID),
		RunKind: "goal", Status: core.RunRunning, Metadata: raw,
	})
	if err != nil {
		return store.Run{}, err
	}
	if err := e.appendEvent(run, "investigation_run_created", map[string]any{"by": opts.By, "version": ver.Version}); err != nil {
		return store.Run{}, err
	}
	return run, nil
}

func (e *Engine) investigationVersion(projectID, version string) (store.ProjectVersion, error) {
	v := strings.TrimSpace(version)
	if v == "" || strings.EqualFold(v, "current") {
		return e.store.Projects().CurrentVersion(projectID)
	}
	if strings.EqualFold(v, "latest") || strings.EqualFold(v, "auto") {
		return store.ProjectVersion{}, core.NewError(ReasonRunNotFound, "goal.CreateInvestigationRun", "implicit latest version is forbidden")
	}
	norm, err := NormalizeDocsVersion(v)
	if err != nil {
		return store.ProjectVersion{}, err
	}
	vers, err := e.store.Projects().ListVersions(projectID)
	if err != nil {
		return store.ProjectVersion{}, err
	}
	for _, ver := range vers {
		if ver.Version == norm {
			return ver, nil
		}
	}
	return store.ProjectVersion{}, core.NewError(ReasonProjectNotRegistered, "goal.CreateInvestigationRun", "version not registered: "+norm)
}

// InstallBindingOptions binds an approved scoped contract to an investigation
// run. The store derives the next generation and projects it onto the run
// atomically; a repeat call supersedes the previous generation.
type InstallBindingOptions struct {
	RunID               string
	NodeID              string
	ScopeHash           string
	ContractFingerprint string
	ScopeContractHash   string
	CandidateSHA256     string
	By                  string
}

// InstallRunBinding appends the next binding generation for a run.
func (e *Engine) InstallRunBinding(opts InstallBindingOptions) (store.RunBinding, error) {
	return e.store.InstallRunBinding(store.RunBinding{
		RunID: opts.RunID, NodeID: opts.NodeID, ScopeHash: opts.ScopeHash,
		ContractFingerprint: opts.ContractFingerprint, ScopeContractHash: opts.ScopeContractHash,
		CandidateSHA256: opts.CandidateSHA256, AuthorizedBy: opts.By,
	})
}

// BindTreeCandidate explicitly selects the implemented native candidate. A new
// generation invalidates prior gates and approvals, including same-source retries.
func (e *Engine) BindTreeCandidate(runID, scopeHash, by string) (store.RunBinding, error) {
	if strings.TrimSpace(by) == "" || strings.TrimSpace(scopeHash) == "" {
		return store.RunBinding{}, core.NewError("tree_candidate_binding_invalid", "goal.BindTreeCandidate", "explicit scope hash and actor required")
	}
	in, err := e.treeEvalInputs(runID, "goal.BindTreeCandidate")
	if err != nil {
		return store.RunBinding{}, err
	}
	if in.run.Status != core.RunRunning || metadataInvestigation(in.run.Metadata) || scopeHash != in.binding.ScopeHash {
		return store.RunBinding{}, core.NewError("tree_candidate_binding_invalid", "goal.BindTreeCandidate", "active native run and matching explicit scope required")
	}
	var native treeRunBinding
	if err := strictTreeRunJSON(in.run.Metadata, &native); err != nil {
		return store.RunBinding{}, err
	}
	scope, err := intenttree.ResolveFrozenScope(in.dir, native.Version, in.binding.NodeID, native.Scope.BaselineSnapshot)
	if err != nil {
		return store.RunBinding{}, err
	}
	if scope.ScopeHash != scopeHash || scope.ContractFingerprint != in.binding.ContractFingerprint || scope.NodeID != native.Scope.NodeID || scope.ScopeHash != native.Scope.ScopeHash {
		return store.RunBinding{}, core.NewError("tree_binding_contract_mismatch", "goal.BindTreeCandidate", "candidate binding cannot change the frozen scope")
	}
	candidate, err := intenttree.CaptureSourceHash(in.root)
	if err != nil {
		return store.RunBinding{}, err
	}
	return e.InstallRunBinding(InstallBindingOptions{
		RunID: runID, NodeID: in.binding.NodeID, ScopeHash: scopeHash,
		ContractFingerprint: in.binding.ContractFingerprint, ScopeContractHash: in.binding.ScopeContractHash,
		CandidateSHA256: candidate, By: strings.TrimSpace(by),
	})
}
