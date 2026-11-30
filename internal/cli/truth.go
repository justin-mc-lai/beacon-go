// Truth commands (P4a): the truth ability's real command group,
// replacing the Phase 0 placeholder. The truth ability owns the
// feature-package lifecycle on disk + ledger: create (skeleton),
// freeze, change (gen-change), refreeze (gen-refreeze), and the
// read-only show/list views (which reuse the spine data path —
// ResolveFeature/ListFeatureContexts — plus the engine's package
// view assembly; no second query implementation lives here).
package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"beacon-go/internal/orchestrator"
	"beacon-go/internal/store"
)

func newTruthCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "truth",
		Short: "Truth ability: canonical tree + optional legacy requirement packages",
		Long: "Requirement truth is the canonical tree under\n" +
			"docs/beacon/<version>/tree/ (intent -> module -> feature -> touchpoint).\n" +
			"The old docs/beacon/<version>/features/<slug>/ packages remain readable\n" +
			"legacy evidence; their truth.md is not a second authority. create/freeze\n" +
			"operate on the legacy package surface and keep it compatible; the tree\n" +
			"commands (plan/tree/node) are the canonical path.",
	}
	c.AddCommand(
		newTruthCreateCmd(), newTruthFreezeCmd(false), newTruthFreezeCmd(true),
		newTruthBaselineCmd(), newTruthShowCmd(), newTruthListCmd(),
		newTruthAskCmd(), newTruthAnswerCmd(), newTruthQuestionsCmd(),
		newTruthIntentCmd(), newTruthConfirmCmd(), newTruthDriftCmd(), newTruthRebaseCmd(),
		// R2b (M16): the truth-map standalone face.
		newTruthMapCmd(),
		// R2d (M3/M4/M13/M14): intent decomposition, kernel
		// brainstorm questions, code2truth intake, revision reopen.
		newTruthBrainstormCmd(),
		newTruthCode2TruthCmd(), newTruthReopenCmd(),
		newTruthFSMCmd(),
		newTruthRolesCmd(),
		newTruthSemanticReviewCmd(),
		newTruthMigrateCmd(), newTruthTreeCmd(), newTruthNodeCmd(), newTruthSnapshotCmd(),
		newTruthAdoptCmd(), newTruthAdoptionCmd(), newTruthArchitectureCmd(), newTruthRegressionCmd(),
		newTruthFeatureCmd(),
	)
	hideAllBut(c, "create", "intent", "confirm", "freeze", "refreeze", "show", "tree", "node", "adopt", "adoption", "architecture", "regression")
	return c
}

func printTruthView(cmd *cobra.Command, v orchestrator.TruthPackageView, asJSON bool) error {
	if asJSON {
		return printJSON(cmd, v)
	}
	// AC-003: a bookkeeping failure (precheck event not written) is a
	// warning on stderr — the freeze outcome itself is unchanged.
	for _, w := range v.EventWarnings {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning:  %s\n", w)
	}
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "package:  %s (%s)\nstatus:   %s\n", v.Slug, v.Version, v.Status)
	fmt.Fprintf(out, "dir:      %s\n", v.PackageDir)
	if v.LifecycleStage != "" {
		fmt.Fprintf(out, "lifecycle: %s/%s\n", v.LifecycleStage, v.LifecycleStatus)
	}
	if v.BranchCheck != "" {
		line := "branch:   check=" + v.BranchCheck
		if v.BranchCheck != orchestrator.BranchCheckNotGit {
			line += fmt.Sprintf(" current=%s canonical=%s", v.CurrentBranch, v.CanonicalBranch)
		}
		fmt.Fprintln(out, line)
	}
	// qa-surface-e2e: the declared surface list is part of the frozen
	// contract, so `truth show` prints it. A legacy package says so
	// explicitly instead of printing an empty list.
	if v.SurfacesDeclared || len(v.Surfaces) > 0 {
		fmt.Fprintf(out, "surfaces: %s (strict=%t)\n", strings.Join(v.Surfaces, ","), v.SurfaceStrict)
	} else {
		fmt.Fprintln(out, "surfaces: undeclared (legacy)")
	}
	// restatement-gate: the signed restatement is part of what the
	// freeze checked, so `truth show` prints it. A legacy package with
	// no file prints nothing here.
	if v.Restatement != nil {
		fmt.Fprintf(out, "restatement: %s confirmed_by=%q matches=%t\n",
			v.Restatement.Path, v.Restatement.ConfirmedBy, v.Restatement.Matches)
	}
	for _, w := range v.Warnings {
		fmt.Fprintf(out, "warning:  %s\n", w)
	}
	if v.Frozen && v.BaselineStatus != "" {
		line := "baseline: " + v.BaselineStatus
		if v.BaselineCommit != "" {
			line += " commit=" + v.BaselineCommit
		}
		if v.BaselineRecorded {
			line += " (recorded)"
		}
		if v.BaselineAlready {
			line += " (already recorded)"
		}
		fmt.Fprintln(out, line)
	}
	if v.BaselineNote != "" {
		fmt.Fprintf(out, "note:     %s\n", v.BaselineNote)
	}
	if v.AlreadyFrozen {
		fmt.Fprintln(out, "note:     already frozen (idempotent)")
	}
	if v.ChangeID != "" {
		fmt.Fprintf(out, "change:   %s (%s)\n", v.ChangeID, v.ChangeDoc)
	}
	if len(v.PendingChangeIDs) > 0 {
		fmt.Fprintf(out, "pending:  %s\n", strings.Join(v.PendingChangeIDs, ", "))
	}
	if v.Blocked {
		fmt.Fprintf(out, "blocked:  %s\n", strings.Join(v.BlockReasons, ", "))
		for _, f := range v.Findings {
			loc := f.File
			if f.Line > 0 {
				loc = fmt.Sprintf("%s:%d", f.File, f.Line)
			}
			fmt.Fprintf(out, "  [%-28s] %s — %s\n", f.Kind, loc, f.Detail)
		}
	}
	return nil
}

