# Beacon Go · dbe52bb 独立安装前 QA

verdict: PASS
candidate: dbe52bba24d7ed71119734c70e1324fde97d6069
binary: c8484e92f2e47ea9a3dd8f758ad0725de45c6c6440a3b2cf6ed56e7132e01639
maker: implementation-host
checker: ses_dd91e41f4ffeQWMvVlkKIeDn90
scope: local-install-preflight
checked_at: 2026-11-29T12:43:42Z

## 结论与适用范围

PASS：此前独立审查通过的产品源码、测试与技能内容已原样提交；本报告绑定的确切二进制来自上述 clean commit，并通过本机安装前适用复验。未发现本次核验范围内仍需修复的问题。

这是该 commit + binary 的安装前 QA 结论，不是用户批准、安装完成、需求树 verified、全项目 gate pass 或版本发布结论。本会话没有执行 `local_release.py approve/install`，没有修改产品源码，没有提交或推送。

- clean worktree：`/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/brownfield-release-dbe52bb`
- binary path：`/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-dbe52bb`
- baseline：`c375eaec456d88a385ed0ee1ef4fb5555a5632e4`
- candidate Git tree：`1b13b14e5b671bdf109e053d049a8ca6aa281627`
- Go：`/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin/go`，运行目标 `darwin/arm64`。
- checker 身份来源：当前 OpenCode server 的只读 session/message API 返回上述 session；其消息中包含本次安装前核验请求，message ID 为 `msg_22751e3f5001g3N0iQict2faf4`。运行环境 `PASEO_AGENT_ID=d73a3466-40d3-44f3-8dcb-742a72498451`。没有以 fixture 的 e2e-checker 冒充本报告 checker。

## 需求来源与提交核对

本轮使用 `gh issue view 49 --repo justin-mc-lai/beacon-go --json number,title,body,state,comments` 重新读取原始需求。原要求仍是：已有功能缺树时，宿主主动调查源码与测试，形成有来源的候选树和 coverage，再交用户审核，冻结前不自动批准。

`gh issue view 49 --repo justin-mc-lai/beacon-go --json body --jq .body | shasum -a 256` 的真实输出为：

```text
05490eb2911356056f32dc1f8d95da1f1d17ad4348577ef2ca972c43aa121a54  -
```

此值绑定本次读取的 issue 正文输出字节（包含 CLI 输出换行），不是 canonical intent-tree 的合同指纹。本轮没有虚构需求树指纹，也没有执行产品需求冻结或发布门评估。

实际 Git 检查：

```sh
git status --short
git rev-parse HEAD
git show -s --format=fuller HEAD
git log --oneline -6
git diff --stat c375eaec456d88a385ed0ee1ef4fb5555a5632e4..HEAD
git diff-tree --no-commit-id --name-only -r HEAD
git rev-parse HEAD^
git rev-parse HEAD^{tree}
git diff --exit-code HEAD
git diff --cached --exit-code
```

结果：开始和结束时均 clean；HEAD 为完整 candidate commit；父提交为上述 baseline；提交标题为 `fix(plan): reconstruct missing requirement trees from existing code`。相对 baseline 共 31 个变更文件。

对上一轮 pass 快照 `/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/brownfield-review-v4` 与 clean candidate 执行：

```sh
git diff --no-index -- <v4>/internal <candidate>/internal
git diff --no-index -- <v4>/e2e <candidate>/e2e
git diff --no-index -- <v4>/skills <candidate>/skills
git diff --no-index -- <v4> <candidate>
```

前三条均退出 0、无差异。全目录比较退出 1，差异仅为 worktree `.git` 指针和两份 QA 文档追加记录：`docs/qa/brownfield-plan-checkpoint.md`、`docs/qa/brownfield-plan-repair.md`；没有其他源码、测试、fixture、技能或配置差异。QA 文档中的作者测试/宿主行为记录只作历史材料，不代替本轮独立执行结果。

## 二进制身份与独立重建

实际命令均退出 0：

