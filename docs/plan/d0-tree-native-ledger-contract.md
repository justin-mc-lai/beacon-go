# D0：树原生账本与门禁合同（T3 审批前置）

- 状态：用户已按推荐方案确认并进入实现；T3–T8 首个切片已实现并回归（见 §14）。整轮发布、跨机与多宿主自动化仍未验收。本文是设计记录，不是冻结合同或发布批准。
- 目的：在动受保护迁移（schema/release/gate）前，把状态、scope、coverage、批准四类合同定案，供用户逐项批准。
- 关联：`docs/plan/project-tree-sdd-product.md`、GitHub #50；冻结需求 Q1/Q8/Q10/Q11/Q13。
- 权威顺序仍按 `AGENTS.md`：canonical intent tree 是唯一需求真相；SQLite 是可重建索引 + 运行账本。

> 本文只记录决定与边界。下文标注 **[需批准]** 的项，未经用户确认不得实施；迁移、gate/release 语义变更属 `AGENTS.md` 授权边界。

## 0. 现行事实（基线）

- 当前 `internal/store/schema.go` 的 `SchemaVersion = 3`。
- `runs` 的 tree 行当前 `CHECK` 强制 `node_id` 非空、`contract_fingerprint`/`scope_hash` 为 64 位非空 —— 因此**今天的 tree run 只能是已冻结范围**，无法承载“未绑定合同的调查 run”。
- `gate_results.feature_id` 仍 `NOT NULL REFERENCES feature_packages` —— 正式 gate 仍是 feature/package 口径。
- tree run 的 `metadata_json` 不可原地修改（不可变绑定），而旧工作流靠改 metadata 存运行态。
- `intenttree/scoped.go` 已实现内容寻址的局部合同快照模型（T2），但**尚未**接入 run 创建/gate。
- 冻结需求：Q1（审阅前不写 canonical）、Q8（旧模式只读退出当前判定）、Q10（批准绑定具体内容）、Q11（unknown 阻塞受影响范围）、Q13（历史 PASS 不授予当前 verified）。

## 1. 三轴状态矩阵（禁止混同）

事实分三轴，各有唯一权威与写入口，**不得互相替代**。

| 轴 | 事实 | 权威/载体 | 唯一写入口（目标态） | 不可用它替代 |
| --- | --- | --- | --- | --- |
| A. 需求生命周期 | `draft / frozen / implemented / verified / delivered / change_pending / deprecated` | canonical tree 节点 JSON | `intenttree` 节点迁移（freeze/verify/deliver/…） | run 完成、覆盖满足、发布批准 |
| B. 运行与绑定 | `run status`、绑定 generation、可变 runtime revision | 运行账本（runs/events/checkpoints） | 树原生阶段机（T3 新增） | 需求是否已验证 |
| C. 交付覆盖/批准 | `baseline_accepted / current_delivery_verified / current_regression_passed / blocked`、三类批准记录 | 运行账本 + 追加式批准/接手记录 | 覆盖判定与批准登记（T3/T7 新增） | 节点 `verified`、整树冻结 |

硬规则：

- `baseline_accepted`（存量接手）**不是** `verified`；`run complete` **不是** `tree verified`；`gate pass` **不是** `version ready`（AGENTS 真源 #7）。
- 覆盖满足只声明“本轮 scope 按获批政策满足”，不能扩大成整树当前 verified。
- 任一轴的状态查询必须带显式作用域键（project/version/node/run/generation），禁止隐式 latest。

## 2. Scope 合同

复用 `scoped.go` 的局部合同快照，作为**执行范围**的唯一身份。

绑定项：

1. 排序后的成员 `(node_id, ContractFingerprint)`；
2. 有序成员边（父→子 ID 序列）；
3. `IntegrationACs`、`DependencyScope`（显式、可审）；
4. `canonical_version` 与 `delivery_version`（两者分列，不混用）；
5. 至少一个真实可执行 touchpoint。

闭合规则：

