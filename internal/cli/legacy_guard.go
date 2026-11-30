package cli

import (
	"strings"

	"beacon-go/internal/core"
	"beacon-go/internal/intenttree"
	"beacon-go/internal/store"
)

const ReasonLegacyTreeConflict = "legacy_entry_conflict_with_tree"

// refuseLegacyPackageWrite stops old feature-package writes when the canonical
// intent tree already exists for this project/version. Old packages are audit
// evidence only; current requirement changes belong to change/truth tree APIs.
func refuseLegacyPackageWrite(st *store.Store, project, version, operation string) error {
	root := store.ResolveRootPath(project)
	proj, err := st.Projects().GetByRootPath(root)
	if err != nil {
		return nil
	}
	ver, err := resolveProjectVersion(st, proj.ID, version)
	if err != nil {
		if strings.EqualFold(version, "latest") || strings.EqualFold(version, "auto") {
			versions, listErr := st.Projects().ListVersions(proj.ID)
			if listErr != nil {
				return listErr
			}
			for _, candidate := range versions {
				if candidate.IsCurrent {
					ver = candidate
					err = nil
					break
				}
			}
		}
		if err != nil {
			return nil
		}
	}
	dir, err := intenttree.ResolveTreeLocation(proj.RootPath, ver.DocsRoot)
	if err != nil {
		return err
	}
	if !intenttree.HasIndex(dir) {
		return nil
	}
	return core.NewError(ReasonLegacyTreeConflict, operation,
		"canonical intent tree exists; old feature-package writes are disabled (use change/truth tree APIs)")
}
