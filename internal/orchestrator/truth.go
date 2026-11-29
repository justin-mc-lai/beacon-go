// Truth package service (P4a): the native feature-package lifecycle
// of the truth ability — create / freeze / change / refreeze over
// real packages on disk plus the store ledger.
//
// Until this slice a feature package could only appear via the P3b
// v1 migration or hand-seeded rows; the truth ability itself was
// empty. The frozen rule stands: requirement truth lives ONLY in
// the package markdown (docs/beacon/<version>/features/<slug>/);
// the store carries pointers, lifecycle snapshots and the event
// trail, never the truth text.
//
// The one sanctioned CLI write into a truth document is the freeze
// status line: freeze/refreeze rewrite ONLY the frontmatter
// `status:` scalar (draft -> frozen), after hashing the original
// bytes into the trail event. `change` never touches the body at
// all — it records a change document under the package's changes/
// directory plus a truth_change_requested event (the gen-change ->
// gen-refreeze governance of charter section 5, item 4).
package orchestrator

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"beacon-go/internal/core"
	"beacon-go/internal/gate"
	"beacon-go/internal/store"
)

// Truth service reason codes (CLI-stable contract strings).
const (
	ReasonTruthSlugInvalid        = "truth_slug_invalid"
	ReasonTruthPackageExists      = "truth_package_already_exists"
	ReasonTruthPackageDirExists   = "truth_package_dir_exists"
	ReasonTruthVersionMissing     = "truth_version_not_recorded"
	ReasonTruthNotFrozen          = "truth_not_frozen"
	ReasonTruthChangePending      = "truth_change_already_pending"
	ReasonTruthNoChangePending    = "truth_no_change_pending"
	ReasonTruthChangeSummaryReq   = "truth_change_summary_required"
	ReasonTruthFreezeBlocked      = "truth_freeze_blocked"
	ReasonTruthFrontmatterMissing = "truth_frontmatter_missing"
)

// Event types written by the truth service (feature-scoped trail).
const (
	EventTruthCreated          = "truth_created"
	EventTruthFrozen           = "truth_frozen"
	EventTruthChangeRequested  = "truth_change_requested"
	EventTruthRefrozen         = "truth_refrozen"
	EventTruthChangeCancelled  = "truth_change_cancelled"
	EventTruthFreezeReconciled = "truth_freeze_reconciled"
	EventTruthIntentUpdated    = "truth_intent_updated"
	EventTruthQuestionAsked    = "truth_question_asked"
	EventTruthQuestionAnswered = "truth_question_answered"
	EventTruthIntentConfirmed  = "truth_intent_confirmed"
	EventTruthChangeRebased    = "truth_change_rebased"
)

// TruthPackageView is the truth ability's read/write surface for one
// feature package: where it lives, what state it is in, and — for
// blocked freeze attempts — exactly what stopped it.
type TruthPackageView struct {
	Slug             string   `json:"slug"`
	FeatureID        string   `json:"feature_id"`
	ProjectRoot      string   `json:"project_root"`
	Version          string   `json:"version"`
	Status           string   `json:"status"` // draft | frozen | change_pending
	Frozen           bool     `json:"frozen"`
	ChangePending    bool     `json:"change_pending"`
	PendingChangeIDs []string `json:"pending_change_ids,omitempty"`
	PackageDir       string   `json:"package_dir"`
	TruthPath        string   `json:"truth_path"`
	TestsPath        string   `json:"tests_path"`
	TasksPath        string   `json:"tasks_path"`
	EvidencePath     string   `json:"evidence_path"`
	LifecycleStage   string   `json:"lifecycle_stage,omitempty"`
	LifecycleStatus  string   `json:"lifecycle_status,omitempty"`
	AlreadyFrozen    bool     `json:"already_frozen,omitempty"`
	ChangeID         string   `json:"change_id,omitempty"`
	ChangeDoc        string   `json:"change_doc,omitempty"`
	// K7 (AC-004): the most recent refreeze's AC difference, so
	// `truth show --json` can answer which ACs a change covered.
	ChangeACDiff *ACDiff        `json:"change_ac_diff,omitempty"`
	TruthSHA256  string         `json:"truth_sha256,omitempty"`
	Blocked      bool           `json:"blocked,omitempty"`
	BlockReasons []string       `json:"block_reasons,omitempty"`
	Findings     []gate.Finding `json:"integrity_findings,omitempty"`
	// S1 (AC-136/139): the branch fact of the package's project
	// and, for frozen packages, the committed-baseline state.
	BranchCheck      string `json:"branch_check,omitempty"`
	CurrentBranch    string `json:"current_branch,omitempty"`
	CanonicalBranch  string `json:"canonical_branch,omitempty"`
	BaselineStatus   string `json:"baseline_status,omitempty"`
	BaselineCommit   string `json:"baseline_commit,omitempty"`
	BaselineRecorded bool   `json:"baseline_recorded,omitempty"`
	BaselineAlready  bool   `json:"baseline_already_recorded,omitempty"`
	BaselineNote     string `json:"baseline_note,omitempty"`
	// R2d (M14): set by truth reopen — the revision chain this
	// reopen just advanced.
	PreviousRevisionID string `json:"previous_revision_id,omitempty"`
	NewRevisionID      string `json:"new_revision_id,omitempty"`
	ReopenReason       string `json:"reopen_reason,omitempty"`
	// qa-surface-e2e: the package's declared surfaces and the strict
	// flag the qa gate reads. A legacy package has SurfacesDeclared
	// false, an empty list and SurfaceStrict false.
	Surfaces         []string            `json:"surfaces,omitempty"`
	SurfacesDeclared bool                `json:"surfaces_declared"`
	SurfaceStrict    bool                `json:"surface_strict"`
	ACSurfaces       map[string][]string `json:"ac_surfaces,omitempty"`
	// restatement-gate: the restatement document beside the four-piece
	// set. A package with no file omits the block entirely.
	Restatement *RestatementView `json:"restatement,omitempty"`
	// Warnings are non-blocking notes (legacy waivers) for this read.
	// They never turn into BlockReasons.
	Warnings []string `json:"warnings,omitempty"`
	// EventWarnings report a bookkeeping failure that did not block the
	// main flow (a precheck-failure event that could not be written).
	// The CLI prints them to stderr instead of stdout.
	EventWarnings []string `json:"event_warnings,omitempty"`
}

