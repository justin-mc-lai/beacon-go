package orchestrator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"beacon-go/internal/core"
	"beacon-go/internal/harness"
	"beacon-go/internal/intenttree"
	"beacon-go/internal/store"
)

type TreeRunOptions struct {
	ProjectRoot       string
	Version           string
	NodeID            string
	SnapshotID        string
	AuthorizationPath string
	By                string
}

// TreeRunFile binds an external host record, never an inherited package state.
type TreeRunFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type TreeRunAuthorization struct {
	Schema                string         `json:"schema"`
	ProjectRoot           string         `json:"project_root"`
	Version               string         `json:"version"`
	ScopeHash             string         `json:"scope_hash"`
	Maker                 string         `json:"maker"`
	MakerExecution        string         `json:"maker_execution"`
	Reviewer              string         `json:"reviewer"`
	ReviewerExecution     string         `json:"reviewer_execution"`
	ReviewVerdict         string         `json:"review_verdict"`
	RequiredRequirements  []string       `json:"required_requirements"`
	EvaluatedRequirements []string       `json:"evaluated_requirements"`
	BlockingFindings      []string       `json:"blocking_findings"`
	HumanConfirmedBy      string         `json:"human_confirmed_by"`
	Review                TreeRunFile    `json:"review"`
	ExecutionRecord       TreeRunFile    `json:"execution_record"`
	Approval              TreeRunFile    `json:"approval"`
	HTML                  TreeRunFile    `json:"html"`
	Coverage              TreeRunFile    `json:"coverage"`
	Topology              *BranchContext `json:"topology,omitempty"`
}

type treeRunBinding struct {
	Schema        string                 `json:"schema"`
	ProjectRoot   string                 `json:"project_root"`
	Version       string                 `json:"version"`
	Scope         intenttree.FrozenScope `json:"scope"`
	Authorization TreeRunFile            `json:"authorization"`
	Maker         string                 `json:"maker"`
}

// TreeRunAttestation is a host-supplied, content-bound record. It is not an
// identity authentication service; absent host execution evidence fails closed.
type TreeRunAttestation struct {
	Schema            string                     `json:"schema"`
	ScopeHash         string                     `json:"scope_hash"`
	MakerExecution    string                     `json:"maker_execution"`
	ReviewerExecution string                     `json:"reviewer_execution"`
	Verdict           string                     `json:"verdict"`
	Requirements      []string                   `json:"requirements"`
	BlockingFindings  []string                   `json:"blocking_findings"`
	HumanConfirmedBy  string                     `json:"human_confirmed_by"`
	HTMLSHA256        string                     `json:"html_sha256"`
	CoverageSHA256    string                     `json:"coverage_sha256"`
	Contracts         []intenttree.ScopeContract `json:"contracts,omitempty"`
	Launch            *TreeReviewLaunch          `json:"launch,omitempty"`
}

type TreeReviewLaunch struct {
	Tool             string      `json:"tool"`
	TaskID           string      `json:"task_id"`
	ParentExecution  string      `json:"parent_execution"`
	RequestScopeHash string      `json:"request_scope_hash"`
	Output           TreeRunFile `json:"output"`
	Request          TreeRunFile `json:"request"`
	Result           TreeRunFile `json:"result"`
}

type TreeHostToolRecord struct {
	Tool            string `json:"tool"`
	TaskID          string `json:"task_id"`
	ParentExecution string `json:"parent_execution"`
	ScopeHash       string `json:"scope_hash"`
	OutputSHA256    string `json:"output_sha256"`
	CallID          string `json:"call_id"`
}

func treeRunError(detail string) error {
	return core.NewError("tree_run_binding_invalid", "tree run", detail)
}

func treeRunReadFile(root string, ref TreeRunFile) ([]byte, error) {
	if strings.TrimSpace(ref.Path) == "" || len(ref.SHA256) != 64 {
		return nil, treeRunError("bound file path and SHA256 required")
	}
	path := ref.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, treeRunError("bound file outside project")
	}
	raw, err := os.ReadFile(real)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != ref.SHA256 {
		return nil, treeRunError("bound file changed: " + ref.Path)
	}
	return raw, nil
}

