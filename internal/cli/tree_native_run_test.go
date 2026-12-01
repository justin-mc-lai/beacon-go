package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beacon-go/internal/core"

	"beacon-go/internal/intenttree"
	"beacon-go/internal/orchestrator"
	"beacon-go/internal/store"
)

func nativeRunFixture(t *testing.T) (string, string, string, orchestrator.TreeRunAuthorization) {
	t.Helper()
	root := treeTestEnv(t)
	seedFreezeTree(t, root, false)
	for _, id := range []string{"t1", "t2", "f", "m", "root"} {
		if _, err := freeze(t, root, id); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(root, "docs/beacon/v0.1.0/tree")
	ids, err := intenttree.ListSnapshots(dir)
	if err != nil || len(ids) != 1 {
		t.Fatalf("snapshots: %v %v", ids, err)
	}
	scope, err := intenttree.ResolveFrozenScope(dir, "v0.1.0", "m", ids[0])
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, value any) orchestrator.TreeRunFile {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(raw)
		return orchestrator.TreeRunFile{Path: name, SHA256: hex.EncodeToString(hash[:])}
	}
	requirements := []string{"t1#t1-1", "t2#t2-1"}
	auth := orchestrator.TreeRunAuthorization{Schema: "beacon-tree-run-authorization.v1", ProjectRoot: store.ResolveRootPath(root), Version: "v0.1.0", ScopeHash: scope.ScopeHash, Maker: "maker", MakerExecution: "maker-session", Reviewer: "reviewer", ReviewerExecution: "independent-task", ReviewVerdict: "pass", RequiredRequirements: requirements, EvaluatedRequirements: requirements, BlockingFindings: []string{}, HumanConfirmedBy: "fixture-user"}
	html, err := intenttree.RenderFrozenScope(dir, scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "review.html"), html, 0600); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(html)
	auth.HTML = orchestrator.TreeRunFile{Path: "review.html", SHA256: hex.EncodeToString(hash[:])}
	for i, schema := range []string{"beacon-tree-review.v1", "beacon-host-review-execution.v1", "beacon-tree-run-coverage.v1"} {
		record := orchestrator.TreeRunAttestation{Schema: schema, ScopeHash: scope.ScopeHash, MakerExecution: auth.MakerExecution, ReviewerExecution: auth.ReviewerExecution, Verdict: "pass", Requirements: requirements}
		if i == 1 {
			record.Launch = &orchestrator.TreeReviewLaunch{Tool: "functions.task", TaskID: auth.ReviewerExecution, ParentExecution: auth.MakerExecution, RequestScopeHash: scope.ScopeHash, Output: auth.Review}
			record.Launch.Request = write("host-request.json", orchestrator.TreeHostToolRecord{Tool: "functions.task", ParentExecution: auth.MakerExecution, ScopeHash: scope.ScopeHash, CallID: "fixture-call"})
			record.Launch.Result = write("host-result.json", orchestrator.TreeHostToolRecord{Tool: "functions.task", TaskID: auth.ReviewerExecution, ParentExecution: auth.MakerExecution, ScopeHash: scope.ScopeHash, OutputSHA256: auth.Review.SHA256, CallID: "fixture-call"})
		}
		if i == 2 {
			record.Contracts = scope.Nodes
		}
		ref := write([]string{"review.json", "execution.json", "coverage.json"}[i], record)
		switch i {
		case 0:
			auth.Review = ref
		case 1:
			auth.ExecutionRecord = ref
		case 2:
			auth.Coverage = ref
		}
	}
	auth.Approval = write("approval.json", orchestrator.TreeRunAttestation{Schema: "beacon-tree-human-approval.v1", ScopeHash: scope.ScopeHash, MakerExecution: auth.MakerExecution, ReviewerExecution: auth.ReviewerExecution, Verdict: "pass", Requirements: requirements, HumanConfirmedBy: auth.HumanConfirmedBy, HTMLSHA256: auth.HTML.SHA256, CoverageSHA256: auth.Coverage.SHA256})
	write("authorization.json", auth)
	return root, ids[0], "authorization.json", auth
}

