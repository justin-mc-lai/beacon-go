# One-shot project initialization (brownfield first run)

The kernel orchestrates support evidence; the host reconstructs the candidate
requirement tree. The kernel never fabricates requirements.

## Entry

```bash
beacon plan initialize --project . --version <v> --feature <slug> --target <source> \
  [--architecture-file arch.json] [--adopt --by <human>] --json
```

Steps in the manifest (`.beacon/init/<slug>/manifest.json`):

1. `intake`: `plan code2truth` support evidence under `.beacon/code2truth/<slug>/`
   (candidate claims, ambiguity). Not a tree.
2. `architecture`: when `--architecture-file` is passed, validated and written to
   `docs/beacon/<v>/architecture/architecture.json`.
3. `adoption`: when requested and a tree exists, an append-only production
   adoption record is written; without a tree it stays `pending: needs_tree`.
4. `candidate_tree`: always `pending` — the host owns it.

Re-running reuses completed intake; `--force` redoes steps. Do not duplicate work.

## Host workflow

1. Read the manifest and `.beacon/code2truth/<slug>/intake.json`; inspect claims and
   ambiguity. A bounded scan or empty claims is not proof the project was understood.
2. Reconstruct observable behaviour from source/callers/tests; separate current
   behaviour, defects, proposed improvements and unknowns.
3. Produce the candidate tree `intent -> module -> feature -> touchpoint`; each
   touchpoint has an observable AC, source refs and an executable verification
   scope. Never invent ACs or placeholders to satisfy a shape.
4. Produce a `coverage_manifest` (covered | excluded with reason | unknown) and the
   architecture support model (entities/relations/mappings). Mappings reference
   real tree node IDs once the tree exists.
5. Write architecture: `beacon truth architecture set --project . --file arch.json`.
   Render it: `beacon truth architecture render --project .`.
6. Materialize drafts: `beacon plan expand`/`beacon plan apply` (host proposals), or
   hand proposals to truth. Drafts are not acceptance.
7. Production-first scan: once the tree exists, record the baseline with
   `beacon truth adopt --project . --node <scope> --by <human>` (or re-run
   initialize with `--adopt`). Adoption is a production fact, not `verified`; gates
   consume it only while the node contract is unchanged.
8. Hand off to beacon-go-truth: HTML review, user approval of current content, then
   freeze the approved scope. Candidate tree, coverage and approval stay separate.

## Refusals

- Do not claim initialization "done" while `candidate_tree` is pending.
- Do not fabricate tree nodes, ACs, coverage, or adoption.
- Do not treat adoption as current verification or authorise a release.
- Do not skip intake when source changed; re-run with `--force` when inputs drift.
