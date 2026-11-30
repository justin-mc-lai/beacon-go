package orchestrator

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"beacon-go/internal/architecture"
	"beacon-go/internal/core"
	"beacon-go/internal/intenttree"
	"beacon-go/internal/store"
)

const InitManifestSchema = "beacon-init-manifest-v1"

// InitStep is one step of a first-time initialization.
type InitStep struct {
	Name    string   `json:"name"`
	Status  string   `json:"status"` // done | pending
	Detail  string   `json:"detail,omitempty"`
	Outputs []string `json:"outputs,omitempty"`
}

// InitManifest is the orchestration progress record. It is not a second truth
// ledger: it lives under .beacon/ (runtime), records support-artifact pointers
// and never claims the candidate tree was formed.
type InitManifest struct {
	Schema    string     `json:"schema"`
	Feature   string     `json:"feature"`
	Version   string     `json:"version"`
	Target    string     `json:"target"`
	Steps     []InitStep `json:"steps"`
	SourceSig string     `json:"source_sig,omitempty"`
	UpdatedAt string     `json:"updated_at"`
}

// InitializeOptions drives one resumable first-time initialization.
type InitializeOptions struct {
	ProjectRoot      string
	Version          string
	Feature          string
	Target           string
	ArchitectureFile string
	Adopt            bool
	AdoptNode        string
	By               string
	Force            bool
	MaxFiles         int // intake file cap; <=0 scans every candidate
}

func initManifestPath(root, feature string) string {
	return filepath.Join(root, ".beacon", "init", feature, "manifest.json")
}

func readInitManifest(root, feature string) (InitManifest, bool, error) {
	raw, err := os.ReadFile(initManifestPath(root, feature))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return InitManifest{}, false, nil
		}
		return InitManifest{}, false, err
	}
	var m InitManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return InitManifest{}, false, err
	}
	return m, true, nil
}

func writeInitManifest(root, feature string, m InitManifest) error {
	path := initManifestPath(root, feature)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".init-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func intakeJSONExists(root, feature string) bool {
	_, err := os.Stat(filepath.Join(root, ".beacon", "code2truth", feature, "intake.json"))
	return err == nil
}

