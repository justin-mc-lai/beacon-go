# 统一审阅转换与树原生交付：候选改造合同

状态：候选，待独立审阅与正式树 HTML 确认；不是冻结合同或实现证据。
来源：本轮用户的产品定义及 Q1–Q15 回答。用户对 Q1–Q9 逐项回答“是”，对 Q10–Q15 回答“全部按推荐确认”。

## 目标

beacon-go 接受用户需求、现有代码和既有需求材料，由宿主生成候选，经独立 Reviewer 审阅转换为标准需求树；用户确认并冻结后，以树作为实现、验证、发布的唯一需求事实源。

旧 Beacon 材料与代码都是调查输入，不是可继续使用的需求模式。不能用隐藏 legacy 分支替代消除旧权威。

## 已确认需求及完成标准

| ID | 用户决定 | 可观察完成标准 |
| --- | --- | --- |
| Q1 | 审阅前不得写正式需求树 | 三类输入均先落支持材料、候选树与覆盖清单。未通过当前内容审阅的 init/apply/grow/update 等写入口不能写 canonical 树，拒绝时节点与索引不变。 |
| Q2 | 候选生成者与 Reviewer 独立 | 宿主启动独立审阅执行者；内核仅校验及登记回执，不运行 agent/LLM。生成者自己签审阅、缺审阅、阻塞 findings 均不能形成正式树。 |
| Q3 | 审阅绑定具体内容与范围 | 回执绑定使用到的源材料快照、候选树、覆盖清单。相关输入变化使受影响范围回执失效；无关文件和执行证据追加不引发需求重审。 |
| Q4 | 实现行为不能自动成为正确需求 | 输入清单分别标明原要求、当前行为、缺陷与改进建议；冲突交用户决定。未解决冲突阻止受影响范围进入正式树，无依赖范围可继续。 |
| Q5 | 关闭无冻结树交付旁路 | 实现准入、阶段推进、验证与发布均显式绑定已确认冻结的树及当前作用域；缺树、未确认、未冻结、change_pending、指纹漂移均拒绝。调查、候选和审阅仍可在无树时进行。 |
| Q6 | 交付链直接消费树 | run、admission、verify、gate/release 使用 project/version/node/scope 及合同指纹和匹配证据。不读取旧包或从树派生的旧包作为中间判断源；Markdown/HTML 仅派生阅读。 |
| Q7 | 后续变更使用同一审阅链 | 增删改与重组先形成变更候选和影响闭包，经独立审阅后由唯一 change 写入口更新正式树，再由用户确认/refreeze。历史冻结正文不可原地覆盖。 |
| Q8 | 历史只读且不参与当前判定 | 关闭旧包创建、修改、继续交付、状态导入及包状态回写入口。历史文档、快照、旧 hash 与报告可作审阅/审计输入；不继承旧冻结、verified、gate pass、release 状态；来源映射不作为产品节点展示。 |
| Q9 | Portfolio 全量重审 | 调查 Portfolio 自身全部需求材料、当前代码、调用点及测试；逐项确定已有节点保留/合并/废弃，建立来源覆盖，不预设模块数，不仅删除 legacy 导航。 |
| Q10 | 用户批准绑定实际内容 | 首次批准整树 HTML 和覆盖清单；后续批准变更子树、差异和影响范围。批准绑定内容/hash，变更后失效；审阅通过不等于用户批准。 |
| Q11 | 未解释的遗漏/冲突/未知项阻塞 | 每项来源明确 covered、用户确认 excluded 或 unknown。unknown、未决定排除、遗漏及阻塞 findings 阻止受影响范围冻结；依赖闭包之外的范围不被误阻塞。 |
| Q12 | 独立审阅需要真实可查工件 | 回执含生成者/Reviewer、独立执行标识、输入指纹、发现清单、结论及工件 hash；核验非空、来源、一致性和独立性。单纯不同姓名不构成已认证的独立执行。宿主无法提供独立执行证据时拒绝通过。 |
| Q13 | 复用测试方法，不复用旧 PASS | 检查旧测试与新合同的覆盖，针对固定当前候选重新执行、登记证据。旧报告可作历史材料，不能授予新树 verified；hash 校验、证据登记、tree verified、gate pass 分层汇报。 |
| Q14 | 现状/缺陷/改进分开 | Portfolio 清单明确 current_behavior、defect、proposed_improvement；未来改进未经用户决定不纳入本轮正式范围。发现缺陷登记问题及需求取舍，不扩张为本轮全量业务修复。 |
| Q15 | 通用链与真实项目双重验证 | CLI 黑盒实跑三类输入成功链及缺审阅、同执行者自审、过期内容、阻塞问题、无冻结树、旧状态恢复等拒绝链；Portfolio 产出有来源候选树、覆盖清单、独立审阅。最终形成正式树/冻结仍等待其具体内容确认。 |

