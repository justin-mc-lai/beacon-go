package intenttree

import "path/filepath"

// lockDirForProject keeps runtime locks under the project's .beacon, never
// inside the canonical tree and never outside the project. The project root
// is passed explicitly instead of being guessed from the tree directory's
// depth: a custom docs root has a different depth, and guessing previously
// placed the lock (and journal) outside the project.
func lockDirForProject(projectRoot string) string {
	return filepath.Join(projectRoot, ".beacon", "locks")
}

func lockPathForProject(projectRoot string) string {
	return filepath.Join(lockDirForProject(projectRoot), "tree-change.lock")
}
