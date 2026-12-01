package orchestrator

import (
	"database/sql"
	"errors"
	"strings"

	"beacon-go/internal/intenttree"
	"beacon-go/internal/store"
)

// RecoverySchema stamps the read-only recovery view (#59).
const RecoverySchema = "beacon-goal-recovery.v1"

// Recovery action names. They are hints for the host, not a scheduler.
const (
	RecoverySatisfyEvidence = "satisfy_evidence"
	RecoveryEvaluateGate    = "evaluate_gate"
	RecoveryWaitForHuman    = "wait_for_human"
	RecoveryComplete        = "complete"
	RecoveryNone            = "none"
)

// RecoveryNode is the bound requirement node as it stands now.
type RecoveryNode struct {
	ID                  string `json:"id"`
	Kind                string `json:"kind"`
	Title               string `json:"title"`
	Path                string `json:"path"`
	Status              string `json:"status"`
	ContractFingerprint string `json:"contract_fingerprint"`
}

// RecoveryBinding identifies the frozen scope this run is bound to.
type RecoveryBinding struct {
	Generation          int    `json:"generation"`
	NodeID              string `json:"node_id"`
	ScopeHash           string `json:"scope_hash"`
	ContractFingerprint string `json:"contract_fingerprint"`
}

// RecoveryRepo is the real working tree, not a claim about it. Known=false means
// the kernel could not read git and says so instead of guessing.
type RecoveryRepo struct {
	Root   string `json:"root,omitempty"`
	Head   string `json:"head,omitempty"`
	Dirty  bool   `json:"dirty"`
	Known  bool   `json:"known"`
	Reason string `json:"reason,omitempty"`
}

// RecoveryGate is one recorded tree gate plus whether it still binds.
type RecoveryGate struct {
	GateType    string   `json:"gate_type"`
	Present     bool     `json:"present"`
	Verdict     string   `json:"verdict,omitempty"`
	ReasonCodes []string `json:"reason_codes,omitempty"`
	Current     bool     `json:"current"`
}

// RecoveryApproval reports a human release approval and whether it still binds.
type RecoveryApproval struct {
	Present        bool   `json:"present"`
	ApprovedBy     string `json:"approved_by,omitempty"`
	MatchesBinding bool   `json:"matches_binding"`
}

// RecoveryNext is the safe next step. SafeToRetry says whether repeating it
// cannot re-run a side effect.
type RecoveryNext struct {
	Action      string `json:"action"`
	Reason      string `json:"reason,omitempty"`
	SafeToRetry bool   `json:"safe_to_retry"`
}

// Recovery composes the stored run facts with the real tree and working tree.
// Read-only: it records no gate, clears no block and consumes no interrupt.
// Expired evidence is reported, never silently dropped, because a stale pass is
// the dangerous case.
type Recovery struct {
	Schema   string           `json:"schema"`
	Run      RunView          `json:"run"`
	Binding  RecoveryBinding  `json:"binding"`
	Node     *RecoveryNode    `json:"node,omitempty"`
	Repo     RecoveryRepo     `json:"repo"`
	Evidence TreeEval         `json:"evidence"`
	Gates    []RecoveryGate   `json:"gates"`
	Approval RecoveryApproval `json:"approval"`
	Next     RecoveryNext     `json:"next"`
}

// Recovery builds the recovery view for one tree run.
func (e *Engine) Recovery(runID string) (Recovery, error) {
	in, err := e.treeEvalInputs(runID, "goal.Recovery")
	if err != nil {
		return Recovery{}, err
	}
	view, err := e.treeRunView(in.run)
	if err != nil {
		return Recovery{}, err
	}
	rec := Recovery{Schema: RecoverySchema, Run: view}
	rec.Binding = RecoveryBinding{
		Generation: in.binding.Generation, NodeID: in.binding.NodeID,
		ScopeHash: in.binding.ScopeHash, ContractFingerprint: in.binding.ContractFingerprint,
	}
	if n, nerr := intenttree.ReadNode(in.dir, in.binding.NodeID); nerr == nil {
		fp, _ := intenttree.ContractFingerprint(n)
		rec.Node = &RecoveryNode{
			ID: n.ID, Kind: string(n.Kind), Title: n.Title, Path: n.Path,
			Status: string(n.Status), ContractFingerprint: fp,
		}
	}
	rec.Repo = recoveryRepo(in.root)
	eval, _, err := e.evaluateTree(runID, "verify")
	if err != nil {
		return Recovery{}, err
	}
	rec.Evidence = eval
	for _, gateType := range []string{"verify", "release"} {
		gate := RecoveryGate{GateType: gateType}
		if stored, gerr := e.store.Gates().LatestTree(runID, gateType); gerr == nil {
			gate.Present = true
			gate.Verdict = stored.Verdict
			gate.ReasonCodes = stored.ReasonCodes
		} else if !errors.Is(gerr, sql.ErrNoRows) {
			return Recovery{}, gerr
		}
		gate.Current, _ = e.treeGatePasses(runID, gateType)
		rec.Gates = append(rec.Gates, gate)
	}
	rec.Approval = e.recoveryApproval(in.binding)
	rec.Next = recoveryNext(view, rec)
	return rec, nil
}