// RestatementView is the read-only `restatement` block of
// `truth show --json`. Matches only says the body's current sha256
// equals the hash recorded in the frontmatter.
type RestatementView struct {
	Path        string `json:"path"`
	ConfirmedBy string `json:"confirmed_by"`
	ConfirmedAt string `json:"confirmed_at"`
	Hash        string `json:"hash"`
	Matches     bool   `json:"matches"`
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

// EventTruthPrecheckFailed is the feature-scoped lifecycle event written
// when a freeze/refreeze precheck blocks the package (AC-003): the
// failure becomes observable in `goal trace --feature` / spine instead
// of only in the CLI exit.
const EventTruthPrecheckFailed = "truth_precheck_failed"

// recordPrecheckFailure writes the truth_precheck_failed event for a
// blocked precheck. It is best-effort on purpose: a bookkeeping write
// failure must not turn a blocked package into a different error, so it
// is reported back as a stderr warning (AC-003).
func (e *Engine) recordPrecheckFailure(ctx store.FeatureContext, op string, view TruthPackageView) []string {
	payload := map[string]any{
		"feature_id":   ctx.Feature.ID,
		"slug":         ctx.Feature.Slug,
		"op":           op,
		"blocked":      view.Blocked,
		"reason_codes": view.BlockReasons,
		"findings":     view.Findings,
	}
	if err := e.appendFeatureEvent(ctx.Feature.ID, EventTruthPrecheckFailed, payload); err != nil {
		return []string{"precheck failure not recorded as " + EventTruthPrecheckFailed + ": " + err.Error()}
	}
	return nil
}

// appendFeatureEvent writes a feature-scoped trail entry (no run).
func (e *Engine) appendFeatureEvent(featureID, eventType string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = e.store.AppendEvent(store.LifecycleEvent{
		FeatureID: featureID, EventType: eventType, Payload: raw,
	})
	return err
}

// pendingChangeIDs scans the feature trail: change requests since
// the last freeze/refreeze clearing event, in request order (the
// same event vocabulary evalTruthFreeze consults).
func (e *Engine) pendingChangeIDs(featureID string) ([]string, error) {
	events, err := e.store.ListEvents(featureID)
	if err != nil {
		return nil, err
	}
	var pending []string
	for _, ev := range events {
		switch ev.EventType {
		case EventTruthChangeRequested, "change_requested", "gen_change":
			var p struct {
				ChangeID string `json:"change_id"`
			}
			if len(ev.Payload) > 0 {
				_ = json.Unmarshal(ev.Payload, &p)
			}
			pending = append(pending, p.ChangeID)
		case EventTruthRefrozen, EventTruthFrozen, EventTruthChangeCancelled, "refreeze", "gen_refreeze":
			pending = nil
		}
	}
	return pending, nil
}

// TruthPackage assembles the current view of one package from fresh
// store rows + the truth frontmatter (read-only).
func (e *Engine) TruthPackage(ctx store.FeatureContext) (TruthPackageView, error) {
	feat, err := e.store.Features().GetByID(ctx.Feature.ID)
	if err != nil {
		return TruthPackageView{}, err
	}
	ctx.Feature = feat
	pkg := e.packageFiles(ctx)
	pending, err := e.pendingChangeIDs(feat.ID)
	if err != nil {
		return TruthPackageView{}, err
	}
	fmStatus := ""
	if pkg.Truth.Present {
		scalars, _, ok := gate.ParseFrontmatter(pkg.Truth.Text)
		if ok {
			fmStatus = scalars["status"]
		}
	}
	decl := gate.ParseSurfaceDeclaration(pkg.Truth.Text)
	v := TruthPackageView{
		Slug: feat.Slug, FeatureID: feat.ID, ProjectRoot: ctx.Project.RootPath,
		Version:          ctx.Version.Version,
		PackageDir:       filepath.Dir(feat.TruthPath),
		TruthPath:        feat.TruthPath,
		TestsPath:        pkg.Tests.Path,
		TasksPath:        pkg.Tasks.Path,
		EvidencePath:     pkg.Evidence.Path,
		Surfaces:         decl.Surfaces,
		SurfacesDeclared: decl.Declared,
		SurfaceStrict:    decl.Strict,
		ACSurfaces:       decl.ACSurfaces,
	}
	// restatement-gate: the restatement document is read-only context
	// for every view; a missing file (a legacy package) leaves the
	// block absent instead of inventing one.
	restRel := siblingPkgPath(feat.TruthPath, gate.RestatementFile)
	if restRel != "" {
		rest, rerr := gate.LoadRestatement(resolvePkgPath(ctx.Project.RootPath, restRel), filepath.ToSlash(restRel))
		if rerr != nil {
			return TruthPackageView{}, rerr
		}
		if rest.Present {
			v.Restatement = &RestatementView{
				Path: rest.Path, ConfirmedBy: rest.ConfirmedBy,
				ConfirmedAt: rest.ConfirmedAt, Hash: rest.Hash, Matches: rest.Matches,
			}
		}
	}
	if lc, err := e.store.Features().GetLifecycle(feat.ID); err == nil {
		v.LifecycleStage = string(lc.Stage)
		v.LifecycleStatus = string(lc.Status)
	}
	switch {
	case len(pending) > 0:
		v.Status = "change_pending"
		v.ChangePending = true
		v.PendingChangeIDs = pending
	case fmStatus != "":
		v.Status = fmStatus
	default:
		v.Status = feat.Status
	}
	v.Frozen = fmStatus == "frozen" && !v.ChangePending
	if recs, rerr := e.trailRecords(feat.ID); rerr == nil {
		v.ChangeACDiff = recs.changeACDiff
	}
	// S1 facts: the branch discipline state of the project
	// (always reported — a non-git project says so instead of
	// silently skipping) and, for a frozen package, whether the
	// frozen body is a committed baseline (AC-139).
	bi := e.branchInfo(ctx.Project.RootPath)
	v.BranchCheck, v.CurrentBranch, v.CanonicalBranch = bi.BranchCheck, bi.CurrentBranch, bi.CanonicalBranch
	if v.Frozen {
		bl := e.factBaseline(ctx, pkg.Truth)
		v.BaselineStatus, v.BaselineCommit = bl.Status, bl.Commit
	}
	return v, nil
}

// ---- create (write half) ----

// CreateTruthPackage creates a new draft package under a registered
// project's recorded version: the four-piece skeleton on disk, the
// feature_packages row, the Think/NotStarted lifecycle snapshot and
// the truth_created trail event.
func (e *Engine) CreateTruthPackage(projectRoot, version, slug string) (TruthPackageView, error) {
	return e.createTruthPackage(projectRoot, version, slug, false)
}

// CreateTruthPackageSDD creates the two-file SDD package: truth.md
// (Spec + AC/TC matrix + FSM + subagent plan) and tasks.md (DAG).
func (e *Engine) CreateTruthPackageSDD(projectRoot, version, slug string) (TruthPackageView, error) {
	return e.createTruthPackage(projectRoot, version, slug, true)
}

func (e *Engine) truthPackageLocation(projectRoot, version, slug string) (store.FeatureContext, string, error) {
	if !slugRe.MatchString(slug) {
		return store.FeatureContext{}, "", core.NewError(ReasonTruthSlugInvalid, "truth.Create",
			"slug "+slug+" is not a valid package slug (lowercase letters, digits, - and _)")
	}
	root := store.ResolveRootPath(projectRoot)
	proj, err := e.store.Projects().GetByRootPath(root)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.FeatureContext{}, "", core.NewError(ReasonProjectNotRegistered, "truth.Create",
				"project not registered: "+root+" (run `beacon projects register` first)")
		}
		return store.FeatureContext{}, "", err
	}
	// AC-136: creating a package writes requirement truth — on a
	// git project that is canonical-branch work only.
	if _, err := e.requireCanonicalBranch(root, "truth.Create"); err != nil {
		return store.FeatureContext{}, "", err
	}
	versions, err := e.store.Projects().ListVersions(proj.ID)
	if err != nil {
		return store.FeatureContext{}, "", err
	}
	// SDD version rule: a docs version is a delivery line, not a
	// per-feature counter. Empty/auto use current; latest uses the
	// largest registered line; an explicit line must already exist.
	var ver *store.ProjectVersion
	raw := strings.ToLower(strings.TrimSpace(version))
	switch raw {
	case "", "auto", "latest":
		if len(versions) == 0 {
			// Greenfield: the first delivery line is v0.0.1.
			opened := store.ProjectVersion{
				ProjectID: proj.ID, Version: "v0.0.1",
				DocsRoot: filepath.Join("docs", "beacon", "v0.0.1"), IsCurrent: true,
			}
			versions = []store.ProjectVersion{opened}
			ver = &versions[0]
		} else {
			for i := range versions {
				if versions[i].IsCurrent {
					ver = &versions[i]
				}
			}
			if raw == "latest" || ver == nil {
				best, ok := latestDocsVersion(versions)
				if !ok {
					return store.FeatureContext{}, "", core.NewError(ReasonTruthVersionMissing, "truth.Create",
						"no usable docs version recorded for project "+root)
				}
				best.IsCurrent = true
				ver = &best
			}
		}
	default:
		norm, nerr := NormalizeDocsVersion(version)
		if nerr != nil {
			return store.FeatureContext{}, "", nerr
		}
		for i := range versions {
			if versions[i].Version == norm {
				ver = &versions[i]
			}
		}
		if ver == nil {
			return store.FeatureContext{}, "", core.NewError(ReasonTruthVersionMissing, "truth.Create",
				"docs version "+norm+" is not registered; open it with `beacon projects bump --level patch` or register it first")
		}
	}
	if ver == nil {
		return store.FeatureContext{}, "", core.NewError(ReasonTruthVersionMissing, "truth.Create",
			"no usable docs version recorded for project "+root)
	}
	if _, err := e.store.Features().GetBySlug(ver.ID, slug); err == nil {
		return store.FeatureContext{}, "", core.NewError(ReasonTruthPackageExists, "truth.Create",
			"package "+slug+" already exists in version "+ver.Version)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return store.FeatureContext{}, "", err
	}
	pkgRel := filepath.Join(ver.DocsRoot, "features", slug)
	absDir := resolvePkgPath(root, pkgRel)
	if _, err := os.Lstat(absDir); err == nil {
		return store.FeatureContext{}, "", core.NewError(ReasonTruthPackageDirExists, "truth.Create",
			"directory "+pkgRel+" already exists on disk but is not registered (migrate it or move it away)")
	} else if !os.IsNotExist(err) {
		return store.FeatureContext{}, "", err
	}
	return store.FeatureContext{Project: proj, Version: *ver}, pkgRel, nil
}

