package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"beacon-go/internal/intenttree"
)

func newTruthAdoptCmd() *cobra.Command {
	var project, version, node, by, productionRef, limitations, supersedes, withdraw string
	var asJSON bool
	c := &cobra.Command{
		Use:   "adopt",
		Short: "Record an append-only production-adoption fact for a scope (does not verify or release)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openWriteStore()
			if err != nil {
				return err
			}
			defer st.Close()
			dir, _, idx, err := resolveTree(st, project, version)
			if err != nil {
				return err
			}
			rec, err := intenttree.BuildAdoption(dir, idx.Version, node, by, productionRef, limitations, supersedes, withdraw)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, rec)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "adopted %s scope=%s members=%d by=%s\n", rec.ID, rec.Scope, len(rec.Members), rec.DeclaredBy)
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default current)")
	c.Flags().StringVar(&node, "node", "", "scope node (empty = whole project)")
	c.Flags().StringVar(&by, "by", "", "declaring human identity (required)")
	c.Flags().StringVar(&productionRef, "production-ref", "", "production/deploy reference (optional)")
	c.Flags().StringVar(&limitations, "limitations", "", "known limitations (optional)")
	c.Flags().StringVar(&supersedes, "supersedes", "", "earlier adoption record this replaces")
	c.Flags().StringVar(&withdraw, "withdraw", "", "earlier adoption record this withdraws")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("by")
	return c
}

func newTruthAdoptionCmd() *cobra.Command {
	var project, version string
	var asJSON bool
	c := &cobra.Command{
		Use:   "adoption",
		Short: "List production-adoption records and the derived active coverage (read-only)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, exists, err := openReadStore()
			if err != nil {
				return err
			}
			if !exists {
				return fail("store_not_found", "truth adoption", "no runtime DB yet")
			}
			defer st.Close()
			dir, _, _, err := resolveTree(st, project, version)
			if err != nil {
				return err
			}
			recs, err := intenttree.ListAdoptions(dir)
			if err != nil {
				return err
			}
			coverage, err := intenttree.ActiveAdoptionCoverage(dir)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, map[string]any{"records": recs, "coverage": coverage})
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "records: %d\n", len(recs))
			for _, r := range recs {
				fmt.Fprintf(out, "  %s scope=%s members=%d by=%s\n", r.ID, r.Scope, len(r.Members), r.DeclaredBy)
			}
			fmt.Fprintf(out, "coverage: %d nodes\n", len(coverage))
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default current)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	return c
}
