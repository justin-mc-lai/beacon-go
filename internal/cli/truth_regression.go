package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"beacon-go/internal/intenttree"
)

func newTruthRegressionCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "regression",
		Short: "Current-regression evidence for unchanged contracts (record/list)",
	}
	c.AddCommand(newTruthRegressionRecordCmd(), newTruthRegressionListCmd())
	return c
}

func newTruthRegressionRecordCmd() *cobra.Command {
	var project, version, node, artifact, by string
	var asJSON bool
	c := &cobra.Command{
		Use:   "record",
		Short: "Record current-regression evidence bound to a frozen node's contract",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openWriteStore()
			if err != nil {
				return err
			}
			defer st.Close()
			dir, projRoot, idx, err := resolveTree(st, project, version)
			if err != nil {
				return err
			}
			rec, err := intenttree.BuildRegression(projRoot, dir, idx.Version, node, artifact, by)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, rec)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "regression %s node=%s by=%s\n", rec.ID, rec.NodeID, rec.RecordedBy)
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default current)")
	c.Flags().StringVar(&node, "node", "", "frozen-or-later node (required)")
	c.Flags().StringVar(&artifact, "artifact", "", "regression artifact path inside the project (required)")
	c.Flags().StringVar(&by, "by", "", "recorder identity (required)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("node")
	_ = c.MarkFlagRequired("artifact")
	_ = c.MarkFlagRequired("by")
	return c
}

func newTruthRegressionListCmd() *cobra.Command {
	var project, version string
	var asJSON bool
	c := &cobra.Command{
		Use:   "list",
		Short: "List current-regression records and the latest per node (read-only)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, exists, err := openReadStore()
			if err != nil {
				return err
			}
			if !exists {
				return fail("store_not_found", "truth regression list", "no runtime DB yet")
			}
			defer st.Close()
			dir, _, _, err := resolveTree(st, project, version)
			if err != nil {
				return err
			}
			recs, err := intenttree.ListRegressions(dir)
			if err != nil {
				return err
			}
			active, err := intenttree.ActiveRegressionCoverage(dir)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, map[string]any{"records": recs, "active": active})
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "records: %d\n", len(recs))
			for _, r := range recs {
				fmt.Fprintf(out, "  %s node=%s by=%s\n", r.ID, r.NodeID, r.RecordedBy)
			}
			fmt.Fprintf(out, "active nodes: %d\n", len(active))
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default current)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	return c
}