func (e *Engine) createTruthPackage(projectRoot, version, slug string, sdd bool) (TruthPackageView, error) {
	location, pkgRel, err := e.truthPackageLocation(projectRoot, version, slug)
	if err != nil {
		return TruthPackageView{}, err
	}
	return e.persistTruthPackage(location, pkgRel, version, slug, sdd)
}

func (e *Engine) persistTruthPackage(location store.FeatureContext, pkgRel, version, slug string, sdd bool) (TruthPackageView, error) {
	proj, ver := location.Project, location.Version
	var err error
	if ver.ID == "" {
		ver, err = e.store.Projects().AddVersion(ver)
		if err != nil {
			return TruthPackageView{}, err
		}
	} else if raw := strings.ToLower(strings.TrimSpace(version)); raw == "" || raw == "auto" || raw == "latest" {
		current, cerr := e.store.Projects().CurrentVersion(proj.ID)
		if cerr != nil || current.ID != ver.ID {
			if err := e.store.Projects().SetCurrent(ver.ID); err != nil {
				return TruthPackageView{}, err
			}
		}
	}
	root := proj.RootPath
	absDir := resolvePkgPath(root, pkgRel)
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return TruthPackageView{}, err
	}
	var files map[string]string
	if sdd {
		files = truthSkeletonSDD(slug, ver.Version, filepath.ToSlash(pkgRel))
	} else {
		files = truthSkeleton(slug, ver.Version, filepath.ToSlash(pkgRel))
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(absDir, name), []byte(text), 0o644); err != nil {
			return TruthPackageView{}, err
		}
	}
	testsPath := filepath.Join(pkgRel, "tests.md")
	if sdd {
		testsPath = filepath.Join(pkgRel, "truth.md")
	}
	feat, err := e.store.Features().CreatePackage(store.FeaturePackage{
		ProjectVersionID: ver.ID, Slug: slug,
		TruthPath: filepath.Join(pkgRel, "truth.md"),
		TestsPath: testsPath,
		Status:    "draft",
	})
	if err != nil {
		return TruthPackageView{}, err
	}
	if err := updateLifecycleMonotonic(e.store.Features(), store.Lifecycle{
		FeatureID: feat.ID, Stage: core.StageThink, Status: core.StatusNotStarted,
	}); err != nil {
		return TruthPackageView{}, err
	}
	if err := e.appendFeatureEvent(feat.ID, EventTruthCreated, map[string]any{
		"slug": slug, "version": ver.Version, "package_dir": filepath.ToSlash(pkgRel),
	}); err != nil {
		return TruthPackageView{}, err
	}
	ctx := store.FeatureContext{Project: proj, Version: ver, Feature: feat}
	return e.TruthPackage(ctx)
}

