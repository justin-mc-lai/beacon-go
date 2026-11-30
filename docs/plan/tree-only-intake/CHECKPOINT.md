# Checkpoint：迁移及树原生新增链已验证，完整切换仍有旧入口阻塞

## 已确认

用户已确认产品定义和 Q1–Q15：先候选/独立宿主审阅，形成正式树，再由用户确认具体内容并冻结；不支持 legacy 模式；树原生交付；历史只读；改造 beacon-go 后全量重审 Portfolio。

## 当前事实

- source commit：`bf8caa7fc614b0caa15648b4b7f13c355e66e190`，dirty 候选，未提交。
- 已修改账本迁移、DAO、树范围及新增树原生run/read/admission实现；仍是dirty候选，未提交。
- 当前已注册项目/version：beacon-go / `v0.0.1`。
- 独立候选审阅：`ses_dd5dbb71dffemHn6g7yJuJ6bJN`，最终 pass。
- 经现有 CLI 的 `change grow` 7 次形成 21 新节点：1 module、5 feature、15 touchpoint。
- 节点总数 70→91；15 draft、6 change_pending；旧 root 级联 change_pending，旧69个非root节点不变。
- 形成独立复核：`ses_dd5d10f20ffeeCqrKUiQKjFbD6`，pass，168字段等价核对。
- coverage 为47来源静态映射，15需求的验证均 planned，不能把covered当测试通过。
- 用户对具体树回复“确认。”；批准已记录在 `prepared/user-approval.json`。
- 22 次 CLI freeze 全部退出0：本轮21节点及root均 frozen，回执 `prepared/freeze.json`。
- root冻结指纹：`436e34d73fd406d1527e593fe8469b7df52f85c8b426f91f1630c7a343e3aa08`。
- 用户回复“同意”授权限定self-host bootstrap，随后两次明确授权3个迁移文件的代码及隔离测试；未授权真实账本升级、提交、安装或发布。
- 新增树原生run/read/admission已接入CLI并在隔离Git项目成功；本仓自身run_id/真实准入尚未建立，未操作实际账本。

## 固定工件

- 候选：`prepared/review-bundle.json`，SHA256 `b44e15b00b5a613f602017ae01bf12c1cbf1741d94b9ee17647287e8428d0ded`。
- 树 source_hash：`04ffdebc69ce6317e273a8df5e686f011dffd439965e7022b265104fc80e9ee6`。
- HTML：`.beacon/artifacts/tree/v0.0.1/index.html`，SHA256 `be3be15ff4d131f66e01e96f949c4df8c930b6510f7473ce64aeeaf93c6ea5d2`。
- 当前 index 文件SHA：`fba44219a0db9d893435961b4929d104de259228d2202f6e9dfc0f2968b2282e`。
- `prepared/formation.json` 含实际7次命令和输出、节点映射与二进制SHA；`formation-review.json` 含独立核对。
- 冻结后树 source_hash：`8964314fd89dd8baf6f2f6021115373a14502acf6f4c6f6f7c10042a569b627d`。
- 冻结后 HTML SHA256：`effe04dfa8c78c3a0d62b1f74fb4f0d8f7274d89615ca828c6e22a6baadf695a`；冻结后 index SHA256：`da05ca251482eb9c3e9c0cde72542409bc182784e741a0344fc5aea917fc34d5`。上述批准前工件哈希仅作原批准记录，不混同冻结后状态。

## 本轮真实检查

使用 PATH 中 `/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin`：

- `go build ./...`：退出0，无输出。
- `go test ./... -count=1`：退出0，全包通过；cli 89.507s、orchestrator 123.216s、intenttree 3.781s。
- `go vet ./...`：退出0，无输出。
- `bash scripts/check_version_consistency.sh`：`version-consistency: ok (0.0.1)`。
- `bash scripts/check_kernel_deps.sh`：`kernel-deps: ok (no removed surfaces in the binary)`。
- `git diff --check`：退出0，无输出。
- e2e 未运行：本轮仅候选/树合同，无产品或CLI行为改动；实现阶段端到端变更必须运行。

这些仅是当前代码基线检查，不是尚未实现的 Q1–Q15 已通过。

## 下一步

