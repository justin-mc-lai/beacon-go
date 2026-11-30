package orchestrator

import (
	"context"
	"encoding/json"
	"strings"

	"beacon-go/internal/core"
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
	bound := info.BindingGeneration > 0 || (info.ContractFingerprint != "" && info.ScopeHash != "")
	st := TreeRunState{
		RunID: run.ID, Stage: stage, NextStage: treeNextStage(stage), Bound: bound,
		BindingGeneration: info.BindingGeneration, RuntimeRevision: info.RuntimeRevision,
	}
	st.Ready, st.Missing, st.ReasonCode = treeAdvanceGate(st)
	return info, st, nil
}

// treeAdvanceGate decides whether the current stage may advance. Implementing
// and verifying need a bound contract; the verify and release gates themselves
// are T3c (formal evidence + human approval), so advancing INTO them is
// refused here with a precise reason rather than the old blanket rejection.
func treeAdvanceGate(st TreeRunState) (bool, []string, string) {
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
		return false, []string{"tree_verify_gate_not_supported"}, "tree_verify_gate_not_supported"
	case StageRelease:
		return false, []string{"tree_release_gate_not_supported"}, "tree_release_gate_not_supported"
	default:
		return false, []string{"tree_stage_unknown"}, "tree_stage_unknown"
	}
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
	v := RunView{
		RunID: run.ID, TreeNodeID: run.NodeID, TreeScopeHash: run.ScopeHash,
		Status: "running", RunStatus: run.Status.String(), CurrentStage: st.Stage,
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
	return e.treeRunView(run)
}
