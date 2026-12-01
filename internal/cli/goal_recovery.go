// goal recovery (#59): the read-only recovery view. It composes stored run
// facts with the real tree and working tree and says what is still true.
// `goal recover` is the acting entry that clears a blocker; this one changes
// nothing.
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newGoalRecoveryCmd() *cobra.Command {
	var runID string
	var asJSON bool
	c := &cobra.Command{
		Use:   "recovery",
		Short: "Read-only recovery view: stage, binding, real repo state, evidence validity, next step",
		Long: "Rebuild delivery context after an interruption without trusting a stale\n" +
			"self-report: the bound scope, the node's current contract, the real git HEAD\n" +
			"and dirty state, which leaf evidence still holds, the recorded gates, any\n" +
			"human approval, and the safe next step. It records nothing and is not\n" +
			"`goal recover`, which clears a blocker.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			eng, closeFn, err := goalReadEngine()
			if err != nil {
				return err
			}
			defer closeFn()
			rec, err := eng.Recovery(runID)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, rec)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "run:      %s (%s, generation %d)\n", rec.Run.RunID, rec.Run.CurrentStage, rec.Binding.Generation)
			if rec.Run.Blocked {
				fmt.Fprintf(out, "blocked:  %s\n", rec.Run.ReasonCode)
			}
			if rec.Node != nil {
				fmt.Fprintf(out, "node:     %s %s (%s)\n", rec.Node.ID, rec.Node.Title, rec.Node.Status)
			}
			fmt.Fprintf(out, "binding:  %s\n", rec.Binding.NodeID)
			if rec.Repo.Known {
				dirty := "clean"
				if rec.Repo.Dirty {
					dirty = "dirty"
				}
				fmt.Fprintf(out, "repo:     %s (%s)\n", shortHash(rec.Repo.Head), dirty)
			} else {
				fmt.Fprintf(out, "repo:     unknown (%s)\n", rec.Repo.Reason)
			}
			fmt.Fprintf(out, "evidence: %s\n", rec.Evidence.Verdict)
			for _, leaf := range rec.Evidence.Leaves {
				if leaf.Reason != "" {
					fmt.Fprintf(out, "  %s %s\n", leaf.NodeID, leaf.Reason)
					continue
				}
				fmt.Fprintf(out, "  %s %s\n", leaf.NodeID, leaf.Category)
			}
			for _, g := range rec.Gates {
				state := "absent"
				if g.Present {
					state = g.Verdict
				}
				if g.Current {
					state += " (current)"
				}
				fmt.Fprintf(out, "gate %-8s %s\n", g.GateType, state)
			}
			if rec.Approval.Present {
				fmt.Fprintf(out, "approval: %s (binds=%v)\n", rec.Approval.ApprovedBy, rec.Approval.MatchesBinding)
			} else {
				fmt.Fprintln(out, "approval: none")
			}
			fmt.Fprintf(out, "next:     %s\n", rec.Next.Action)
			if rec.Next.Reason != "" {
				fmt.Fprintf(out, "          %s\n", rec.Next.Reason)
			}
			return nil
		},
	}
	c.Flags().StringVar(&runID, "run-id", "", "goal run id (required)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("run-id")
	return c
}
