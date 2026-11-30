# 树原生自举：账本受保护改动待授权

状态：用户已同意限定的 self-host bootstrap，并明确授权本文件列出的三个迁移文件代码修改和隔离测试；迁移/DAO切片已实现并独立审阅通过，未执行真实用户账本升级。

依据：已批准冻结的 Q5/Q6/Q8、`contract-details.md`；独立只读方案核查任务 `ses_dd5c17cf3ffecAR47mJ2vsN62y`。该审阅未运行迁移或测试，不能作为实现通过证据。

## 为什么需要改账本

当前 `runs.feature_id NOT NULL REFERENCES feature_packages`，且 `lifecycle_events.feature_id NOT NULL`。仅增加 CLI 参数不能创建不依赖包的真实运行；不得填空包、假 feature 或新增另一份 run 账本。

## 已授权的受保护文件

1. `internal/store/schema.go`：schema version 2→3，原位扩展 runs，重建 events 可空 feature_id，约束/索引/历史保护触发器及 schema 校验。
2. `internal/store/store.go`：开库预检、版本分派和显式迁移授权；writer-track 在任何 schema 改动前检查。空库初始化和升级均原子处理。
3. `internal/store/migrate_runs_tree.go`（新增）：隔离 fixture 中的 v1/v2→v3 原子迁移、保全与回退测试所需实现。

范围仅为代码及隔离测试。真实用户账本的备份、升级、切换仍需另行明确授权；不自动升级 `~/.beacon/beacon-go.db`。

## 实现与验证回执

- `SchemaVersion=3`。同一 runs 表支持显式 tree 来源和范围字段；原账本运行迁入 history 来源，不改历史原始内容/关联。当前尚未移除旧 package-origin 运行调用，所以不能宣称所有旧模式已关闭。
- v1/v2 写打开默认返回 `store_migration_required`；只有显式 `OpenOptions.AllowMigration` 执行升级。只读查询按旧schema列投影，未更改真实用户账本。
- 固定SQLite连接、BEGIN IMMEDIATE、事务内源合同及目标DDL检查、FK/integrity检查；复制保留rowid和原JSON字节；FK恢复核查。history只读、tree binding不可变，REPLACE rowid冲突也受recursive_triggers保护。
- 隔离测试覆盖8个破坏步骤回滚、v1 scope升级及run重建统一回滚、独立连接同步竞争、schema漂移、错track、重连、artifact/checkpoint/event历史保护及无package的DAO运行。
- 独立迁移/DAO审阅：`ses_dd5a51190ffeR7laT1lQ1h87sz`，PASS。新增native链审阅：`ses_dd591746affeO88vdyyK72ddSE`，native create/read/admission PASS，完整切换仍BLOCK（F7 package入口）。
- 最新二进制：`/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/beacon-tree-native`，SHA256 `7242439c1696a29756af393c763f80618754579c1f7b2a1760b9673a474b9005`。只用于隔离验收，未安装。
- 最终完整检查：build/vet退出0；`go test ./... -count=1`全包通过（cli116.263s/orchestrator156.595s/store3.556s）；版本一致性、依赖检查通过；完整shell E2E退出0。
- 最终E2E日志：`/var/folders/2j/1wjsxq4n62n3xx85xmkxy5hm0000gn/T/opencode/tree-native-final-e2e.log`。其中新无包run链PASS，旧回归链仍在，不能把shell PASS扩大成“已经禁止旧模式”。

## 单一运行模型

- 保留同一张 runs。旧八列原值保留，旧行 `record_origin=legacy`，派生显示 `history_only`，所有旧状态包括 active 都不能 resume/tick/complete 或授予当前状态。
- 新行 `record_origin=tree`，旧 feature_id 为 NULL，必须绑定 project_version_id、node_id、contract_fingerprint、scope_hash 及可复核范围输入引用。运行绑定不可原地修改。
- 节点不 FK 到可重建的 tree_nodes 索引；创建时及准入时共用一次树范围规范化与合同核验。
- lifecycle_events 允许 feature_id NULL；树事件必须关联真实 tree run，历史事件原字段及顺序保留，append-only 触发器重建。
- checkpoints 仍引用 runs；历史 checkpoint 不得追加。gate/artifact 的历史字段和关联保留，不允许旧结果授权当前树。尚未树原生实现的 gate/verify/release 明确拒绝，不能把本最小切片扩大为 Q6 全量完成。

## 迁移保证与测试

- 固定连接、事务外 FK 预检/开关、BEGIN IMMEDIATE、建新表→复制原字段及rowid→删旧表→新表改原名；不先 rename 旧 runs，避免 checkpoints FK 改指向。
- 提交前验证 FK、历史内容/关联、schema/索引/触发器；user_version 与改动同事务提交。任何步骤失败均完整回滚，重试幂等，恢复 FK 后才能返回可写句柄。
- 未授权旧库写打开明确拒绝，不静默升级；旧库只读按实际 schema 查询；未知schema、跨track和损坏FK拒绝。
- 必测：空库无任何包行的创建/读取/准入，旧active/verified/release/gate/checkpoint/artifact保全且不能恢复，复制/drop/rename/trigger/提交故障注入、重试和同步竞争、错误scope/过期合同/零叶子/无关范围。
- baseline/worktree/topology 在树原生运行中仍为真实检查；缺事实时阻塞，不因缺包而标不适用。最小闭环独立验收后立即恢复正常准入，无通用bootstrap开关。

## 当前已实现的非迁移基础切片

`internal/intenttree/run_scope.go` / `run_scope_test.go`：只读解析显式 version/node/snapshot 的冻结范围，比较当前 index/body、明确历史snapshot的合同和有序成员绑定，使用各节点 ContractFingerprint（不把执行证据追加当合同变化），拒绝空范围、未冻结、版本错配、隐式latest、重复key、危险ID、环、游离节点、重复path、正文漂移和越界节点/index/snapshot文件。独立审查后放弃从当前执行状态推算冻结fingerprint，明确绑定immutable snapshot，避免verified→delivered等正常变更误拒绝。

这还不是完整准入：未包含已审依赖图、用户批准登记、独立审阅回执、run存储、Git baseline/topology。不得用于当前开工准入，也未修改已有 CLI 调用路径。先获得迁移文件授权，再接入真实运行及完整准入。

真实运行记录：首次 `go test ./internal/intenttree -run '^TestFrozenRunScope' -count=1` 对预期缺失行为失败；实现后同命令通过；审查新增探针分别真实Red→Green；全包intenttree通过。最终全仓build/test/vet、version consistency、kernel deps、diff检查通过。独立实现审阅 `ses_dd5b9b9c7ffe966saN831Ss50v` 最终pass，仅核销该基础切片，不是完整准入。详细hash与未覆盖边界见CHECKPOINT.md。