1. 具体HTML批准及22节点freeze已完成。
2. 独立只读核查 `ses_dd5c77c24ffeoK4G4oWhhfmzyb` 确认：当前真实run均通过feature_packages，goal/module/program/queue/workflow均无无包run路径；`implement admit`必须已有run，包级FrozenFact仍参与判断。禁止为本轮使用派生旧包过渡。
3. 当前是工具自托管依赖阻塞，不是已运行admission所得reason code；没有运行admission，不声称AllowImplement。仅commit不能消除包FK和包判定依赖。
4. 限定self-host bootstrap已授权。当前独立架构审阅 `ses_dd5c17cf3ffecAR47mJ2vsN62y` 确认：同一runs表原位扩展tree绑定、旧行history-only，还需events.feature_id可空；方案见 `bootstrap-ledger.md`。
5. 3个迁移文件代码/隔离测试已授权并实现；真实账本升级仍未授权，bootstrap不能覆盖commit/push/install/release授权。
6. T1–T6 实现和独立验收后，才做 T7 Portfolio 全量重审，再 T8 总核销。

禁止：将访谈确认冒充具体HTML批准、候选pass冒充冻结、基线Go测试通过冒充新功能验收；自动commit/push/install/release；覆盖用户既有dirty文件。

## 自举基础切片结果

- 首次实际Red：缺失行为导致成功及全部拒绝探针失败；实现后Green。
- 独立审查发现执行状态影响完整fingerprint绑定，修复后再次发现同根因的verified→delivered场景。按纪律停止推算方案，改为显式冻结snapshot方案，而非继续叠加状态猜测。
- 当前 `ResolveFrozenScope(dir,version,nodeID,snapshotID)` 要求显式snapshot，拒绝latest；对照immutable baseline校验稳定合同、成员及原冻结绑定，执行状态/证据追加不改变scope。
- 同类扫描覆盖projection.Constraint/TruthPath、重复key、空/白/路径别名/危险ID、环/游离节点、目录/index/node外链、snapshot envelope/body及sourcehash一致性。后者有实际Red→Green。
- 独立审查 `ses_dd5b9b9c7ffe966saN831Ss50v` 最终pass，F1–F5已关闭，仅此基础切片。
- 固定文件SHA：run_scope.go `5df66ff0236115b9e9f423b0d0bba4e16aca010834f59b0b308774779db2c555`；run_scope_test.go `227908e618f5c6f3398d5fa630c9fb137ae93a34030c9fb30b5a0a637ea9d684`。
- 最终全仓真实检查：build退出0；test全包通过（cli111.805s/orchestrator172.931s/intenttree1.992s）；vet退出0；version-consistency ok(0.0.1)；kernel-deps ok；diff --check退出0。
- 上述为基础切片历史记录；后续CLI接入与迁移结果见下。仍不能宣称整轮Q6通过。

## 受保护迁移实现与审阅

- SchemaVersion=3；同一runs表增加record_origin/project_version_id/node_id/contract_fingerprint/scope_hash，tree行feature_id=NULL；events.feature_id可空。旧行history-only，旧原始JSON、rowid和关联保留。
- OpenOptions.AllowMigration为代码显式授权；旧v1/v2默认写打开返回store_migration_required，read-only旧列可查；实际~/.beacon/beacon-go.db未升级。
- 固定连接BEGIN IMMEDIATE、旧合同预检、原子重建runs/events、目标DDL/索引/触发器校验、FK/integrity校验及统一version提交；失败恢复FK和旧schema，跨track先拒绝。
- 历史run/checkpoint/artifact/event不可写；tree binding metadata不可改、DELETE/ID或rowid REPLACE拒绝。recursive_triggers在每个DSN连接固定，强制连接替换回归通过。
- migration tests包含v1/v2成功、8步破坏故障回滚、v1 scope升级到run重建同事务回滚、双执行者同步屏障竞争、漂移源零改动拒绝、NULL DAO全链无package。
- 独立审阅 `ses_dd5a51190ffeR7laT1lQ1h87sz` 最终迁移/DAO PASS；后续补充v1故障和连接替换测试已实跑Green。

## 树原生新增CLI链

