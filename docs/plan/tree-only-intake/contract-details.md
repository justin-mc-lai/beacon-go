# 候选执行合同细化

本文件为 requirements.md 的技术细化，不是已实现能力。所有未列状态迁移均拒绝。

## 单一规范化输入与影响闭包

IntakeBundle 包含 schema、project_root、version、baseline_source_hash、maker_execution、sources、candidate、coverage、dependencies、decisions。source_id/Q-ID/临时 candidate_key 稳定且唯一，重复 JSON key、空白值、符号链接越界、相对/绝对别名重复拒绝。每份显式纳入的来源绑定真实文件字节 hash；不对未使用的无关文件求 hash。候选完整性边界必须声明，不允许用空清单证明完整。

coverage 的每个 source_item 恰有一条处置，covered 指向存在的 candidate_key，excluded 必须有用户决定的具体工件与 hash，unknown 阻塞受影响范围。原要求、当前行为、缺陷、建议分别标类型；冲突登记双方 source_item 和决策 hash，不从代码自动推断用户取舍。声明来源全集而漏行、重复行、未知目标、遗漏评估都拒绝。

节点间业务依赖由已审 canonical 合同内的 dependencies 定义，不能由某次 CLI 任意缩小。首次引入的依赖边包含在待审 delta 中，闭包由内核一次规范化并供 review/apply/approval/freeze/admission 共用。变更集合 D 的影响集合包括 D、跨兄弟的反向依赖者及它们的反向依赖传递闭包；执行前置包含影响集合的正向依赖。移动需包含原/新父和关联消费者，删除有活动依赖者时拒绝或一并审阅其移除。缺失端点、自依赖、循环都拒绝。共同祖先仅属于指纹级联集合，不自动把全部兄弟当作业务受影响范围。

scope_hash 绑定 project/version/baseline、候选 delta、规范化依赖图及完整闭包。各入口不得重新推断另一套 scope。无业务依赖的兄弟可消费其仍有效的冻结 baseline；共同 root 的 change_pending 不自动授予放行，也不自动阻塞所有独立兄弟。真正依赖了待变更合同的范围必须拒绝。

## 状态、失效与批准

| 实体/状态 | 事件与前置 | 结果 |
| --- | --- | --- |
| candidate | 完整来源/覆盖提交 | review_pending |
| review_pending | 当前输入完整评估、无阻塞、独立执行工件有效 | reviewed |
| review_pending | 阻塞发现 | changes_requested |
| review_pending/reviewed | 相关输入、覆盖、候选、决定或基线漂移 | candidate，旧回执失效 |
| changes_requested | 修改完成 | candidate，必须重新提交 |
| reviewed | 相同内容/scope/base 写入 | canonical draft；留 candidate_key → node_id + normalized_body_hash 映射 |
| canonical draft | 当前 HTML、覆盖、映射及 scope 获用户明确批准 | human_confirmed |
| human_confirmed | 内容/覆盖/HTML/范围变化 | canonical draft，批准失效 |
| human_confirmed | 叶子与后代条件成立，底向上冻结 | frozen |
| frozen | 新需求或缺陷提出 | candidate_delta，冻结历史保持不变 |
| candidate_delta | 独立审阅通过 | reviewed_delta |
| reviewed_delta | 候选、源、决定、scope 或 baseline 改变 | candidate_delta |
| reviewed_delta | 当前基线、影响闭包原子校验及唯一 change 写入 | change_pending |
| change_pending | 当前差异、影响、HTML/覆盖用户批准 | human_confirmed |

review 输入不包含后生的 minted node_id；形成时用候选临时 key、kind、规范化正文/AC/verification/父子关系作确定性等价比较。映射外的正文增加、删减或修改均拒绝。批准绑定 canonical SourceHash、review input hash、mapping hash、coverage hash、HTML hash 和 scope_hash；任何一项变化均不得复用。证据追加不进入合同 hash。

## 独立执行工件与完整评估

