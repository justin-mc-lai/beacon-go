package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"beacon-go/internal/orchestrator"
	"beacon-go/internal/store"
)

func newPlanInitializeCmd() *cobra.Command {
	var project, version, feature, target, archFile, by, adoptNode string
	var adopt, force, asJSON, localOnly bool
	var maxFiles int
	c := &cobra.Command{
		Use:   "initialize",
		Short: "Resumable first-time init: code2truth intake + optional architecture/adoption; never fabricates the tree",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openWriteStore()
			if err != nil {
				return err
			}
			defer st.Close()
			root := store.ResolveRootPath(project)
			if localOnly {
				if err := setLocalOnlyMode(root); err != nil {
					return err
				}
				if err := ensureArtifactsIgnored(root); err != nil {
					return err
				}
				if err := ensureDocsIgnored(root); err != nil {
					return err
				}
			}
			eng := orchestrator.NewEngine(st)
			m, err := eng.InitializeProject(orchestrator.InitializeOptions{
				ProjectRoot: project, Version: version, Feature: feature, Target: target,
				ArchitectureFile: archFile, Adopt: adopt, AdoptNode: adoptNode, By: by, Force: force, MaxFiles: maxFiles,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, m)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "feature: %s  version: %s\n", m.Feature, m.Version)
			for _, s := range m.Steps {
				fmt.Fprintf(out, "  [%-10s] %-16s %s\n", s.Status, s.Name, s.Detail)
			}
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default current)")
	c.Flags().StringVar(&feature, "feature", "", "init feature slug (required)")
	c.Flags().StringVar(&target, "target", "", "source path to intake (required)")
	c.Flags().StringVar(&archFile, "architecture-file", "", "host-provided architecture JSON (optional)")
	c.Flags().BoolVar(&adopt, "adopt", false, "record production adoption for --adopt-node/project")
	c.Flags().StringVar(&adoptNode, "adopt-node", "", "adoption scope node (empty = whole project)")
	c.Flags().StringVar(&by, "by", "", "host/human identity")
	c.Flags().BoolVar(&force, "force", false, "redo completed steps")
	c.Flags().BoolVar(&localOnly, "local-only", false, "keep .beacon/ and docs/beacon/ local (never commit SDD state)")
	c.Flags().IntVar(&maxFiles, "max-files", 500, "intake file cap; 0 scans every candidate")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("feature")
	_ = c.MarkFlagRequired("target")
	return c
}