// ---- freeze / refreeze shared precheck ----

// freezePrecheck runs the freeze gate's factual half: the four-piece
// set complete and non-empty, then the Truth Integrity Gate in
// block mode (AC-101 judgement, reused — which also covers the
// no-undecided-deferral requirement via its deferral_pending
// findings). It returns the blocked view when anything fails.
//
// firstFreeze is true only for a package's FIRST freeze: the surface
// declaration and the restatement are mandatory there, while a
// refreeze of a previously frozen (legacy) package keeps both legacy
// waivers.
func (e *Engine) freezePrecheck(ctx store.FeatureContext, by string, firstFreeze bool) (TruthPackageView, bool, error) {
	view, err := e.TruthPackage(ctx)
	if err != nil {
		return TruthPackageView{}, false, err
	}
	pkg := e.packageFiles(ctx)
	sdd := pkg.Contract == SDDContract
	for _, member := range pkg.RequiredMembers() {
		if !member.File.Present || strings.TrimSpace(member.File.Text) == "" {
			view.Blocked = true
			view.BlockReasons = []string{core.ReasonIntegrityPackageIncomplete}
			view.Findings = []gate.Finding{{
				Kind: "missing_or_empty_" + member.Name, ReasonCode: core.ReasonIntegrityPackageIncomplete,
				File: member.File.Path, Detail: "package member " + member.Name + " is missing or empty",
				RepairRoute: gate.DefaultRepairRoute,
			}}
			return view, false, nil
		}
	}
	if sdd {
		findings := append(sddFreezeFindings(pkg), e.sddRecordedReviewFindings(ctx, pkg, true)...)
		if len(findings) > 0 {
			view.Blocked = true
			view.Findings = findings
			seen := map[string]bool{}
			for _, f := range findings {
				if !seen[f.ReasonCode] {
					view.BlockReasons = append(view.BlockReasons, f.ReasonCode)
					seen[f.ReasonCode] = true
				}
			}
			return view, false, nil
		}
	}
	// qa-surface-e2e: a declared surface list must be non-empty and
	// in the closed vocabulary, and under strict (the default for a
	// new freeze) every AC's `surface=` must stay inside it. A first
	// freeze must declare the key at all; a package frozen before this
	// rule keeps the legacy waiver (its key is history, not a fresh
	// omission).
	surfaceDecl := gate.ParseSurfaceDeclaration(pkg.Truth.Text)
	effective := surfaceDecl
	effective.Strict = surfaceDecl.EffectiveStrict()
	if codes := gate.ValidateSurfaceDeclarationForFreeze(effective, firstFreeze); len(codes) > 0 {
		view.Blocked = true
		view.BlockReasons = codes
		for _, code := range codes {
			detail := "surface declaration rejected: " + code
			if code == core.ReasonTruthSurfaceRequired && !surfaceDecl.Declared {
				detail = "a first freeze must declare `surfaces: [api|web|desktop|cli]`; this draft carries no surfaces key"
			}
			view.Findings = append(view.Findings, gate.Finding{
				Kind: code, ReasonCode: code, File: pkg.Truth.Path,
				Detail:      detail,
				RepairRoute: gate.DefaultRepairRoute,
			})
		}
		return view, false, nil
	}
	// restatement-gate (AC-002/AC-004): between the surface declaration
	// and the integrity gate, a first freeze must carry a confirmed,
	// unfrayed restatement and every AC must point into it. A refreeze
	// keeps the legacy waiver: no blocking, warnings only.
	restRel := siblingPkgPath(ctx.Feature.TruthPath, gate.RestatementFile)
	rest, rerr := gate.LoadRestatement(resolvePkgPath(ctx.Project.RootPath, restRel), filepath.ToSlash(restRel))
	if rerr != nil {
		return TruthPackageView{}, false, rerr
	}
	if sdd && !rest.Present {
		// SDD packages carry confirmed_by/confirmed_at/hash in truth.md
		// frontmatter; the fifth file is not required.
	} else if codes := gate.ValidateRestatementForFreeze(rest, firstFreeze); len(codes) > 0 {
		view.Blocked = true
		view.BlockReasons = codes
		for _, code := range codes {
			view.Findings = append(view.Findings, gate.Finding{
				Kind: code, ReasonCode: code, File: rest.Path,
				Detail:      restatementDetail(code, rest),
				RepairRoute: gate.DefaultRepairRoute,
			})
		}
		return view, false, nil
	}
	if rest.Present && firstFreeze {
		if untraceable := gate.UntraceableACs(pkg.Truth.Text, rest); len(untraceable) > 0 {
			view.Blocked = true
			view.BlockReasons = []string{core.ReasonACNotTraceableToRestatement}
			for _, ac := range untraceable {
				view.Findings = append(view.Findings, gate.Finding{
					Kind: core.ReasonACNotTraceableToRestatement, ReasonCode: core.ReasonACNotTraceableToRestatement,
					File:        pkg.Truth.Path,
					Detail:      ac + " carries no usable restates=<section> token pointing into " + rest.Path,
					RepairRoute: gate.DefaultRepairRoute,
				})
			}
			return view, false, nil
		}
	} else if !rest.Present && !firstFreeze {
		view.Warnings = append(view.Warnings, gate.RestatementWarnings(rest)...)
	} else if rest.Present {
		// A refreeze with a restatement on disk: its defects are waived,
		// but they are reported.
		view.Warnings = append(view.Warnings, gate.RestatementWarnings(rest)...)
	}
	iv, err := e.EvaluateIntegrity(ctx, by, gate.IntegrityModeBlock)
	if err != nil {
		return TruthPackageView{}, false, err
	}
	if iv.Verdict == string(gate.VerdictBlocked) {
		view.Blocked = true
		view.BlockReasons = iv.ReasonCodes
		view.Findings = iv.Findings
		return view, false, nil
	}
	// R1 intent gate (ask before sign): intent snapshot, open
	// questions, per-AC coverage, FSM and parity. Structural and
	// deterministic; the interaction lives in truth ask/answer.
	if findings := gate.CheckIntentGate(pkg); len(findings) > 0 {
		view.Blocked = true
		view.Findings = findings
		seen := map[string]bool{}
		for _, f := range findings {
			if f.ReasonCode != "" && !seen[f.ReasonCode] {
				seen[f.ReasonCode] = true
				view.BlockReasons = append(view.BlockReasons, f.ReasonCode)
			}
		}
		return view, false, nil
	}
	return view, true, nil
}