宿主适配器输出启动记录：maker 实际执行标识、Reviewer 实际独立 task/session 标识、父子调用关联、请求输入 hash、返回工件与 hash。使用宿主真实工具回执作为证据；子任务继承的同一个环境变量不能证明独立，应使用宿主返回的独立 task ID。本轮 maker 的 PASEO_AGENT_ID 仅作为宿主执行上下文；Reviewer 以 functions.task 返回的 ses_* 标识登记，不能用编造 UUID。

内核核对启动工件和审阅输出对应的标识、输入集合与结果，source/candidate/coverage/scope 一致。required_requirement_ids 与 evaluated_requirement_ids 必须集合相等，非空无重复无未知 ID；pass 必须与 findings 的阻塞级别一致。缺实际启动记录或内容不一致时拒绝。这里的可信边界是受信宿主提供的执行记录，不提供对抗用户任意伪造宿主/账本的身份认证；不得声称不同字符串即认证独立。

## 树原生账本模型：提交迁移实现前必须再审阅

新增运行只接受显式 project/version/node_id/contract_fingerprint/scope_hash，关联 canonical 节点快照。不得为维持 FK 创建伪 feature_package。run、lifecycle、gate、artifact、checkpoint 的当前查询均携带该范围；gate 还绑定当前证据集合，不能按隐式 latest 复活旧结果。

现有 feature_packages、feature_lifecycle、runs、gate_results、checkpoints、artifact_refs、lifecycle_events 的历史关系必须保留。迁移不得把 legacy active/frozen/verified/released 自动转成新状态；历史 run（包括 active）只读标识 history_only，不可 resume/tick/complete 授权当前树。新当前运行记录和旧历史记录具有明确命名空间和来源；它们不是两套需求权威，旧记录仅可查。

schema 细节需作为独立子候选评审后申请受保护迁移文件授权；真实用户 DB 升级另需明确授权。测试：空 DB 无 feature_package 行完成树原生运行；旧 active/verified/release/gate/checkpoint/artifact fixture 可查且不能放行；重启、自动 import、doctor、sync-status 不复活；中途失败原子回滚且历史字节/关联完整；重试幂等。备份不能代替回滚验证。

## 本轮自托管 T0

1. 先在 docs/plan 下补完整来源、覆盖、feature 六节正文、叶 AC/结构化验证计划，独立 Reviewer 实际审阅这些工件。
2. 通过后仅用现有 change API 在当前树追加草稿，记录旧工具没有运行时强制审阅门禁的事实；宿主必须先核验 pass 和当前 hash，不用 legacy 包作过渡。
3. 核对实际新增/修改 delta 与 reviewed candidate 等价，生成 canonical HTML、覆盖清单和具体 source_hash；交用户明确确认。在此之前不得 freeze。
4. 用户确认后使用节点 freeze API 底向上冻结；申请真实 run 并运行 admission。未执行不宣称允许实现。
5. 若 committed baseline、拓扑或其他检查阻塞，如实报告实际 reason code。未获 commit 授权不得提交，不得用临时非 Git 副本、旧包派生或放宽门禁绕过。

## 测试与真实项目

自动叶使用 beacon-capture-command.v1 + go-json + discover_tests，非空 required_tests，planned TestCase 对应每个 AC。后续实现测试和 Red/Green，不能先宣布执行成功。

Q9/Q14/Q15 计划使用项目内 scripts/check_portfolio_intake.py custom-json：显式读取 Portfolio 授权源清单、候选、覆盖、旧节点处置、分类及独立审阅启动工件，核对真实 hash、全集覆盖、未知/阻塞与 source→candidate 映射。输出 BEACON_CAPTURE_* 绑定、具名正断言 cases；无真实文件或只提供合成 fixture 应失败。适配器自身源码和输入文件集合绑定采集 hash；不接受调用者手填 verdict。其单元 fixture 只能证明适配器行为，不能核销真实 Portfolio。

T6 仅 beacon-go 子范围，T7 产生 Portfolio 实物，T8 才能总核销。当前完成定义是交付真实候选及审阅；Portfolio 正式树 HTML、批准及冻结是后续具体内容关口，不预先批准未知树。