func (e *Engine) readTreeRunAuthorization(root, dir string, ref TreeRunFile, scope intenttree.FrozenScope) (TreeRunAuthorization, error) {
	var auth TreeRunAuthorization
	raw, err := treeRunReadFile(root, ref)
	if err != nil {
		return auth, err
	}
	if err := strictTreeRunJSON(raw, &auth); err != nil {
		return auth, err
	}
	if auth.Schema != "beacon-tree-run-authorization.v1" || store.ResolveRootPath(auth.ProjectRoot) != root || auth.Version != scope.Version || auth.ScopeHash != scope.ScopeHash {
		return auth, treeRunError("authorization must bind current project/version/scope")
	}
	for _, value := range []string{auth.Maker, auth.MakerExecution, auth.Reviewer, auth.ReviewerExecution, auth.HumanConfirmedBy} {
		if strings.TrimSpace(value) == "" || value != strings.TrimSpace(value) {
			return auth, treeRunError("canonical execution and confirmation identities required")
		}
	}
	if auth.Maker == auth.Reviewer || auth.MakerExecution == auth.ReviewerExecution || auth.ReviewVerdict != "pass" || len(auth.BlockingFindings) != 0 {
		return auth, treeRunError("current independent passing review required")
	}
	required := map[string]bool{}
	for _, id := range auth.RequiredRequirements {
		if strings.TrimSpace(id) == "" || id != strings.TrimSpace(id) || required[id] {
			return auth, treeRunError("nonempty unique requirement set required")
		}
		required[id] = true
	}
	wanted := map[string]bool{}
	for _, entry := range scope.Nodes {
		n, err := intenttree.ReadNode(dir, entry.NodeID)
		if err != nil {
			return auth, err
		}
		if n.Kind == intenttree.KindTouchpoint {
			for _, ac := range n.ACs {
				wanted[n.ID+"#"+ac.ID] = true
			}
		}
	}
	if len(wanted) != len(required) {
		return auth, treeRunError("review requirements must cover every scoped leaf AC")
	}
	for id := range wanted {
		if !required[id] {
			return auth, treeRunError("scoped AC missing from review: " + id)
		}
	}
	if len(required) == 0 || len(auth.EvaluatedRequirements) != len(required) {
		return auth, treeRunError("complete nonzero evaluation required")
	}
	for _, id := range auth.EvaluatedRequirements {
		if !required[id] {
			return auth, treeRunError("missing, repeated or unknown evaluation")
		}
		delete(required, id)
	}
	for _, file := range []TreeRunFile{auth.Review, auth.ExecutionRecord, auth.Approval, auth.HTML, auth.Coverage} {
		if _, err := treeRunReadFile(root, file); err != nil {
			return auth, err
		}
	}
	expectedHTML, err := intenttree.RenderFrozenScope(dir, scope)
	if err != nil {
		return auth, err
	}
	actualHTML, err := treeRunReadFile(root, auth.HTML)
	if err != nil {
		return auth, err
	}
	if !bytes.Equal(expectedHTML, actualHTML) {
		return auth, treeRunError("approved HTML is not the canonical frozen scope view")
	}
	for i, file := range []TreeRunFile{auth.Review, auth.ExecutionRecord, auth.Approval, auth.Coverage} {
		raw, err := treeRunReadFile(root, file)
		if err != nil {
			return auth, err
		}
		var record TreeRunAttestation
		if err := strictTreeRunJSON(raw, &record); err != nil {
			return auth, err
		}
		schemas := []string{"beacon-tree-review.v1", "beacon-host-review-execution.v1", "beacon-tree-human-approval.v1", "beacon-tree-run-coverage.v1"}
		if record.Schema != schemas[i] || record.ScopeHash != scope.ScopeHash || record.MakerExecution != auth.MakerExecution || record.ReviewerExecution != auth.ReviewerExecution || record.Verdict != "pass" || len(record.BlockingFindings) != 0 {
			return auth, treeRunError("host record does not bind this reviewed scope")
		}
		seen := map[string]bool{}
		for _, id := range record.Requirements {
			if !wanted[id] || seen[id] {
				return auth, treeRunError("invalid record evaluation")
			}
			seen[id] = true
		}
		if len(seen) != len(wanted) {
			return auth, treeRunError("incomplete record evaluation")
		}
		if i == 2 && (record.HumanConfirmedBy != auth.HumanConfirmedBy || record.HTMLSHA256 != auth.HTML.SHA256 || record.CoverageSHA256 != auth.Coverage.SHA256) {
			return auth, treeRunError("approval binds different HTML/coverage")
		}
		if i == 1 {
			launch := record.Launch
			if launch == nil || (launch.Tool != "functions.task" && launch.Tool != "functions.subagent") || launch.TaskID != auth.ReviewerExecution || launch.ParentExecution != auth.MakerExecution || launch.RequestScopeHash != scope.ScopeHash || launch.Output.SHA256 != auth.Review.SHA256 || launch.Output.Path != auth.Review.Path {
				return auth, treeRunError("host launch/return evidence must bind actual reviewer task and review output")
			}
			var request, response TreeHostToolRecord
			requestBytes, err := treeRunReadFile(root, launch.Request)
			if err != nil {
				return auth, err
			}
			responseBytes, err := treeRunReadFile(root, launch.Result)
			if err != nil {
				return auth, err
			}
			if err := strictTreeRunJSON(requestBytes, &request); err != nil {
				return auth, err
			}
			if err := strictTreeRunJSON(responseBytes, &response); err != nil {
				return auth, err
			}
			if strings.TrimSpace(request.CallID) == "" || request.CallID != response.CallID || request.Tool != launch.Tool || response.Tool != launch.Tool || response.TaskID != launch.TaskID || (request.TaskID != "" && request.TaskID != response.TaskID) || request.ParentExecution != auth.MakerExecution || response.ParentExecution != auth.MakerExecution || request.ScopeHash != scope.ScopeHash || response.ScopeHash != scope.ScopeHash || response.OutputSHA256 != auth.Review.SHA256 {
				return auth, treeRunError("host request/return records disagree with review execution")
			}
		}
		if i == 3 && !reflect.DeepEqual(record.Contracts, scope.Nodes) {
			return auth, treeRunError("coverage contracts differ from canonical scope")
		}
	}
	return auth, nil
}