| 情形 | 结果 |
| --- | --- |
| 闭包内某节点 `draft/change_pending` | 拒绝（`tree_scoped_draft_in_closure`） |
| 闭包外存在 draft（future work） | 不阻塞当前 scope |
| 闭包内依赖/业务未知 | 阻塞，或按已批准保守回归策略扩大范围（已知不能当空） |
| scope 根无有效可执行叶子 | 拒绝（`tree_scoped_no_executable_leaf`） |

失效规则：

- 状态、实现、验证证据追加、正常 rollup → **不改变** scope 合同身份。
- AC、成员、边界、依赖、`canonical_version` 变化 → 相关 scope 合同失效，需重新批准。
- 旧 whole-tree snapshot 规则保留，不删除 frozen-root 检查，也不在解析失败时静默降级为 scoped。

## 3. 绑定 generation 与 runtime revision **[需批准]**

目标：同一 run 可从未绑定调查开始，truth 批准后安装不可变合同绑定。

| 概念 | 含义 | 可变性 |
| --- | --- | --- |
| 调查 run（draft） | 已创建、尚无冻结合同；仅有目标/来源/原话 | runtime 可变 |
| binding generation | 一次经批准安装的不可变合同绑定（scope hash、合同指纹、候选、批准人、时间） | 不可变；只能被 supersede |
| runtime revision | 推进 run 状态的可变计数器 | CAS 递增 |

规则：

1. 未绑定 generation 时，implement/verify/complete 明确拒绝。
2. truth 当前内容批准 + freeze 后，在同一事务内安装 generation 1（写绑定 + 事件 + revision）。
3. 合同变化时**显式** supersede：安装新 generation 或开启 successor run；旧批准、旧证据对新 generation 失效。
4. 提交边界在锁内核对 generation/candidate/fence；旧执行者返回的结果被拒绝（不接受“检查后再写”）。
5. `current` 首次解析后锁定；不得每轮重新取 current 掩盖漂移。

**[需批准]** 是否允许“同一 run 内多 generation”，或强制“新合同=新 run（successor）”。推荐：允许 supersede generation，旧 generation 只读；跨版本走 successor。

## 4. Coverage 与存量消费 **[需批准]**

覆盖分类（与执行状态正交）：

- `covered`：在声明维度完成调查/映射。
- `excluded`：有理由且经必要的用户范围确认。
- `unknown`：仍待调查/决策。
- `executed`（测试是否真跑）单独记录，不能由 covered 推导。

存量消费矩阵（D0 关键决定）：

| 本轮角色 | 判定 | 允许依据 | 禁止 |
| --- | --- | --- | --- |
| 未变且未受影响的存量 | `baseline_accepted` | 有效生产接手记录 + 适用性判断 | 要求造假实施/假 Red；写成 verified |
| changed/new 行为 | `current_delivery_verified` | 当前候选交付证据 | 复用旧 PASS |
| 合同未变但受影响的依赖 | `current_regression_passed` | 当前回归证据 | 要求重演开发 Red |
| 依赖/业务未知 | `blocked` | 已批准保守回归或明确阻塞 | 当成空依赖 |

生产接手记录（T7 落地）要求：append-only；绑定精确 scope/合同指纹/来源/声明人/时间/生产对象；粗范围不自动覆盖新增叶；不改 `Node.Status`、不产 Red/QA；撤回/替代保留历史。**[需批准]** 该记录首期是否复用 sidecar 文件（推荐）还是新增表。

## 5. 批准矩阵

| 批准 | 批准人 | 绑定对象 | 失效条件 | 采集产物 |
| --- | --- | --- | --- | --- |
| 需求内容批准 | 用户 | 当前 tree 视图/coverage/source_hash | 内容或 scope 变化 | Q10 记录 |
| 独立审阅 | 宿主 reviewer（≠maker） | commit/diff/需求指纹/回执 | 输入变化 | Q2/Q12 回执 |
| 生产接手确认 | 用户 | adoption 记录（精确 scope/合同） | 合同/成员变化 | adoption 记录 |
| 发布批准 | 用户 | final candidate + 目标产物 + scope + 选定证据集 | candidate/证据/合同变化 | 不可变发布批准记录 |

