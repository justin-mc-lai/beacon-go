# Beacon Go · bf8caa7 独立安装前 QA

verdict: PASS
candidate: bf8caa7fc614b0caa15648b4b7f13c355e66e190
binary: c1c00f58cb6653fd9ff5603c2a6e30896354047f960bec290033b1efcb96fb06
maker: implementation-host
checker: ses_dd91e41f4ffeQWMvVlkKIeDn90
scope: local-install-preflight
checked_at: 2026-11-29T14:31:52Z

## 结论与绑定

PASS：本次相对已核验父提交仅为同包文件拆分；移动的 type/function 定义块逐字节一致，库存扫描正文保持一致。文件大小守卫通过。指定二进制与从 clean candidate 独立重建的产物逐字节一致，并通过真实 CLI fixture、定向回归及完整 E2E。

本结论仅适用于以下 commit + binary 的本机安装前核验，不是用户批准、已安装、真实项目 gate pass 或全项目发布结论。本会话没有执行 approve/install、git commit/push，也没有修改受审源码。

- worktree：`/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/brownfield-release-bf8caa7`
- binary path：`/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-bf8caa7`
- parent：`dbe52bba24d7ed71119734c70e1324fde97d6069`
- candidate tree：`2396878d939a04cfdf4d291bb64cce398bc7df21`
- Go：`/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin/go`，目标 `darwin/arm64`。
- checker 身份已从当前 OpenCode server 只读 session/message API 核对，返回 session 中包含本次任务，user message ID 为 `msg_227b69a21001JeSCxcHR4o9woT`；环境 `PASEO_AGENT_ID=d73a3466-40d3-44f3-8dcb-742a72498451`。不是 fixture 的合成 checker 身份。
- 需求仍为 issue #49；本轮通过 `gh issue view 49 --repo justin-mc-lai/beacon-go --json number,title,body,state` 重新读取。本报告不把 issue 正文或代码 hash 当作 canonical intent-tree 合同指纹。

## 提交与纯移动核对

实际执行：

```sh
git status --porcelain=v1 --untracked-files=all
git rev-parse HEAD
git rev-parse HEAD^
git rev-parse HEAD^{tree}
git show -s --format=fuller HEAD
git diff --stat HEAD^..HEAD
git diff --name-status HEAD^..HEAD
git diff HEAD^..HEAD -- internal/orchestrator/code2truth.go internal/orchestrator/code2truth_intake.go
git diff --check HEAD^..HEAD
```

全部退出 0。开始和结束时工作区均 clean，HEAD/parent 与报告绑定值一致。提交标题：`refactor(plan): split source intake from code inventory`。提交只改变两个文件：

```text
M internal/orchestrator/code2truth.go
A internal/orchestrator/code2truth_intake.go
```

对 `git show <parent>:internal/orchestrator/code2truth.go` 和 candidate 中两个 blob 实际运行 `python3 -B -c '…'` 断言：

1. 以 `// Code2TruthView is the intake surface` 为边界，从父文件提取全部后缀；与新 `code2truth_intake.go` 中相同边界至 EOF 的后缀做原始 bytes 相等比较。
2. 父文件剩余前缀仅删除移出的 `encoding/json`、`beacon-go/internal/core`、`beacon-go/internal/store` imports，并规范文件末尾边界空行后，必须与新的 `code2truth.go` 原始 bytes 相等。

断言全部通过，命令退出 0。真实结果：

```text
moved_declaration_block_bytes: 8690
old_block_sha256: 96db6f88211c0588bae2b0f245a4af53ba812e33c2810a403b260337ce2afbb5
new_block_sha256: 96db6f88211c0588bae2b0f245a4af53ba812e33c2810a403b260337ce2afbb5
moved_block_exactly_equal: true
remaining_inventory_equal_after_only_import_removal_and_boundary_blank: true
```

移动的 4 个 type 和 4 个 function：

```text
Code2TruthView
Code2TruthPlanning
Code2TruthRegion
Code2TruthBatchView
code2TruthPlanning
(*Engine).Code2TruthIntake
(*Engine).PlanCode2TruthIntake
(*Engine).code2TruthIntake
```

新文件只增加同包 `package orchestrator` 和所需 imports，没有增加 init、build tag 或其他声明。签名、字段、JSON tags、函数体、候选状态写入、拒绝路径和渲染/宿主交接文本均在相等的定义块内。

### 文件大小守卫

```sh
bash scripts/check_file_size.sh
```

退出 0，真实输出：

```text
file-size guard: ok
```

按 blob 换行计数：父 `code2truth.go` 为 616 行；新 `code2truth.go` 为 407 行；`code2truth_intake.go` 为 213 行。守卫脚本及 ADR 未改，没有新增例外或放宽 500 行规则。

## 确切二进制与可重现构建

实际执行，均退出 0：

```sh
shasum -a 256 /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-bf8caa7
/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin/go version -m /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-bf8caa7
/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin/go build -trimpath -o /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-bf8caa7-rebuilt ./cmd/beacon
shasum -a 256 /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-bf8caa7-rebuilt /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-bf8caa7
cmp -s /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-bf8caa7-rebuilt /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-bf8caa7
```

`go version -m` 关键真实输出：

```text
go1.27.4
path beacon-go/cmd/beacon
mod beacon-go v0.0.0-20261129142853-bf8caa7fc614
build -trimpath=true
build CGO_ENABLED=1
build GOARCH=arm64
build GOOS=darwin
build vcs=git
build vcs.revision=bf8caa7fc614b0caa15648b4b7f13c355e66e190
build vcs.time=2026-11-29T14:28:53Z
build vcs.modified=false
```