- goal run增加显式--version/--node/--snapshot/--authorization/--executor-id；同runs原子写tree run及event，不生成旧包。
- truth tree --node --snapshot --json返回同一ResolveFrozenScope；--format html共用RenderFrozenScope和canonical renderer，授权按真实HTML字节比对。
- 授权消费完整scope节点/AC、review/host启动返回/coverage/approval实际工件hash；相关记录scope及requirements全集互校，coverage合同映射相等，拒绝姓名替换式自审、缺host启动、矛盾taskID、重复key含Unicode casefold。
- tree metadata受DB不可变保护；admission重算当前scope，检查active run、明确冻结snapshot、固定commit中envelope及全部跨snapshot node_ref字节、named真实Git根、保护路径dirty policy与当前tree-bound topology。
- 自举阶段仅支持single_repo单primary全根topology，其他不偷偷降级而阻塞。未实现tree tick/complete等阶段mutation返回tree_run_stage_not_supported，不回旧包。
- 独立新增链审查 `ses_dd591746affeO88vdyyK72ddSE` PASS，仅native create/read/admission范围；全切换BLOCK因F7旧package-origin入口尚存。
- 测试fixtures与host审批均明确合成，不冒充用户真实批准/独立执行事实。

## 当前必需检查与候选

- 最近全仓test全部通过：cli122.448s、orchestrator159.541s、store2.967s；build/vet退出0；version consistency和kernel deps通过；diff检查通过。
- 完整bash e2e/run_e2e.sh已通过；日志 `/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/tree-native-e2e.log`，没有覆盖用户dirty e2e/last_run.log。
- 上一完整检查二进制SHA3fcfc65c6381624bf4a1ce32cd4465b47a026b95051daf16cdf82be421eaaea2；补active-run守卫及v1/连接替换测试后的最新临时二进制SHA7242439c1696a29756af393c763f80618754579c1f7b2a1760b9673a474b9005，binary独立fixture已PASS。最终全仓回归需以最终日志更新，不能混用二进制。
- 最终同候选全仓检查已执行：build/vet退出0；test全包通过（cli116.263s/orchestrator156.595s/store3.556s）；版本/内核依赖/diff检查通过。最新binary完整shell E2E退出0，日志 `T/opencode/tree-native-final-e2e.log`，包含新无包链成功与三条拒绝，旧链仍存在不作无legacy验收。
- 本机安装旧binary实际测试goal run --node返回unknown flag；不覆盖安装。

## 真实剩余工作（不能宣布全量完成）

1. F7：旧package-origin goal/run/admission及旧入口仍可执行。需在完整切换时封口，并同步改真实CLI/engine/e2e fixtures；目前全shell E2E仍含旧成功链，PASS不证明无旧模式。
2. Q1/Q2/Q3/Q7：审阅前候选隔离/规范化scope依赖闭包、形成/变更统一硬门尚未全部实现。
3. tree-native tick/worktree/verify/gate/release全链及相关账本绑定未完成，不能用本最小run证明。
4. 本仓准入需要真实committed baseline及真实host/用户批准绑定；尚未授权commit，无本仓admission pass。可继续在授权bootstrap最小范围内修复，但不能扩为一般绕门。
5. AGENTS/ADR/skills旧包口径仍待同批对齐；Portfolio全量重审未开始；不引入只隐藏legacy的替代方案。

## 恢复正常准入前的当前关口

- 本轮用户最新授权仅为三个迁移文件修改和隔离测试，已完成相应调整；不能推导为git commit授权。
- 为核对新准入消费的同一规范化范围，使用候选binary实际执行：
  `truth tree --project . --version v0.0.1 --node n_0328948f6126 --snapshot v0.0.1-20261130T021026.588434000Z --json`。
- 实算scope_hash `4c601765d62a1ad07abf4f8bcc77286e8178067c9adc9e27be31d831131e14e9`；模块合同指纹 `d3eda197e94f66087b57013becc6611b519202eb54f91e34c1f2c8e0e54f5286`，21合同节点。
- 同一renderer实际生成 `prepared/frozen-scope.html`，SHA256 `48e70529d08b267a9acae7c3926b0d6446ad0fdddef387d8b1c88f3f8f20af94`；这是已冻结范围的派生视图，不重写已批准合同。
- 当前本仓冻结baseline仍modified/untracked，不可能满足Git已提交baseline检查；未运行本仓admission，不伪造reason code或已有run。
- 已完成限定bootstrap的迁移及新增native最小链核查。继续恢复本仓正常准入需明确commit授权（仅本轮合同/自举代码，排除e2e/last_run.log及pre-install用户文件），并登记真实host review/已有用户批准的内容等价绑定。实际账本升级仍不在本次授权中。