func TestTreeNativeRunHostToolRecords(t *testing.T) {
	for _, tool := range []string{"functions.task", "functions.subagent"} {
		for _, scenario := range []string{
			"valid", "request-task-present", "unknown-tool", "empty-tool", "blank-tool", "padded-tool",
			"launch-tool-mismatch", "request-tool-mismatch", "response-tool-mismatch",
			"launch-task", "request-task", "response-task", "empty-response-task",
			"launch-parent", "request-parent", "response-parent", "empty-call", "blank-call", "response-call",
			"launch-scope", "request-scope", "response-scope", "output-path", "output-hash", "response-output",
		} {
			t.Run(tool+"/"+scenario, func(t *testing.T) {
				root, snapshot, authorization, auth := nativeRunFixture(t)
				read := func(ref orchestrator.TreeRunFile, value any) {
					raw, err := os.ReadFile(filepath.Join(root, ref.Path))
					if err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal(raw, value); err != nil {
						t.Fatal(err)
					}
				}
				write := func(ref *orchestrator.TreeRunFile, value any) {
					raw, err := json.Marshal(value)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(root, ref.Path), raw, 0600); err != nil {
						t.Fatal(err)
					}
					hash := sha256.Sum256(raw)
					ref.SHA256 = hex.EncodeToString(hash[:])
				}
				var execution orchestrator.TreeRunAttestation
				read(auth.ExecutionRecord, &execution)
				launch := execution.Launch
				var request, response orchestrator.TreeHostToolRecord
				read(launch.Request, &request)
				read(launch.Result, &response)
				launch.Tool, request.Tool, response.Tool = tool, tool, tool
				otherTool := "functions.subagent"
				if tool == otherTool {
					otherTool = "functions.task"
				}
				switch scenario {
				case "request-task-present":
					request.TaskID = response.TaskID
				case "unknown-tool":
					launch.Tool, request.Tool, response.Tool = "functions.other", "functions.other", "functions.other"
				case "empty-tool":
					launch.Tool, request.Tool, response.Tool = "", "", ""
				case "blank-tool":
					launch.Tool, request.Tool, response.Tool = " \t", " \t", " \t"
				case "padded-tool":
					launch.Tool, request.Tool, response.Tool = " "+tool, " "+tool, " "+tool
				case "launch-tool-mismatch":
					launch.Tool = otherTool
				case "request-tool-mismatch":
					request.Tool = otherTool
				case "response-tool-mismatch":
					response.Tool = otherTool
				case "launch-task":
					launch.TaskID = "other-session"
				case "request-task":
					request.TaskID = "other-session"
				case "response-task":
					response.TaskID = "other-session"
				case "empty-response-task":
					response.TaskID = ""
				case "launch-parent":
					launch.ParentExecution = "other-parent"
				case "request-parent":
					request.ParentExecution = "other-parent"
				case "response-parent":
					response.ParentExecution = "other-parent"
				case "empty-call":
					request.CallID, response.CallID = "", ""
				case "blank-call":
					request.CallID, response.CallID = " \t", " \t"
				case "response-call":
					response.CallID = "other-call"
				case "launch-scope":
					launch.RequestScopeHash = strings.Repeat("f", 64)
				case "request-scope":
					request.ScopeHash = strings.Repeat("f", 64)
				case "response-scope":
					response.ScopeHash = strings.Repeat("f", 64)
				case "output-path":
					launch.Output.Path = "./" + auth.Review.Path
				case "output-hash":
					launch.Output.SHA256 = strings.Repeat("f", 64)
				case "response-output":
					response.OutputSHA256 = strings.Repeat("f", 64)
				}
				write(&launch.Request, request)
				write(&launch.Result, response)
				write(&auth.ExecutionRecord, execution)
				write(&orchestrator.TreeRunFile{Path: authorization}, auth)
				out, err := runCLI(t, "goal", "run", "--project", root, "--version", "v0.1.0", "--node", "m", "--snapshot", snapshot, "--authorization", authorization, "--executor-id", "maker", "--json")
				valid := scenario == "valid" || scenario == "request-task-present"
				if valid {
					if err != nil {
						t.Fatalf("valid %s host records rejected: %s %v", tool, out, err)
					}
					if runID, ok := parseDoc(t, out)["run_id"].(string); !ok || runID == "" {
						t.Fatalf("created run missing ID: %s", out)
					}
				} else if err == nil || !strings.Contains(out+err.Error(), "tree_run_binding_invalid") {
					t.Fatalf("tampered host records must fail binding validation: %s %v", out, err)
				}
				st, err := store.Open(storePathFromEnv(t))
				if err != nil {
					t.Fatal(err)
				}
				defer st.Close()
				var count int
				want := 0
				if valid {
					want = 1
				}
				if err := st.DB().QueryRow(`SELECT count(*) FROM runs`).Scan(&count); err != nil || count != want {
					t.Fatalf("persisted runs: got %d, want %d: %v", count, want, err)
				}
			})
		}
	}
}