独立重建和提供的 binary 均为：

```text
c1c00f58cb6653fd9ff5603c2a6e30896354047f960bec290033b1efcb96fb06
```

`cmp -s` 退出 0，逐字节一致；执行全部测试后再次计算提供的 binary SHA 仍相同。

## 本轮真实复验

以下命令均在 clean worktree 执行。令 `B=/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-bf8caa7`，`G=/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin/go`。

```sh
"$B" plan code2truth --help
"$B" --version
python3 -B e2e/brownfield_plan_cli.py --binary "$B"
"$G" test ./internal/cli ./internal/orchestrator ./skills -run 'Test(PlanCode2Truth|Code2Truth|TruthR2dFacesCLI|PlanExpansion|PlanReconstructed|Brownfield|TreeWorkflow|MissingRequirements|Router|InstallMaterializes)' -count=1
bash scripts/check_version_consistency.sh
env PATH="/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin:$PATH" bash scripts/check_kernel_deps.sh
```

全部退出 0。真实输出：

```text
Beacon CLI v0.0.1
ok  beacon-go/internal/cli           0.763s
ok  beacon-go/internal/orchestrator  1.374s
ok  beacon-go/skills                 0.598s
version-consistency: ok (0.0.1)
kernel-deps: ok (no removed surfaces in the binary)
```

真实 `plan code2truth --help` 存在，列出 repeatable target、feature、project、version、by、json 参数，并保留 evidence-only、宿主语义分析及用户审核后冻结边界。

CLI fixture 直接执行指定 binary，真实输出：

```json
{"result":"PASS","fixture":"source -> candidate -> draft tree -> review HTML","nodes":4,"candidate_only":true,"user_approval_recorded":false,"binary_sha256":"c1c00f58cb6653fd9ff5603c2a6e30896354047f960bec290033b1efcb96fb06"}
```

覆盖：无需求包/树和 partial QA 目录的成功接手、重复扫描保持已有树、真实 init/expand/apply 生成 draft、HTML、低置信源分析交接，以及空源、重复 JSON/大小写别名、重复子节点、缺验证叶子、草稿直接验证等拒绝分支。定向测试另含 legacy 入口、目标别名、输出别名保护、静态提取未命中、版本作用域不变性及 F1/F4 回归。没有用静态合同检查或显式 proposal fixture 代替宿主 LLM 行为评估。

## 完整 E2E：指定 binary 与临时日志

实际独立运行：

```sh
env PATH="/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin:$PATH" \
  BEACON_BIN=/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-bf8caa7 \
  BEACON_E2E_LOG=/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-bf8caa7-e2e.log \
  E2E_INNER=0 PYTHONDONTWRITEBYTECODE=1 bash e2e/run_e2e.sh
```

退出码：0。日志 3616 行，关键真实输出：

```text
started: 2026-11-29 22:31:29 CST
BEACON_STORE_PATH=/tmp/beacon-e2e.DxlcwQ5L/beacon.db (isolated temp store)
gate release cli_rc=1
gate release verdict=blocked
E2E RESULT: PASS — full chain completed (run run_4fdb2d8a9a14c6dda575867e done)
elapsed: 5s
workspace kept at: /tmp/beacon-e2e.DxlcwQ5L
```

- 第 31 行 brownfield fixture PASS，binary SHA 与本报告一致，4 个 draft 节点，未记录用户批准。
- 第 1457–1458 行 release 被拒绝，是未人工确认时应阻塞的负向断言。
- 第 3612 行 `qa_execution_invalid` 是 STEP 12 空机器结果不能继承旧 PASS 的预期拒绝。
- 第 3614 行为完整链路最终 PASS。

fixture 的测试用确认、合成角色和 completed/done 状态只属于临时项目及独立账本，不能当作真实项目批准或发布结论。

完整日志：

```text
path: /var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/pre-install-bf8caa7-e2e.log
SHA-256: e63ee89c98632b65a9293c386a5b4a5278ba9e7aa016796fd2225a8b1ed9a01d
```

`e2e/last_run.log` 开始/结束及 HEAD blob 的 SHA-256 均为：

```text
0e73fe9c482154e0cd57d3fc7ab4553a425744d5db69f01bbdf3f93d507d132f
```

## 限制与后续

1. 本轮是已通过安装前 QA 的父提交之纯文件拆分复核，已用原始 bytes 相等断言确认无逻辑差异。因此没有重复全仓测试/vet，也没有重跑全部历史故障注入或跨平台探针。作者提供的全量日志没有冒充本轮独立执行结果。
2. 未验证远端 CI 作业状态；已独立执行仓内 file-size 守卫本身，未放宽规则。未运行 Windows、强杀/掉电、磁盘耗尽、并发目录替换或跨模型批量行为评估。
3. 本轮不包含宿主 LLM 行为结论，也未把其他会话行为样本计入此 PASS。
4. 未执行本机目标 approve/install、目标 preimage 检查、安装备份/回滚或安装后功能验证。本报告绑定新 commit/SHA，不能用父提交报告替代新候选批准清单。
5. 产品源码只读。写入仅为仓外报告、临时构建和 E2E 产物；核验结束时 HEAD 未变且 `git status --porcelain=v1 --untracked-files=all` 无输出。

下一步：主执行者将本报告和同一 exact binary 纳入仓内 `scripts/local_release.py` 的新候选批准清单入口。用户批准与安装由获授权执行者另行完成；本报告不提供全项目发布结论。