// applyFreeze performs the freeze write half shared by freeze and
// refreeze: hash the current truth bytes, flip the frontmatter
// status line to frozen (the one sanctioned body write), move the
// package status + lifecycle, and append the trail event.
func (e *Engine) applyFreeze(ctx store.FeatureContext, eventType string, payload map[string]any) (TruthPackageView, error) {
	root := ctx.Project.RootPath
	abs := resolvePkgPath(root, ctx.Feature.TruthPath)
	// The "before" hash must describe the bytes the author froze, so read
	// them BEFORE the materials normalization below rewrites a draft mark.
	rawBefore, err := os.ReadFile(abs)
	if err != nil {
		return TruthPackageView{}, err
	}
	testsRawBefore, _ := os.ReadFile(resolvePkgPath(root, ctx.Feature.TestsPath))
	// M7 (R2a): a landed freeze/refreeze refreshes the materials — stale
	// and draft marks settle to current before the frozen record is
	// written, so a frozen package never reads `materials_status: draft`.
	e.clearPackageMaterialsStale(ctx)
	raw, err := os.ReadFile(abs)
	if err != nil {
		return TruthPackageView{}, err
	}
	// qa-surface-e2e: a fresh freeze of a package that declares
	// surfaces without saying surface_strict becomes strict. A legacy
	// package (no surfaces key) is untouched, and an explicit
	// `surface_strict: false` stays the author's waiver. The write
	// happens after truth_sha256_before was taken, so that hash still
	// describes the bytes the author froze; the body fingerprints below
	// are taken from `raw` after this write, because they describe the
	// frozen body (which carries the injected flag).
	surfaceDecl := gate.ParseSurfaceDeclaration(string(rawBefore))
	if surfaceDecl.Declared && len(surfaceDecl.Surfaces) > 0 && !surfaceDecl.StrictDeclared {
		if updated, changed := setFrontmatterScalar(string(raw), "surface_strict", "true"); changed {
			if err := os.WriteFile(abs, []byte(updated), 0o644); err != nil {
				return TruthPackageView{}, err
			}
			raw = []byte(updated)
		}
	}
	// SDD's coverage authority aliases truth, so hash the normalized final
	// truth bytes on both sides rather than mixing pre/post strict metadata.
	if packageContract(string(raw)) == SDDContract {
		testsRawBefore = raw
	}
	sum := sha256.Sum256(rawBefore)
	if payload == nil {
		payload = map[string]any{}
	}
	payload["slug"] = ctx.Feature.Slug
	payload["truth_sha256_before"] = hex.EncodeToString(sum[:])
	payload["surfaces"] = surfaceDecl.Surfaces
	payload["surface_strict"] = surfaceDecl.EffectiveStrict()
	// Package body fingerprint (P4c): the drift baseline doctor
	// rebuild checks later. Recorded from the pre-flip bytes — the
	// fingerprint normalizes the status line out, so it describes
	// the frozen BODY, identical before and after the flip.
	payload["package_fingerprint"] = core.PackageFingerprint(raw, testsRawBefore)
	payload["fingerprint_alg"] = core.FingerprintAlg
	// R1: requirement-level hashes are the drift baseline. The
	// package fingerprint says "something moved"; this map says
	// WHICH acceptance criterion moved.
	payload["requirement_fingerprints"] = core.RequirementFingerprints(raw)
	payload["requirement_fingerprint_alg"] = core.RequirementFingerprintAlg
	// S1 (AC-137): the four-surface fingerprint (the refreeze
	// transaction's proof base — at least one requirement surface
	// must change) and the document's declared revision id (the
	// drift comparison base), recorded from the same bytes.
	pkg := e.packageFiles(ctx)
	payload["surface_fingerprint"] = core.PackageContractFingerprint(
		[]byte(pkg.Truth.Text), []byte(pkg.Tests.Text), []byte(pkg.Tasks.Text), []byte(pkg.Restatement.Text))
	payload["surface_fingerprint_alg"] = core.ContractSurfaceFingerprintAlg
	if scalars, _, ok := gate.ParseFrontmatter(string(raw)); ok {
		if rev := scalars["revision_id"]; rev != "" {
			payload["revision_id"] = rev
		} else if rev := scalars["revision"]; rev != "" {
			payload["revision_id"] = rev
		}
	}
	if updated, changed := setFrontmatterStatus(string(raw), "frozen"); changed {
		if err := os.WriteFile(abs, []byte(updated), 0o644); err != nil {
			return TruthPackageView{}, err
		}
	}
	if err := e.store.Features().UpdatePackageStatus(ctx.Feature.ID, "frozen"); err != nil {
		return TruthPackageView{}, err
	}
	if err := updateLifecycleMonotonic(e.store.Features(), store.Lifecycle{
		FeatureID: ctx.Feature.ID, Stage: core.StageFreeze, Status: core.StatusCompleted,
	}); err != nil {
		return TruthPackageView{}, err
	}
	// S1 (AC-139): the post-flip body hash plus a baseline
	// attempt. The flip is normally still uncommitted at this
	// instant, so the event usually records baseline_status=
	// uncommitted and the baseline lands later via commit +
	// `truth baseline`; when the frozen body is already committed
	// the baseline_commit rides in this very event.
	if finalRaw, ferr := os.ReadFile(abs); ferr == nil {
		payload["truth_sha256_after"] = sha256HexOf(finalRaw)
	}
	bl := e.probeBaseline(ctx)
	payload["baseline_status"] = bl.Status
	if bl.Status == BaselineCommitted {
		payload["baseline_commit"] = bl.Commit
	}
	if err := e.appendFeatureEvent(ctx.Feature.ID, eventType, payload); err != nil {
		return TruthPackageView{}, err
	}
	// Phase 2: also snapshot the frozen contract into the current draft
	// version manifest. A legacy tree without a manifest is a no-op, so
	// this never changes existing freeze behavior.
	if fp, ok := payload["surface_fingerprint"].(string); ok && fp != "" {
		ids := []string{}
		switch v := payload["change_ids"].(type) {
		case []string:
			ids = append(ids, v...)
		case []any:
			for _, x := range v {
				if s, ok := x.(string); ok {
					ids = append(ids, s)
				}
			}
		}
		if cid, ok := payload["change_id"].(string); ok && cid != "" {
			ids = append(ids, cid)
		}
		_ = e.RecordVersionPackage(ctx, fp, ids)
	}
	view, err := e.TruthPackage(ctx)
	if err != nil {
		return TruthPackageView{}, err
	}
	view.TruthSHA256 = hex.EncodeToString(sum[:])
	return view, nil
}

