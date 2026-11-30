"""Generate review-only candidate artifacts. Never writes a canonical tree or DB."""

import hashlib
import json
import os
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def read_json(path):
    def unique_pairs(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise ValueError(f"duplicate JSON key: {key}")
            result[key] = value
        return result

    return json.loads(path.read_text(), object_pairs_hook=unique_pairs)


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    out = HERE / "prepared"
    out.mkdir(exist_ok=True)
    source_groups = {
        "candidate-coverage": ["internal/cli/tree_init.go", "internal/cli/tree_expand.go", "internal/intenttree/expand.go"],
        "independent-host-review": ["internal/orchestrator/planner_review.go", "internal/orchestrator/sdd_review.go"],
        "tree-native-delivery": ["internal/orchestrator/admission.go", "internal/orchestrator/frozen_fact.go", "internal/orchestrator/tree_feature.go", "internal/orchestrator/release_check.go", "internal/store/schema.go", "internal/intenttree/stagegate.go"],
        "governed-evolution": ["internal/cli/change.go", "internal/cli/change_grow.go", "internal/intenttree/change_grow.go", "internal/cli/tree_freeze.go", "internal/intenttree/freeze.go", "internal/orchestrator/workflow_confirm.go", "internal/orchestrator/workflow.go", "internal/orchestrator/workflow_facts.go", "internal/orchestrator/state_port.go", "internal/cli/tree_node_truth.go", "internal/cli/migrate.go", "internal/cli/tree_migrate.go", "internal/cli/truth_migrate.go", "internal/cli/projects_state.go", "internal/cli/doctor.go", "internal/orchestrator/legacy_close.go"],
        "portfolio-reconstruction": ["internal/orchestrator/code2truth_intake.go", "internal/cli/truth_r2d.go"],
    }
    features = read_json(HERE / "features.json")
    module = read_json(HERE / "module.json")
    all_q = []
    source_entries = []
    coverage = []
    proposals = {}
    for feature in features["children"]:
        slug = feature["slug"]
        leaves = read_json(HERE / f"{slug}.json")
        qids = [ac["id"] for leaf in leaves["children"] for ac in leaf["acs"]]
        all_q.extend(qids)
        feature["doc"] = (
            f"## 问题\n{feature['intent']}\n## 目标用户\n提交需求并审阅交付的用户及宿主 agent。"
            f"\n## 场景\n用户材料、代码或旧需求进入标准树，及后续树驱动变更交付。"
            f"\n## 范围\n{', '.join(qids)}；以 requirements.md 与 contract-details.md 为候选来源。"
            "\n## 非目标\n自动发布安装、认证系统、跨项目业务修复；历史 PASS 不继承。"
            f"\n## 验收标准\n全部子叶 {', '.join(qids)} 对应实际成功及拒绝验证，禁止零评估通过。"
        )
        if slug == "candidate-coverage":
            feature["domain_fsm"]["transitions"].append({"from": "review_pending", "to": "candidate", "event": "relevant_input_changed"})
            feature["doc"] += "\n## 首次形成状态链\nreviewed → canonical draft（当前候选等价映射）→ human_confirmed（具体 HTML/覆盖/范围批准）→ frozen（底向上冻结）；批准后内容变化回 canonical draft，旧批准失效。未列转移拒绝。"
        if slug == "governed-evolution":
            feature["domain_fsm"]["transitions"].extend([
                {"from": "reviewed_delta", "to": "candidate_delta", "event": "relevant_input_or_base_changed"},
                {"from": "refrozen", "to": "candidate_delta", "event": "new_change"},
            ])
            feature["doc"] += "\n## 状态与失效\nrefrozen 是新合同 frozen 的本轮变更完成态，不另建节点状态。reviewed_delta 的来源、候选、覆盖、决定或基线变更回 candidate_delta；human_confirmed 后漂移回 change_pending。冻结后新变更从 candidate_delta 开始。未列转移拒绝。"
        for leaf in leaves["children"]:
            q = leaf["acs"][0]["id"]
            number = int(q[1:])
            if q in {"Q9", "Q14", "Q15"}:
                command = {
                    "schema": "beacon-capture-command.v1", "adapter": "custom-json",
                    "argv": ["./scripts/check_portfolio_intake.py", "--requirement", q, "--manifest", ".beacon/intake/portfolio/current.json"],
                    "test_files": ["scripts/check_portfolio_intake.py"],
                    "required_tests": [f"portfolio-{q.lower()}-real-artifacts"],
                }
                ref = f"scripts/check_portfolio_intake.py:portfolio-{q.lower()}-real-artifacts"
            else:
                name = f"TestTreeOnlyQ{number:02d}"
                command = {
                    "schema": "beacon-capture-command.v1", "adapter": "go-json",
                    "argv": ["go", "test", "./internal/cli", "-run", f"^{name}$"],
                    "discover_tests": True, "required_tests": [name],
                }
                ref = f"internal/cli/tree_only_contract_test.go:{name}"
            leaf["verification"] = {"type": "test", "spec": json.dumps(command, ensure_ascii=False, separators=(",", ":"))}
            leaf["test_cases"] = [{"id": f"TC-{q}", "ac_id": q, "kind": "e2e", "ref": ref, "status": "planned"}]
            leaf["doc"] += " 验证为 planned；命令与用例未实现/未执行，不是通过证据。"
            coverage.append({"source_item": q, "disposition": "covered", "candidate_key": f"{slug}/{leaf['slug']}", "verification_status": "planned"})
        proposals[slug] = leaves
        for name in source_groups[slug]:
            path = ROOT / name
            source_entries.append({"id": name, "kind": "current_code", "path": name, "sha256": digest(path), "purpose": "existing-behavior-and-gap-not-requirement-authority"})
            coverage.append({"source_item": name, "disposition": "covered", "candidate_key": slug, "requirement_ids": qids})
    if sorted(all_q, key=lambda item: int(item[1:])) != [f"Q{i}" for i in range(1, 16)]:
        raise ValueError("missing or duplicate Q ID")
    for name in ["requirements.md", "contract-details.md"]:
        path = HERE / name
        source_entries.append({"id": name, "kind": "confirmed-intent-record" if name == "requirements.md" else "candidate-technical-detail", "path": str(path.relative_to(ROOT)), "sha256": digest(path)})
        coverage.append({"source_item": name, "disposition": "covered", "candidate_key": "reviewed-tree-delivery", "requirement_ids": all_q})
    for q in all_q:
        source_entries.append({"id": q, "kind": "user-confirmed-decision", "path": "docs/plan/tree-only-intake/requirements.md", "section": q, "sha256": digest(HERE / "requirements.md")})
    baseline = ROOT / "docs/beacon/v0.0.1/tree/index.json"
    source_entries.append({"id": "existing-tree-baseline", "kind": "baseline", "path": str(baseline.relative_to(ROOT)), "sha256": digest(baseline)})
    coverage.append({"source_item": "existing-tree-baseline", "disposition": "covered", "candidate_key": "reviewed-tree-delivery", "purpose": "governed-addition-preserving-existing-stable-ids"})
    bundle = {
        "schema": "beacon-tree-only-candidate-review.v1", "status": "candidate-not-canonical",
        "project": str(ROOT), "version": "v0.0.1", "maker": "host-tree-only-maker",
        "maker_execution": os.environ.get("PASEO_AGENT_ID", "unconfirmed"),
        "scope": {"module_count": 1, "counting_scope": "this-change-only", "requirements": all_q,
                  "input_boundary": "confirmed Q1-Q15, current self-host tree baseline and the explicitly listed implementation dependencies; not a whole-repo requirement audit",
                  "unknowns": ["runtime-schema implementation requires separate reviewed proposal and protected-path authorization", "specific canonical HTML approval pending", "run/admission and committed-baseline authorization pending", "Portfolio source reconstruction deferred to T7, not claimed covered now"]},
        "sources": source_entries, "coverage": coverage,
        "module_proposal": module, "feature_proposal": features, "leaf_proposals": proposals,
        "tool_boundary": "review artifact only; no canonical/DB writes; planned test refs do not prove execution",
    }
    path = out / "review-bundle.json"
    path.write_text(json.dumps(bundle, ensure_ascii=False, indent=2) + "\n")
    print(json.dumps({"path": str(path), "sha256": digest(path), "requirements": len(all_q), "source_items": len(source_entries), "coverage_rows": len(coverage), "test_status": "planned"}, ensure_ascii=False))


if __name__ == "__main__":
    main()
