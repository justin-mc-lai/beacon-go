#!/usr/bin/env python3
"""Isolated binary-level fixture, not a real user's review or release approval."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", required=True)
    binary = Path(parser.parse_args().binary).resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="beacon-tree-run-") as temp:
        root = Path(temp) / "project"
        root.mkdir()
        env = dict(os.environ, BEACON_STORE_PATH=str(Path(temp) / "isolated.db"),
                   GIT_AUTHOR_NAME="fixture", GIT_AUTHOR_EMAIL="fixture@local",
                   GIT_COMMITTER_NAME="fixture", GIT_COMMITTER_EMAIL="fixture@local")

        def cli(*args, refuse=False):
            result = subprocess.run([str(binary), *map(str, args)], cwd=root, env=env,
                                    capture_output=True, text=True, timeout=60)
            assert (result.returncode != 0) == refuse, (args, result.returncode, result.stdout, result.stderr)
            return json.loads(result.stdout) if result.stdout.lstrip().startswith("{") else result.stdout

        def git(*args):
            subprocess.run(["git", *args], cwd=root, env=env, check=True,
                           capture_output=True, text=True, timeout=30)

        def write(name, value, raw=False):
            data = value if raw else (json.dumps(value, ensure_ascii=False) + "\n").encode()
            (root / name).write_bytes(data)
            return {"path": name, "sha256": hashlib.sha256(data).hexdigest()}

        git("init", "-b", "main")
        cli("projects", "register", "--path", root, "--version", "v0.0.1", "--json")
        top = cli("plan", "init", "--project", root, "--version", "v0.0.1",
                  "--title", "Tree-native fixture", "--intent", "Observable delivery", "--json")["root"]["id"]

        def add(parent, child):
            proposal = write("proposal.json", {"children": [child]})
            return cli("plan", "apply", "--project", root, "--version", "v0.0.1",
                       "--node", parent, "--proposal", proposal["path"], "--json")["nodes"][0]["id"]

        module = add(top, {"kind": "module", "slug": "delivery", "title": "Delivery"})
        feature = add(module, {"kind": "feature", "slug": "observable", "title": "Observable",
                              "doc": "\n".join("## " + heading + "\nfixture" for heading in
                                               ["问题", "目标用户", "场景", "范围", "非目标", "验收标准"])})
        leaf = add(feature, {"kind": "touchpoint", "slug": "result", "title": "Observable result",
                             "acs": [{"id": "AC-1", "text": "One observable result"}],
                             "verification": {"type": "test", "spec": "fixture planned selector"}})
        reports = []
        for node in [leaf, feature, module, top]:
            reports.append(cli("truth", "node", "freeze", "--project", root,
                               "--version", "v0.0.1", "--node", node, "--json"))
        snapshot = reports[-1]["snapshot_id"]
        html = root / "approved-scope.html"
        output = cli("truth", "tree", "--project", root, "--version", "v0.0.1",
                     "--node", module, "--snapshot", snapshot, "--format", "html", "--out", html)
        scope_hash = output.split("scope=")[1].split(")")[0]
        html_ref = {"path": html.name, "sha256": hashlib.sha256(html.read_bytes()).hexdigest()}
        scope = cli("truth", "tree", "--project", root, "--version", "v0.0.1",
                    "--node", module, "--snapshot", snapshot, "--json")
        assert scope["scope_hash"] == scope_hash
        contracts = scope["nodes"]
        requirements = [leaf + "#AC-1"]

        def record(schema):
            return {"schema": schema, "scope_hash": scope_hash, "maker_execution": "fixture-maker-session",
                    "reviewer_execution": "fixture-independent-task", "verdict": "pass", "requirements": requirements,
                    "blocking_findings": []}

        review = write("review.json", record("beacon-tree-review.v1"))
        request = write("request.json", {"tool": "functions.task", "task_id": "", "parent_execution": "fixture-maker-session",
                                          "scope_hash": scope_hash, "output_sha256": "", "call_id": "fixture-call"})
        returned = write("return.json", {"tool": "functions.task", "task_id": "fixture-independent-task",
                                          "parent_execution": "fixture-maker-session", "scope_hash": scope_hash,
                                          "output_sha256": review["sha256"], "call_id": "fixture-call"})
        execution = record("beacon-host-review-execution.v1")
        execution["launch"] = {"tool": "functions.task", "task_id": "fixture-independent-task",
                               "parent_execution": "fixture-maker-session", "request_scope_hash": scope_hash,
                               "output": review, "request": request, "result": returned}
        execution_ref = write("execution.json", execution)
        coverage = record("beacon-tree-run-coverage.v1")
        coverage["contracts"] = contracts
        coverage_ref = write("coverage.json", coverage)
        approval = record("beacon-tree-human-approval.v1")
        approval.update(human_confirmed_by="fixture-user", html_sha256=html_ref["sha256"], coverage_sha256=coverage_ref["sha256"])
        approval_ref = write("approval.json", approval)
        auth = {"schema": "beacon-tree-run-authorization.v1", "project_root": str(root), "version": "v0.0.1",
                "scope_hash": scope_hash, "maker": "fixture-maker", "maker_execution": "fixture-maker-session",
                "reviewer": "fixture-reviewer", "reviewer_execution": "fixture-independent-task", "review_verdict": "pass",
                "required_requirements": requirements, "evaluated_requirements": requirements, "blocking_findings": [],
                "human_confirmed_by": "fixture-user", "review": review, "execution_record": execution_ref,
                "approval": approval_ref, "html": html_ref, "coverage": coverage_ref,
                "topology": {"schema": "BranchContext.v1", "topology_kind": "single_repo", "scopes": [
                    {"scope_id": "project", "git_root": str(root), "worktree_path": str(root), "role": "primary",
                     "writable": True, "dirty_policy": "fail_closed"}], "confirmed": True}}
        write("authorization.json", auth)
        args = ["goal", "run", "--project", root, "--version", "v0.0.1", "--node", module,
                "--snapshot", snapshot, "--authorization", "authorization.json", "--executor-id", "fixture-maker", "--json"]
        uncommitted = cli(*args)
        rejected = cli("implement", "admit", "--run-id", uncommitted["run_id"], "--json", refuse=True)
        assert "canonical_refreeze_not_committed" in rejected["reason_codes"]
        git("add", ".")
        git("commit", "-m", "fixture reviewed frozen tree")
        created = cli(*args)
        admitted = cli("implement", "admit", "--run-id", created["run_id"], "--json")
        assert admitted["allow_implement"] is True
        write("implementation.txt", b"normal implementation after admission\n", raw=True)
        assert not (root / "docs/beacon/v0.0.1/features").exists()
        cli("goal", "tick", "--run-id", created["run_id"], "--by", "fixture-maker", "--json", refuse=True)
        write("review.json", {"changed": True})
        refused = cli("implement", "admit", "--run-id", created["run_id"], "--json", refuse=True)
        assert "tree_run_authorization_changed" in refused["reason_codes"]
        git("restore", "review.json")

        # Full tree-native chain: evidence-backed gates -> tick -> approve -> complete.
        # There is no host-attested gate shortcut; a pass must come from
        # evaluate-tree replaying real coverage.
        removed = subprocess.run([str(binary), "goal", "gate", "record-tree", "--run-id", created["run_id"],
                                  "--type", "verify", "--verdict", "pass", "--by", "verify-fixture"],
                                 cwd=root, env=env, capture_output=True, text=True, timeout=60)
        assert removed.returncode != 0, removed
        help_text = subprocess.run([str(binary), "goal", "gate", "--help"], cwd=root, env=env,
                                   capture_output=True, text=True, timeout=60).stdout
        assert "record-tree" not in help_text, help_text
        uncovered = cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", "verify",
                        "--by", "verify-fixture", "--json", refuse=True)
        assert any(str(code).startswith("tree_leaf_unverified:") for code in uncovered["reason_codes"]), uncovered
        # Production-adoption baseline: the frozen module subtree is the
        # real, unchanged delivery surface.
        adoption = cli("truth", "adopt", "--project", root, "--version", "v0.0.1", "--node", module,
                       "--by", "human-fixture", "--production-ref", "fixture-prod", "--json")
        def bind(run=created, scope=scope_hash, by="fixture-maker", refuse=False):
            return cli("goal", "bind-candidate", "--run-id", run["run_id"],
                       "--scope-hash", scope, "--by", by, "--json", refuse=refuse)

        bind(scope=" ", refuse=True)
        bind(scope="0" * 64, refuse=True)
        bind(by=" ", refuse=True)
        stale = cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", "verify",
                    "--by", "verify-fixture", "--json", refuse=True)
        assert "tree_candidate_mismatch" in stale["reason_codes"], stale
        rebound = bind()
        assert rebound["generation"] == 2, rebound
        verified = cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", "verify",
                       "--by", "verify-fixture", "--json")
        assert verified["verdict"] == "pass", verified
        # Recovery is read-only and must agree with the gate it did not record.
        recovery = cli("goal", "recovery", "--run-id", created["run_id"], "--json")
        assert recovery["schema"] == "beacon-goal-recovery.v1", recovery
        assert recovery["evidence"]["verdict"] == "pass", recovery
        assert recovery["next"]["action"] == "evaluate_gate", recovery
        assert recovery["repo"]["known"] is True, recovery
        assert recovery["approval"]["present"] is False, recovery
        step = cli("goal", "tick", "--run-id", created["run_id"], "--by", "fixture-maker", "--json")
        assert step["current_stage"] == "qa", step
        released = cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", "release",
                       "--by", "verify-fixture", "--json")
        assert released["verdict"] == "pass", released
        step = cli("goal", "tick", "--run-id", created["run_id"], "--by", "fixture-maker", "--json")
        assert step["current_stage"] == "release", step
        cli("goal", "approve-release", "--run-id", created["run_id"], "--approved-by", "human-fixture", "--json")
        # A source edit invalidates existing passes and approval without a rebind.
        write("implementation.txt", b"second implementation candidate\n", raw=True)
        cli("goal", "complete", "--run-id", created["run_id"], "--human-confirmed",
            "--confirmed-by", "human-fixture", "--json", refuse=True)
        stale = cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", "verify",
                    "--by", "verify-fixture", "--json", refuse=True)
        assert "tree_candidate_mismatch" in stale["reason_codes"], stale
        bind()
        cli("goal", "complete", "--run-id", created["run_id"], "--human-confirmed",
            "--confirmed-by", "human-fixture", "--json", refuse=True)
        for typ in ["verify", "release"]:
            cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", typ,
                "--by", "verify-fixture", "--json")
        cli("goal", "complete", "--run-id", created["run_id"], "--human-confirmed",
            "--confirmed-by", "human-fixture", "--json", refuse=True)
        cli("goal", "approve-release", "--run-id", created["run_id"], "--approved-by", "human-fixture", "--json")
        # Rebinding identical source still requires fresh gates and approval.
        bind()
        cli("goal", "complete", "--run-id", created["run_id"], "--human-confirmed",
            "--confirmed-by", "human-fixture", "--json", refuse=True)
        for typ in ["verify", "release"]:
            cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", typ,
                "--by", "verify-fixture", "--json")
        cli("goal", "complete", "--run-id", created["run_id"], "--human-confirmed",
            "--confirmed-by", "human-fixture", "--json", refuse=True)
        cli("goal", "approve-release", "--run-id", created["run_id"], "--approved-by", "human-fixture", "--json")
        # New evidence for the same contract/candidate also invalidates approval.
        cli("truth", "adopt", "--project", root, "--version", "v0.0.1", "--node", module,
            "--by", "human-fixture", "--production-ref", "fixture-prod-refreshed",
            "--supersedes", adoption["id"], "--json")
        for typ in ["verify", "release"]:
            cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", typ,
                "--by", "verify-fixture", "--json")
        cli("goal", "complete", "--run-id", created["run_id"], "--human-confirmed",
            "--confirmed-by", "human-fixture", "--json", refuse=True)
        # Approvals are immutable within a generation. Explicitly begin a new
        # generation before approving the replacement evidence.
        bind()
        for typ in ["verify", "release"]:
            cli("goal", "gate", "evaluate-tree", "--run-id", created["run_id"], "--type", typ,
                "--by", "verify-fixture", "--json")
        cli("goal", "approve-release", "--run-id", created["run_id"], "--approved-by", "human-fixture", "--json")
        done = cli("goal", "complete", "--run-id", created["run_id"], "--human-confirmed",
                   "--confirmed-by", "human-fixture", "--json")
        assert done["status"] == "completed", done
        bind(refuse=True)
        print(json.dumps({"result": "PASS", "scope": "tree-native create/status/admit + evidence gate/tick/approve/complete",
                          "package_created": False, "success": 1,
                          "refusals": ["uncommitted", "stale-review", "record-tree-removed", "gate-without-coverage",
                                       "candidate-mismatch", "wrong-scope", "blank-scope-actor", "stale-gates",
                                       "stale-approval-after-reeval", "same-source-rebind", "changed-evidence-approval", "completed-rebind"],
                          "binary_sha256": hashlib.sha256(binary.read_bytes()).hexdigest()}))


if __name__ == "__main__":
    main()