func recoveryRepo(root string) RecoveryRepo {
	repo := RecoveryRepo{Root: root}
	head, err := qaGit(root, "rev-parse", "HEAD")
	if err != nil {
		repo.Reason = "git HEAD unreadable; working tree state is unknown"
		return repo
	}
	status, serr := qaGit(root, "status", "--porcelain")
	if serr != nil {
		repo.Reason = "git status unreadable; working tree state is unknown"
		return repo
	}
	repo.Head = strings.TrimSpace(head)
	repo.Dirty = strings.TrimSpace(status) != ""
	repo.Known = true
	return repo
}

func (e *Engine) recoveryApproval(binding store.RunBinding) RecoveryApproval {
	approval, err := e.store.ReleaseApprovals().Latest(binding.RunID)
	if errors.Is(err, sql.ErrNoRows) {
		return RecoveryApproval{}
	}
	if err != nil {
		return RecoveryApproval{}
	}
	eval, in, evalErr := e.evaluateTree(binding.RunID, "release")
	identity := ""
	var hashErr error
	if evalErr == nil {
		identity, hashErr = treeEvidenceIdentity(eval, in)
	}
	return RecoveryApproval{
		Present: true, ApprovedBy: approval.ApprovedBy,
		MatchesBinding: approval.Generation == binding.Generation &&
			approval.ScopeHash == binding.ScopeHash &&
			approval.CandidateSHA256 == binding.CandidateSHA256 &&
			approval.ProjectVersionID == binding.ProjectVersionID &&
			evalErr == nil && hashErr == nil && eval.Verdict == "pass" &&
			approval.EvidenceSetHash != "" && approval.EvidenceSetHash == identity,
	}
}

func recoveryNext(view RunView, rec Recovery) RecoveryNext {
	pass := func(gateType string) bool {
		for _, g := range rec.Gates {
			if g.GateType == gateType {
				return g.Current
			}
		}
		return false
	}
	switch {
	case view.Status == "completed":
		return RecoveryNext{Action: RecoveryNone, Reason: "run is already completed", SafeToRetry: true}
	case rec.Evidence.Verdict != "pass":
		reason := "leaf evidence is missing, stale or invalid; inspect prior execution before retrying side effects"
		if len(rec.Evidence.ReasonCodes) > 0 {
			reason = rec.Evidence.ReasonCodes[0]
		}
		return RecoveryNext{Action: RecoverySatisfyEvidence, Reason: reason}
	case view.CurrentStage == StageRelease && pass("release") && rec.Approval.Present && rec.Approval.MatchesBinding:
		return RecoveryNext{Action: RecoveryComplete, Reason: "release gate and approval still bind"}
	case view.CurrentStage == StageRelease && pass("release"):
		return RecoveryNext{Action: RecoveryWaitForHuman, Reason: "human release approval is required"}
	case !pass("verify"):
		return RecoveryNext{Action: RecoveryEvaluateGate, Reason: "evidence holds but no current verify gate", SafeToRetry: true}
	case view.CurrentStage == StageRelease && !pass("release"):
		return RecoveryNext{Action: RecoveryEvaluateGate, Reason: "release gate is missing or stale", SafeToRetry: true}
	case view.CurrentStage == StageQA || view.CurrentStage == StageImplement:
		return RecoveryNext{Action: RecoveryEvaluateGate, Reason: "advance needs the current gate", SafeToRetry: true}
	default:
		return RecoveryNext{Action: RecoveryNone, Reason: "nothing pending on the kernel side", SafeToRetry: true}
	}
}
