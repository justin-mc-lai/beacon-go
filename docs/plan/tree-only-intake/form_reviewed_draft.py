"""Self-host T0: form exactly the reviewed draft through change grow; never freeze."""

import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
PREPARED = HERE / "prepared"
TREE = ROOT / "docs/beacon/v0.0.1/tree"


def load(path):
    return json.loads(path.read_text())


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")


def main():
    binary = Path(sys.argv[1]).resolve(strict=True)
    bundle_path = PREPARED / "review-bundle.json"
    bundle, review = load(bundle_path), load(PREPARED / "reviewer.json")
    if review["verdict"] != "pass" or review["findings"] or sha(bundle_path) != review["reviewed_candidate_sha256"]:
        raise ValueError("current independent pass required")
    if set(review["evaluated_requirement_ids"]) != set(bundle["scope"]["requirements"]):
        raise ValueError("review must evaluate complete scope")
    for item in bundle["sources"]:
        if sha(ROOT / item["path"]) != item["sha256"]:
            raise ValueError(f"reviewed source changed: {item['id']}")
    if bundle["maker_execution"] == review["execution_id"]:
        raise ValueError("independent execution required")
    if (PREPARED / "formation.json").exists():
        raise ValueError("formation receipt exists; explicit recovery required, not automatic replay")
    original = load(TREE / "index.json")
    env = dict(os.environ, BEACON_STORE_PATH=str(Path.home() / ".beacon/beacon-go.db"))
    receipts, mapping = [], {}
    write(PREPARED / "before-index.json", original)

    def grow(parent_id, proposal, label):
        index = load(TREE / "index.json")
        parent = next(node for node in index["nodes"] if node["id"] == parent_id)
        proposal_path = PREPARED / f"apply-{label}.json"
        write(proposal_path, proposal)
        command = [str(binary), "change", "grow", "--project", str(ROOT), "--version", "v0.0.1",
                   "--node", parent_id, "--proposal", str(proposal_path),
                   "--base-fingerprint", parent["fingerprint"], "--by", bundle["maker"],
                   "--summary", "Q1-Q15 reviewed tree-only contract; candidate " + sha(bundle_path), "--json"]
        result = subprocess.run(command, cwd=ROOT, env=env, text=True, capture_output=True)
        receipt = {"label": label, "argv": command, "exit_code": result.returncode, "stdout": result.stdout, "stderr": result.stderr}
        receipts.append(receipt)
        write(PREPARED / "formation-attempt.json", {"candidate_sha256": sha(bundle_path), "receipts": receipts})
        if result.returncode:
            raise RuntimeError(result.stderr or result.stdout)
        new_index = load(TREE / "index.json")
        formed = []
        for child in proposal["children"]:
            path = parent["path"] + "/" + child["slug"]
            entry = next(node for node in new_index["nodes"] if node["path"] == path)
            formed.append((child, entry))
            mapping[path] = entry["id"]
        return formed

    module = grow(original["root_id"], bundle["module_proposal"], "module")[0][1]
    features = grow(module["id"], bundle["feature_proposal"], "features")
    for child, entry in features:
        grow(entry["id"], bundle["leaf_proposals"][child["slug"]], child["slug"])

    final = load(TREE / "index.json")
    comparisons = []

    def compare(parent_path, proposal):
        for child in proposal["children"]:
            path = parent_path + "/" + child["slug"]
            node = load(TREE / "nodes" / (mapping[path] + ".json"))
            for field in ("kind", "title", "intent", "doc", "acs", "test_cases", "domain_fsm", "verification"):
                if node.get(field) != child.get(field):
                    raise ValueError(f"candidate/canonical mismatch: {path} {field}")
            comparisons.append({"candidate_key": path.removeprefix("root/"), "node_id": node["id"], "node_sha256": sha(TREE / "nodes" / (node["id"] + ".json")), "fields_equal": True})

    compare("root", bundle["module_proposal"])
    compare(module["path"], bundle["feature_proposal"])
    for child, entry in features:
        compare(entry["path"], bundle["leaf_proposals"][child["slug"]])
    before_ids = {node["id"] for node in original["nodes"]}
    added = [node["id"] for node in final["nodes"] if node["id"] not in before_ids]
    if len(added) != 21 or set(added) != set(mapping.values()):
        raise ValueError("unexpected node delta")
    render = subprocess.run([str(binary), "truth", "tree", "--project", str(ROOT), "--version", "v0.0.1", "--format", "html"], cwd=ROOT, env=env, text=True, capture_output=True)
    if render.returncode:
        raise RuntimeError(render.stderr or render.stdout)
    receipt = {"candidate_sha256": sha(bundle_path), "reviewer_task_id": review["execution_id"],
               "baseline_index_sha256": sha(PREPARED / "before-index.json"), "current_index_sha256": sha(TREE / "index.json"),
               "binary_sha256": sha(binary), "added_nodes": added, "comparisons": comparisons,
               "commands": receipts, "html_stdout": render.stdout, "html_stderr": render.stderr,
               "freeze_executed": False, "implementation_admission": "not_attempted", "user_html_approval": "pending"}
    write(PREPARED / "formation.json", receipt)
    print(json.dumps({"added": len(added), "candidate_equivalence_checks": len(comparisons), "html": render.stdout, "freeze": False, "approval": "pending"}, ensure_ascii=False))


if __name__ == "__main__":
    main()
