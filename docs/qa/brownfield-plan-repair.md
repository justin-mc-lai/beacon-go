# #49 · 已有功能缺需求树的接手修复

Issue: https://github.com/justin-mc-lai/beacon-go/issues/49

## 问题与判断

已有代码和测试是足以启动需求重建的来源。缺需求包/树本身不是 plan 的调查阻塞。
原链路把候选树写成 optional；`truth code2truth` 又要求创建旧包，使宿主停在技术缺项，
将“源码分析与补树”的责任推回用户。#43 的结构化 claim 解决了静态提取，未闭合宿主接手流程。

权威顺序不变：源码证明当前实现，宿主分析形成候选，用户审阅并批准本轮内容，
truth 冻结 canonical intent-tree JSON。缺陷不自动升格为需求，静态扫描不等于行为验收。

## 方案与完成定义

1. 确定性工具：`beacon plan code2truth` 复用 code2truth 扫描逻辑，只写支持性 intake，
   不依赖旧包或树，不新增旧包，不改 canonical 树状态；兼容 `truth code2truth`。
2. 宿主合同：读取授权范围源码、调用者和测试，重建业务行为、FSM/拒绝路径；
   复用已有 ID，产出候选树 + coverage_manifest、缺陷/改进/未知项和验证策略。
3. 用户接手点：只就真实范围冲突、内容取舍和批准提问。可读源码不再重复询问读取许可，
   不让用户先写需求。truth 交当前 HTML/source_hash 供审核后冻结。
4. 冻结/验证/发布规则保持现状。普通 brainstorm 可不建树；已有功能缺树必须补齐候选。

原子任务依赖：扫描入口与来源归一化 → 宿主行为/树合同 → 路由与安装分发 →
成功/拒绝 CLI fixture → 全仓检查。修改后的独立审查是验收输入，不由作者自签。

## 对象、状态与拒绝

优先顺序：可用源码范围 → 静态事实 → 宿主行为分析 → 已有节点归属 → 候选叶子 AC/验证 →
coverage_manifest/审查 → 用户审阅 → truth 冻结。

支持材料状态仅为 candidate/support_evidence_only。宿主生成的 proposal 尚未落盘时不声称已有树；
通过 `plan apply` 落盘的节点保持 draft。扫描成功不自动推进任何 run、批准、冻结或验收状态。

- 可读源码 + 缺包/树 → 继续调查。
- 静态零命中 + 可读实现 → 低置信 source claim + AMB-003，宿主继续阅读。
- 空/不存在的源码 → 精确报源缺失，不能编造候选。
- partial QA 目录或重复扫描 → 保留文件/已有 ID，不新建第二权威。
- 无用户批准 → 交审阅材料，不能自动冻结。
- 无运行证据 → 不标 tree verified，不形成 QA/release PASS。

## 同类扫描表

| 根因 | 入口/调用点 | 修复/检查 | 拒绝路径 |
|---|---|---|---|
| 只有扫描、缺后续树分析 | plan/truth code2truth、plan/goal/truth 技能 | shared planning handoff、brownfield reference、examples/evals | inventory/claim 不能冒充树完成 |
| 旧包前置阻塞 | PlanCode2TruthIntake、legacy CreateTruthPackage | evidence-only plan；legacy 共享 package-location 预检后写支持材料，再创建包 | QA-only、重复 legacy 包、I/O 失败重试 |
| 支持路径别名误写权威 | intake.json/intake.md 及全部祖先 | rooted path 检查 + 临时文件原子 rename | 文件/目录 symlink、项目外 alias、目录占位；hardlink 不改原 inode |
| 来源身份漂移 | CLI 与单/多区域 engine 入口 | NormalizeCode2TruthTargets；区域 slug 由 canonical path 决定 | 空/空白/无目录；相对/绝对/符号别名去重；反序不改区域 ID |
| 扫描低覆盖被误判缺源码 | inventory、claims | Go `_test.go` 分类、实现/测试优先、明确 truncated、low-confidence source fallback | 空 claim、unsupported/config-only、无测试/截断不计行为验证 |
| proposal 输入歧义 | Proposal.UnmarshalJSON、plan expand/apply、change grow | 复用 unique-key 校验并折叠字段别名；PrepareExpansion 预生成全部节点/ID 和 prospective index | 重复 key/大小写别名、重复子节点/已有路径、同标题不同 slug、空集合、空白标题、跳级、无验证叶子 |
| 技能未触发/未分发 | skills router、embedded package、Install | 缺树/反推信号、brownfield reference 安装断言 | 路由及文本检查不计宿主模型行为评估 |

