package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"beacon-go/internal/architecture"
)

func newTruthArchitectureCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "architecture",
		Short: "Technical architecture support model (read/validate + set), never requirement truth",
	}
	c.AddCommand(newTruthArchitectureShowCmd(), newTruthArchitectureSetCmd())
	return c
}

func newTruthArchitectureShowCmd() *cobra.Command {
	var project, version string
	var asJSON bool
	c := &cobra.Command{
		Use:   "show",
		Short: "Show and validate the architecture support model (read-only)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, exists, err := openReadStore()
			if err != nil {
				return err
			}
			if !exists {
				return fail("store_not_found", "truth architecture show", "no runtime DB yet")
			}
			defer st.Close()
			dir, _, idx, err := resolveTree(st, project, version)
			if err != nil {
				return err
			}
			m, err := architecture.Load(dir)
			if err != nil {
				return err
			}
			findings := architecture.Validate(m, idx)
			hash, _ := m.Hash()
			if asJSON {
				if perr := printJSON(cmd, map[string]any{"model": m, "hash": hash, "findings": findings}); perr != nil {
					return perr
				}
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "entities=%d relations=%d mappings=%d hash=%s\n",
					len(m.Entities), len(m.Relations), len(m.Mappings), hash)
				for _, f := range findings {
					fmt.Fprintf(cmd.OutOrStdout(), "  invalid: %s\n", f)
				}
			}
			if len(findings) > 0 {
				return fail("architecture_invalid", "truth architecture show", "architecture support model has findings")
			}
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default current)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	return c
}

func newTruthArchitectureSetCmd() *cobra.Command {
	var project, version, file string
	var asJSON bool
	c := &cobra.Command{
		Use:   "set",
		Short: "Validate and write the architecture support model from a JSON file",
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
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			var m architecture.Model
			if err := json.Unmarshal(raw, &m); err != nil {
				return err
			}
			if findings := architecture.Validate(m, idx); len(findings) > 0 {
				return fail("architecture_invalid", "truth architecture set", fmt.Sprint(findings))
			}
			hash, err := architecture.Save(dir, m)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd, map[string]any{"hash": hash, "entities": len(m.Entities)})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "architecture written hash=%s\n", hash)
			return nil
		},
	}
	c.Flags().StringVar(&project, "project", ".", "project root")
	c.Flags().StringVar(&version, "version", "", "docs version (default current)")
	c.Flags().StringVar(&file, "file", "", "architecture JSON file (required)")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	_ = c.MarkFlagRequired("file")
	return c
}
