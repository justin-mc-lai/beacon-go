---
name: beacon-go-plan
description: Think-first planning and review. Use for 规划, plan, review, 意图树, 接手已有项目/二开, or existing functionality without requirements/tree coverage. Reconstruct missing candidate requirements from code and tests, analyze gaps, and deliver a candidate tree for user review before truth freeze. The planner never implements, freezes truth, or issues a QA/release verdict.
---

# beacon-plan

Planning is a harness of its own — it ends at a clarified intent and a
reviewed plan, never at code. Modes (pick exactly one primary mode,
then work it):

| mode | what it does | Go surface |
|------|--------------|------------|
| pln-brainstorm | Socratic questions + first-principles decomposition before freeze | `beacon truth ask` / `beacon truth answer` (one question at a time, each with a recommendation) |
| pln-fsm | Domain FSM decomposition: entity precedence, aggregate transitions, illegal slots | `beacon truth fsm check` / `beacon fsm transition` (mandatory for any workflow, order, dispatch, approval, lifecycle, or multi-state feature) |
| pln-review | multi-angle planner review of a plan or package | host executes reviewers; `beacon goal planner-review` / `beacon verify planner-review` record their findings, one block blocks all |
| pln-source | source-anchored research — read the code, never invent | host reads the repo; findings land in the intent (`beacon truth intent`) |
| pln-brownfield | reconstruct existing functionality without requirement-tree coverage | `beacon plan code2truth --target <repo>` then host behavior analysis, candidate-tree proposals and coverage review; user approval precedes truth freeze |
| pln-tree | intent-tree planning: root intent -> module -> feature -> touchpoint | `beacon plan init` / `plan expand` / `plan apply` (kind rules + <=7 children per expansion) |
| pln-friction | capture friction into the improvement input | record it as a truth question (`beacon truth ask`) until intake exists |

Planning clarifies questions one by one and records the user's words, goal,
non-goals and constraints. The planner proposes; truth owns the subsequent
review/sign/freeze workflow, and the user owns scope decisions and approval.

## Reframe (mandatory analysis, `references/reframe.md`)

For every valid business planning request, distill the user's own words into a
confirmable intent before structuring. This is a shared analysis requirement,
not an extra mode and not a separate skill the user must call. Read
`references/reframe.md` completely and cover:

1. start from the utterance, files and code;
2. when ambiguous, name two or three possible problems and the signal that tells them apart;
3. give 8–12 terms ranked by how much they change what gets built (simple tasks may be shorter, and say why);
4. per term: plain meaning, the user's matching words, one real project/paper/system citation, and what it lets the user ask an agent for;
5. open and confirm each citation; remove or mark unconfirmed ones — never fake a source;
6. two or three neighboring fields: what carries over, where the analogy breaks, the terms that return;
7. gaps, unknowns and hidden assumptions;
8. a professional and a plain-language restatement, with the decisions the user still owns.

Complexity changes length, not coverage. Do not pad terms to hit a count.

Hard rules:

1. Investigate before structuring — clarify intent, sources, options and unknowns.
2. Search before invent — truth, source, evidence, memory first.
3. No fake delivery — placeholders and docs-only evidence are not a plan.
4. Stay in the harness: planner != implementer; route onward to
   beacon-truth / beacon-goal instead of stretching this skill.

## Tree planning (pln-tree)

Candidate tree only (optional for general discovery; required for inherited functionality missing tree coverage; canonical formation belongs to truth):

1. Create the root once: `beacon plan init --project . --title <title> --intent <intent>`.
2. Expand one draft parent at a time with a proposal JSON:
   `beacon plan expand --node <id> --children <proposal.json>` validates only;
   `beacon plan apply --node <id> --proposal <proposal.json>` writes drafts.
3. A proposal carries `provenance` (model/prompt hash/skill/tokens/cost); the host
   agent produces it, the kernel records it.
4. Never exceed 7 children per expansion; never skip a kind
   (`intent -> module -> feature -> touchpoint`).

### Canonical `proposal.json` (required shape)

`beacon plan expand --children` and `plan apply --proposal` accept exactly this envelope. Do not invent another top-level key.