// FreezeTruthPackage freezes a draft package: precheck (four-piece
// completeness + integrity block-mode clean), then the status-line
// flip + Freeze/Completed lifecycle + truth_frozen event carrying
// the pre-flip truth hash. Re-freezing an already frozen package
// (no change pending) is idempotent.
func (e *Engine) FreezeTruthPackage(ctx store.FeatureContext, by string) (TruthPackageView, error) {
	// AC-136: freezing writes requirement truth — canonical-only.
	if _, err := e.requireCanonicalBranch(ctx.Project.RootPath, "truth.Freeze"); err != nil {
		return TruthPackageView{}, err
	}
	view, err := e.TruthPackage(ctx)
	if err != nil {
		return TruthPackageView{}, err
	}
	if view.ChangePending {
		return view, core.NewError(core.ReasonTruthChangePending, "truth.Freeze",
			"package "+view.Slug+" has a pending change; close it with `beacon truth refreeze`")
	}
	if view.Frozen {
		pkg := e.packageFiles(ctx)
		if pkg.Contract == SDDContract {
			findings := e.sddRecordedReviewFindings(ctx, pkg, true)
			if len(findings) > 0 {
				view.Blocked = true
				view.Findings = findings
				for _, f := range findings {
					view.BlockReasons = append(view.BlockReasons, f.ReasonCode)
				}
				return view, freezeBlockedError("truth.Freeze", view)
			}
		}
		// Idempotent re-freeze: reconcile the lifecycle snapshot
		// if it drifted, but never rewrite the document or stack
		// duplicate freeze events when nothing changed.
		if view.LifecycleStage != string(core.StageFreeze) || view.LifecycleStatus != string(core.StatusCompleted) {
			if err := updateLifecycleMonotonic(e.store.Features(), store.Lifecycle{
				FeatureID: ctx.Feature.ID, Stage: core.StageFreeze, Status: core.StatusCompleted,
			}); err != nil {
				return TruthPackageView{}, err
			}
			raw, rerr := os.ReadFile(resolvePkgPath(ctx.Project.RootPath, ctx.Feature.TruthPath))
			if rerr != nil {
				return TruthPackageView{}, rerr
			}
			sum := sha256.Sum256(raw)
			if err := e.appendFeatureEvent(ctx.Feature.ID, EventTruthFreezeReconciled, map[string]any{
				"slug": view.Slug, "by": by, "truth_sha256": hex.EncodeToString(sum[:]),
			}); err != nil {
				return TruthPackageView{}, err
			}
			view, err = e.TruthPackage(ctx)
			if err != nil {
				return TruthPackageView{}, err
			}
		}
		// AC-139 auto-record: an already-frozen package whose
		// body is committed but carries no baseline record yet
		// gets the record in passing (the same recording
		// `truth baseline` performs explicitly).
		if recs, rerr := e.trailRecords(ctx.Feature.ID); rerr == nil && recs.baseline == nil {
			if bl := e.probeBaseline(ctx); bl.Status == BaselineCommitted {
				if err := e.appendFeatureEvent(ctx.Feature.ID, EventTruthBaselineRecorded, map[string]any{
					"baseline_commit": bl.Commit, "truth_sha256": bl.TruthSHA256,
					"canonical_branch": view.CanonicalBranch, "by": by, "auto": true,
				}); err != nil {
					return TruthPackageView{}, err
				}
				view.BaselineStatus, view.BaselineCommit = bl.Status, bl.Commit
				view.BaselineRecorded = true
			}
		}
		view.AlreadyFrozen = true
		return view, nil
	}
	// A package with a freeze record on its trail was frozen before:
	// the missing-surface waiver is history, not a choice made now.
	recs, err := e.trailRecords(ctx.Feature.ID)
	if err != nil {
		return TruthPackageView{}, err
	}
	pre, ok, err := e.freezePrecheck(ctx, by, recs.freeze == nil)
	if err != nil {
		return TruthPackageView{}, err
	}
	if !ok {
		pre.EventWarnings = append(pre.EventWarnings, e.recordPrecheckFailure(ctx, "truth.Freeze", pre)...)
		return pre, freezeBlockedError("truth.Freeze", pre)
	}
	return e.applyFreeze(ctx, EventTruthFrozen, map[string]any{"by": by})
}