规则：

- “填 confirmed-by 字符串”不等于真实人工批准；宿主只能登记真实确认。
- 需求批准、接手确认、发布批准是三种独立事实，不能互相替代。
- **[需批准]** 发布批准是否升级为一等不可变记录（推荐：是），而非仅事件 + 布尔位。

## 6. 门禁与发布语义变更 **[需批准]**

1. tree gate 绑定键扩展为：`run_id + project_version_id + binding_generation + scope_hash + candidate + 证据集合指纹`。
2. `gate_results` 允许“feature 或 tree”二选一：**[需批准]** 将 `feature_id` 放宽为可空并新增 tree 绑定列，或新增独立 tree 门禁表。推荐：同一表放宽 + 显式 CHECK，保留历史行。
3. 节点全局 `verified` 不能授权其它 run/候选；leaf verify 与 gate 必须绑定当前 run/generation/candidate。
4. 发布只声明“本次 scope 按获批政策满足”；历史 baseline 与本轮 QA/release 分列汇报。
5. 同一合同下 candidate/部署产物变化 → 旧发布批准失效。
6. release 语义、gate 语义的变更受 `AGENTS.md` 授权边界约束。

## 7. 证据与执行归属

- artifact 需绑定：run、binding generation、scope、candidate、execution worktree、内容 hash/provenance；不可只存可被刷新替换的 artifact ID。
- 区分 canonical 需求位置、执行 worktree、最终集成候选、证据归档位置；卫星 worktree 的 Green 不自动授权集成后候选。
- 首期：canonical 元数据可恢复、本地验证证据可消费、缺失/篡改严格拒绝。
- 后置：跨机/空 DB 的完整 portable 证据重建（不承诺；不得把 metadata rebuild 说成 verified delivery rebuild）。

## 8. T3 账本迁移合同（v4/v5/v6 已实现；真实账本升级仍需授权）

目标：同一账本（runs/events/checkpoints/gate/artifacts）承载树原生运行；不建第二账本。

分三步，避免一次性破坏性重建。

**v4（本批，已实现）**：加性迁移，只新增不可变 `run_bindings`（generation、`supersedes_generation`、scope_hash、合同指纹、scope 合同 hash、candidate、批准人、时间）。`runs`/`gate_results`/`artifact_refs` 不动；`run_bindings` 由 insert-only 触发器 + `UNIQUE(run_id, generation)` 保护；历史 run 的 `record_origin` 不被改写。

**v5（本批，已实现；独立失败注入覆盖 runs/events/gate/artifact/triggers）**：破坏性重建
1. `runs`：新增 `binding_generation`/`runtime_revision`；tree origin 允许“未绑定”（`contract_fingerprint`/`scope_hash` 可空），CHECK 改为“已绑定则 64 位非空、generation>0”。
2. `gate_results`：`feature_id` 可空 + tree 绑定列，CHECK 为 feature-or-tree 二选一；历史行保全。
3. `artifact_refs`：新增绑定 generation/candidate 的 provenance 列。
4. `lifecycle_events` 已允许 `feature_id NULL` 且 tree 事件必须关联 tree run；保持 append-only 触发器。

**v6（本批，已实现；加性）**：新增不可变 `release_approvals`（run/generation/project_version/scope/candidate/evidence_set/approved_by/created_at），insert-only 触发器；v5→v6 只建表，不重建；旧数据保全有测试。发布批准由此升级为一等不可变记录。

迁移保证（沿用现有迁移模式）：

- 显式 `OpenOptions.AllowMigration`；未授权旧库写打开拒绝，不静默升级。
- 固定连接、`BEGIN IMMEDIATE`、建新表→复制原字段与 rowid→删旧→改名；提交前校验 FK/integrity/触发器；任一步失败完整回滚、重试幂等。
- v1/v2/v3 历史保全：state/JSON/关联/顺序不变；history/tree 不可变触发器保持。
- 真实用户账本升级**另行授权**，不在代码提交内自动执行。

