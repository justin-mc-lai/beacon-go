package intenttree

// RenderFrozenScope uses the canonical renderer on the explicit frozen scope
// plus its ancestors. Navigation and runtime ledger state cannot alter review bytes.
func RenderFrozenScope(dir string, scope FrozenScope) ([]byte, error) {
	snap, bodies, err := ReadSnapshotWithBodies(dir, scope.BaselineSnapshot)
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	for _, n := range scope.Nodes {
		selected[n.NodeID] = true
	}
	for id := scope.NodeID; id != ""; id = bodies[id].ParentID {
		selected[id] = true
	}
	idx := Index{Schema: Schema, Version: snap.Version, RootID: snap.RootID}
	for _, en := range snap.Nodes {
		if selected[en.ID] {
			idx.Nodes = append(idx.Nodes, IndexEntry{ID: en.ID, ParentID: en.ParentID, Kind: en.Kind, Status: en.Status, Title: en.Title, Path: en.Path, Constraint: en.Constraint, Fingerprint: en.Fingerprint, FingerprintAlg: en.FingerprintAlg})
		}
	}
	return RenderHTMLTreeWithContext(idx, bodies, nil, RenderContext{RequirementVersion: snap.Version, SnapshotID: snap.ID, SnapshotCreatedAt: snap.CreatedAt, RuntimeVersion: snap.RuntimeVersion, RuntimeCommit: snap.RuntimeCommit, BinarySHA: snap.BinarySHA}), nil
}
