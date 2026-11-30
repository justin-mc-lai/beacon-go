"""Freeze the user-approved T0 contract using the existing node CLI only."""

import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
OUT = HERE / "prepared"
TREE = ROOT / "docs/beacon/v0.0.1/tree"


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def load(path):
    return json.loads(path.read_text())


def save(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")


def main():
    binary = Path(sys.argv[1]).resolve(strict=True)
    formation = load(OUT / "formation.json")
    review = load(OUT / "formation-review.json")
    if review["verdict"] != "pass" or review["findings"]:
        raise ValueError("independent formation review required")
    for path, expected in [
        (TREE / "index.json", review["index_sha256"]),
        (ROOT / ".beacon/artifacts/tree/v0.0.1/index.html", review["html_sha256"]),
        (OUT / "review-bundle.json", review["candidate_sha256"]),
        (binary, formation["binary_sha256"]),
    ]:
        if digest(path) != expected:
            raise ValueError(f"approved artifact changed: {path}")
    if (OUT / "freeze-attempt.json").exists():
        raise ValueError("existing attempt: inspect and recover explicitly")
    approval = {
        "schema": "host-user-tree-approval.v1",
        "provenance": "用户在收到具体树 HTML、source_hash、候选及范围链接后的直接回复：确认。",
        "user_response": "确认。",
        "source_hash": review["source_hash"],
        "html_sha256": review["html_sha256"],
        "index_sha256": review["index_sha256"],
        "candidate_sha256": review["candidate_sha256"],
        "scope": "本轮21节点/Q1–Q15、47来源映射及root级联影响",
        "authorization": "批准当前内容冻结并检查实现准入；不授权提交、推送、安装、发布或用户账本迁移",
    }
    save(OUT / "user-approval.json", approval)
    idx = load(TREE / "index.json")
    added = set(formation["added_nodes"])
    nodes = [node for node in idx["nodes"] if node["id"] in added]
    nodes.sort(key=lambda node: (-node["path"].count("/"), node["path"]))
    nodes.append(next(node for node in idx["nodes"] if node["id"] == idx["root_id"]))
    env = dict(os.environ, BEACON_STORE_PATH=str(Path.home() / ".beacon/beacon-go.db"))
    receipts = []
    for node in nodes:
        command = [str(binary), "truth", "node", "freeze", "--project", str(ROOT),
                   "--version", "v0.0.1", "--node", node["id"], "--json"]
        result = subprocess.run(command, cwd=ROOT, env=env, capture_output=True, text=True)
        receipts.append({"node_id": node["id"], "argv": command, "exit_code": result.returncode,
                         "stdout": result.stdout, "stderr": result.stderr})
        save(OUT / "freeze-attempt.json", {"approval": approval, "commands": receipts})
        if result.returncode:
            raise RuntimeError(result.stderr or result.stdout)
    result = subprocess.run([str(binary), "truth", "tree", "--project", str(ROOT),
                             "--version", "v0.0.1", "--format", "html"],
                            cwd=ROOT, env=env, capture_output=True, text=True)
    if result.returncode:
        raise RuntimeError(result.stderr or result.stdout)
    final = load(TREE / "index.json")
    if any(node["status"] != "frozen" for node in final["nodes"] if node["id"] in added or node["id"] == final["root_id"]):
        raise ValueError("freeze incomplete")
    receipt = {"approval": approval, "commands": receipts, "freeze_count": len(receipts),
               "root_fingerprint": next(node["fingerprint"] for node in final["nodes"] if node["id"] == final["root_id"]),
               "index_sha256": digest(TREE / "index.json"), "html_stdout": result.stdout,
               "html_sha256": digest(ROOT / ".beacon/artifacts/tree/v0.0.1/index.html"),
               "implementation_admission": "not_established", "implementation_started": False}
    save(OUT / "freeze.json", receipt)
    print(json.dumps({key: receipt[key] for key in ("freeze_count", "root_fingerprint", "html_stdout", "implementation_admission")}, ensure_ascii=False))


if __name__ == "__main__":
    main()
