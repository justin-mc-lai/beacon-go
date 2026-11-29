#!/usr/bin/env python3
"""Source-to-draft-tree CLI fixture; the host proposal is explicit, not LLM output."""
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
    binary = Path(parser.parse_args().binary).resolve()
    with tempfile.TemporaryDirectory(prefix="beacon-brownfield-") as temp:
        root = Path(temp) / "project"
        root.mkdir()
        env = dict(os.environ, BEACON_STORE_PATH=str(Path(temp) / "store.db"))

        def cli(*args, rejected=False):
            proc = subprocess.run([str(binary), *map(str, args)], cwd=root, env=env,
                                  text=True, capture_output=True, timeout=30)
            assert (proc.returncode != 0) == rejected, (args, proc.returncode, proc.stdout, proc.stderr)
            return json.loads(proc.stdout) if proc.stdout.lstrip().startswith("{") else proc.stdout

        (root / "intake.py").write_text("def accept(text):\n    return bool(text.strip())\n")
        (root / "test_intake.py").write_text(
            "import unittest\nfrom intake import accept\n"
            "class IntakeTest(unittest.TestCase):\n"
            "    def test_accept_and_refuse(self):\n"
            "        self.assertTrue(accept('hello'))\n"
            "        self.assertFalse(accept(''))\n"
            "        self.assertFalse(accept('  '))\n")
        cli("projects", "register", "--path", root, "--version", "v0.0.1", "--json")
        partial = root / "docs/beacon/v0.0.1/features/intake/qa/old.log"
        partial.parent.mkdir(parents=True)
        partial.write_text("preserve previous QA\n")
        intake_args = ("plan", "code2truth", "--project", root, "--version", "v0.0.1",
                       "--feature", "intake", "--target", root, "--by", "fixture-host", "--json")
        intake = cli(*intake_args)
        assert intake["candidate_claims"] and not intake["package_created"]
        assert not intake["truth_authority"] and not intake["planning"]["auto_freeze"]
        assert intake["planning"]["candidate_tree_required"]
        assert intake["source_inventory"]["counts"]["test"] == 1
        assert not (partial.parent.parent / "truth.md").exists()
        tests = subprocess.run(["python3", "-m", "unittest", "test_intake"], cwd=root,
                               env=env, text=True, capture_output=True, timeout=30)
        assert tests.returncode == 0, tests.stderr

        root_id = cli("plan", "init", "--project", root, "--version", "v0.0.1",
                      "--title", "Message intake", "--intent", "Accept usable messages", "--json")["root"]["id"]

        def proposal(parent, children, rejected=False):
            path = root / "proposal.json"
            path.write_text(json.dumps({"children": children, "provenance": {
                "skill": "beacon-go-plan", "by": "fixture-host",
                "sources": ["intake.py:1", "test_intake.py:4"]}}))
            result = cli("plan", "expand", "--project", root, "--node", parent,
                         "--children", path, "--json", rejected=rejected)
            if rejected:
                return result
            return cli("plan", "apply", "--project", root, "--node", parent,
                       "--proposal", path, "--json")["nodes"][0]["id"]

        module = proposal(root_id, [{"kind": "module", "title": "Messages"}])
        feature = proposal(module, [{"kind": "feature", "title": "Intake",
                                     "intent": "Preserve nonblank input; refuse blank input. source: intake.py:1"}])
        bad = root / "ambiguous.json"
        for raw in (
                '{"children":[{"kind":"touchpoint","title":"A","title":"B"}]}',
                '{"children":[{"kind":"module","title":"A","Title":"B"}]}',
                '{"children":[{"kind":"module","title":"Same"},{"kind":"module","title":"Same"}]}'):
            bad.write_text(raw)
            for action, flag in (("expand", "--children"), ("apply", "--proposal")):
                cli("plan", action, "--project", root, "--node", root_id,
                    flag, bad, "--json", rejected=True)
        ac = {"id": "AC-001", "text": "Nonblank input is accepted; empty and whitespace input are refused. source: intake.py:1"}
        proposal(feature, [{"kind": "touchpoint", "title": "Missing verification", "acs": [ac]}], rejected=True)
        leaf = proposal(feature, [{"kind": "touchpoint", "title": "Blank message refusal", "acs": [ac],
                                  "verification": {"type": "test", "spec": "python3 -m unittest test_intake"}}])
        coverage = {"module_count": 1, "counting_scope": "fixture message behavior, not source directories",
                    "coverage_manifest": [{"source": "intake.py:1", "test": "test_intake.py:4", "node_id": leaf,
                                           "ac": "AC-001", "status": "covered", "execution": "passed"}]}
        (root / "coverage_manifest.json").write_text(json.dumps(coverage))
        tree_path = root / "docs/beacon/v0.0.1/tree/index.json"
        before = tree_path.read_bytes()
        cli(*intake_args)
        assert before == tree_path.read_bytes(), "repeat intake changed the canonical tree"
        assert partial.read_text() == "preserve previous QA\n"
        tree = cli("plan", "tree", "--project", root, "--json")
        assert len(tree["nodes"]) == 4 and all(n["status"] == "draft" for n in tree["nodes"])
        html = root / "review.html"
        cli("truth", "tree", "--project", root, "--format", "html", "--out", html)
        assert "Blank message refusal" in html.read_text()
        cli("verify", "leaf", "--project", root, "--node", leaf, "--by", "fixture-host",
            "--kind", "evidence", "--artifact", partial, "--json", rejected=True)
        empty = Path(temp) / "empty"
        empty.mkdir()
        cli("plan", "code2truth", "--project", root, "--target", empty, "--feature", "empty", "--json", rejected=True)
        # No exported symbol or recognized entry is still a readable source,
        # so static extraction must hand off rather than block the host.
        unfamiliar = Path(temp) / "unfamiliar"
        unfamiliar.mkdir()
        (unfamiliar / "accept.go").write_text('package intake\nfunc accept(text string) bool { return text != "" }\n')
        low = cli("plan", "code2truth", "--project", root, "--target", unfamiliar,
                  "--feature", "unfamiliar", "--json")
        assert low["candidate_claims"] and any(a["id"] == "AMB-003" for a in low["ambiguity"])
        print(json.dumps({"result": "PASS", "fixture": "source -> candidate -> draft tree -> review HTML",
                          "nodes": 4, "candidate_only": True, "user_approval_recorded": False,
                          "binary_sha256": hashlib.sha256(binary.read_bytes()).hexdigest()}))


if __name__ == "__main__":
    main()
