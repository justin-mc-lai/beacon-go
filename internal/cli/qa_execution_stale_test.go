package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// evidence-hash-check AC-001: after a registered acceptance artifact is
// tampered, the qa gate must report qa_execution_stale. The map previously
// recorded this as an uncovered literal assertion; this test closes it.
func TestQAGateBlocksStaleAfterExecutionReportTamper(t *testing.T) {
	q := newKernelQA(t, "python3 case.py", "actual-case")
	run := q.autotest(true)
	report, _ := run["report_path"].(string)
	if strings.TrimSpace(report) == "" {
		t.Fatalf("autotest did not report an invocation report: %v", run)
	}
	// Finish the parts that would otherwise make the gate pass, so the only
	// remaining reason can be the tampered report.
	path := q.review("product", "pass", "checker")
	q.call(true, "goal", "attach-verifier", "--run-id", q.run, "--source", "checker", "--ref", path)

	abs := report
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(q.root, abs)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, append(raw, []byte("\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runCLI(t, "gate", "evaluate", "qa", "--project", q.root, "--feature", q.slug, "--run", q.run, "--evaluator", "checker", "--json")
	if err == nil {
		t.Fatalf("tampered invocation report still passed the qa gate: %s", out)
	}
	if !strings.Contains(err.Error(), "qa_execution_stale") {
		t.Fatalf("want qa_execution_stale, got %v\n%s", err, out)
	}
	if !strings.Contains(out, ":stale") {
		t.Fatalf("gate checks do not mark the result stale: %s", out)
	}
}
