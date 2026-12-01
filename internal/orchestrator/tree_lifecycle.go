package orchestrator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"beacon-go/internal/core"
	"beacon-go/internal/intenttree"
	"beacon-go/internal/store"
)

// treeStageOrder is the fixed tree-native stage plan. StageQA is the internal
// name of the verify stage (the ability is `verify`).
var treeStageOrder = []string{StagePlan, StageTruth, StageImplement, StageQA, StageRelease}

// TreeRunState is the derived tree stage-machine view of one run.
type TreeRunState struct {
	RunID             string
	Stage             string
	NextStage         string
	Bound             bool
	BindingGeneration int
	RuntimeRevision   int
	Ready             bool
	Missing           []string
	ReasonCode        string
}

func treeNextStage(stage string) string {
	for i, s := range treeStageOrder {
		if s == stage && i+1 < len(treeStageOrder) {
			return treeStageOrder[i+1]
		}
	}
	return ""
}

func metadataInvestigation(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}
	v, ok := m["investigation"].(bool)
	return ok && v
}

// treeState derives the current stage, binding state and runtime revision.
// A native (frozen-scope) run starts at implement; an investigation run starts
// at plan.
func (e *Engine) treeState(run store.Run) (store.TreeRunInfo, TreeRunState, error) {
	info, err := e.store.Runs().GetTreeInfo(run.ID)
	if err != nil {
		return store.TreeRunInfo{}, TreeRunState{}, err
	}
	if info.Origin != "tree" {
		return info, TreeRunState{}, core.NewError(ReasonRunNotFound, "goal.treeState", "not a tree run: "+run.ID)
	}
	latest, err := e.store.Runs().LatestTreeStage(run.ID)
	if err != nil {
		return info, TreeRunState{}, err
	}
	stage := latest
	if stage == "" {
		if metadataInvestigation(run.Metadata) {
			stage = StagePlan
		} else {
			stage = StageImplement
		}
	}
	bound := info.BindingGeneration > 0
	st := TreeRunState{
		RunID: run.ID, Stage: stage, NextStage: treeNextStage(stage), Bound: bound,
		BindingGeneration: info.BindingGeneration, RuntimeRevision: info.RuntimeRevision,
	}
	st.Ready, st.Missing, st.ReasonCode = e.treeAdvanceGate(info, st)
	return info, st, nil
}

// treeAdvanceGate decides whether the current stage may advance. Implementing
// and verifying need a bound contract; the verify and release gates themselves
// are T3c (formal evidence + human approval), so advancing INTO them is
// refused here with a precise reason rather than the old blanket rejection.
func (e *Engine) treeAdvanceGate(info store.TreeRunInfo, st TreeRunState) (bool, []string, string) {
	switch st.NextStage {
	case "":
		return false, []string{"tree_release_completion_pending"}, "tree_release_completion_pending"
	case StageTruth:
		return true, nil, ""
	case StageImplement:
		if !st.Bound {
			return false, []string{"tree_binding_required"}, "tree_binding_required"
		}
		return true, nil, ""
	case StageQA:
		if ok, reason := e.treeGatePasses(st.RunID, "verify"); !ok {
			return false, []string{reason}, reason
		}
		return true, nil, ""
	case StageRelease:
		if ok, reason := e.treeGatePasses(st.RunID, "release"); !ok {
			return false, []string{reason}, reason
		}
		return true, nil, ""
	default:
		return false, []string{"tree_stage_unknown"}, "tree_stage_unknown"
	}
}

