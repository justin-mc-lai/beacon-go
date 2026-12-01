# skills (go:embed)

The seven public skill packages are embedded in the binary under their
installed names: `beacon-go-goal`, `beacon-go-plan`, `beacon-go-truth`,
`beacon-go-change`, `beacon-go-implement`, `beacon-go-verify`, and
`beacon-go-release`. Each directory carries a `SKILL.md` (the always-loaded
surface), `agents/openai.yaml`, `references/`, `examples/`, and `evals/`.

The contents are slim operating manuals for the Go binary. The Python v1.6.19
skill tree remains the deeper historical reference; each `references/core.md`
here is distilled from it and says so.

Hosts discover skills from files, not from binaries: run
`beacon skills install` to materialize this set into a host skill directory
(`~/.claude/skills`, `~/.codex/skills`, `~/.config/opencode/skills`,
`~/.agents/skills`, or `--dir`). Installed names are namespaced
(`beacon-go-goal`, `beacon-go-truth`, …) so they never collide with the Python
v1 `beacon-<id>` set, plus one generated `beacon-go` router skill whose
version comes from the binary.

Source directory names match the frontmatter `name` and the installed
directory name, so the same package passes `quick_validate.py` before and
after installation. The router is generated at install time because it must
name the current skill set without carrying a stale version literal.

`beacon-go-plan` includes `pln-brownfield` for inherited codebases;
`beacon-go-verify` includes `qa-code-review`, a host-side parallel reviewer
protocol that registers an aggregate artifact without pretending the kernel
ran the reviewers.

`beacon skills bridge --executor-root <checkout>` reports the host/executor
split without installing or renaming anything: the executor's version, commit,
licenses and real skill/agent/hook surfaces, plus the thin project rule that
keeps beacon as the requirement baseline and the executor as the driver.
An unset executor root is reported as absent, never guessed.

`--lock executor.lock.json` pins that checkout the way a lockfile pins a
dependency: version, commit, licenses, surface counts and a content hash over
every regular checkout file except Git metadata. `--check-lock` recomputes it and fails on
any drift. Install and upgrade still belong to the upstream's own installer;
beacon never vendors, copies or rewrites the tree, so an upgrade is a visible
diff in the lock instead of a silent change in behaviour.

### Executor lock inspection boundary

Path containment is checked against the filesystem state observed before writing.
This is not an atomic checkout snapshot or protection against concurrent path replacement.

`skills bridge --lock <path>` writes a `beacon-executor-lock.v2` inspection
snapshot. The writer rejects paths inside the executor checkout before creating
files or directories, including relative paths and symbolic-link aliases. If `--executor-root`
points to a nested plugin, coverage expands to its Git checkout root. For a
confirmed non-Git directory, coverage is that directory only. Missing Git,
failed Git discovery and linked `.git` markers are rejected rather than reducing
coverage to a nested directory. Source/version identity is
read locally; upstream authenticity is not verified.

The digest includes all regular checkout files, relative paths, content and
executable bits. This includes host entrypoints, plugin manifests, model/config
files, license/notice contents, source and built runtime entrypoints. Only `.git`
metadata is excluded. Dependency directories such as `node_modules`, tool caches
and build outputs are included because a host can execute their contents.
Symbolic links and special files outside Git metadata are rejected, including linked
executor roots and dependency links. A checkout with linked dependencies cannot
produce a lock. The digest does not inspect files within `.git` metadata directories
or follow a Git worktree's `.git` pointer file. Ordinary relative/absolute path aliases resolve to the same
checkout. v1 locks used narrower coverage and must be explicitly regenerated;
they are not silently upgraded.

`--check-lock --json` emits one JSON document and exits nonzero on drift, just
like text mode. `--outdated` remains a read-only upstream tag query; it does not
install or upgrade anything.

`ready` means the local surface/reference inspection passed. It does not prove
host compatibility, project-rule loading, dependency completeness, licensing
permission, or actual skill/agent/hook invocation. Reports explicitly keep
`runtime_verified` false. License names report presence, not permission or legal
review. No installer, host process or user configuration is changed by detection.
