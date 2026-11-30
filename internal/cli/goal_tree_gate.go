package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"beacon-go/internal/core"
	"beacon-go/internal/orchestrator"
)

// newGoalTreeGateRecordCmd records a host-attested tree gate verdict bound to
// the run's current binding generation/scope/candidate.
func newGoalTreeGateRecordCmd() *cobra.Command {
	var runID, gateType, verdict, by string
	var reasons []string
	var asJSON bool
	c := &cobra.Command{
		Use:   "record-tree",
		Short: "Record a tree gate verdict bound to the run's current binding",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if gateType != "verify" && gateType != "release" {
				return fail("tree_gate_invalid", "goal gate record-tree", "--type must be verify or release")
			}
			eng, closeFn, err := goalEngine("")
			if err != nil {
				return err
			}
			defer closeFn()
			rec, err := eng.RecordTreeGate(orchestrator.RecordTreeGateOptions{
				RunID: runID, GateType: gateType, Verdict: verdict, ReasonCodes: reasons, By: by,
			})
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
	c.Flags().StringVar(&verdict, "verdict", "", "pass | blocked (required)")
	c.Flags().StringSliceVar(&reasons, "reason", nil, "blocked reason code (repeatable)")
	c.Flags().StringVar(&by, "by", "", "recorder identity (required)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("run-id")
	_ = c.MarkFlagRequired("type")
	_ = c.MarkFlagRequired("verdict")
	_ = c.MarkFlagRequired("by")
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
	c.Flags().StringVar(&evidenceSet, "evidence-set-hash", "", "hash of the accepted evidence set (optional)")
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