// treeGatePasses checks the newest tree gate is a pass bound to the run's
// current binding generation, scope and candidate.
func (e *Engine) treeGatePasses(runID, gateType string) (bool, string) {
	binding, err := e.store.RunBindings().Current(runID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "tree_binding_required"
	}
	if err != nil {
		return false, "tree_gate_error"
	}
	gate, gerr := e.store.Gates().LatestTree(runID, gateType)
	if errors.Is(gerr, sql.ErrNoRows) {
		return false, "tree_" + gateType + "_gate_missing"
	}
	if gerr != nil {
		return false, "tree_gate_error"
	}
	if gate.Verdict != "pass" {
		return false, "tree_" + gateType + "_gate_blocked"
	}
	if gate.ProjectVersionID != binding.ProjectVersionID || gate.BindingGeneration != binding.Generation || gate.ScopeHash != binding.ScopeHash || gate.CandidateSHA256 != binding.CandidateSHA256 {
		return false, "tree_" + gateType + "_gate_stale"
	}
	eval, in, err := e.evaluateTree(runID, gateType)
	if err != nil || eval.Verdict != "pass" {
		return false, "tree_" + gateType + "_gate_stale"
	}
	identity, err := treeEvidenceIdentity(eval, in)
	if err != nil {
		return false, "tree_gate_error"
	}
	events, err := e.store.ListEventsByRun(runID)
	if err != nil {
		return false, "tree_gate_error"
	}
	for _, event := range events {
		if event.EventType != "tree_gate_evaluated" {
			continue
		}
		var receipt treeGateReceipt
		if json.Unmarshal(event.Payload, &receipt) == nil && receipt.EvidenceHash == identity {
			stored, _ := json.Marshal(gate)
			recorded, _ := json.Marshal(receipt.Gate)
			if bytes.Equal(stored, recorded) {
				return true, ""
			}
		}
	}
	return false, "tree_" + gateType + "_gate_untrusted"
}

func (e *Engine) treeStagePlan(stage string) []StagePlanEntry {
	idx := -1
	for i, s := range treeStageOrder {
		if s == stage {
			idx = i
		}
	}
	out := make([]StagePlanEntry, 0, len(treeStageOrder))
	for i, s := range treeStageOrder {
		status := "pending"
		switch {
		case i < idx:
			status = "done"
		case i == idx:
			status = "active"
		}
		out = append(out, StagePlanEntry{Stage: s, Status: status, Skills: ProgressiveSkills[s], LoopStage: string(LoopStageForProductStage(s))})
	}
	return out
}

func treeOwner(st TreeRunState) string {
	switch st.NextStage {
	case "":
		return "human"
	case StageImplement:
		if !st.Bound {
			return "host"
		}
	}
	if strings.HasPrefix(st.ReasonCode, "tree_verify") || strings.HasPrefix(st.ReasonCode, "tree_release") {
		return "host"
	}
	return "host"
}

// treeRunView builds the RunView for a tree run from the stage machine.
func (e *Engine) treeRunView(run store.Run) (RunView, error) {
	_, st, err := e.treeState(run)
	if err != nil {
		return RunView{}, err
	}
	status := "running"
	if run.Status == core.RunClosed || run.Status == core.RunSucceeded {
		status = "completed"
	}
	v := RunView{
		RunID: run.ID, TreeNodeID: run.NodeID, TreeScopeHash: run.ScopeHash,
		Status: status, RunStatus: run.Status.String(), CurrentStage: st.Stage,
		LoopStage: string(LoopStageForProductStage(st.Stage)), ExecutorMode: "external",
		StartedAt: run.StartedAt, StagePlan: e.treeStagePlan(st.Stage),
		BindingGeneration: st.BindingGeneration, RuntimeRevision: st.RuntimeRevision,
	}
	if skills := ProgressiveSkills[st.Stage]; len(skills) > 0 {
		v.NextSkill = skills[0]
	}
	v.Workflow = &WorkflowView{
		RunID: run.ID, Mode: "tree", Stage: st.Stage, Ready: st.Ready,
		Missing: st.Missing, Next: treeNextAction(st), Owner: treeOwner(st),
	}
	if st.NextStage == "" {
		v.TickHint = "release completion requires the T3c gate and human approval"
	} else if !st.Ready {
		v.Blocked = true
		v.ReasonCode = st.ReasonCode
		v.TickHint = "blocked: " + strings.Join(st.Missing, ",")
	} else {
		v.TickHint = "tick to advance " + st.Stage + " -> " + st.NextStage
	}
	return v, nil
}

func treeNextAction(st TreeRunState) string {
	if st.NextStage == "" {
		return "await_release_completion"
	}
	if !st.Ready {
		return "satisfy:" + strings.Join(st.Missing, ",")
	}
	return "tick:" + st.NextStage
}

// treeWorkflowCheck reports the tree stage machine's readiness.
func (e *Engine) treeWorkflowCheck(run store.Run) (WorkflowView, error) {
	_, st, err := e.treeState(run)
	if err != nil {
		return WorkflowView{}, err
	}
	return WorkflowView{
		RunID: run.ID, Mode: "tree", Stage: st.Stage, Ready: st.Ready,
		Missing: st.Missing, Next: treeNextAction(st), Owner: treeOwner(st),
	}, nil
}