// sourceSignature is a cheap, deterministic fingerprint of the source inputs
// (relative path + size + mtime). Generated state (.beacon, docs/beacon) and
// VCS metadata are excluded so re-running initialization does not look like a
// source change. A drift means intake must re-run rather than reuse stale
// support evidence.
func sourceSignature(root string) (string, error) {
	h := sha256.New()
	var rows []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if info.IsDir() {
			if path == root {
				return nil
			}
			switch info.Name() {
			case ".git", ".beacon", "node_modules":
				return filepath.SkipDir
			}
			if rel == "docs/beacon" || strings.HasPrefix(rel, "docs/beacon/") {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil
		}
		rows = append(rows, rel+"\x00"+strconv.FormatInt(info.Size(), 10)+"\x00"+strconv.FormatInt(info.ModTime().UnixNano(), 10))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(rows)
	for _, r := range rows {
		fmt.Fprintf(h, "%s\n", r)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// InitializeProject runs the kernel-side first-time initialization steps and
// writes a resumable manifest. It produces support evidence only: the candidate
// requirement tree is the host's job (plan apply/truth review), so that step is
// always reported pending.
func (e *Engine) InitializeProject(opts InitializeOptions) (InitManifest, error) {
	root := store.ResolveRootPath(opts.ProjectRoot)
	proj, err := e.store.Projects().GetByRootPath(root)
	if err != nil {
		return InitManifest{}, core.NewError(ReasonProjectNotRegistered, "plan.Initialize", "project not registered: "+root)
	}
	if strings.TrimSpace(opts.Feature) == "" {
		return InitManifest{}, core.NewError("init_feature_required", "plan.Initialize", "--feature is required")
	}
	if strings.TrimSpace(opts.Target) == "" {
		return InitManifest{}, core.NewError("init_target_required", "plan.Initialize", "--target is required")
	}
	ver, err := e.investigationVersion(proj.ID, opts.Version)
	if err != nil {
		return InitManifest{}, err
	}
	by := strings.TrimSpace(opts.By)
	if by == "" {
		by = "host"
	}
	m := InitManifest{Schema: InitManifestSchema, Feature: opts.Feature, Version: ver.Version, Target: opts.Target}

	sig, err := sourceSignature(opts.Target)
	if err != nil {
		return InitManifest{}, err
	}
	m.SourceSig = sig
	done := map[string]InitStep{}
	if prev, ok, err := readInitManifest(root, opts.Feature); err != nil {
		return InitManifest{}, err
	} else if ok && !opts.Force {
		for _, s := range prev.Steps {
			if s.Status == "done" {
				done[s.Name] = s
			}
		}
		// Source drift invalidates the intake reuse even without --force.
		if prev.SourceSig != "" && prev.SourceSig != sig {
			delete(done, "intake")
		}
	}

	// 1. intake (support evidence only)
	if s, ok := done["intake"]; ok && intakeJSONExists(root, opts.Feature) {
		m.Steps = append(m.Steps, s)
	} else {
		view, err := e.PlanCode2TruthIntakeLimit(root, ver.Version, opts.Feature, opts.Target, by, opts.MaxFiles)
		if err != nil {
			return InitManifest{}, err
		}
		m.Steps = append(m.Steps, InitStep{
			Name: "intake", Status: "done",
			Outputs: []string{view.IntakeJSON, view.IntakeMarkdown},
		})
	}

	treeDir := intenttree.TreeDir(root, ver.DocsRoot)
	idx, idxErr := intenttree.ReadIndex(treeDir)
	treeExists := idxErr == nil
	if idxErr != nil && !errors.Is(idxErr, os.ErrNotExist) {
		return InitManifest{}, idxErr
	}

	// 2. architecture (host-provided support model)
	archStep := InitStep{Name: "architecture", Status: "pending", Detail: "no --architecture-file"}
	if strings.TrimSpace(opts.ArchitectureFile) != "" {
		raw, err := os.ReadFile(opts.ArchitectureFile)
		if err != nil {
			return InitManifest{}, err
		}
		var am architecture.Model
		if err := json.Unmarshal(raw, &am); err != nil {
			return InitManifest{}, err
		}
		var findings []string
		if idxErr == nil {
			findings = architecture.Validate(am, idx)
		} else {
			findings = architecture.ValidateStructure(am)
		}
		if len(findings) > 0 {
			return InitManifest{}, core.NewError("architecture_invalid", "plan.Initialize", strings.Join(findings, "; "))
		}
		hash, err := architecture.Save(treeDir, am)
		if err != nil {
			return InitManifest{}, err
		}
		archStep = InitStep{Name: "architecture", Status: "done", Detail: hash,
			Outputs: []string{filepath.Join(architecture.Dir(treeDir), "architecture.json")}}
	}
	m.Steps = append(m.Steps, archStep)

	// 3. adoption (needs an existing tree to snapshot)
	adoptStep := InitStep{Name: "adoption", Status: "pending", Detail: "adoption not requested"}
	if opts.Adopt {
		if strings.TrimSpace(opts.By) == "" {
			return InitManifest{}, core.NewError("init_adopt_by_required", "plan.Initialize", "--adopt requires --by")
		}
		if !treeExists {
			adoptStep = InitStep{Name: "adoption", Status: "pending", Detail: "needs_tree: run plan apply + truth freeze first"}
		} else if s, ok := done["adoption"]; ok && !opts.Force {
			m.Steps = append(m.Steps, s)
			adoptStep = InitStep{}
		} else {
			rec, err := intenttree.BuildAdoption(treeDir, ver.Version, opts.AdoptNode, opts.By, "", "", "", "")
			if err != nil {
				return InitManifest{}, err
			}
			adoptStep = InitStep{Name: "adoption", Status: "done", Detail: rec.ID,
				Outputs: []string{intenttree.AdoptionPath(treeDir, rec.ID)}}
		}
	}
	if adoptStep.Name != "" {
		m.Steps = append(m.Steps, adoptStep)
	}

	// 4. candidate tree: host-owned semantic reconstruction, always pending.
	m.Steps = append(m.Steps, InitStep{Name: "candidate_tree", Status: "pending",
		Detail: "host reconstructs the candidate tree; kernel never fabricates it"})

	m.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err := writeInitManifest(root, opts.Feature, m); err != nil {
		return InitManifest{}, err
	}
	return m, nil
}
