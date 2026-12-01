// verify map (#56 B): lint a host-produced verification map against the
// canonical intent tree. Read-only. The map is a derived projection; it never
// becomes a requirement authority and no gate consumes the lint result.
package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"beacon-go/internal/verifymap"
)

func newVerifyMapCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "map",
		Short: "Verification-map projection: lint a map against the canonical tree",
	}
	c.AddCommand(newVerifyMapLintCmd(), newVerifyMapPlanCmd(), newVerifyMapRecordCmd())
	return c
}

func newVerifyMapPlanCmd() *cobra.Command {
	var project, version, mapPath, outPath string
	var asJSON bool
	c := &cobra.Command{
		Use:   "plan",
		Short: "List the leaves that still need a verification entry (host work orders)",
		Long: "Emit one work order per touchpoint that has no map entry, or whose entry\n" +
			"predates the current requirement contract. A missing map is valid: every\n" +
			"touchpoint is then unplanned. Nothing is executed and no gate reads this.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, projRoot, idx, err := resolveTreeRead(project, version, "verify map plan")
			if err != nil {
				return err
			}
			path := mapPath
			var loaded *verifymap.Map
			if path == "" {
				path = verifymap.Path(projRoot, idx.Version)
			}
			if m, lerr := verifymap.Load(path); lerr == nil {
				loaded = &m
			} else if mapPath != "" || !os.IsNotExist(lerr) {
				return fail(verifymap.ReasonEntryInvalid, "verify map plan", lerr.Error()+" ("+path+")")
			}
			doc, err := verifymap.Plan(dir, loaded)
			if err != nil {
				return err
			}
			if outPath != "" {
				raw, merr := json.MarshalIndent(doc, "", "  ")
				if merr != nil {
					return merr
				}
				if err := os.WriteFile(outPath, append(raw, '\n'), 0o644); err != nil {
					return err
				}
			}
			if asJSON {
				return printJSON(cmd, doc)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "verify map plan: %s (%d orders, %d/%d touchpoints covered)\n",
				doc.State, len(doc.Orders), doc.CoveredTouchpoints, doc.Touchpoints)
			for _, o := range doc.Orders {
				fmt.Fprintf(out, "  %-13s %s  %s\n", o.Reason, o.NodeID, o.Path)
			}
			if outPath != "" {
				fmt.Fprintf(out, "wrote %s\n", outPath)
			}
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default: current)")
	c.Flags().StringVar(&mapPath, "map", "", "map file (default <version>/verifymap/map.json)")
	c.Flags().StringVar(&outPath, "out", "", "write the work orders as JSON")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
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

func newVerifyMapRecordCmd() *cobra.Command {
	var project, version, mapPath, entryPath, outPath string
	var asJSON bool
	c := &cobra.Command{
		Use:   "record",
		Short: "Validate one static recipe and stamp only that entry's contract source",
		Long: "Validate a candidate entry against the canonical tree, replace the same\n" +
			"node's existing entry, and stamp only that entry's contract source. Feature\n" +
			"entries require explicit covered_touchpoints. Retained entries keep their\n" +
			"source and may remain stale. Legacy entries require explicit re-recording.\n" +
			"Invalid or orphan merges are rejected without writing. Re-record legacy\n" +
			"features with authored covered_touchpoints before retaining them.\n" +
			"This records a static recipe, not a live run or proof. Nothing is written\n" +
			"unless --out is given. No gate consumes this map.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, projRoot, idx, err := resolveTreeRead(project, version, "verify map record")
			if err != nil {
				return err
			}
			entry, err := verifymap.LoadEntry(entryPath)
			if err != nil {
				return err
			}
			path := mapPath
			var current *verifymap.Map
			if path == "" {
				path = verifymap.Path(projRoot, idx.Version)
			}
			if m, lerr := verifymap.Load(path); lerr == nil {
				current = &m
			} else if mapPath != "" || !os.IsNotExist(lerr) {
				return fail(verifymap.ReasonEntryInvalid, "verify map record", lerr.Error()+" ("+path+")")
			}
			res, err := verifymap.Record(projRoot, dir, current, entry)
			if err != nil {
				return err
			}
			if outPath != "" {
				raw, merr := json.MarshalIndent(res.Map, "", "  ")
				if merr != nil {
					return merr
				}
				if err := os.WriteFile(outPath, append(raw, '\n'), 0o644); err != nil {
					return err
				}
			}
			if asJSON {
				return printJSON(cmd, res)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "verify map record: %s (%d entries, %d/%d touchpoints covered)\n",
				res.Report.State, len(res.Map.Entries), res.Report.Covered, res.Report.Touchpoints)
			fmt.Fprintf(out, "derived_from: %s\n", shortHash(res.Map.DerivedFrom))
			for _, f := range res.Report.Findings {
				fmt.Fprintf(out, "  %s %s\n", f.Code, f.Detail)
			}
			if outPath != "" {
				fmt.Fprintf(out, "wrote %s\n", outPath)
			} else {
				fmt.Fprintln(out, "no file written; pass --out <map.json> to persist")
			}
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default: current)")
	c.Flags().StringVar(&entryPath, "entry", "", "candidate entry JSON (required)")
	c.Flags().StringVar(&mapPath, "map", "", "existing map file (default <version>/verifymap/map.json)")
	c.Flags().StringVar(&outPath, "out", "", "write the folded map here")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("entry")
	return c
}

func shortHash(h string) string {
	if len(h) <= 12 {
		return h
	}
	return strings.TrimSpace(h[:12])
}