func TestTreeNativeRunCreatesAdmitsWithoutPackage(t *testing.T) {
	root, snapshot, authorization, _ := nativeRunFixture(t)
	out := mustRun(t, "goal", "run", "--project", root, "--version", "v0.1.0", "--node", "m", "--snapshot", snapshot, "--authorization", authorization, "--executor-id", "maker", "--json")
	view := parseDoc(t, out)
	runID := view["run_id"].(string)
	if view["tree_node_id"] != "m" || view["blocked"] != true {
		t.Fatalf("native view: %s", out)
	}
	refused, refusal := runCLI(t, "implement", "admit", "--run-id", runID, "--json")
	if refusal == nil || !strings.Contains(refused, "tree_run_worktree_invalid") {
		t.Fatalf("nonGit admitted: %s %v", refused, refusal)
	}
	st, err := store.Open(storePathFromEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	var count int
	err = st.DB().QueryRow(`SELECT count(*) FROM feature_packages`).Scan(&count)
	st.Close()
	if err != nil || count != 0 {
		t.Fatalf("package dependency: %d %v", count, err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs/beacon/v0.1.0/features")); !os.IsNotExist(err) {
		t.Fatalf("derived package files created: %v", err)
	}
	tickOut, tickErr := runCLI(t, "goal", "tick", "--run-id", runID, "--by", "maker", "--json")
	if tickErr == nil || !strings.Contains(tickOut+tickErr.Error(), "tree_verify_gate_missing") {
		t.Fatalf("tree tick must be blocked by the T3c verify gate, not fall back to a package path: %s %v", tickOut, tickErr)
	}
	if err := os.WriteFile(filepath.Join(root, "review.json"), []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = runCLI(t, "implement", "admit", "--run-id", runID, "--json")
	if err == nil || !strings.Contains(out, "tree_run_authorization_changed") {
		t.Fatalf("stale review admitted: %s %v", out, err)
	}
}

func TestTreeNativeRunRejectsUnreviewedPartialAndSelfReview(t *testing.T) {
	for _, scenario := range []string{"self-review", "partial-review", "zero-evaluation", "missing-record", "wrong-scope", "blocked-findings", "record-semantic-forgery", "duplicate-json-key", "case-alias-key", "unicode-case-alias-key", "unbound-html", "missing-host-launch", "conflicting-host-task"} {
		t.Run(scenario, func(t *testing.T) {
			root, snapshot, authorization, auth := nativeRunFixture(t)
			switch scenario {
			case "self-review":
				auth.ReviewerExecution = auth.MakerExecution
			case "partial-review":
				auth.RequiredRequirements = auth.RequiredRequirements[:1]
				auth.EvaluatedRequirements = auth.EvaluatedRequirements[:1]
			case "zero-evaluation":
				auth.EvaluatedRequirements = nil
			case "missing-record":
				auth.ExecutionRecord.Path = "missing.json"
			case "wrong-scope":
				auth.ScopeHash = strings.Repeat("f", 64)
			case "blocked-findings":
				auth.BlockingFindings = []string{"unresolved"}
			case "record-semantic-forgery":
				raw := []byte(`{"schema":"beacon-tree-review.v1","scope_hash":"other"}`)
				if err := os.WriteFile(filepath.Join(root, "review.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
				hash := sha256.Sum256(raw)
				auth.Review.SHA256 = hex.EncodeToString(hash[:])
			case "unbound-html":
				raw := []byte("unrelated HTML")
				if err := os.WriteFile(filepath.Join(root, "review.html"), raw, 0600); err != nil {
					t.Fatal(err)
				}
				hash := sha256.Sum256(raw)
				auth.HTML.SHA256 = hex.EncodeToString(hash[:])
			case "missing-host-launch":
				raw, _ := json.Marshal(orchestrator.TreeRunAttestation{Schema: "beacon-host-review-execution.v1", ScopeHash: auth.ScopeHash, MakerExecution: auth.MakerExecution, ReviewerExecution: auth.ReviewerExecution, Verdict: "pass", Requirements: auth.RequiredRequirements})
				if err := os.WriteFile(filepath.Join(root, "execution.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
				hash := sha256.Sum256(raw)
				auth.ExecutionRecord.SHA256 = hex.EncodeToString(hash[:])
			case "conflicting-host-task":
				path := filepath.Join(root, "host-request.json")
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var request orchestrator.TreeHostToolRecord
				if err := json.Unmarshal(raw, &request); err != nil {
					t.Fatal(err)
				}
				request.TaskID = "different-task"
				raw, _ = json.Marshal(request)
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
				hash := sha256.Sum256(raw)
				path = filepath.Join(root, "execution.json")
				raw, err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var execution orchestrator.TreeRunAttestation
				if err := json.Unmarshal(raw, &execution); err != nil {
					t.Fatal(err)
				}
				execution.Launch.Request.SHA256 = hex.EncodeToString(hash[:])
				raw, _ = json.Marshal(execution)
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
				hash = sha256.Sum256(raw)
				auth.ExecutionRecord.SHA256 = hex.EncodeToString(hash[:])
			}
			raw, err := json.Marshal(auth)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "duplicate-json-key" {
				raw = []byte(strings.Replace(string(raw), "{", `{"maker":"other",`, 1))
			}
			if scenario == "case-alias-key" {
				raw = []byte(strings.Replace(string(raw), "{", `{"MAKER":"other",`, 1))
			}
			if scenario == "unicode-case-alias-key" {
				raw = []byte(strings.Replace(string(raw), "{", `{"ſcope_hash":"other",`, 1))
			}
			if err := os.WriteFile(filepath.Join(root, authorization), raw, 0600); err != nil {
				t.Fatal(err)
			}
			out, err := runCLI(t, "goal", "run", "--project", root, "--version", "v0.1.0", "--node", "m", "--snapshot", snapshot, "--authorization", authorization, "--executor-id", "maker", "--json")
			if err == nil {
				t.Fatalf("invalid authorization created run: %s", out)
			}
			st, err := store.Open(storePathFromEnv(t))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			var count int
			if err := st.DB().QueryRow(`SELECT count(*) FROM runs`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("partial run persisted: %d %v", count, err)
			}
		})
	}
}

func TestTreeNativeRunBindingCannotBeRewritten(t *testing.T) {
	root, snapshot, authorization, _ := nativeRunFixture(t)
	view := parseDoc(t, mustRun(t, "goal", "run", "--project", root, "--version", "v0.1.0", "--node", "m", "--snapshot", snapshot, "--authorization", authorization, "--executor-id", "maker", "--json"))
	st, err := store.Open(storePathFromEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	runID := view["run_id"].(string)
	if err := st.Runs().UpdateRunState(runID, core.RunRunning, json.RawMessage(`{"scope":{"nodes":[]}}`), nil); err == nil {
		t.Fatal("tree binding mutable through state update")
	}
	if _, err := st.Runs().UpdateRunStateCAS(runID, json.RawMessage(`{}`), core.RunRunning, json.RawMessage(`{}`), nil); err != nil {
		t.Fatalf("nonmatching CAS should not mutate: %v", err)
	}
	for _, statement := range []string{
		`INSERT OR REPLACE INTO runs SELECT id,feature_id,run_kind,status,iteration,started_at,ended_at,'{}',record_origin,project_version_id,node_id,contract_fingerprint,scope_hash FROM runs WHERE id=?`,
		`DELETE FROM runs WHERE id=?`,
		`INSERT OR REPLACE INTO runs(rowid,id,feature_id,run_kind,status,iteration,started_at,ended_at,metadata_json,record_origin,project_version_id,node_id,contract_fingerprint,scope_hash) SELECT rowid,'replacement-id',feature_id,run_kind,status,iteration,started_at,ended_at,metadata_json,record_origin,project_version_id,node_id,contract_fingerprint,scope_hash FROM runs WHERE id=?`,
	} {
		if _, err := st.DB().Exec(statement, runID); err == nil {
			t.Fatalf("tree binding replaced/deleted: %s", statement)
		}
	}
	if err := st.Runs().UpdateStatus(runID, core.RunClosed); err != nil {
		t.Fatal(err)
	}
	st.Close()
	out, err := runCLI(t, "implement", "admit", "--run-id", runID, "--json")
	if err == nil || !strings.Contains(out, "tree_run_not_active") {
		t.Fatalf("closed run admitted: %s %v", out, err)
	}
}

func TestTreeNativeRunGitAdmissionRequiresCommittedBaselineAndTopology(t *testing.T) {
	root, snapshot, authorization, auth := nativeRunFixture(t)
	gitCLI(t, root, "init", "-b", "main")
	raw, err := json.Marshal(auth)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, authorization), raw, 0600); err != nil {
		t.Fatal(err)
	}
	view := parseDoc(t, mustRun(t, "goal", "run", "--project", root, "--version", "v0.1.0", "--node", "m", "--snapshot", snapshot, "--authorization", authorization, "--executor-id", "maker", "--json"))
	runID := view["run_id"].(string)
	out, err := runCLI(t, "implement", "admit", "--run-id", runID, "--json")
	if err == nil || !strings.Contains(out, "canonical_refreeze_not_committed") || !strings.Contains(out, "topology_gate_missing") {
		t.Fatalf("uncommitted/missing topology admitted: %s %v", out, err)
	}
	auth.Topology = &orchestrator.BranchContext{Schema: orchestrator.BranchContextSchema, TopologyKind: orchestrator.TopologySingleRepo, Confirmed: true, Scopes: []orchestrator.BranchScope{{ScopeID: "project", GitRoot: store.ResolveRootPath(root), WorktreePath: store.ResolveRootPath(root), Role: "primary", Writable: true, DirtyPolicy: "fail_closed"}}}
	raw, err = json.Marshal(auth)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, authorization), raw, 0600); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, root, "add", ".")
	gitCLI(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@local", "commit", "-m", "fixture frozen baseline")
	view = parseDoc(t, mustRun(t, "goal", "run", "--project", root, "--version", "v0.1.0", "--node", "m", "--snapshot", snapshot, "--authorization", authorization, "--executor-id", "maker", "--json"))
	runID = view["run_id"].(string)
	out = mustRun(t, "implement", "admit", "--run-id", runID, "--json")
	if parseDoc(t, out)["allow_implement"] != true {
		t.Fatalf("committed tree not admitted: %s", out)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("fixture=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = runCLI(t, "implement", "admit", "--run-id", runID, "--json")
	if err == nil || !strings.Contains(out, "unscoped_dirty_state") {
		t.Fatalf("protected dirty path admitted: %s %v", out, err)
	}
	if err := os.Remove(filepath.Join(root, ".env")); err != nil {
		t.Fatal(err)
	}
	// An ignored immutable body is not a committed requirement baseline.
	body := filepath.ToSlash(filepath.Join("docs/beacon/v0.1.0/tree/snapshots", snapshot, "nodes/t1.json"))
	gitCLI(t, root, "rm", "--cached", body)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(body+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, root, "add", ".gitignore")
	gitCLI(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@local", "commit", "-m", "fixture ignored snapshot body")
	out, err = runCLI(t, "implement", "admit", "--run-id", runID, "--json")
	if err == nil || !strings.Contains(out, "baseline_bodies_committed") {
		t.Fatalf("ignored uncommitted snapshot body admitted: %s %v", out, err)
	}
}

func TestTreeNativeRunRejectsTopologyFilteringAwayProject(t *testing.T) {
	root, snapshot, authorization, auth := nativeRunFixture(t)
	gitCLI(t, root, "init", "-b", "main")
	auth.Topology = &orchestrator.BranchContext{Schema: orchestrator.BranchContextSchema, TopologyKind: orchestrator.TopologySingleRepo, Confirmed: true, Scopes: []orchestrator.BranchScope{{ScopeID: "project", GitRoot: store.ResolveRootPath(root), WorktreePath: store.ResolveRootPath(root), Role: "primary", Writable: true, DirtyPolicy: "fail_closed", Path: "nonexistent"}}}
	raw, _ := json.Marshal(auth)
	if err := os.WriteFile(filepath.Join(root, authorization), raw, 0600); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, root, "add", ".")
	gitCLI(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@local", "commit", "-m", "fixture scoped baseline")
	view := parseDoc(t, mustRun(t, "goal", "run", "--project", root, "--version", "v0.1.0", "--node", "m", "--snapshot", snapshot, "--authorization", authorization, "--executor-id", "maker", "--json"))
	out, err := runCLI(t, "implement", "admit", "--run-id", view["run_id"].(string), "--json")
	if err == nil || !strings.Contains(out, "topology_gate_blocked") {
		t.Fatalf("empty topology evaluation admitted: %s %v", out, err)
	}
}