func (e *Engine) CreateTreeRun(opts TreeRunOptions) (store.Run, error) {
	if strings.TrimSpace(opts.By) == "" || opts.Version == "" || opts.NodeID == "" {
		return store.Run{}, treeRunError("explicit maker/version/node required")
	}
	root := store.ResolveRootPath(opts.ProjectRoot)
	proj, err := e.store.Projects().GetByRootPath(root)
	if err != nil {
		return store.Run{}, err
	}
	versions, err := e.store.Projects().ListVersions(proj.ID)
	if err != nil {
		return store.Run{}, err
	}
	ver, ok := pickVersion(versions, opts.Version)
	if !ok {
		return store.Run{}, treeRunError("registered version required")
	}
	dir, err := intenttree.ResolveTreeLocation(root, ver.DocsRoot)
	if err != nil {
		return store.Run{}, err
	}
	scope, err := intenttree.ResolveFrozenScope(dir, ver.Version, opts.NodeID, opts.SnapshotID)
	if err != nil {
		return store.Run{}, err
	}
	path := opts.AuthorizationPath
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return store.Run{}, err
	}
	hash := sha256.Sum256(raw)
	ref := TreeRunFile{Path: opts.AuthorizationPath, SHA256: hex.EncodeToString(hash[:])}
	auth, err := e.readTreeRunAuthorization(root, dir, ref, scope)
	if err != nil {
		return store.Run{}, err
	}
	if opts.By != auth.Maker {
		return store.Run{}, treeRunError("run maker differs from reviewed maker")
	}
	binding := treeRunBinding{Schema: "beacon-tree-run.v1", ProjectRoot: root, Version: ver.Version, Scope: scope, Authorization: ref, Maker: opts.By}
	meta, err := json.Marshal(binding)
	if err != nil {
		return store.Run{}, err
	}
	candidate, err := intenttree.CaptureSourceHash(root)
	if err != nil {
		return store.Run{}, err
	}
	var run store.Run
	err = e.store.WithTx(func(tx *store.Tx) error {
		var err error
		run, err = tx.Runs().CreateRun(store.Run{Origin: "tree", ProjectVersionID: ver.ID, NodeID: scope.NodeID, ContractFingerprint: scope.ContractFingerprint, ScopeHash: scope.ScopeHash, RunKind: "goal", Status: core.RunRunning, Metadata: meta})
		if err != nil {
			return err
		}
		_, err = tx.AppendEvent(store.LifecycleEvent{RunID: sql.NullString{String: run.ID, Valid: true}, EventType: "tree_run_created", Payload: meta})
		return err
	})
	if err != nil {
		return store.Run{}, err
	}
	// A native frozen-scope run is bound from creation: record generation 1 so
	// the stage machine and gates have a current binding to attach to.
	if _, err := e.store.InstallRunBinding(store.RunBinding{
		RunID: run.ID, NodeID: scope.NodeID, ScopeHash: scope.ScopeHash,
		ContractFingerprint: scope.ContractFingerprint, CandidateSHA256: candidate, AuthorizedBy: opts.By,
	}); err != nil {
		_ = e.store.Runs().UpdateStatus(run.ID, core.RunFailed)
		return store.Run{}, err
	}
	return run, nil
}

