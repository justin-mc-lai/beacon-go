package orchestrator

import (
	"encoding/json"

	"beacon-go/internal/core"
	"beacon-go/internal/store"
)

// Code2TruthView is the intake surface's result.
type Code2TruthView struct {
	Slug           string                `json:"slug"`
	Version        string                `json:"version"`
	TargetRoot     string                `json:"target_project_root"`
	Status         string                `json:"status"` // candidate
	TruthAuthority bool                  `json:"truth_authority"`
	Inventory      Code2TruthInventory   `json:"source_inventory"`
	Claims         []Code2TruthClaim     `json:"candidate_claims"`
	Ambiguity      []Code2TruthAmbiguity `json:"ambiguity,omitempty"`
	IntakeJSON     string                `json:"intake_json_path"`
	IntakeMarkdown string                `json:"intake_markdown_path"`
	PackageCreated bool                  `json:"package_created"`
	TreeMapping    string                `json:"tree_mapping"`
	Planning       Code2TruthPlanning    `json:"planning"`
}

// Code2TruthPlanning is a handoff, not a verdict that the host has executed it.
type Code2TruthPlanning struct {
	NextSkill             string   `json:"next_skill"`
	Owner                 string   `json:"owner"`
	CandidateTreeRequired bool     `json:"candidate_tree_required"`
	UserReviewRequired    bool     `json:"user_review_required"`
	AutoFreeze            bool     `json:"auto_freeze"`
	Steps                 []string `json:"steps"`
}

func code2TruthPlanning() Code2TruthPlanning {
	return Code2TruthPlanning{
		NextSkill: "beacon-go-plan", Owner: "host", CandidateTreeRequired: true,
		UserReviewRequired: true, AutoFreeze: false,
		Steps: []string{
			"Read source entry points, callers, tests and existing truth; missing requirements are an investigation input, not a reason to stop.",
			"Reconstruct observable behavior and domain FSM; separate current behavior, defects, proposed improvements and unknowns.",
			"Reconcile existing node IDs, then produce intent -> module -> feature -> touchpoint proposals with source refs, ACs and verification scope.",
			"Account for every scoped source/behavior in coverage_manifest as covered, excluded with reason, or unknown; report module_count and review findings.",
			"Hand the candidate tree and unresolved scope decisions to beacon-go-truth for canonical formation and HTML review; ask the user to approve the reviewed content before freeze.",
		},
	}
}

// Code2TruthRegion is one area in a multi-area intake.
type Code2TruthRegion struct {
	Area   string `json:"area"`
	Target string `json:"target"`
	Slug   string `json:"slug"`
	Files  int    `json:"files"`
	Claims int    `json:"claims"`
}

// Code2TruthBatchView is the result of a multi-area intake.
type Code2TruthBatchView struct {
	BaseFeature string             `json:"base_feature"`
	Areas       []Code2TruthView   `json:"areas"`
	Regions     []Code2TruthRegion `json:"regions"`
}

// Code2TruthIntake runs one intake: scan the target, persist
// the Python-shaped intake artifacts under
// .beacon/code2truth/<slug>/, create the draft package via the
// normal create path, and stamp the claims into its truth.md
// under the reverse-draft banner.
func (e *Engine) Code2TruthIntake(projectRoot, version, slug, targetRoot, by string) (Code2TruthView, error) {
	return e.code2TruthIntake(projectRoot, version, slug, targetRoot, by, 500, true)
}

// Code2TruthIntakeLimit is Code2TruthIntake with an explicit file cap
// (maxFiles <= 0 scans every candidate).
func (e *Engine) Code2TruthIntakeLimit(projectRoot, version, slug, targetRoot, by string, maxFiles int) (Code2TruthView, error) {
	return e.code2TruthIntake(projectRoot, version, slug, targetRoot, by, maxFiles, true)
}

// PlanCode2TruthIntake works before any feature package or tree exists. It only
// records support evidence; semantic reconstruction remains the host's work.
func (e *Engine) PlanCode2TruthIntake(projectRoot, version, slug, targetRoot, by string) (Code2TruthView, error) {
	return e.code2TruthIntake(projectRoot, version, slug, targetRoot, by, 500, false)
}

// PlanCode2TruthIntakeLimit is the plan intake with an explicit file cap
// (maxFiles <= 0 scans every candidate).
func (e *Engine) PlanCode2TruthIntakeLimit(projectRoot, version, slug, targetRoot, by string, maxFiles int) (Code2TruthView, error) {
	return e.code2TruthIntake(projectRoot, version, slug, targetRoot, by, maxFiles, false)
}

