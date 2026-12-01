package skills

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// BridgeSchema is the version stamp of the host-bridge report.
const BridgeSchema = "beacon-host-bridge.v1"

// Bridge reason codes. A bridge is reported, never silently repaired: the
// kernel does not install, overwrite or launch the upstream executor.
const (
	ReasonBridgeUnsafe           = "bridge_checkout_unsafe"
	ReasonBridgeExecutorAbsent   = "bridge_executor_absent"
	ReasonBridgeExecutorPartial  = "bridge_executor_partial"
	ReasonBridgeReferenceBroken  = "bridge_reference_broken"
	ReasonBridgeHostSkillsAbsent = "bridge_host_skills_absent"
)

// Surface is one executor surface (skills/agents/hooks/playbooks) found under
// the executor root.
type Surface struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
	Path  string `json:"path"`
}

// Reference is one relative markdown link inside a skill body, resolved
// against the skill directory.
type Reference struct {
	Skill    string `json:"skill"`
	Ref      string `json:"ref"`
	Path     string `json:"path"`
	Resolved bool   `json:"resolved"`
}

// ExecutorReport describes one detected upstream executor install. Identity
// fields are read from the checkout itself; nothing is guessed from a name.
type ExecutorReport struct {
	CheckoutRoot    string      `json:"checkout_root,omitempty"`
	Source          string      `json:"source"`
	Licensing       string      `json:"licensing"`
	Verification    string      `json:"verification"`
	RuntimeVerified bool        `json:"runtime_verified"`
	Root            string      `json:"root"`
	Version         string      `json:"version,omitempty"`
	Commit          string      `json:"commit,omitempty"`
	Licenses        []string    `json:"licenses,omitempty"`
	Surfaces        []Surface   `json:"surfaces"`
	Missing         []string    `json:"missing,omitempty"`
	Broken          []Reference `json:"broken_references,omitempty"`
	Verdict         string      `json:"verdict"` // ready | partial | absent
	ReasonCodes     []string    `json:"reason_codes,omitempty"`
}

// BridgeReport is the deterministic host-bridge picture: what the host has
// installed, what the upstream executor provides, and the thin project rule
// that joins them.
type BridgeReport struct {
	Schema          string          `json:"schema"`
	Verification    string          `json:"verification"`
	RuntimeVerified bool            `json:"runtime_verified"`
	Host            string          `json:"host"`
	HostDir         string          `json:"host_dir"`
	Beacon          []string        `json:"beacon_skills"`
	Executor        *ExecutorReport `json:"executor,omitempty"`
	Contract        string          `json:"contract"`
	LoadHint        string          `json:"load_hint"`
	Verdict         string          `json:"verdict"` // ready | partial | absent
	ReasonCodes     []string        `json:"reason_codes,omitempty"`
}

var markdownLink = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// executorSurfaces is the ordered surface table. A surface counts the files a
// host would actually discover, not directories that merely exist.
var executorSurfaces = []struct {
	kind     string
	dir      string
	glob     string
	optional bool
}{
	{"skills", "skills", "*/SKILL.md", false},
	{"agents", "agents", "*.md", false},
	{"hooks", "hooks", "*.json", false},
	{"playbooks", "playbooks", "*.md", true},
}

// DetectExecutor inspects one checkout and reports the surfaces it really
// provides. It never writes, installs or upgrades anything.
func DetectExecutor(root string) *ExecutorReport {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	rep := &ExecutorReport{Root: abs, Surfaces: []Surface{}, Verdict: "absent", Source: "local checkout; upstream provenance not authenticated", Licensing: "file presence only; permission and obligations not verified", Verification: "static file inspection only; dependencies and host invocation unverified"}
	if strings.TrimSpace(root) == "" {
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeExecutorAbsent)
		return rep
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeExecutorAbsent)
		return rep
	}
	checkout, err := executorCheckoutRoot(abs)
	if err != nil {
		rep.Verdict = "partial"
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeUnsafe)
		return rep
	}
	rep.CheckoutRoot = checkout
	if _, err := executorContentHash(checkout); err != nil {
		rep.Verdict = "partial"
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeUnsafe)
		return rep
	}
	rep.Version = executorVersion(abs)
	rep.Commit = executorCommit(abs)
	rep.Licenses = licenseFiles(checkout)
	for _, s := range executorSurfaces {
		dir := filepath.Join(abs, s.dir)
		n := countFiles(dir, s.glob)
		if n > 0 {
			rep.Surfaces = append(rep.Surfaces, Surface{Kind: s.kind, Count: n, Path: dir})
			continue
		}
		if !s.optional {
			rep.Missing = append(rep.Missing, s.kind)
		}
	}
	if len(rep.Surfaces) == 0 {
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeExecutorAbsent)
		return rep
	}
	rep.Broken = brokenReferences(abs)
	switch {
	case len(rep.Missing) == 0 && len(rep.Broken) == 0:
		rep.Verdict = "ready"
	case len(rep.Missing) > 0:
		rep.Verdict = "partial"
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeExecutorPartial)
	}
	if len(rep.Broken) > 0 {
		rep.Verdict = "partial"
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeReferenceBroken)
	}
	return rep
}