```sh
shasum -a 256 /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-dbe52bb
/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin/go version -m /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-dbe52bb
/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin/go build -trimpath -o /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-dbe52bb-rebuilt ./cmd/beacon
shasum -a 256 /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-dbe52bb-rebuilt /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-dbe52bb
cmp -s /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-dbe52bb-rebuilt /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-dbe52bb
```

`go version -m` 关键真实输出：

```text
go1.27.4
path beacon-go/cmd/beacon
mod beacon-go v0.0.0-20261129123853-dbe52bba24d7
build -trimpath=true
build CGO_ENABLED=1
build GOARCH=arm64
build GOOS=darwin
build vcs=git
build vcs.revision=dbe52bba24d7ed71119734c70e1324fde97d6069
build vcs.time=2026-11-29T12:38:53Z
build vcs.modified=false
```

提供的 binary 与独立从 clean commit 重建的 binary SHA-256 相同，`cmp -s` 退出 0，逐字节一致：

```text
c8484e92f2e47ea9a3dd8f758ad0725de45c6c6440a3b2cf6ed56e7132e01639
```

核验结束时再次计算提供的 binary SHA，仍为同一值。

## 本轮实际复验

以下命令在 clean worktree 执行；`$B` 指上述确切 binary，`$G` 指上述绝对 Go 路径。

| 实际命令 | 退出码/结果 |
|---|---|
| `$B --version` | 0；`Beacon CLI v0.0.1` |
| `$B plan code2truth --help` | 0；真实新入口存在，列出 repeatable `--target`、`--feature`、`--project`、`--version`、`--by`、`--json`；说明 evidence-only、宿主分析和冻结前用户审核边界 |
| `python3 -B e2e/brownfield_plan_cli.py --binary $B` | 0；success/refusal fixture PASS |
| `$G test ./internal/cli ./internal/orchestrator ./internal/intenttree ./skills -run 'Test(PlanExpansion\|PlanReconstructed\|PlanCode2Truth\|Code2Truth\|TruthR2dFacesCLI\|TruthCreate\|ChangeGrow\|ChangeRecovery\|TreeExpand\|Proposal\|AgentsMD\|Brownfield\|TreeWorkflow\|MissingRequirements\|Router\|InstallMaterializes)' -count=1` | 0；四包通过，真实测试选择表达式使用正则 `|`（表格中反斜杠用于转义分隔符） |
| `bash scripts/check_version_consistency.sh` | 0；`version-consistency: ok (0.0.1)` |
| `env PATH="/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin:$PATH" bash scripts/check_kernel_deps.sh` | 0；`kernel-deps: ok (no removed surfaces in the binary)` |
| `git diff --check c375eaec456d88a385ed0ee1ef4fb5555a5632e4` | 0 |

针对测试真实输出：

```text
ok  beacon-go/internal/cli           1.242s
ok  beacon-go/internal/orchestrator  1.031s
ok  beacon-go/internal/intenttree     0.973s
ok  beacon-go/skills                  1.296s
```

独立 brownfield CLI fixture 真实输出：

```json
{"result":"PASS","fixture":"source -> candidate -> draft tree -> review HTML","nodes":4,"candidate_only":true,"user_approval_recorded":false,"binary_sha256":"c8484e92f2e47ea9a3dd8f758ad0725de45c6c6440a3b2cf6ed56e7132e01639"}
```

该 fixture 用显式 proposal 验证确定性工具链，包含空源、重复 key/字段别名、重复子节点、缺验证叶子、草稿直接验证的拒绝，以及低置信源码接手。它不是宿主 LLM 行为评估。

### 使用确切 binary 的故障恢复复验

另以 `python3 -B -c '…'` 调用 `$B`，在临时项目及独立 `BEACON_STORE_PATH` 中实跑三个故障场景；故障注入仅作用于临时 fixture，不修改受审源码：

