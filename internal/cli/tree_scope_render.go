package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"beacon-go/internal/intenttree"
)

func writeFrozenScopeHTML(cmd *cobra.Command, dir, projRoot, version, nodeID, snapshotID, outPath string) error {
	scope, err := intenttree.ResolveFrozenScope(dir, version, nodeID, snapshotID)
	if err != nil {
		return err
	}
	data, err := intenttree.RenderFrozenScope(dir, scope)
	if err != nil {
		return err
	}
	def := filepath.Join(projRoot, ".beacon", "artifacts", "tree", version, "scope", nodeID+".html")
	path, err := writeTreeRender(outPath, "", def, data)
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (%d bytes, sha256=%s, scope=%s)\n", path, len(data), hashHex(data), scope.ScopeHash)
	return nil
}