受保护文件清单（T3 实施前需逐项批准）：

```
internal/store/schema.go
internal/store/store.go
internal/store/migrate_runs_tree.go（或新增 v4 迁移文件）
internal/store/dao_runs.go
internal/store/dao_rest.go（gates/artifacts）
internal/orchestrator/gates_eval.go
internal/orchestrator/qa_evidence.go
internal/orchestrator/complete.go
internal/orchestrator/tree_stage.go
```

## 9. 冻结合同协调

| 合同 | 本设计的处理 |
| --- | --- |
| Q1 审阅前不写 canonical | 调查 run 只产支持候选；正式 writer 需当前独立审阅 |
| Q8 旧模式退出当前交付 | 增量期不核销兼容；最终按 Q8 封口或经 change/refreeze 批准 |
| Q10 首次整树 HTML/coverage 批准 | 保证整树认知审阅；局部执行批准另绑定，若改变原解释先 change/refreeze |
| Q11 unknown 阻塞影响范围 | 闭包内 unknown 阻塞；业务 excluded 需用户确认 |
| Q13 历史 PASS 不授予当前 verified | baseline accepted ≠ verified；不借旧报告/gate |

## 10. 待用户决定的开放问题（给推荐）

1. 同 run 多 generation vs 新合同=successor run —— 推荐：allow supersede，跨版本 successor。
2. tree gate 复用 `gate_results`（放宽 feature_id）vs 新表 —— 推荐：同表放宽 + CHECK，保全历史。
3. 发布批准升级为不可变记录 —— 推荐：是。
4. 生产接手记录 sidecar vs 新表 —— 推荐：首期 sidecar，后续按需投影。
5. 未绑定调查 run 存于 `runs` vs 独立 `intakes` —— 推荐：存于 `runs`（phase 字段区分），避免双账本。
6. v4 是否允许 tree run 的 `metadata_json` 局部可变（现为整体不可变）—— 推荐：绑定/批准保持不可变到 `run_bindings`，运行态放可变列，不放开 metadata。

## 11. T3 验收计划（批准后执行）

- 迁移：v1/v2/v3 成功升级、故障注入逐步回滚、重试幂等、历史保全、同步双执行者竞争。
- 运行：无冻结 scope 可建调查 run；未绑定拒绝 implement/verify/complete；truth 批准后绑定 generation；supersede 后旧执行者提交被拒。
- Scope：draft 在闭包外不阻塞；闭包内 draft/unknown 拒绝；正常 verify+rollup 不改变 scope 合同。
- Gate：feature 与 tree 双口径历史共存；tree gate 绑定 generation/candidate；旧 tree 绑定不得授权当前 run。
- 完成：缺正式 verify、缺独立 verifier、缺人工 release 确认均不能 complete。
- 证据：artifact provenance 不可偷换；candidate 变化使旧发布批准失效。
- 真实入口：build/test/vet/e2e/版本一致性/内核依赖全绿；独立审查固定 source commit + binary SHA + 需求指纹。

## 12. 范围外

- 不实现本文；不改 schema；不升级真实用户账本；不改 release/gate 语义（均待批准）。
- 不含跨机 portable 证据重建、多仓发布协调、克隆业务节点。
- 不把 D0 批准等同于 T3 实施授权。

## 13. 授权清单（逐项，实施前需明确批准）

