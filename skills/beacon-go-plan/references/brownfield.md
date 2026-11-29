# Existing functionality → candidate requirements tree

## Entry and completion

Use `pln-brownfield` when an existing feature has no requirement package, no tree,
or incomplete tree coverage. 缺需求不阻塞 plan：代码、调用者、测试和项目说明是调查输入。
Candidate tree generation is required for this branch, even when ordinary brainstorm
can stop at a clarified plan. Kernel intake is not semantic reconstruction.

Complete this branch with candidate-tree proposals, source/behavior coverage,
existing-node reconciliation, review findings, and user decisions for truth review.
Every scoped behavior is covered, excluded with a reason, or unknown. A zero-row
coverage table, inventory counts or a Markdown skeleton cannot satisfy completion.

## Workflow

1. **Discover source.** Read project instructions, existing tree, docs, entry points,
   callers and tests inside the authorized workspace. Infer a readable source scope
   from the requested feature and record it. Do not ask permission again to read an
   already authorized path. Missing requirements alone never asks the user to author them.
   If implementation really is unavailable, report the searched locations and the
   exact missing source. Questions about a genuine scope conflict remain user-owned.
2. **Collect evidence.** Run `beacon plan code2truth --project <root> --version <v> --target <source> --feature <slug> --by <id> --json`.
   `--target` is repeatable for separate source areas. This entry only writes
   `.beacon/code2truth/<slug>/` support evidence and works without a legacy package/tree,
   with a QA-only package directory, or on repeated intake. Inspect `source_inventory`,
   `candidate_claims`, `ambiguity`, `planning` and `truncated`. A bounded scan is not
   proof that the whole project was read. `truth code2truth` is legacy compatibility.
   If structural extraction misses readable implementations, continue from the
   low-confidence source-file claims (`AMB-003`); these prove source availability,
   not inferred behavior. Inspect the source directly rather than asking for requirements.
3. **Reconstruct behavior.** Follow production entry → caller → state/data effects →
   success/refusal output, then read associated tests. Summarize user-observable
   behavior in plain language with `file:line` references. Classify each finding as
   observed behavior, defect, proposed improvement, or unknown. A defect is a review
   finding, not an acceptance criterion to preserve. A proposed improvement has no
   implementation proof until implemented and verified. No tests means unknown
   coverage, not a reason to stop reading the code.
4. **Organize and review.** Derive product modules rather than copying directories
   or counting legacy feature packages as modules. Map existing node IDs and source
   ownership first; merge overlaps. For workflows, model entity precedence, aggregate
   FSM and illegal transitions. Reuse the same tree; frozen-node changes go through
   change. If independent review is requested, use `beacon-go-verify` `qa-code-review`
   on fixed source snapshots and preserve the real reviewer receipt. A missing
   independent reviewer limits the review conclusion, not source investigation.
5. **Produce the candidate tree.** Write host proposals in
   `intent -> module -> feature -> touchpoint` order. Each touchpoint includes an
   observable AC, source/entry/test references, executable verification scope, and
   gaps. Put source refs in node `doc`/AC text and `provenance.sources`. Validate each
   expansion with `beacon plan expand`; use `plan apply` only when materializing draft
   nodes in the existing/new tree is part of the authorized task. Otherwise deliver
   proposal files for truth to apply. Never call a source inventory a generated tree.
6. **Improve and account for gaps.** Deliver `coverage_manifest` rows with
   source/behavior, existing-or-proposed node, AC, test pointer, coverage state
   (`covered|excluded|unknown`), reason and execution status. State the counting scope
   of `module_count`; list dependencies, negative paths, defects and proposed changes.
   Inspect truncated/unsupported sources rather than treating them as covered.
7. **Hand off for approval.** Give truth the candidate tree, coverage, source refs,
   findings and unresolved product decisions. The user reviews scope/content
   before truth freeze, not before routine source analysis. Truth forms/refines the sole canonical
   tree, delivers current HTML + source_hash, obtains explicit approval, then freezes
   the approved scope. Planning is not approval, tree verified, gate pass or release.

## Handoff receipt

Return the candidate paths, `module_count` counting scope, `coverage_manifest`,
existing-ID map, review findings, uncertainties, dependencies and verification strategy.
Include real `run_id/current_stage/existing_artifacts/next_action/owner`; no run is
`未确认`, not an invented blocker to starting plan. `next=truth` when reconstruction
is ready; otherwise continue host investigation until a named unavailable input or
product decision is the actual next dependency.

## Refusal probes

- Existing source + missing package/tree → continue reconstruction, not “write requirements first”.
- QA-only directory + repeated intake → retain existing files and IDs; no duplicate tree.
- Code contradicts user intent → preserve both references and ask one product question.
- Empty/missing source → report an exact source blocker, never invent behavior.
- No tests, truncated scan or static claims only → mark unknown/unverified, never claim acceptance.
- Draft proposals + no user approval → deliver review material; never auto-freeze.