## 实体与工作流

- 源材料快照先于候选；候选及覆盖清单先于独立审阅；当前审阅通过先于 canonical 草稿；当前 HTML/覆盖批准先于 freeze；冻结合同先于交付证据与验证。
- Intake：collected → candidate → review_pending → reviewed；阻塞则 changes_requested；相关输入变更回到 candidate。候选不属于正式节点生命周期。
- Truth：reviewed candidate → canonical draft → human_confirmed → frozen。实现状态仍使用既有节点生命周期，不创建并行状态账本。
- Change：candidate_delta → independently_reviewed → applied/change_pending → human_confirmed → refrozen。写入先核对基线及影响闭包，祖先失效自底向上修复。
- 交付/门禁只读消费当前树合同及对应 scope 的证据，禁止恢复或反向同步旧包状态。
- 非法路径包括：未审阅写 canonical、自审或空审阅通过、换输入复用审阅、未确认冻结、无树准入、证据过期授予 verified、历史 gate 授予当前发布通过、绕过 change 修改已形成树。

## 本轮候选结构

这是本轮改造范围，不是 beacon-go 全部产品模块清单。既有树保留稳定节点 ID，通过 change 加入本轮合同；不另起并行正式树。

1 个候选产品模块「统一审阅转换与树原生交付」，5 个功能边界：

1. 审阅前候选及覆盖：Q1、Q3、Q4、Q11。
2. 独立宿主审阅：Q2、Q12。
3. 树原生交付与证据：Q5、Q6、Q13。
4. 受控演进与历史隔离：Q7、Q8、Q10。
5. Portfolio 全量需求重建：Q9、Q14、Q15。

每个功能展开为相应 Q 编号叶子，共 15 个可观察叶子。源材料映射在候选/审计清单中，不能生成 legacy 产品分支。

## 原子实施任务及依赖

| 任务 | 依赖 | 输入与输出 | 验证 |
| --- | --- | --- | --- |
| T0 候选审阅与正式合同 | 用户决策 | 当前文件、候选 proposal、来源范围 → 独立审阅、正式树草稿、HTML、批准及 freeze 回执 | 审阅真实工件、覆盖完整、CLI 形成，不手改 canonical |
| T1 候选/覆盖/审阅规范化 | T0 准入 | 单一候选输入及 scope 规范化入口；回执与独立执行工件校验、相关输入 hash | 缺失/空白/重复 key/别名/漂移/零评估/阻塞发现 Red→Green |
| T2 正式形成与 change 门禁 | T1 | reviewed candidate → canonical；统一批准、冻结、change 基线与作用域校验 | 所有写入口拒绝绕过；失败零写；初次及变更成功链 |
| T3 树原生运行模型 | T2 | 去除 run/gate/admission 对包文件、包状态与派生旧包的依赖，使用显式树作用域 | 需读取真实表结构，给账本 schema 变更与回退测试；无旧状态继承 |
| T4 旧入口与隐式恢复清理 | T3 | CLI、自动 import、sync、doctor、legacy-close、历史 hash 消费逐项处理 | 调用点/入口/测试/拒绝路径扫描表；隐藏入口也不可执行旧写行为 |
| T5 文档/skill/fixture 对齐 | T1–T4 | AGENTS、ADR、术语、仓内 skills、CLI help、e2e fixture 同步 | 七能力顺序不变；没有内核 agent 调用；合同与真实入口一致 |
| T6 beacon-go 子范围验证和独立盲审 | T1–T5 | 固定 diff/input hash、二进制 SHA、真实日志 → 独立审查工件 | 只核验通用能力与允许开始调查的条件；不得授予 Q9/Q14/Q15 或整轮完成 |
| T7 Portfolio 全量重审 | T6 | 仅调用改造后临时构建二进制（不覆盖本机安装）调查、生成候选、独立审阅 | 全部来源有去向，冲突明确；交候选及覆盖审阅；未批准不改正式树 |
| T8 整轮核销及独立复核 | T7 | Q1–Q15 当前合同、实际工件与全部运行证据 | 逐项核销；Q9/Q14/Q15 未验证不得宣布整轮完成；具体树批准仍属于用户 |