- [x] §3 绑定 generation/runtime revision 语义（已实现：CAS + supersede）
- [x] §4 存量消费矩阵与生产接手记录形态（已实现 sidecar、未变基线消费与 `current_regression_passed`）
- [x] §5 发布批准升级为一等不可变记录（已实现 `release_approvals`）
- [x] §6 门禁 key 与 gate 表放宽（已实现 tree gate 绑定 generation/scope/candidate）
- [x] v4（`run_bindings`，加性）
- [x] v5（runs/gate/artifact 破坏性重建）
- [x] v6（`release_approvals`，加性）
- [ ] 真实用户账本升级、tag/GitHub Release、本机安装（受保护，仍需显式授权）
- [x] §10 六个开放问题按推荐方案确认（allow supersede、同表 gate、发布批准一等记录、sidecar、unbound in runs、metadata 不放开）
- [ ] 发布门执行与跨机/多宿主验收

未勾选项不得在 T3 中默认为“已批准”。

## 14. 实现状态（截至本更新）

以下合同已落地并有测试；仍是 0.x 演进，未改变七能力与 intent-tree 唯一权威：

| 领域 | 已实现 | 关键位置 |
| --- | --- | --- |
| 账本 schema | v4 增 `run_bindings`；v5 允许未绑定 tree run + tree gate 列；v6 增不可变 `release_approvals`（加性，v5→v6 只建表） | `internal/store/schema.go`、`migrate_runs_tree.go` |
| 运行模型 | 未绑定调查 run 创建；绑定 generation 安装/接续（单事务插入+投影+事件）；`runtime_revision` CAS | `internal/orchestrator/tree_investigation.go`、`store/dao_bindings.go`、`store/tree_run_state.go` |
| 阶段机 | 事件驱动 `plan→truth→implement→verify→release`；进入 implement 需绑定；进入 verify/release 需对应 tree gate pass；release 完成 pending | `internal/orchestrator/tree_lifecycle.go` |
| 门禁 | `EvaluateTreeGate` 重放完整 `ValidateVerifiedDelivery`（Red/Green + 独立 review）且是**唯一 pass 来源**；`RecordTreeGate` 宿主自证入口已按 #56 C 删除，历史 `gate_results` 行保留审计含义；`RecordReleaseApproval`/`CompleteTreeRun`；`goal gate status-tree/evaluate-tree`、`goal approve-release`、`goal complete` 接 tree | 同上 + `internal/cli/goal_tree_gate.go` |
| 生产接手 | `adoption` 追加式 sidecar；`truth adopt`/`truth adoption`；门禁仅在合同指纹未变时按 baseline_accepted 消费，变更即失效 | `internal/intenttree/adoption.go`、`internal/cli/truth_adoption.go` |
| 架构 | 支持模型（实体/关系/映射、状态、哈希、校验）+ HTML 视图 + 需求下钻 | `internal/architecture/*`、`internal/cli/truth_architecture.go` |
| 用户地图 | `truth tree --format html` 生成两个自包含静态页：`index.html` 地图（目标、模块卡、架构分层）与 `index-tree.html` 三栏细节树，互相跳转；工程细节折叠，无需服务 | `internal/reqmap/*`、`internal/cli/tree.go` |
| 开发工作台 | `tree serve`：`/` 树、`/architecture` 架构、绑定写回；仅开发调试，不作为验收路径 | `internal/cli/tree_binding.go`、`internal/intenttree/render_html.go` |
| 初始化 | `plan initialize` 可恢复编排（intake/architecture/adoption/manifest；候选树始终 host 产） | `internal/orchestrator/initialize.go`、`internal/cli/plan_initialize.go` |
| 旧包写保护 | canonical 树存在时拒绝旧 feature-package 写入，覆盖剩余 truth 命令 | `internal/cli/legacy_guard.go` |

仍未实现（显式）：未知依赖的保守回归策略（依赖图缺失）；发布门（tag/Release）执行；跨机 portable 证据重建；宿主侧候选树/coverage 的完整 skill 自动化；两轮真实业务迭代与多宿主 trace。

已实现补充：`current_regression_passed` sidecar（`intenttree/regression.go`，`truth regression record/list`）仅在合同指纹未变且回归工件哈希匹配时满足 gate；source epoch 硬校验（inventory `source_epoch`）与 initialize `source_sig` 漂移重跑；claim 覆盖校验拒绝引用未入清单的来源。