```json
{
  "children": [
    {
      "kind": "module",
      "title": "节点冻结合同",
      "slug": "node-freeze-contract",
      "intent": "一句话说明这个节点要达成什么",
      "acs": ["可验证的验收标准"],
      "test_cases": [],
      "verification": {}
    }
  ],
  "provenance": {
    "model": "<model>",
    "skill": "beacon-go-plan",
    "by": "host-agent",
    "sources": ["GH#52"]
  }
}
```

Rules: `children` is non-empty and at most 7; each child carries `kind` and `title`; kinds follow `intent -> module -> feature -> touchpoint`; leaves carry `acs` and a verification. A top-level `root`, `intent`, `nodes`, `schema` or `schema_version` key is not a proposal and is rejected by `plan expand`.

## Brownfield intake (pln-brownfield)

Use this mode for existing projects, missing requirements, missing tree nodes,
or legacy functionality found during delivery repair. 缺需求不阻塞 plan：已有代码就是调查来源。
Read `references/brownfield.md` completely and execute its source-to-candidate-tree
workflow. Discover the source inside the authorized project; continue analysis
without asking the user to write requirements or reconfirm a readable source path.

1. Run `beacon plan code2truth --project <root> --version <v> --target <source> --feature <slug> --by <id>`.
   It writes support evidence without requiring or creating a legacy package/tree.
2. The host reads implementations, callers and tests, reconstructs observable behavior,
   and produces the missing candidate tree + coverage_manifest. Static claim counts
   alone do not complete intake. Separate current behavior, defects and proposed improvements.
3. Reconcile existing IDs and analyze FSM/negative paths before adding proposals.
   For independent inherited-code review, route to `beacon-go-verify` mode `qa-code-review`.
4. Hand off the candidate, findings and real scope decisions to truth for canonical
   formation, HTML review, user approval and freeze. Technical reconstruction is the host's work;
   the user owns scope/conflict decisions and approval of the reviewed content.

`truth code2truth` remains a legacy package-creation compatibility entry, not a
prerequisite for plan. Code proves current implementation; canonical intent-tree JSON
is the requirement authority after user review and truth freeze.

## One-shot initialization (brownfield first run)

When the user asks to initialize a project once and then evolve by node, run the
kernel orchestration and reconstruct the candidate tree yourself:

1. `beacon plan initialize --project <root> --version <v> --feature <slug> --target <source> [--architecture-file <json>] [--adopt --by <human>]`.
   It writes `.beacon/init/<slug>/manifest.json` plus code2truth support evidence.
2. Reconstruct behaviour from source/callers/tests and produce the candidate
   `intent -> module -> feature -> touchpoint` tree with ACs, source refs and an
   executable verification scope, a `coverage_manifest`, and an architecture
   model. The kernel never fabricates the tree; `candidate_tree` stays pending.
3. Write the architecture (`beacon truth architecture set/render`), materialize
   drafts (`plan expand`/`plan apply`), and record production baseline
   (`beacon truth adopt`) only after the tree exists and the user confirms.
4. Hand off to beacon-go-truth for HTML review, user approval and freeze.
   Adoption is a production fact, never `verified`, and does not authorise a
   release.

Read `references/initialize.md` completely before the first initialization command.

## Tree delivery contract

For project intake, module decomposition or requirement-tree generation, read
`examples/module-tree-workflow.md` completely before proposing nodes.
First resolve the product modules from user intent and existing truth; distinguish
product modules, implementation components, iteration packages and reading groups.
Report `module_count` with the exact counting scope. A package count is not a module count.
候选树可选（一般调查）；已有功能缺树时必须补齐候选树。plan 的调查、头脑风暴、分析无需已有树或 HTML。
When proposing a tree, use `intent -> module -> feature -> touchpoint`; each leaf has
an observable AC, source reference, implementation entry/test pointer and verification scope.
Inventory ALL authored ACs in `coverage_manifest`: covered, excluded with reason,
or unknown. A test command pointer is not proof of implementation or execution.
For inherited material, map existing node IDs and reconcile duplicates before
creating new nodes. Do not bulk-copy frozen packages into a parallel tree and call
that the unified product structure; frozen reorganization uses change/refreeze.
An optional candidate HTML uses `beacon plan tree --project <root> --version <v> --format html`.
It is two static pages (human map + companion three-pane detail tree, cross-linked), never a
service-dependent page; return `html_path` and source fingerprint only if actually generated; truth owns
the mandatory canonical HTML review and freeze. Existing CLI `plan apply` is a
tool name, not evidence that canonical formation belongs to the plan stage.
For a requested full workflow, hand the plan and existing run ID to goal/truth,
record decisions and blockers, and advance only the stages whose exit conditions hold.
Draft generation, scope confirmation and frozen requirement acceptance are separate states.