| 场景 | 故障时实际结果 | 修复故障后实际结果 |
|---|---|---|
| `tree/` 为 0555、nodes 可写，索引写失败 | apply 退出 1；canonical 文件及 cache 不变；journal 保留 | 同 proposal apply 退出 0；2 个节点；journal 删除；audit 退出 0 |
| SQLite trigger 拒绝全部 tree_nodes INSERT，追加与恢复均失败 | apply 退出 1；canonical 文件及 cache 不变；journal 保留 | 删除 trigger 后 apply 退出 0；2 个节点；journal 删除；audit 退出 0 |
| DB 追加完成后，expansions/ 为 0555 导致记录写失败 | apply 退出 1；canonical 文件及 cache 完整回滚；journal 已清除 | 恢复权限后 apply 退出 0；2 个节点；journal 删除；audit 退出 0 |

这些探针直接执行报告绑定的 binary，而非新构建的测试专用替代品。预期拒绝的退出 1 已由探针断言，不能误读为未解决测试失败。

## 完整 E2E：确切 binary 与临时日志

本轮独立执行的完整命令：

```sh
env PATH="/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin:$PATH" \
  BEACON_BIN=/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-dbe52bb \
  BEACON_E2E_LOG=/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-dbe52bb-e2e.log \
  E2E_INNER=0 PYTHONDONTWRITEBYTECODE=1 bash e2e/run_e2e.sh
```

真实退出码：0。日志共 3616 行，关键输出：

```text
started: 2026-11-29 20:41:43 CST
beacon: /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-dbe52bb
Beacon CLI v0.0.1
gate release cli_rc=1
gate release verdict=blocked
E2E RESULT: PASS — full chain completed (run run_058f703c72f97256b556e3df done)
elapsed: 5s
workspace kept at: /tmp/beacon-e2e.5DDfdOTr
```

- 第 31 行：brownfield fixture PASS，binary SHA 与本报告一致，4 个 draft 节点、`user_approval_recorded=false`。
- 第 1457–1458 行：未满足人工确认时 release 被拒绝，这是预期负向测试。
- 第 3612 行：`qa_execution_invalid` 被拒绝；这是 STEP 12 的空机器结果不能继承旧 PASS 的预期负向测试。
- 第 3614 行：完整链路最终 PASS。

E2E 的临时项目、合成 maker/checker、测试用确认及 done 状态仅属于该 fixture；不代表真实项目的用户批准或发布。整个 E2E 使用 `/tmp/beacon-e2e.5DDfdOTr/beacon.db`，未使用默认用户账本。

完整日志路径及 SHA-256：

```text
/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-dbe52bb-e2e.log
ed227ad0b9dc7576c9817b5a3a6e19e105fbf9ef19924d07498d66736e9ea7ad
```

受保护的 `e2e/last_run.log` 前后及 `git show HEAD:e2e/last_run.log` 的 SHA-256 均为：

```text
0e73fe9c482154e0cd57d3fc7ab4553a425744d5db69f01bbdf3f93d507d132f
```

## 覆盖边界与后续

1. 本轮核验绑定 exact commit、提供的 exact binary、实际命令及独立 checker；源码与上一轮 pass 一致，因此只跑适用针对测试，没有重新跑全仓 `go test ./...` 或 `go vet ./...`。本轮独立执行了 clean commit 的可重现构建、针对测试、完整 E2E、版本/依赖检查。
2. 未验证安装后的目标文件、目标 preimage、安装备份/回滚、技能实际宿主安装状态或安装历史；这些属于后续 `scripts/local_release.py` 批准清单和安装执行阶段。本报告本身不代签用户批准。
3. 本轮没有运行真实宿主 LLM 行为评估；其他会话的 11-node 样本未计入本报告 PASS。静态合同检查与确定性 fixture 不扩大为任意模型行为保证。
4. 未验证 Windows 运行、进程强杀/掉电、磁盘耗尽、并发目录替换或跨模型批量行为。本轮文件权限与 DB 失败探针只证明列出的失败/恢复分支。
5. 本报告未登记为真实项目的 Beacon gate/release 结论，也未声称全项目发布就绪。
6. 本轮源码只读；报告写在仓外指定路径，E2E 日志及构建/测试产物在临时目录。最终 `git status --porcelain=v1 --untracked-files=all` 无输出，HEAD 未改变。

下一步：由主执行者将本报告、exact commit 和同一 binary 纳入仓内 `scripts/local_release.py` 的批准清单入口；批准与安装仍由获授权的执行者单独完成。
