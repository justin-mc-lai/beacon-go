package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"beacon-go/internal/core"
	"beacon-go/internal/orchestrator"
)

func newGoalBindCandidateCmd() *cobra.Command {
	var runID, scopeHash, by string
	var asJSON bool
	c := &cobra.Command{
		Use:   "bind-candidate",
		Short: "Bind implemented source to an active native run; invalidate prior gates and approvals",
		Long:  "After implementation, bind the current source before evaluating tree gates. Every call creates a new binding generation, invalidating all prior gates and release approvals. This does not verify evidence or approve release.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			eng, closeFn, err := goalEngine("")
			if err != nil {
				return err
			}
			defer closeFn()
			binding, err := eng.BindTreeCandidate(runID, scopeHash, by)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, binding)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "candidate bound for %s generation=%d candidate=%s; prior gates and approvals invalidated\n", runID, binding.Generation, binding.CandidateSHA256)
			return nil
		},
	}
	c.Flags().StringVar(&runID, "run-id", "", "active native goal run id (required)")
	c.Flags().StringVar(&scopeHash, "scope-hash", "", "expected frozen scope hash (required)")
	c.Flags().StringVar(&by, "by", "", "binding actor (required)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	for _, flag := range []string{"run-id", "scope-hash", "by"} {
		_ = c.MarkFlagRequired(flag)
	}
	return c
}

// newGoalTreeGateStatusCmd reads the newest tree gate of a run/type.
func newGoalTreeGateStatusCmd() *cobra.Command {
	var runID, gateType string
	var asJSON bool
	c := &cobra.Command{
		Use:   "status-tree",
		Short: "Read the newest tree gate verdict for a run",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			eng, closeFn, err := goalReadEngine()
			if err != nil {
				return err
			}
			defer closeFn()
			rec, err := eng.LatestTreeGate(runID, gateType)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, rec)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "gate %s %s %s generation=%d candidate=%s\n",
				rec.GateType, rec.Verdict, rec.RunID, rec.BindingGeneration, rec.CandidateSHA256)
			return nil
		},
	}
	c.Flags().StringVar(&runID, "run-id", "", "goal run id (required)")
	c.Flags().StringVar(&gateType, "type", "", "gate type: verify | release (required)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("run-id")
	_ = c.MarkFlagRequired("type")
	return c
}

// newGoalApproveReleaseCmd records an immutable human release approval bound to
// the run's current binding generation/scope/candidate.
func newGoalApproveReleaseCmd() *cobra.Command {
	var runID, approvedBy, evidenceSet string
	var asJSON bool
	c := &cobra.Command{
		Use:   "approve-release",
		Short: "Record an immutable human release approval bound to the current binding",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(approvedBy) == "" {
				return core.NewError(core.ReasonReleaseConfirmIDRequired, "goal approve-release", "the approving identity is required")
			}
			eng, closeFn, err := goalEngine("")
			if err != nil {
				return err
			}
			defer closeFn()
			rec, err := eng.RecordReleaseApproval(orchestrator.RecordReleaseApprovalOptions{
				RunID: runID, ApprovedBy: approvedBy, EvidenceSetHash: evidenceSet,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, rec)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "release approved by %s for %s generation=%d candidate=%s\n",
				rec.ApprovedBy, rec.RunID, rec.Generation, rec.CandidateSHA256)
			return nil
		},
	}
	c.Flags().StringVar(&runID, "run-id", "", "goal run id (required)")
	c.Flags().StringVar(&approvedBy, "approved-by", "", "approving human identity (required)")
	c.Flags().StringVar(&evidenceSet, "evidence-set-hash", "", "expected current evidence hash (optional; kernel computes and binds it)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("run-id")
	_ = c.MarkFlagRequired("approved-by")
	return c
}

// newGoalTreeGateEvaluateCmd evaluates a tree gate from real leaf evidence and
// records the verdict bound to the run's current binding.
func newGoalTreeGateEvaluateCmd() *cobra.Command {
	var runID, gateType, by string
	var asJSON bool
	c := &cobra.Command{
		Use:   "evaluate-tree",
		Short: "Evaluate a tree gate from leaf evidence and record the verdict",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if gateType != "verify" && gateType != "release" {
				return fail("tree_gate_invalid", "goal gate evaluate-tree", "--type must be verify or release")
			}
			eng, closeFn, err := goalEngine("")
			if err != nil {
				return err
			}
			defer closeFn()
			rec, err := eng.EvaluateTreeGate(runID, gateType, by)
			if err != nil {
				return err
			}
			if asJSON {
				if perr := printJSON(cmd, rec); perr != nil {
					return perr
				}
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "gate %s %s %s generation=%d reasons=%s\n",
					rec.GateType, rec.Verdict, rec.RunID, rec.BindingGeneration, strings.Join(rec.ReasonCodes, ","))
			}
			if rec.Verdict != "pass" {
				code := "tree_gate_blocked"
				if len(rec.ReasonCodes) > 0 {
					code = rec.ReasonCodes[0]
				}
				return fail(code, "goal gate evaluate-tree", "tree gate blocked")
			}
			return nil
		},
	}
	c.Flags().StringVar(&runID, "run-id", "", "goal run id (required)")
	c.Flags().StringVar(&gateType, "type", "", "gate type: verify | release (required)")
	c.Flags().StringVar(&by, "by", "", "evaluator identity (required)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("run-id")
	_ = c.MarkFlagRequired("type")
	_ = c.MarkFlagRequired("by")
	return c
}