func newTruthCreateCmd() *cobra.Command {
	var project, version, slug string
	var asJSON, sdd bool
	c := &cobra.Command{
		Use:   "create",
		Short: "Create a draft feature package (four-piece or SDD two-file skeleton)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openWriteStore()
			if err != nil {
				return err
			}
			defer st.Close()
			if err := refuseLegacyPackageWrite(st, project, version, "truth create"); err != nil {
				return err
			}
			eng := orchestrator.NewEngine(st)
			var v orchestrator.TruthPackageView
			if sdd {
				v, err = eng.CreateTruthPackageSDD(project, version, slug)
			} else {
				v, err = eng.CreateTruthPackage(project, version, slug)
			}
			if err != nil {
				return err
			}
			if err := autoLinkTruthNode(st, v.ProjectRoot, v.Version, v.Slug, v.TruthPath); err != nil {
				return err
			}
			return printTruthView(cmd, v, asJSON)
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root path (must be registered)")
	c.Flags().StringVar(&version, "version", "", "docs version (default: the project's current version)")
	c.Flags().StringVar(&slug, "slug", "", "feature package slug (required)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	c.Flags().BoolVar(&sdd, "sdd", false, "create the SDD two-file package (truth.md + tasks.md)")
	_ = c.MarkFlagRequired("slug")
	return c
}

// newTruthFreezeCmd builds freeze (refreeze=false) and refreeze
// (refreeze=true): the same precheck + write path in the engine.
func newTruthFreezeCmd(refreeze bool) *cobra.Command {
	var project, feature, version, by string
	var asJSON, acceptCurrent bool
	use, short := "freeze", "Freeze a draft package (completeness + integrity precheck, then status: frozen)"
	if refreeze {
		use, short = "refreeze", "Refreeze a change-pending package, closing its pending change(s)"
	}
	c := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openWriteStore()
			if err != nil {
				return err
			}
			defer st.Close()
			if err := refuseLegacyPackageWrite(st, project, version, "truth "+use); err != nil {
				return err
			}
			ctx, err := resolveGateFeature(st, project, feature, version)
			if err != nil {
				return err
			}
			eng := orchestrator.NewEngine(st)
			var v orchestrator.TruthPackageView
			if refreeze {
				v, err = eng.RefreezeTruthPackageAcceptCurrent(ctx, by, acceptCurrent)
			} else {
				v, err = eng.FreezeTruthPackage(ctx, by)
			}
			if v.Slug != "" {
				if lerr := autoLinkTruthNode(st, v.ProjectRoot, v.Version, v.Slug, v.TruthPath); lerr != nil {
					return lerr
				}
				if perr := printTruthView(cmd, v, asJSON); perr != nil {
					return perr
				}
			}
			return err
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root path")
	c.Flags().StringVar(&feature, "feature", "", "feature slug (required)")
	c.Flags().StringVar(&version, "version", "", "docs version filter")
	c.Flags().StringVar(&by, "by", "cli", "actor identity (recorded on the trail + the integrity evaluation)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	c.Flags().BoolVar(&acceptCurrent, "accept-current", false, "refreeze: close the change when no base fingerprint is on record (explicit owner acknowledgement)")
	_ = c.MarkFlagRequired("feature")
	return c
}

func newTruthChangeCmd() *cobra.Command {
	var project, feature, version, summary, by string
	var asJSON, cancelChange, acceptCurrent bool
	c := &cobra.Command{
		Use:   "legacy",
		Short: "Legacy: register a change against a frozen feature package (tree-first: prefer `change request`)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if acceptCurrent && !cancelChange {
				return fmt.Errorf("--accept-current only applies with --cancel")
			}
			st, err := openWriteStore()
			if err != nil {
				return err
			}
			defer st.Close()
			if err := refuseLegacyPackageWrite(st, project, version, "change legacy"); err != nil {
				return err
			}
			ctx, err := resolveGateFeature(st, project, feature, version)
			if err != nil {
				return err
			}
			eng := orchestrator.NewEngine(st)
			if cancelChange {
				v, err := eng.CancelTruthChange(ctx, by, acceptCurrent)
				if v.Slug != "" {
					if perr := printTruthView(cmd, v, asJSON); perr != nil {
						return perr
					}
				}
				return err
			}
			v, err := eng.RequestTruthChange(ctx, summary, by)
			if v.Slug != "" {
				if lerr := autoLinkTruthNode(st, v.ProjectRoot, v.Version, v.Slug, v.TruthPath); lerr != nil {
					return lerr
				}
				if perr := printTruthView(cmd, v, asJSON); perr != nil {
					return perr
				}
			}
			return err
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root path")
	c.Flags().StringVar(&feature, "feature", "", "feature slug (required)")
	c.Flags().StringVar(&version, "version", "", "docs version filter")
	c.Flags().StringVar(&summary, "summary", "", "what the change is (required)")
	c.Flags().StringVar(&by, "by", "cli", "who requests the change")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	c.Flags().BoolVar(&cancelChange, "cancel", false, "cancel the pending change when its body never moved (returns the package to frozen)")
	c.Flags().BoolVar(&acceptCurrent, "accept-current", false, "with --cancel: proceed when the change record has no base fingerprint")
	_ = c.MarkFlagRequired("feature")
	return c
}

// newTruthBaselineCmd is `truth baseline` (S1, AC-139): verify
// the frozen body's commit state on the canonical branch and
// record the baseline (baseline_commit + body sha) on the trail.
// Freeze attempts the same recording in passing when the body is
// already committed; this command is the explicit path after the
// author commits. Idempotent.
func newTruthBaselineCmd() *cobra.Command {
	var project, feature, version, by string
	var asJSON bool
	c := &cobra.Command{
		Use:   "baseline",
		Short: "Record the committed baseline of a frozen package (AC-139: frozen becomes consumable once committed on the canonical branch)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openWriteStore()
			if err != nil {
				return err
			}
			defer st.Close()
			if err := refuseLegacyPackageWrite(st, project, version, "truth baseline"); err != nil {
				return err
			}
			ctx, err := resolveGateFeature(st, project, feature, version)
			if err != nil {
				return err
			}
			eng := orchestrator.NewEngine(st)
			v, err := eng.BaselineTruth(ctx, by)
			if v.Slug != "" {
				if lerr := autoLinkTruthNode(st, v.ProjectRoot, v.Version, v.Slug, v.TruthPath); lerr != nil {
					return lerr
				}
				if perr := printTruthView(cmd, v, asJSON); perr != nil {
					return perr
				}
			}
			return err
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root path")
	c.Flags().StringVar(&feature, "feature", "", "feature slug (required)")
	c.Flags().StringVar(&version, "version", "", "docs version filter")
	c.Flags().StringVar(&by, "by", "cli", "actor identity (recorded on the trail)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("feature")
	return c
}

func newTruthShowCmd() *cobra.Command {
	var project, feature, version string
	var asJSON bool
	c := &cobra.Command{
		Use:   "show",
		Short: "Show one package's state (read-only; data via the spine feature contexts)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, exists, err := openReadStore()
			if err != nil {
				return err
			}
			if !exists {
				return fail(ReasonFeatureNotFound, "truth show", "no runtime DB yet, feature not found: "+feature)
			}
			defer st.Close()
			ctx, err := resolveGateFeature(st, project, feature, version)
			if err != nil {
				return err
			}
			eng := orchestrator.NewEngine(st)
			v, err := eng.TruthPackage(ctx)
			if err != nil {
				return err
			}
			return printTruthView(cmd, v, asJSON)
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root path")
	c.Flags().StringVar(&feature, "feature", "", "feature slug (required)")
	c.Flags().StringVar(&version, "version", "", "docs version filter")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("feature")
	return c
}

func newTruthListCmd() *cobra.Command {
	var project string
	var asJSON bool
	c := &cobra.Command{
		Use:   "list",
		Short: "List feature packages (read-only; optionally of one project)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, exists, err := openReadStore()
			if err != nil {
				return err
			}
			if !exists {
				if asJSON {
					return printJSON(cmd, map[string]any{"features": []orchestrator.TruthPackageView{}})
				}
				fmt.Fprintln(cmd.OutOrStdout(), "no packages")
				return nil
			}
			defer st.Close()
			root := ""
			if project != "" {
				root = store.ResolveRootPath(project)
			}
			ctxs, err := st.ListFeatureContexts(root)
			if err != nil {
				return err
			}
			eng := orchestrator.NewEngine(st)
			views := []orchestrator.TruthPackageView{}
			for _, ctx := range ctxs {
				v, err := eng.TruthPackage(ctx)
				if err != nil {
					return err
				}
				views = append(views, v)
			}
			if asJSON {
				return printJSON(cmd, map[string]any{"features": views})
			}
			if len(views) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no packages")
				return nil
			}
			for _, v := range views {
				fmt.Fprintf(cmd.OutOrStdout(), "%-42s %-8s %s/%s\n", v.Slug, v.Version, v.Status, v.LifecycleStage)
			}
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", "", "project root path (default: all projects)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	return c
}
