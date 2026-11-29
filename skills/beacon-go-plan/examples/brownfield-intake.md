# Brownfield intake (chain: full-delivery)

Input: existing functionality without a requirement package or intent-tree coverage.

For module/requirement-tree intake, also read `module-tree-workflow.md` completely;
its coverage_manifest and counting scope govern tree proposals; candidate HTML is optional in plan, mandatory canonical HTML belongs to truth.

1. Read `references/brownfield.md`; locate readable code and tests in the authorized
   project. 缺需求不阻塞 plan；用户无需先写需求或再次确认可读源码路径。
2. `beacon plan code2truth --project . --version <v> --target <repo> --feature <slug> --by <id>`
   writes source evidence only. No legacy package or existing tree is required.
3. The host follows entry points, callers, state/data changes, refusal paths and tests.
   Produce a candidate tree + coverage_manifest; distinguish observed behavior,
   defects, proposed improvements and unknowns. Inventory/claims alone are incomplete.
4. Reconcile existing node IDs instead of duplicating covered features. Model the
   workflow FSM; if independent review is requested, use `beacon-go-verify` mode
   `qa-code-review` on fixed snapshots and retain actual review receipts.
5. Deliver proposals, coverage, findings and product questions to truth. The human
   resolves real scope conflicts, reviews current HTML/source_hash, and approves
   content before `truth node freeze`. Do not auto-confirm the reverse draft.

Success fixture: a Go source with `Accept(text) bool` and its `_test.go`, but no
package/tree, yields source-backed proposals for intent → message module → intake
feature → empty-input refusal touchpoint. The leaf says what a caller observes;
its source refs, positive/negative tests and confidence appear in coverage_manifest.
An existing QA-only directory is preserved. All materialized nodes stay draft.

Refusal: an empty code directory names the missing source. No tests means unknown
coverage, not invented PASS. Missing user approval stops promotion at truth review;
it does not stop the earlier source analysis. `truth code2truth` is legacy compatibility.