任务可进一步按真实依赖拆小；不能以停留在 T1/T4 的局部结果宣称全量完成。

## 已核查调用面

- 候选与写树：`internal/cli/tree_init.go`、`tree_expand.go`、`change_grow.go`；`internal/intenttree/expand.go`、`change_grow.go`。
- 冻结：`internal/cli/tree_freeze.go`、`internal/intenttree/freeze.go`，当前缺审阅/批准强制检查。
- 旧写入：`internal/cli/truth.go`、`truth_r2d.go`、`migrate.go`、`tree_migrate.go`、`truth_migrate.go`、`projects_state.go`、`doctor.go`、`tree_node_truth.go`。
- 隐式旧恢复：`internal/orchestrator/state_port.go`、`workflow.go`、`workflow_facts.go`、`legacy_close.go`。
- 包级交付：`internal/orchestrator/admission.go`、`frozen_fact.go`、`tree_feature.go`、`release_check.go`；`internal/intenttree/stagegate.go`。
- 运行外键：`internal/store/schema.go` 的 runs/gate_results 仍外键引用 feature_packages，不能仅删 CLI 假装完成。
- 内核审阅执行漂移：`internal/orchestrator/planner_review.go`，应转为宿主回执，不在内核启动 reviewer。

## 验证策略

行为变更先固定断言并运行有效 Red，再实现与 Green；旧模式成功测试应改为明确拒绝及新流程成功链，不能只删测试。所有受影响入口均扫描，不能只覆盖可见 help。

必跑：`go build ./...`、`go test ./... -count=1`、`go vet ./...`、`bash e2e/run_e2e.sh`、`bash scripts/check_version_consistency.sh`、`bash scripts/check_kernel_deps.sh`。

守卫探针：空集合、空白值、路径相对/绝对别名、重复 key、相反描述、零评估、自审执行者、已修改输入、过期批准、已有 verified/旧 gate、错误 project/version/node、无依赖范围与依赖闭包、失败零写。

## 授权与待确认事实

用户确认了 gate/release 以树为权威的语义调整（Q5/Q6）、旧入口退出和旧状态只读隔离（Q8）。本轮先评估账本迁移实现，不把访谈确认扩张为修改受保护迁移文件或操作用户账本的授权。真实 schema 方案必须经独立审阅并在明确列出受保护改动后取得授权；若改变已确认需求应重新提出。

本仓现有 root 已 frozen。需由 change 形成新合同，当前 HTML 未生成/批准，run_id 与实现准入尚未确认。批准访谈范围不等于批准尚未生成的具体 HTML；缺准入不得写产品实现。

未涵盖：自动发布/提交/推送/安装、认证系统开发、外部 agent 调度平台、Portfolio 跨项目业务改造、替用户解决尚未暴露的具体需求冲突。独立执行记录提供可核查证据，不声称 caller identity 本身是密码学认证。

## 候选规范及当前工具边界

`contract-details.md` 补充规范化、状态矩阵、依赖闭包、运行模型和自托管步骤；`prepare_candidate.py` 只生成本目录候选审阅包，不写 canonical、账本或产品代码。`prepared/review-bundle.json` 是待审的完整候选；原始五份叶 proposal 是输入模板，不可直接落树。

候选中的测试状态一律 planned。结构化 capture 选择器和 required_tests 只声明今后必须执行什么，不表示测试存在、Red/Green 已运行或叶子 verified。Portfolio 用计划的 custom-json 实查适配器，需实际来源、覆盖与独立审阅工件才能产生成功用例；没有工件必须失败，不能用手写 PASS 或 fixture 代替真实 Portfolio 结果。

## 用户现存改动保护

beacon-go：`e2e/last_run.log`、`docs/qa/pre-install-*.md` 不覆盖。

Portfolio：`scripts/inbox_build.py`、`scripts/test_inbox_build.py`、`status/bots.json`、`status/bots.md`、`status/inbox.md`、`docs/beacon/v0.1.8/features/gh-8-brand-naming/` 及其他既有 dirty 闭环实现不覆盖、不清理、不自动提交。
