// verify map (#56 B): lint a host-produced verification map against the
// canonical intent tree. Read-only. The map is a derived projection; it never
// becomes a requirement authority and no gate consumes the lint result.
package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"beacon-go/internal/verifymap"
)

func newVerifyMapCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "map",
		Short: "Verification-map projection: lint a map against the canonical tree",
	}
	c.AddCommand(newVerifyMapLintCmd())
	return c
}

func newVerifyMapLintCmd() *cobra.Command {
	var project, version, mapPath string
	var asJSON, strict bool
	c := &cobra.Command{
		Use:   "lint",
		Short: "Lint a verification map: node identity, drive steps, evidence paths, coverage, derivation",
		Long: "Check a host-produced verification map against the canonical tree.\n" +
			"Structural damage fails the command. Coverage gaps and a stale derivation\n" +
			"are reported as state so an in-flight map stays usable; --strict turns any\n" +
			"non in_sync state into an error. Nothing is written and no gate reads this.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, projRoot, idx, err := resolveTreeRead(project, version, "verify map lint")
			if err != nil {
				return err
			}
			path := mapPath
			if path == "" {
				path = verifymap.Path(projRoot, idx.Version)
			}
			m, err := verifymap.Load(path)
			if err != nil {
				return fail(verifymap.ReasonEntryInvalid, "verify map lint", err.Error()+" ("+path+")")
			}
			rep, err := verifymap.Lint(projRoot, dir, m)
			if err != nil {
				return err
			}
			verifymap.SortFindings(rep.Findings)
			if asJSON {
				if perr := printJSON(cmd, rep); perr != nil {
					return perr
				}
			} else {
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "verify map: %s (%d entries, %d/%d touchpoints covered)\n",
					rep.State, rep.Entries, rep.Covered, rep.Touchpoints)
				fmt.Fprintf(out, "map:   %s\n", path)
				fmt.Fprintf(out, "from:  %s\n", shortHash(rep.DerivedFrom))
				fmt.Fprintf(out, "tree:  %s\n", shortHash(rep.Current))
				for _, f := range rep.Findings {
					if f.NodeID == "" {
						fmt.Fprintf(out, "  %s %s\n", f.Code, f.Detail)
						continue
					}
					fmt.Fprintf(out, "  %s %s: %s\n", f.Code, f.NodeID, f.Detail)
				}
			}
			switch {
			case rep.State == verifymap.StateInvalid || rep.State == verifymap.StateOrphan:
				code := verifymap.ReasonEntryInvalid
				if len(rep.Findings) > 0 {
					code = rep.Findings[0].Code
				}
				return fail(code, "verify map lint", "verification map is "+rep.State)
			case strict && rep.State != verifymap.StateInSync:
				return fail(verifymap.ReasonDerivedStale, "verify map lint", "verification map is "+rep.State)
			}
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default: current)")
	c.Flags().StringVar(&mapPath, "map", "", "map file (default <version>/verifymap/map.json)")
	c.Flags().BoolVar(&strict, "strict", false, "fail on any state other than in_sync")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	return c
}

func shortHash(h string) string {
	if len(h) <= 12 {
		return h
	}
	return strings.TrimSpace(h[:12])
}