func countFiles(dir, glob string) int {
	matches, err := filepath.Glob(filepath.Join(dir, glob))
	if err != nil {
		return 0
	}
	n := 0
	for _, m := range matches {
		if info, err := os.Stat(m); err == nil && !info.IsDir() {
			n++
		}
	}
	return n
}

// executorVersion searches from the plugin directory through the checkout root.
// A missing stamp is reported as empty.
func executorVersion(root string) string {
	checkout, err := executorCheckoutRoot(root)
	if err != nil {
		return ""
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	for dir := root; ; dir = filepath.Dir(dir) {
		if raw, err := os.ReadFile(filepath.Join(dir, "VERSION")); err == nil {
			if v := strings.TrimSpace(string(raw)); v != "" {
				return v
			}
		}
		if v := packageJSONVersion(filepath.Join(dir, "package.json")); v != "" {
			return v
		}
		if dir == checkout || filepath.Dir(dir) == dir {
			break
		}
	}
	return ""
}

func packageJSONVersion(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var doc struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ""
	}
	return strings.TrimSpace(doc.Version)
}

func executorCommit(root string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func licenseFiles(root string) []string {
	var out []string
	entries, err := os.ReadDir(root)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToUpper(e.Name())
		if strings.HasPrefix(name, "LICENSE") || strings.HasPrefix(name, "NOTICE") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// brokenReferences resolves every relative markdown link in each skill body.
// The check is deliberately local: it proves the files a skill points at are
// present in this checkout, and nothing about how a model will read them.
func brokenReferences(root string) []Reference {
	var out []Reference
	checkout, rootErr := executorCheckoutRoot(root)
	skillDirs, err := filepath.Glob(filepath.Join(root, "skills", "*", "SKILL.md"))
	if err != nil {
		return out
	}
	sort.Strings(skillDirs)
	for _, skill := range skillDirs {
		raw, err := os.ReadFile(skill)
		if err != nil {
			continue
		}
		name := filepath.Base(filepath.Dir(skill))
		dir := filepath.Dir(skill)
		for _, m := range markdownLink.FindAllStringSubmatch(string(raw), -1) {
			ref := strings.TrimSpace(strings.SplitN(m[1], "#", 2)[0])
			if ref == "" || strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") ||
				strings.HasPrefix(ref, "mailto:") || strings.HasPrefix(ref, "/") {
				continue
			}
			if !strings.HasSuffix(ref, ".md") {
				continue
			}
			path := filepath.Join(dir, filepath.FromSlash(ref))
			info, statErr := os.Stat(path)
			canonical, canonicalErr := filepath.EvalSymlinks(path)
			rel, relErr := filepath.Rel(checkout, canonical)
			resolved := statErr == nil && !info.IsDir() && rootErr == nil && canonicalErr == nil && relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
			r := Reference{Skill: name, Ref: ref, Path: path, Resolved: resolved}
			if !r.Resolved {
				out = append(out, r)
			}
		}
	}
	return out
}

// DetectBridge composes the host view, the executor view and the project rule.
// An empty executorRoot is reported as absent; it is never searched for in
// machine-specific locations.
func DetectBridge(host, home, executorRoot string) (BridgeReport, error) {
	rep := BridgeReport{Schema: BridgeSchema, Host: canonicalHost(host), Verification: "static file inspection only; ready does not mean host compatibility or runtime verified"}
	dir, err := HostDir(host, home)
	if err != nil {
		return BridgeReport{}, err
	}
	rep.HostDir = dir
	rep.Beacon = installedSkills(dir)
	if len(rep.Beacon) == 0 {
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeHostSkillsAbsent)
	}
	if strings.TrimSpace(executorRoot) != "" {
		rep.Executor = DetectExecutor(executorRoot)
		if rep.Executor != nil {
			rep.ReasonCodes = append(rep.ReasonCodes, rep.Executor.ReasonCodes...)
		}
	} else {
		rep.ReasonCodes = append(rep.ReasonCodes, ReasonBridgeExecutorAbsent)
	}
	rep.Verdict = bridgeVerdict(rep)
	rep.Contract = bridgeContract(rep)
	rep.LoadHint = "load this rule in the project's host instruction file before the first beacon or executor call"
	return rep, nil
}

func bridgeVerdict(rep BridgeReport) string {
	switch {
	case rep.Executor == nil || rep.Executor.Verdict == "absent":
		return "absent"
	case len(rep.Beacon) == 0 || rep.Executor.Verdict != "ready":
		return "partial"
	default:
		return "ready"
	}
}

// bridgeContract is the thin project rule from the delivery-loop decision:
// the executor keeps its own skills, beacon owns the requirement baseline,
// evidence and gates, and neither replaces the other.
func bridgeContract(rep BridgeReport) string {
	var b strings.Builder
	b.WriteString("# Beacon bridge rule\n\n")
	b.WriteString("This project delivers through beacon-go requirements and an installed host executor.\n")
	b.WriteString("Both stay authoritative in their own lane; neither is copied, renamed or overridden.\n\n")
	b.WriteString("## Lane split\n\n")
	b.WriteString("- beacon-go owns the confirmed requirement baseline, scope, acceptance contract, evidence binding and gate verdicts.\n")
	b.WriteString("- The host executor owns planning, parallel agents, worktrees and driving the real application.\n")
	b.WriteString("- The kernel never calls a model and never starts an agent. The executor never freezes requirements.\n\n")
	b.WriteString("## Required order\n\n")
	b.WriteString("1. Read the current requirement baseline and the invalidated evidence before acting.\n")
	b.WriteString("2. If the target or acceptance is unconfirmed, clarify or propose an exploration experiment; do not freeze.\n")
	b.WriteString("3. Pick the executor's own skill by risk. Do not rename or copy them.\n")
	b.WriteString("4. Prove behaviour with the project's real driver, then bind the result to the requirement baseline.\n")
	b.WriteString("5. A code change evaluates the regression scope first. A requirement change goes through the controlled change path and waits for approval.\n")
	b.WriteString("6. A check that could not run is reported as unverified. Never report a pass from an old artifact or a skipped check.\n\n")
	b.WriteString("## Detected state\n\n")
	b.WriteString("Static file inspection only. A ready verdict does not verify dependency completeness, licensing permission, project rule loading, host compatibility or actual executor invocation. Runtime remains unverified.\n\n")
	b.WriteString("- host: `" + rep.Host + "` (" + rep.HostDir + ")\n")
	if rep.Executor == nil {
		b.WriteString("- executor: not detected\n")
	} else {
		b.WriteString("- executor root: `" + rep.Executor.Root + "`\n")
		b.WriteString("- checkout coverage root: `" + rep.Executor.CheckoutRoot + "`\n")
		b.WriteString("- source: " + rep.Executor.Source + "\n")
		b.WriteString("- licensing: " + rep.Executor.Licensing + "\n")
		if rep.Executor.Version != "" {
			b.WriteString("- executor version: `" + rep.Executor.Version + "`\n")
		}
		if rep.Executor.Commit != "" {
			b.WriteString("- executor commit: `" + rep.Executor.Commit + "`\n")
		}
		kinds := make([]string, 0, len(rep.Executor.Surfaces))
		for _, s := range rep.Executor.Surfaces {
			kinds = append(kinds, s.Kind+"="+strconv.Itoa(s.Count))
		}
		b.WriteString("- executor surfaces: " + strings.Join(kinds, ", ") + "\n")
		if len(rep.Executor.Missing) > 0 {
			b.WriteString("- executor surfaces missing: " + strings.Join(rep.Executor.Missing, ", ") + "\n")
		}
		if len(rep.Executor.Broken) > 0 {
			b.WriteString("- unresolved skill references: " + strconv.Itoa(len(rep.Executor.Broken)) + "\n")
		}
	}
	b.WriteString("- beacon skills installed here: " + strconv.Itoa(len(rep.Beacon)) + "\n")
	return b.String()
}