// treeTick advances the tree stage machine one step when its precondition
// holds. Verify/release gates belong to T3c, so those transitions stay blocked
// with a precise reason instead of the old blanket tree_run_stage_not_supported.
func (e *Engine) treeTick(ctx context.Context, run store.Run, by string) (RunView, error) {
	info, st, err := e.treeState(run)
	if err != nil {
		return RunView{}, err
	}
	v, err := e.treeRunView(run)
	if err != nil {
		return RunView{}, err
	}
	if st.NextStage == "" {
		v.UpToDate = true
		v.ReasonCode = "tree_release_completion_pending"
		return v, nil
	}
	if !st.Ready {
		v.Blocked = true
		v.ReasonCode = st.ReasonCode
		return v, nil
	}
	_, err = e.store.AdvanceTreeRun(run.ID, info.RuntimeRevision, st.Stage, st.NextStage, by)
	if err != nil {
		if code, ok := core.ReasonCodeOf(err); ok && code == "tree_runtime_revision_conflict" {
			v.Blocked = true
			v.ReasonCode = code
			return v, nil
		}
		return RunView{}, err
	}
	// The advance succeeded: this tick is a success even though the NEXT stage
	// awaits its gate. Status still reports the pending blocker.
	advanced, verr := e.treeRunView(run)
	if verr != nil {
		return RunView{}, verr
	}
	advanced.Blocked = false
	advanced.ReasonCode = ""
	advanced.TickHint = "advanced to " + advanced.CurrentStage
	return advanced, nil
}

// RecordReleaseApproval records an immutable human release approval bound to
// the run's current binding generation/scope/candidate.
type RecordReleaseApprovalOptions struct {
	RunID           string
	ApprovedBy      string
	EvidenceSetHash string
}

func (e *Engine) RecordReleaseApproval(opts RecordReleaseApprovalOptions) (store.ReleaseApproval, error) {
	binding, err := e.store.RunBindings().Current(opts.RunID)
	if err != nil {
		return store.ReleaseApproval{}, core.NewError("tree_binding_required", "goal.RecordReleaseApproval", "install a binding before approving release")
	}
	if ok, reason := e.treeGatePasses(opts.RunID, "release"); !ok {
		return store.ReleaseApproval{}, core.NewError(reason, "goal.RecordReleaseApproval", "current evaluated release gate required")
	}
	eval, in, err := e.evaluateTree(opts.RunID, "release")
	if err != nil {
		return store.ReleaseApproval{}, err
	}
	identity, err := treeEvidenceIdentity(eval, in)
	if err != nil {
		return store.ReleaseApproval{}, err
	}
	if opts.EvidenceSetHash != "" && opts.EvidenceSetHash != identity {
		return store.ReleaseApproval{}, core.NewError("tree_release_approval_mismatch", "goal.RecordReleaseApproval", "evidence set differs from current evaluation")
	}
	return e.store.ReleaseApprovals().Insert(store.ReleaseApproval{
		RunID: opts.RunID, Generation: binding.Generation, ProjectVersionID: binding.ProjectVersionID,
		ScopeHash: binding.ScopeHash, CandidateSHA256: binding.CandidateSHA256,
		EvidenceSetHash: identity, ApprovedBy: opts.ApprovedBy,
	})
}