## Route examples

Three worked routes; open the file before acting (they are examples, not
requirement authority — the frozen package is):

- `examples/vague-requirement.md` — chain `honest-block`: a vague request is turned into questions, not guesses.
- `examples/domain-fsm-decomposition.md` — chain `domain-fsm`: workflow/lifecycle features must decompose entity precedence, aggregate transitions, and illegal slots.
- `examples/vague-requirement.md` — chain `honest-block`: a one-line request without an outcome stops at questions.
- `examples/source-anchored-review.md` — chain `full-delivery`: every claim in a plan cites a file or command output.
- `examples/brownfield-intake.md` — chain `full-delivery`: an inherited codebase becomes candidate claims, open questions, and a reviewed tree before freeze.
- `examples/module-tree-workflow.md` — chain `full-delivery`: investigate sources, optionally propose a tree, then hand off to truth and report the live stage.

## HARD GATE

- 严格交付（规划）：完整读取 `../beacon-go-verify/references/strict-delivery.md`，
  输出完成定义、原子任务、依赖与验证策略；记录不适用项和待确认事实。
- Existing functionality without requirements/tree coverage must enter pln-brownfield
  and produce a source-backed candidate tree. Report a source blocker only after
  checking the authorized code and recording exactly what is unavailable.

- Any request that involves workflow, state transition, dispatch, lifecycle, approval, or order flow MUST trigger `pln-fsm`: decompose Entity Precedence, Aggregate FSM, and Illegal Transition Slots before routing to truth freeze.
- Planning ends at a clarified intent and a reviewed plan. Never at code, never at a
  frozen package, never at a QA or release verdict.
- One question at a time, each with a recommendation. Never bundle five questions
  to look productive.
- Resolve the current iteration's scope and defer future work explicitly.
- Never write the plan from imagination: read the truth package, the code, the
  evidence, the memory first. Brownfield code is candidate evidence, never
  requirement authority.

## Load before acting

Read `references/core.md` completely before the first command. It carries the
mode definitions, the ask/sign chain and the boundaries. Read
`references/reframe.md` completely before the first business restatement. Do
not act from this summary alone.

## Output contract (minimum)

- `mode_id`: one of `pln-brainstorm|pln-fsm|pln-review|pln-source|pln-brownfield|pln-tree|pln-friction`
- the artifact for that mode (question list, FSM matrix, review verdict, findings, scope options)
- `evidence_refs`: files read, commands run, sources cited
- `module_count`, `coverage_manifest`: for module/tree proposals, with counting scope, exclusions and unknowns explicit; `html_path` only for an actual optional render
- for pln-brownfield: candidate-tree proposal paths, existing-ID reconciliation,
  behavior/source/test coverage, defects vs proposed improvements, and unresolved user decisions
- `run_id`, `current_stage`, `existing_artifacts`, `next_action`, `owner`: current run receipt; absent run is unconfirmed, never invented
- `next`: one of `truth|goal|stop`
- `plain_summary`: one sentence a non-engineer understands

## Refuse (no fake delivery)

Stop and say so — do not proceed — when any of these is true:

1. You make source claims without reading the available truth or code; absent truth is an investigation input, not a blocker to starting plan.
2. You would present a plan without naming what is explicitly out of scope.
3. The "plan" is a restatement of the request with no decisions in it.
4. You are about to write "方案应该可行" instead of checking it against the repo.
5. You would answer your own question on the user's behalf.
6. You are re-planning work that is already planned instead of executing it.
7. You are waiting for a decision but have not asked for it in one clear question.
8. You would drift into implementing or freezing because planning feels slow.
9. You would end inherited-code intake with only inventory/claims, or ask the user
   to supply requirements while readable implementations have not been investigated.