func (e *Engine) treeRunAdmission(run store.Run) (AdmissionResult, error) {
	res := AdmissionResult{Schema: "goal-implement-admission.v1", RunID: run.ID, Status: "pass", ExpectedWorktree: ".", WorktreeRef: "."}
	add := func(name string, ok bool, reason, detail string) {
		res.Items = append(res.Items, AdmissionItem{Check: name, Applicable: true, OK: ok, ReasonCode: reason, Detail: detail})
		if !ok {
			res.ReasonCodes = append(res.ReasonCodes, reason)
		}
	}
	add("run_active", run.Status == core.RunRunning, "tree_run_not_active", "only a current running tree run can authorize implementation")
	var bound treeRunBinding
	if err := strictTreeRunJSON(run.Metadata, &bound); err != nil {
		return res, err
	}
	if bound.Schema != "beacon-tree-run.v1" || bound.Scope.NodeID != run.NodeID || bound.Scope.ScopeHash != run.ScopeHash || bound.Scope.ContractFingerprint != run.ContractFingerprint {
		return res, treeRunError("run metadata binding mismatch")
	}
	ver, err := e.store.Projects().GetVersionByID(run.ProjectVersionID)
	if err != nil {
		return res, err
	}
	proj, err := e.store.Projects().GetByID(ver.ProjectID)
	if err != nil {
		return res, err
	}
	if proj.RootPath != bound.ProjectRoot || ver.Version != bound.Version {
		return res, treeRunError("run belongs to another project/version")
	}
	dir, err := intenttree.ResolveTreeLocation(proj.RootPath, ver.DocsRoot)
	if err != nil {
		return res, err
	}
	scope, scopeErr := intenttree.ResolveFrozenScope(dir, ver.Version, run.NodeID, bound.Scope.BaselineSnapshot)
	current := scopeErr == nil && scope.ScopeHash == run.ScopeHash
	add("tree_contract", current, "tree_run_scope_changed", "explicit frozen tree scope must match run")
	if scopeErr != nil {
		res.Items[len(res.Items)-1].Detail = scopeErr.Error()
	}
	if current && !reflect.DeepEqual(scope, bound.Scope) {
		return res, treeRunError("complete scope metadata differs from normalized tree")
	}
	auth, authErr := e.readTreeRunAuthorization(proj.RootPath, dir, bound.Authorization, scope)
	add("review_and_confirmation", authErr == nil, "tree_run_authorization_changed", "current independent review and human approval required")
	if authErr != nil {
		res.Items[len(res.Items)-1].Detail = authErr.Error()
	}
	ctx := context.Background()
	if harness.IsGitRepo(ctx, proj.RootPath) {
		snapshotRel, err := filepath.Rel(proj.RootPath, filepath.Join(dir, "snapshots", bound.Scope.BaselineSnapshot, "snapshot.json"))
		if err != nil {
			return res, err
		}
		prefix, err := harness.ShowPrefix(ctx, proj.RootPath)
		if err != nil {
			return res, err
		}
		commit, headErr := harness.HeadCommit(ctx, proj.RootPath)
		committed, commitErr := harness.ShowFile(ctx, proj.RootPath, commit, filepath.ToSlash(filepath.Join(prefix, snapshotRel)))
		live, readErr := os.ReadFile(filepath.Join(proj.RootPath, snapshotRel))
		add("baseline_committed", headErr == nil && commitErr == nil && readErr == nil && bytes.Equal(committed, live), "canonical_refreeze_not_committed", "frozen snapshot must match committed HEAD")
		snapshot, bodiesErr := intenttree.ReadSnapshot(dir, bound.Scope.BaselineSnapshot)
		allBodies := headErr == nil && bodiesErr == nil
		for _, en := range snapshot.Nodes {
			file := filepath.Clean(filepath.Join(filepath.Dir(filepath.Join(proj.RootPath, snapshotRel)), en.NodeRef))
			rel, err := filepath.Rel(proj.RootPath, file)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				allBodies = false
				break
			}
			live, err := os.ReadFile(file)
			if err != nil {
				allBodies = false
				break
			}
			recorded, err := harness.ShowFile(ctx, proj.RootPath, commit, filepath.ToSlash(filepath.Join(prefix, rel)))
			if err != nil || !bytes.Equal(live, recorded) {
				allBodies = false
				break
			}
		}
		add("baseline_bodies_committed", allBodies, "canonical_refreeze_not_committed", "all immutable snapshot bodies must exist at the same committed baseline")
		branch, branchErr := harness.CurrentBranch(ctx, proj.RootPath)
		add("worktree_binding", branchErr == nil && branch != "HEAD" && harness.IsGitRepoRoot(ctx, proj.RootPath), "tree_run_worktree_invalid", "real named project worktree required")
		paths, err := harness.StatusEntries(ctx, proj.RootPath)
		if err != nil {
			return res, err
		}
		clean := true
		violations, _ := dirtyViolations(paths, filepath.ToSlash(ver.DocsRoot)+"/tree")
		clean = len(violations) == 0
		add("dirty_policy", clean, "unscoped_dirty_state", "canonical requirements and protected files must not be dirty")
		if authErr == nil && auth.Topology != nil && auth.Topology.Confirmed {
			contextValid := auth.Topology.Schema == BranchContextSchema && len(auth.Topology.Scopes) > 0 && auth.Topology.TopologyKind == TopologySingleRepo && len(auth.Topology.Scopes) == 1
			projectBound := false
			seen := map[string]bool{}
			for _, sc := range auth.Topology.Scopes {
				if strings.TrimSpace(sc.ScopeID) == "" || seen[sc.ScopeID] || !sc.Writable || sc.DirtyPolicy != "fail_closed" || sc.Role != "primary" || sc.Path != "" {
					contextValid = false
				}
				seen[sc.ScopeID] = true
				if store.ResolveRootPath(sc.WorktreePath) == proj.RootPath && store.ResolveRootPath(sc.GitRoot) == proj.RootPath {
					projectBound = true
				}
			}
			if contextValid && projectBound {
				v := e.evaluateTopologyLive(*auth.Topology, proj.RootPath, filepath.ToSlash(ver.DocsRoot)+"/tree")
				add("topology_gate", v.Status == TopologyGatePass, "topology_gate_blocked", "current tree-bound topology projection must pass")
			} else {
				add("topology_gate", false, "topology_gate_blocked", "nonempty writable project-bound topology required")
			}
		} else {
			add("topology_gate", false, "topology_gate_missing", "tree-bound confirmed topology is required; legacy package projections are not consumed")
		}
	} else {
		add("worktree_binding", false, "tree_run_worktree_invalid", "Git worktree facts are required; missing Git cannot downgrade admission")
	}
	res.AllowImplement = len(res.ReasonCodes) == 0
	res.Blocked = !res.AllowImplement
	if res.Blocked {
		res.Status = "blocked"
		res.ReasonCode = res.ReasonCodes[0]
	} else {
		res.ReasonCode = core.ReasonGoalImplementAdmissOK
	}
	return res, nil
}