// CompleteTreeRun closes a tree run only at the release stage, with a passing
// release gate and an immutable approval matching the current binding,
// candidate and approver. It never fabricates any of those facts.
func (e *Engine) CompleteTreeRun(runID, approvedBy string) (RunView, error) {
	run, err := e.store.Runs().GetByID(runID)
	if err != nil {
		return RunView{}, err
	}
	if run.Origin != "tree" {
		return RunView{}, core.NewError("tree_complete_invalid", "goal.CompleteTreeRun", "not a tree run")
	}
	_, st, err := e.treeState(run)
	if err != nil {
		return RunView{}, err
	}
	if st.Stage != StageRelease {
		return RunView{}, core.NewError("tree_complete_not_at_release", "goal.CompleteTreeRun", "run must reach the release stage before completion")
	}
	binding, err := e.store.RunBindings().Current(runID)
	if err != nil {
		return RunView{}, core.NewError("tree_binding_required", "goal.CompleteTreeRun", "a bound contract is required")
	}
	if ok, reason := e.treeGatePasses(runID, "release"); !ok {
		return RunView{}, core.NewError(reason, "goal.CompleteTreeRun", "release gate is not a current pass")
	}
	approval, err := e.store.ReleaseApprovals().Latest(runID)
	if errors.Is(err, sql.ErrNoRows) {
		return RunView{}, core.NewError("tree_release_approval_required", "goal.CompleteTreeRun", "human release approval is required")
	}
	if err != nil {
		return RunView{}, err
	}
	if approval.Generation != binding.Generation || approval.ScopeHash != binding.ScopeHash ||
		approval.CandidateSHA256 != binding.CandidateSHA256 || approval.ApprovedBy != strings.TrimSpace(approvedBy) || !e.recoveryApproval(binding).MatchesBinding {
		return RunView{}, core.NewError("tree_release_approval_mismatch", "goal.CompleteTreeRun", "approval does not match the current binding/candidate/approver")
	}
	if err := e.store.Runs().UpdateStatus(runID, core.RunClosed); err != nil {
		return RunView{}, err
	}
	if err := e.appendEvent(run, "tree_run_completed", map[string]any{"approved_by": approvedBy, "generation": binding.Generation}); err != nil {
		return RunView{}, err
	}
	updated, err := e.store.Runs().GetByID(runID)
	if err != nil {
		return RunView{}, err
	}
	return e.treeRunView(updated)
}

// LatestTreeGate returns the newest tree gate of a run/type (read-only).
func (e *Engine) LatestTreeGate(runID, gateType string) (store.TreeGateRecord, error) {
	return e.store.Gates().LatestTree(runID, gateType)
}

// TreeLeafEvidence is one leaf's classification inside a scope evaluation.
type TreeLeafEvidence struct {
	NodeID   string `json:"node_id"`
	Category string `json:"category"` // baseline | current
	Reason   string `json:"reason,omitempty"`
}

// TreeEval is a scope evaluation before it is recorded as a gate. Recording and
// reporting share it so a recovery view can never disagree with the gate about
// which leaf counts.
type TreeEval struct {
	RunID       string             `json:"run_id"`
	GateType    string             `json:"gate_type"`
	Verdict     string             `json:"verdict"`
	ReasonCodes []string           `json:"reason_codes,omitempty"`
	Leaves      []TreeLeafEvidence `json:"leaves"`
}

type treeEvalInputs struct {
	run     store.Run
	binding store.RunBinding
	root    string
	dir     string
	idx     intenttree.Index
}

type treeGateReceipt struct {
	Gate         store.TreeGateRecord `json:"gate"`
	EvidenceHash string               `json:"evidence_hash"`
}