func (e *Engine) code2TruthIntake(projectRoot, version, slug, targetRoot, by string, maxFiles int, createPackage bool) (Code2TruthView, error) {
	requestedVersion := version
	if !slugRe.MatchString(slug) {
		return Code2TruthView{}, core.NewError(ReasonTruthSlugInvalid, "plan.Code2Truth", "invalid intake slug: "+slug)
	}
	projectRoot = store.ResolveRootPath(projectRoot)
	targets, err := NormalizeCode2TruthTargets([]string{targetRoot})
	if err != nil {
		return Code2TruthView{}, err
	}
	targetAbs := targets[0]
	inv := collectCode2TruthInventory(targetAbs, maxFiles)
	providerAvailable, providerRefs := detectUnderstandAnything(targetAbs)
	claims, ambiguity := buildCandidateClaims(inv, providerAvailable, providerRefs)
	if len(claims) == 0 {
		return Code2TruthView{}, core.NewError(core.ReasonCode2TruthClaimsEmpty, "truth.Code2Truth",
			"intake produced no reviewable claim; empty claim tables are an intake failure")
	}
	if err := validateIntakeCoverage(inv, claims); err != nil {
		return Code2TruthView{}, err
	}
	if ambiguity == nil {
		ambiguity = []Code2TruthAmbiguity{}
	}
	var ctx store.FeatureContext
	var legacyLocation store.FeatureContext
	var legacyPackage string
	if createPackage {
		var err error
		legacyLocation, legacyPackage, err = e.truthPackageLocation(projectRoot, version, slug)
		if err != nil {
			return Code2TruthView{}, err
		}
		version = legacyLocation.Version.Version
	} else {
		proj, err := e.store.Projects().GetByRootPath(projectRoot)
		if err != nil {
			return Code2TruthView{}, core.NewError(ReasonProjectNotRegistered, "plan.Code2Truth", "project not registered: "+projectRoot)
		}
		if version == "" || version == "current" {
			ver, err := e.store.Projects().CurrentVersion(proj.ID)
			if err != nil {
				return Code2TruthView{}, err
			}
			version = ver.Version
		} else {
			norm, err := NormalizeDocsVersion(version)
			if err != nil {
				return Code2TruthView{}, err
			}
			versions, err := e.store.Projects().ListVersions(proj.ID)
			if err != nil {
				return Code2TruthView{}, err
			}
			found := false
			for _, ver := range versions {
				found = found || ver.Version == norm
			}
			if !found {
				return Code2TruthView{}, core.NewError(ReasonTruthVersionMissing, "plan.Code2Truth", "version not registered: "+norm)
			}
			version = norm
		}
	}
	planning := code2TruthPlanning()

	// Intake artifacts (Python's output shape, minus lighthouse).
	output, err := openCode2TruthOutput(projectRoot, slug)
	if err != nil {
		return Code2TruthView{}, err
	}
	defer output.Close()
	payload := map[string]any{
		"schema_version": "1.0", "artifact": "code2truth-intake",
		"status": "candidate", "feature": slug, "version": version,
		"target_project_root": targetAbs, "generated_at": nowISO(),
		"authority": "support_evidence_only", "truth_authority": false,
		"tree_mapping":      code2TruthTreeMapping,
		"formal_truth_rule": "canonical intent-tree JSON is the sole requirement authority; code is evidence for candidate reconstruction, reviewed by the user before truth freeze",
		"planning":          planning,
		"source_inventory":  inv,
		"candidate_truth": map[string]any{
			"status": "candidate", "truth_authority": false,
			"claims": claims, "ambiguity": ambiguity,
		},
		"promotion_gate": map[string]any{
			"user_confirmation_required":   true,
			"direct_package_write_allowed": false,
			"route":                        "beacon-go-plan -> beacon-go-truth; existing frozen nodes use beacon change request",
		},
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return Code2TruthView{}, err
	}
	if err := writeCode2TruthArtifact(output, "intake.json", append(raw, '\n')); err != nil {
		return Code2TruthView{}, err
	}
	md := renderCode2TruthMarkdown(slug, targetAbs, inv, claims, ambiguity, providerAvailable)
	if err := writeCode2TruthArtifact(output, "intake.md", []byte(md)); err != nil {
		return Code2TruthView{}, err
	}

	if createPackage {
		pkg, err := e.persistTruthPackage(legacyLocation, legacyPackage, requestedVersion, slug, false)
		if err != nil {
			return Code2TruthView{}, err
		}
		ctx, err = e.featureContext(pkg.FeatureID)
		if err != nil {
			return Code2TruthView{}, err
		}
		text, err := readTruthText(ctx)
		if err != nil {
			return Code2TruthView{}, err
		}
		text, _ = setFrontmatterScalar(text, "code2truth_candidate", "true")
		text = replaceSection(text, "## Code2Truth 反推草稿", renderCode2TruthSection(targetAbs, inv, claims, ambiguity))
		if err := writeTruthText(ctx, text); err != nil {
			return Code2TruthView{}, err
		}
		_ = e.appendFeatureEvent(ctx.Feature.ID, EventTruthCode2Truth, map[string]any{
			"by": by, "target": targetAbs, "claims": len(claims),
			"files": inv.FileCount, "intake": ".beacon/code2truth/" + slug + "/intake.json",
		})
	}
	return Code2TruthView{
		Slug: slug, Version: version, TargetRoot: targetAbs,
		Status: "candidate", TruthAuthority: false,
		Inventory: inv, Claims: claims, Ambiguity: ambiguity,
		IntakeJSON:     ".beacon/code2truth/" + slug + "/intake.json",
		IntakeMarkdown: ".beacon/code2truth/" + slug + "/intake.md",
		PackageCreated: createPackage, TreeMapping: code2TruthTreeMapping, Planning: planning,
	}, nil
}