// freezeBlockedError builds the typed failure for a blocked
// freeze/refreeze: the headline reason is the first block code.
func freezeBlockedError(op string, view TruthPackageView) error {
	code := ReasonTruthFreezeBlocked
	if len(view.BlockReasons) > 0 {
		code = view.BlockReasons[0]
	}
	return core.NewError(code, op, fmt.Sprintf(
		"package %s is blocked by the freeze precheck (%d finding(s)); first reasons: %s",
		view.Slug, len(view.Findings), strings.Join(view.BlockReasons, ", ")))
}

// restatementDetail is the human half of a restatement finding: the
// exact file and the fact that failed, so the author can repair it
// without guessing.
func restatementDetail(code string, rest gate.Restatement) string {
	file := rest.Path
	if file == "" {
		file = gate.RestatementFile
	}
	switch code {
	case core.ReasonRestatementRequired:
		return "a first freeze requires " + file + " (five sections, confirmed_by, body hash)"
	case core.ReasonRestatementUnconfirmed:
		return file + " has an empty confirmed_by; an unsigned restatement does not count as confirmation"
	case core.ReasonRestatementStale:
		return file + " body sha256 " + rest.BodySHA256 + " does not match the recorded hash " + rest.Hash
	case core.ReasonRestatementSectionsMissing:
		return file + " is missing required section(s): " + strings.Join(rest.MissingSections(), ", ")
	}
	return file + " failed the restatement check: " + code
}