func treeEvidenceIdentity(eval TreeEval, in treeEvalInputs) (string, error) {
	// Include complete scoped node/evidence state, not just the pass verdict.
	contract, err := intenttree.BuildScopedContract(in.dir, in.binding.NodeID, "")
	if err != nil {
		return "", err
	}
	nodes := []intenttree.Node{}
	for _, member := range contract.Nodes {
		n, err := intenttree.ReadNode(in.dir, member.ID)
		if err != nil {
			return "", err
		}
		nodes = append(nodes, n)
	}
	adoptions, err := intenttree.ActiveAdoptionCoverage(in.dir)
	if err != nil {
		return "", err
	}
	scopedAdoptions := map[string]intenttree.AdoptionMember{}
	for _, member := range contract.Nodes {
		if adoption, ok := adoptions[member.ID]; ok {
			scopedAdoptions[member.ID] = adoption
		}
	}
	adoptionRecords, err := intenttree.ListAdoptions(in.dir)
	if err != nil {
		return "", err
	}
	var scopedRecords []intenttree.AdoptionRecord
	for _, record := range adoptionRecords {
		for _, member := range record.Members {
			if _, ok := scopedAdoptions[member.ID]; ok {
				scopedRecords = append(scopedRecords, record)
				break
			}
		}
	}
	raw, err := json.Marshal(struct {
		Eval            TreeEval
		Binding         store.RunBinding
		Nodes           []intenttree.Node
		Adoption        map[string]intenttree.AdoptionMember
		AdoptionRecords []intenttree.AdoptionRecord
	}{eval, in.binding, nodes, scopedAdoptions, scopedRecords})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (e *Engine) treeEvalInputs(runID, op string) (treeEvalInputs, error) {
	run, err := e.store.Runs().GetByID(runID)
	if err != nil {
		return treeEvalInputs{}, err
	}
	if run.Origin != "tree" {
		return treeEvalInputs{}, core.NewError("tree_gate_invalid", op, "only tree runs evaluate tree gates")
	}
	binding, err := e.store.RunBindings().Current(runID)
	if err != nil {
		return treeEvalInputs{}, core.NewError("tree_binding_required", op, "install a binding before evaluating a gate")
	}
	ver, err := e.store.Projects().GetVersionByID(run.ProjectVersionID)
	if err != nil {
		return treeEvalInputs{}, err
	}
	proj, err := e.store.Projects().GetByID(ver.ProjectID)
	if err != nil {
		return treeEvalInputs{}, err
	}
	dir, err := intenttree.ResolveTreeLocation(proj.RootPath, ver.DocsRoot)
	if err != nil {
		return treeEvalInputs{}, err
	}
	idx, err := intenttree.ReadIndex(dir)
	if err != nil {
		return treeEvalInputs{}, err
	}
	return treeEvalInputs{run: run, binding: binding, root: proj.RootPath, dir: dir, idx: idx}, nil
}

// EvaluateTreeGate evaluates a tree gate from real leaf evidence in the run's
// current binding scope, then records the verdict (pass/blocked) bound to the
// binding generation/scope/candidate.
func (e *Engine) EvaluateTreeGate(runID, gateType, by string) (store.TreeGateRecord, error) {
	eval, in, err := e.evaluateTree(runID, gateType)
	if err != nil {
		return store.TreeGateRecord{}, err
	}
	var recorded store.TreeGateRecord
	identity := ""
	if eval.Verdict == "pass" {
		identity, err = treeEvidenceIdentity(eval, in)
		if err != nil {
			return recorded, err
		}
	}
	err = e.store.WithTx(func(tx *store.Tx) error {
		var err error
		recorded, err = tx.Gates().RecordTree(store.TreeGateRecord{
			RunID: runID, GateType: gateType, Verdict: eval.Verdict, ReasonCodes: eval.ReasonCodes,
			ProjectVersionID: in.binding.ProjectVersionID, ScopeHash: in.binding.ScopeHash,
			CandidateSHA256: in.binding.CandidateSHA256, BindingGeneration: in.binding.Generation,
		})
		if err != nil {
			return err
		}
		payload, err := json.Marshal(treeGateReceipt{Gate: recorded, EvidenceHash: identity})
		if err != nil {
			return err
		}
		_, err = tx.AppendEvent(store.LifecycleEvent{RunID: sql.NullString{String: runID, Valid: true}, EventType: "tree_gate_evaluated", Payload: payload})
		return err
	})
	return recorded, err
}

// evaluateTree classifies every leaf through evaluateLeafEvidence, including
// adoption baselines and current verified evidence. `release` additionally
// requires a passing `verify` gate.
// It records nothing, so a read-only caller can ask the same question.
func (e *Engine) evaluateTree(runID, gateType string) (TreeEval, treeEvalInputs, error) {
	if gateType != "verify" && gateType != "release" {
		return TreeEval{}, treeEvalInputs{}, core.NewError("tree_gate_invalid", "goal.EvaluateTreeGate", "verify or release gate required")
	}
	in, err := e.treeEvalInputs(runID, "goal.EvaluateTreeGate")
	if err != nil {
		return TreeEval{}, treeEvalInputs{}, err
	}
	coverage, err := intenttree.ActiveAdoptionCoverage(in.dir)
	if err != nil {
		return TreeEval{}, treeEvalInputs{}, err
	}
	children := map[string][]intenttree.IndexEntry{}
	byID := map[string]intenttree.IndexEntry{}
	for _, en := range in.idx.Nodes {
		children[en.ParentID] = append(children[en.ParentID], en)
		byID[en.ID] = en
	}
	eval := TreeEval{RunID: runID, GateType: gateType, Leaves: []TreeLeafEvidence{}}
	var reasons []string
	source, sourceErr := intenttree.CaptureSourceHash(in.root)
	if sourceErr != nil || in.binding.CandidateSHA256 == "" || source != in.binding.CandidateSHA256 {
		reasons = append(reasons, "tree_candidate_mismatch")
	}
	contract, contractErr := intenttree.BuildScopedContract(in.dir, in.binding.NodeID, "")
	contractHash, _ := contract.Hash()
	n, nodeErr := intenttree.ReadNode(in.dir, in.binding.NodeID)
	fp, _ := intenttree.ContractFingerprint(n)
	scopeHash := contractHash
	if !metadataInvestigation(in.run.Metadata) {
		var native treeRunBinding
		if json.Unmarshal(in.run.Metadata, &native) == nil {
			scope, err := intenttree.ResolveFrozenScope(in.dir, native.Version, in.binding.NodeID, native.Scope.BaselineSnapshot)
			if err != nil {
				contractErr = err
			} else {
				scopeHash = scope.ScopeHash
			}
		}
	}
	if contractErr != nil || nodeErr != nil || fp != in.binding.ContractFingerprint || scopeHash != in.binding.ScopeHash || (in.binding.ScopeContractHash != "" && in.binding.ScopeContractHash != contractHash) {
		reasons = append(reasons, "tree_binding_contract_mismatch")
	}
	var baseline []string
	leaves := 0
	var walk func(string) error
	walk = func(id string) error {
		en, ok := byID[id]
		if !ok {
			reasons = append(reasons, "tree_node_missing:"+id)
			return nil
		}
		if en.Status == intenttree.StatusDeprecated {
			return nil
		}
		if en.Kind == intenttree.KindTouchpoint {
			leaves++
			category, err := e.evaluateLeafEvidence(in.root, in.dir, id, coverage)
			if err != nil {
				reasons = append(reasons, err.Error())
				eval.Leaves = append(eval.Leaves, TreeLeafEvidence{NodeID: id, Reason: err.Error()})
			} else {
				leaf := TreeLeafEvidence{NodeID: id, Category: category}
				if category == "" {
					leaf.Category = "current"
				}
				switch category {
				case "baseline":
					baseline = append(baseline, id)
				}
				eval.Leaves = append(eval.Leaves, leaf)
			}
		}
		for _, ch := range children[id] {
			if err := walk(ch.ID); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(in.binding.NodeID); err != nil {
		return TreeEval{}, in, err
	}
	if leaves == 0 {
		reasons = append(reasons, "tree_scope_no_leaf")
	}
	if gateType == "release" {
		if ok, reason := e.treeGatePasses(runID, "verify"); !ok {
			reasons = append(reasons, reason)
		}
	}
	eval.Verdict = "pass"
	if len(reasons) > 0 {
		eval.Verdict = "blocked"
		// de-duplicate
		seen := map[string]bool{}
		uniq := reasons[:0]
		for _, r := range reasons {
			if !seen[r] {
				seen[r] = true
				uniq = append(uniq, r)
			}
		}
		reasons = uniq
	}
	if eval.Verdict == "pass" && len(baseline) > 0 {
		sort.Strings(baseline)
		for _, id := range baseline {
			reasons = append(reasons, "baseline_accepted:"+id)
		}
	}
	eval.ReasonCodes = reasons
	return eval, in, nil
}

// evaluateLeafEvidence classifies how one leaf satisfies a tree gate:
//   - "baseline": active production adoption with an unchanged contract
//   - "": full current verification (verified/delivered + ValidateVerifiedDelivery
//     replaying the capture-delivery receipt)
//
// Regression sidecars are audit records, not trusted execution receipts.
// A changed contract invalidates the production baseline.
func (e *Engine) evaluateLeafEvidence(projectRoot, dir, nodeID string, coverage map[string]intenttree.AdoptionMember) (string, error) {
	n, err := intenttree.ReadNode(dir, nodeID)
	if err != nil {
		return "", errors.New("tree_leaf_unreadable:" + nodeID)
	}
	cf, cfErr := intenttree.ContractFingerprint(n)
	if m, ok := coverage[nodeID]; ok && cfErr == nil && cf == m.ContractFingerprint {
		return "baseline", nil // unchanged production behaviour
	}
	if n.Status != intenttree.StatusVerified && n.Status != intenttree.StatusDelivered {
		return "", errors.New("tree_leaf_unverified:" + nodeID)
	}
	if err := intenttree.ValidateVerifiedDelivery(e.store, projectRoot, dir, n); err != nil {
		return "", errors.New("tree_leaf_evidence_invalid:" + nodeID)
	}
	return "", nil
}