## 验证策略与边界

- 真正新入口失败（unknown flag）→ 实现后通过的 CLI 回归。
- `e2e/brownfield_plan_cli.py` 在临时项目/独立账本中走“源码+测试、无需求 → intake →
  宿主 fixture proposal → init/expand/apply → draft 树 → HTML”，同时实跑成功/拒绝分支。
- Go 单元与 CLI 回归覆盖旧入口兼容、非法输入、输出保护、静态未识别、重复/别名和作用域。
- 仓库规定 build、test、vet、e2e、版本一致性、kernel-deps 全部执行。

宿主 fixture 的 proposals 是显式写入的语义样本，不是内核推理或任意 LLM 合规证明。
技能 eval 的 contains/references 检查只是文本合同检查。跨宿主模型真实行为评估单独汇报，
不能用 fixture 或独立代码审查冒充。本修复不安装本机二进制、不发布、不批准任何项目需求。

## 最终实跑记录（2026-11-29）

候选来自基线 `c375eaec456d88a385ed0ee1ef4fb5555a5632e4` 加本次工作区 diff；
未提交候选不能声称为一个新的 source commit。临时二进制 SHA-256：
`1095f9428d961926aebc48d2796c070d63a5e8ef3473bcc0ee22c0ef22603de9`。
Go 位于 `$HOME/.local/opt/go1.27.4/bin/go`，检查时将该目录加入 PATH。

| 实际命令 | 结果 |
|---|---|
| `go build ./...` | 退出 0 |
| `go test ./... -count=1` | 全包通过；CLI 79.291s，orchestrator 111.771s |
| `go vet ./...` | 退出 0 |
| `bash scripts/check_version_consistency.sh` | `version-consistency: ok (0.0.1)` |
| `bash scripts/check_kernel_deps.sh` | `kernel-deps: ok (no removed surfaces in the binary)` |
| `BEACON_BIN=<临时候选> BEACON_E2E_LOG=<临时日志> bash e2e/run_e2e.sh` | 退出 0；新 brownfield fixture PASS，完整 `E2E RESULT: PASS` |
| `git diff --check` | 退出 0 |

完整 E2E 日志：`/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/brownfield-e2e-final.log`。
日志第 31 行是 4 个 draft 节点的源码接手成功/拒绝 fixture，第 3614 行为完整链路 PASS。
原工作区的 `e2e/last_run.log` 和 `docs/qa/pre-install-c375eae.md` 未作为本次改动处理。

### 独立代码审查

reviewer session：`ses_dd91e41f4ffeQWMvVlkKIeDn90`；在隔离只读 worktree 四轮检查。
最终结论：**pass**。前几轮 block 及处理检查点见 `brownfield-plan-checkpoint.md`。
最终独立实跑四个相关包完整测试、build/vet/一致性/依赖、brownfield CLI fixture、
文件权限及 DB 写入失败/恢复、冻结同名节点保护、JSON 别名拒绝、版本不变性和同步并发。
reviewer 没有独立复跑全仓测试或完整 `run_e2e.sh`；上表为主执行者的全仓实跑。

### 真实宿主技能行为试跑

宿主 session：`ses_dd8f428baffekqj4dtx7nJr9Jr`。只给“已有功能缺树，读代码与测试补齐候选，
用户审核后再冻结”的原始任务、从候选二进制安装到临时目录的技能、源码、临时候选和独立账本。
没有给修复 diff 或手写树 proposal；宿主自行分析与生成提案。

- 产出：1 intent、1 产品 module、3 feature、6 touchpoint，共 **11 个 draft 节点**。
- 来源覆盖：6 covered、2 unknown、4 excluded；module_count 口径和来源/AC/验证逐条列出。
- 验证：原 3 项 unittest 全通过；6 个叶子观察命令退出 0；`verify audit ok=true`；
  源码和原测试 SHA 前后不变。
- 用户接手点：审核 6 条候选 AC，以及“字符串、顺序调用、实例内存收件箱”范围。
  非字符串结构化拒绝列为未知/改进；没有要求用户先写需求，也没有重复请求源码读取许可。
- 产物：`/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/brownfield-host-eval/project/plan-receipt.json`；
  同项目 `planning/candidate-tree.html`、`planning/coverage_manifest.json` 和 `planning/logs/`。
- 无批准、无冻结、无 goal 晋级；源码接手行为 PASS 只覆盖此次宿主样本，不是任意模型保证。

未验证：Windows 运行、进程强杀/掉电、磁盘耗尽、并发目录替换、跨模型批量行为评估。
