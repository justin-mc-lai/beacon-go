# 项目级需求树驱动 SDD：产品方案与多代理复核记录

- 日期：2026-11-30。
- 源码复核基线：`8fad916ba3aa3f53230bed2429dceef43952f8b0`。
- 状态：用户已确认产品方向，方案经多代理只读复核后可进入详细设计；功能尚未实现验收。
- 性质：规划及执行记录，不是第二需求权威、冻结合同、QA PASS 或发布批准。
- GitHub 跟踪：[#50](https://github.com/justin-mc-lai/beacon-go/issues/50)；Issue 承载本方案的发布副本与后续执行跟踪。
- 需求权威仍按 `AGENTS.md`：canonical intent tree；受保护改动及冻结合同修订须另行批准。

## 1. 产品定位与用户意图复述

Beacon Go 是一个以需求树为长期业务真相、以架构图为全景入口、由 Skill 自动驱动的项目级 SDD 系统：**一次接手项目，按节点描述业务，按版本持续交付。**

用户第一次接手已有项目，只调用一次 Skill。宿主自动调查源码、文档和测试，调研可补齐的信息，检查业务边界、状态流转、缺陷及未知项，形成覆盖项目的候选需求树和技术架构全景。候选经过独立审阅后才能形成正式草稿；用户审核具体内容，并可批量确认已有生产范围，形成合法接手基线。

后续用户只需要选择节点、描述业务变化。系统自动恢复上下文，调查需求与实现，解释歧义、发现遗漏、复述业务意图，准备审阅材料、执行变更和实现、登记验证证据并推进阶段。用户无需手写 proposal、技术 slug、指纹、快照 ID、证据绑定或 tick 命令。

用户可以分别调用 `beacon-go-plan`、`beacon-go-truth`、`beacon-go-implement` 等阶段 Skill，也可由 `beacon-go-goal` 串联完整工作流。分别调用和 Goal 调用共用同一合同、运行上下文和执行事实，不能形成两套工作流。

### 1.1 目标交互示例

以下是建议的用户体验，不声明这些语法或完整能力已经实现。各宿主采用实际支持的 Skill 调用方式。

```text
beacon-go-plan：初始化当前项目，分析现有业务，生成需求树和架构图。
beacon-go-plan <节点引用>：退款超过三天后需要人工审核。
beacon-go-truth <节点引用>：按刚才确认的方案形成需求。
beacon-go-implement <节点引用>
beacon-go-goal <节点引用>：完成退款人工审核能力。
```

“一次调用”表示系统持续负责完成任务并支持中断恢复，不要求所有工作在一个短回合内完成。系统自动化技术操作，用户仍负责真实业务取舍、当前内容批准、存量生产确认与最终发布确认。

### 1.2 用户故事

1. 作为项目接手人，我只初始化一次就能获得有来源的需求树、架构图和覆盖清单。
2. 我能区分原要求、当前行为、缺陷、建议改进和未知项，不会把现有缺陷自动固化为正确需求。
3. 我能批量确认已生产使用的范围，不必为接入 Beacon 重新开发一次。
4. 接手确认不会制造测试通过、Red/Green 或独立审查记录。
5. 我能选择模块、功能或触点，仅描述业务变化，由系统自动定位实现和依赖。
6. Plan 会解释歧义、补齐调查，并用专业版与大白话版复述意图，无需额外调用 `/reframe`。
7. 我可以分别执行阶段 Skill，也可以用 Goal 执行完整链路。
8. 项目长期使用一棵逻辑树，以稳定节点 ID、合同指纹及版本差异记录演进。
9. 闭包外未来草稿不阻塞当前成熟范围；影响当前范围的未知不能被忽略。
10. 任务中断后能继续，重复调用不重复建树、重复推进或伪造历史。
11. 我能复制节点引用和宿主调用文本，从架构总览进入相关需求。
12. 系统仅在真实业务决策、批准或能力/权限硬缺失处停下来。
13. 每轮交付可追溯到准确合同、执行候选、验证证据及批准内容。

## 2. Reframe 后的领域边界

这件事的主线是**项目级规格驱动开发（SDD）**；存量项目接手是进入系统的方式，面向目标的 Skill 自动化是使用方式。

| 概念 | 本项目中的含义 | 参考依据 |
| --- | --- | --- |
| 规格驱动开发 | 需求是持续约束实现与验收的合同，不是一次性文档 | [Spec Kit](https://github.com/github/spec-kit) |
| 渐进式存量演进 | 先理解已有系统，再逐块演进，不推倒重来 | [Strangler Fig](https://martinfowler.com/bliki/StranglerFigApplication.html) |
| 接缝（seam） | 可独立调查、修改及验证的业务/技术边界 | 同上 |
| 可执行规格 | 叶子用具体正例和拒绝例说明可验证行为 | [Cucumber BDD](https://cucumber.io/docs/bdd/) |
| 分层架构视图 | 先展示系统与应用/服务，再下钻技术组件 | [C4](https://c4model.com/) |
| 内容寻址 | 内容不变复用引用，版本保存不可变快照 | [Git Objects](https://git-scm.com/book/en/v2/Git-Internals-Git-Objects) |
| 决策记录 | 记录重要选择的理由及后果，不要求每个节点机械创建 ADR | [ADR](https://adr.github.io/) |
| 活文档 | 需求随系统演进，并由真实验证持续检查 | [Cucumber BDD](https://cucumber.io/docs/bdd/) |

这些资料在本会话此前阶段已实际读取；本次代码复核未重新进行网页事实验收。它们提供方法，不替代项目需求或代码证据。

借鉴版本控制的基线、稳定身份及差异，但需求冲突涉及业务语义，不能只做文本合并。借鉴架构知识管理的分层图和决策记录，但业务模块与技术组件并非一一对应，必须保留多对多映射。

## 3. 既有事实与二次复核纠正

现有需求树、源码接手、冻结、节点变更、快照和叶子验证是可复用基础。但以下能力不能被当作已经实现：

| 代码事实 | 方案影响 |
| --- | --- |
| tree-native 仅有冻结范围 create/read/admission，`loadRun` 拒绝后续阶段 | 不是纯改提示词；必须补齐运行模型和完整调用链 |
| tree metadata 整体不可变，旧工作流通过修改 metadata 保存进度 | 分离不可变合同授权与可变运行态 |
| 正式 gate 表及 QA 仍以 feature/package 为上下文 | 扩展同一账本及消费者，禁止伪造 FeatureID |
| 首次局部成熟范围仍依赖全根冻结快照 | 新增明确的 scoped contract snapshot，不删除旧全树规则 |
| rollup 重写 child fingerprints，scope 又要求与冻结绑定相同 | 必须实跑正常执行/rollup/scope 连贯性，避免执行事实导致合同误失效 |
| lineage delta 比较完整 Fingerprint，dependency_scope 只是祖先闭包 | 分开合同/结构/执行/输入变化；祖先不能冒充业务依赖 |
| InitTree 未使用完整恢复协议 | 进度文件不能单独修复 root/index/cache/migration 半完成 |
| 静态扫描有文件、证据、大小和语言边界 | “完整”须用覆盖及来源一致性证明，不能用扫描数量替代 |
| 需求树没有技术实体/关系模型 | 架构图需要有来源的支持模型，不能只重新排版需求树 |
| Skill 分发、旧名称、CLI 示例及 eval 存在漂移 | 同批核对安装、调用和真实宿主行为，不能只改 SKILL.md |

其中 native stage 未贯通属于此前已知实施任务，不将它重复宣称为本次新发现。

## 4. 设计合同

### 4.1 一棵树与职责边界

- 保留七能力，不新增第八个 SDD/design 能力或阶段。
- canonical intent tree 是唯一需求权威。SQLite 的树索引可重建，运行事实仍按现有运行账本边界管理；不能把所有运行状态都说成可仅从树恢复。
- 技术架构资料是有来源的支持模型，不是第二需求权威。
- 宿主负责 LLM、调研、worker 与独立 reviewer；内核负责规范化、写保护、状态、证据校验及门禁。
- worktree 继续是核心实现能力，不能为自动化而取消准入。

### 4.2 初始化：先候选、后审阅、再正式形成

```text
识别项目与来源 → 固定来源版本 → 分片调查
→ 业务及技术结构重建 → 候选树/架构/覆盖清单
→ 独立审阅 → 正式草稿 → 用户当前内容批准 → 冻结批准范围
```

“完整”表示声明范围逐项有交代，不表示全部细节已知或所有叶子均成熟。

- `covered`、用户确认的 `excluded`、`unknown` 分别记录；测试执行状态另列。
- 缺陷、当前行为和建议改进分开；冲突交用户决定。
- 未成熟行为保留在候选/覆盖材料，不用假 AC、TBD 或空跑命令创建叶子。
- 现有 kind 矩阵及累计子节点约束不变，不分批规避上限。
- 现有树先对账稳定 ID，再由内核创建缺失节点，不按目录机械复制需求。
- 当前有效独立审阅前，不允许初始化原话直接授权 canonical root/apply 写入。

### 4.3 无树、无合法 run 时的启动边界

不能为保存初始化进度填假 feature、假节点或假冻结指纹。

引导阶段可保存不可变 intake revision/manifest；它仅证明支持工件的输入、来源及内容。显式 project/version/operation pointer 只定位工件，不独立保存正式 stage/status。中断后通过输入及产物回读重算进度，尚未建立 run 就如实记录未建立。

运行模型设计应支持项目/版本级未绑定调查 run；节点未形成时用显式 pending 目标与 source scope，不把草稿塞进现有仅支持 frozen scope 的 CreateTreeRun。Truth 批准后安装精确不可变合同绑定。

若支持材料先于合法 run 形成，后来的 run 仅登记“本次采用该 revision”，不补造过去的运行历史。正式运行事实以同一 runs/events/checkpoints 为准，展示材料由其派生。

### 4.4 来源一致性、读取边界与恢复

- 每轮固定 source commit/tree；dirty 内容用显式不可变输入/overlay。
- live 扫描须在封口时核对新增、删除、重命名及修改。逐文件真实 hash 不自动构成共同存在过的来源快照。
- 枚举、读取、结构提取、宿主行为核实分开记账；未读、超大、不支持、读取失败、symlink、非普通文件有明确结果。
- bounded 调查逐片继续，不能把 truncated/no-match 当作行为不存在。
- source key 与本机绝对路径、顺序编号分离；使用稳定来源身份及项目相对路径。历史 node ID 不重键。
- intake revision 不覆盖已发布字节；严格 manifest 校验后再原子更新显式作用域 pointer；多目标部分失败不报 complete。
- 有合法 run 时：保存校验工件 → 登记采用 → 更新派生 pointer；跨文件/DB失败通过回读恢复，不假称存在跨介质原子事务。
- 根创建复用既有锁/journal，恢复 root/index、tree_nodes 及 tree_migrations 原状态。覆盖 SaveTree 已提交、journal 未清断点。
- 显式传递 canonical project root/tree location，替代固定目录层数推导。
- 已有合法扩展树严格接手；未知残留、损坏或冲突拒绝，不删树重建。
- local-only 配置是可重入后续步骤，不 force 覆盖指令、不自动 untrack；local-only 不等于无 DB。
- 先承诺进程中断恢复；未实现文件/目录同步耐久协议前不承诺掉电恢复。

### 4.5 统一上下文与局部合同快照

一个规范化入口供 validate/persist/query 使用。分析上下文允许无冻结合同；执行上下文必须绑定当前批准的精确范围。

新增 scoped contract snapshot，使用明确 schema 与旧 whole snapshot 分派，绑定：

1. sorted 节点 ID 与 ContractFingerprint 集合；
2. 成员边、集成 AC、明确边界；
3. 已批准依赖范围；
4. canonical version 与 delivery version。

祖先导航与合同依赖分开。执行范围至少有一个真实可验收叶；闭包外 future draft 不拖交付，闭包内 unknown 拒绝。粗节点生产声明不强制可执行叶，不能混用这两种 scope。

旧 whole snapshot 规则保留；不能删除 frozen-root 检查，也不能旧解析失败后静默降级。状态变化、证据追加和正常 rollup 不改变稳定 scope 合同身份；合同、成员、AC 或边界变化使相关授权失效。

current 首次解析后锁定显式版本和 run；并非永久冻结所有 hash。合法变更经批准安装后继 binding generation 或 successor run，旧授权显式失效，不自动刷新 current 掩盖漂移。

### 4.6 树原生运行、证据与 worktree

同一交付关联覆盖 plan → truth → implement → verify → release。内部历史 `qa` 存储值需兼容分派，不在 Skill 修复中无差别替换持久化字面量。

- 不可变合同/授权与可变 runtime/revision 分离。
- schema 显式迁移同一 runs/events/checkpoints/gate/artifact 账本，保留历史，不生成假 feature。
- gate 及证据绑定 run、项目/交付版本、generation、scope、candidate 与所选证据集合。
- artifact ID 可变刷新不能偷换证据；消费不可变内容身份/hash及 provenance。
- 节点全局 verified 不是其他 run 已完成当前验证的许可。
- node-only 旧命令不能成为漏过 run 准入的旁路或替当前 run 授权。
- canonical 需求位置、execution worktree、final candidate、证据归档位置分别绑定。
- 卫星 worktree 的 Green 不自动授权集成后候选；候选变化重新验证。
- 单仓单命名 worktree先做纵向切片，不将其扩大成多仓或并行集成已验证。

### 4.7 并发、状态迁移与恢复

worker 提交不可变结果；唯一 canonical writer 按 canonical root 加锁，在提交边界核对 generation、合同、candidate、worktree 和 fencing token，并通过 journal + DB transaction 实现恢复。

仅在写入前查询一次 CAS 不足。必须验证“准入后 binding 被替代，旧执行者再返回”的拒绝；旧 journal 不得回滚覆盖新 generation。长时间宿主工作不必持有 DB 事务，最终提交必须被串行化和 fencing。

status/trace/恢复计划纯读，不创建锁文件或触发修复；真正 resume 是显式 mutation。恢复不能清除尚未满足的人工门，不重复派工或核销。

### 4.8 生产接手与本轮验证分层

append-only canonical adoption sidecar 保存现存生产事实，绑定精确 project/version/成员/合同及来源、声明人/时间、生产对象、已知限制、撤回与替代。记录自身有完整性 hash，适用性从记录与当前范围派生，不再存一份漂移的有效布尔值。

它不改 Node.Status，不制造 implementation、Red/Green、VerificationEvidence 或 QA/release PASS。粗范围不自动覆盖后续新增叶。工具 Beacon 的 binary/source 身份不能冒充被接手产品的生产部署身份。

门禁消费政策必须先批准，统一产生下列范围判定，而非借用 verified：

| 本轮角色 | 判定与依据 |
| --- | --- |
| 未变且未受影响存量 | baseline accepted：有效接手覆盖与适用性判断，不要求假实施/假 Red |
| changed/new 行为 | current delivery verified：当前候选交付证明 |
| 合同未变但受影响依赖 | current regression passed：当前回归证明，不重演开发 Red |
| 未知/证据缺失 | blocked：保守验证政策或真实阻塞，业务未知不能靠回归消除 |

发布只声明获批 scope 满足本次政策，不能扩大成整树当前 verified。历史 baseline 的历史真实性与对当前候选的适用性分开；不能把旧 Green 变成新候选 Green。

### 4.9 版本、输入及恢复边界

分开 requirement contract delta、structure delta、execution delta、source/input delta。现有 ancestor scope 不是业务依赖；有来源的技术关系也不自动证明业务依赖覆盖完整，unknown不能当空集合。

与 #46 协调：已有 discover_tests 是部分缓解，不重做已实现子集；稳定行为选择器与执行输入快照分离，旧冻结 Spec 修改走 change/refreeze。首期支持的验证器必须实际输入闭合，被忽略目录中的相关输入也要 hash 或明确不支持。

先保留保守新鲜度/回归策略，精细输入优化后置，不能仅为缩小范围削弱 guard。

- canonical 树、接手声明和范围合同可恢复：首期必须。
- 原运行环境内证据可消费，缺失/篡改拒绝：首期必须。
- 新机器/空 DB 恢复完整 reserved capture 与 verified delivery：可后续独立交付，首期不承诺。

不能把 metadata rebuild 称为验证证据重建。未来 portable bundle 的自洽 hash 不能认证工具来源；受控 import 不得将任意手写 JSON 升级成 reserved capture。

### 4.10 需求、接手与发布批准分别绑定

需求内容批准、生产接手确认、发布批准是不同事实。发布批准绑定 run/generation/scope/交付版本、最终 candidate、目标产物身份及本次选定的 evidence/coverage manifest。

同一需求合同下代码、集成候选或部署产物改变，也使旧发布批准不适用。无关证据追加不应使批准无谓失效。宿主只能登记真实确认，不以 confirmed-by 字符串代签。

候选审阅内容到冻结视图的等价关系须明确校验；freeze 改变字节时不能自动挪用旧批准。需要重新批准或经批准的合同投影等价协议。

### 4.11 技术架构模型与工作台

架构支持模型表达应用/服务、组件、存储、外部系统和有类型关系，区分 observed/inferred/proposed/unknown，绑定来源及 revision。技术实体与需求 ID/合同多对多映射，需求树父子边不冒充技术调用或数据流。

首期可放现有 orchestrator 支持工件，不强制新 architecture package、图数据库、外部绘图服务或第二套 Web 应用。复用统一 canonical renderer，增加 overview 与需求下钻。

工作台支持复制结构化节点引用与宿主适配调用、生产范围确认、差异/影响/状态展示。引用不含 CSRF token、不依赖随机端口、不以本机绝对路径作可移植身份，不拼接业务文本为 shell 命令。没有宿主桥接时不称点击已运行 Agent。

修正 constraint 节点选择及 hash 导航；保持 loopback、Origin/CSRF、严格字段、并发指纹和共享写入口。标准库 loopback HTTP 不等于已移除的远程 agent/LLM API，不能误读依赖检查。

复制节点引用优先于克隆业务节点。若以后支持 clone，须新身份、来源及重新确认，不继承原验证结论。

### 4.12 Skill 自动化与完整 Reframe 蒸馏

Plan 使用一个 primary mode；FSM、brownfield等是按条件强制执行的 supporting analyses，不相互排斥。对有效业务规划请求，完整 Reframe 是共同分析要求，复杂度主要改变呈现方式，不机械凑术语。

蒸馏检查表：

1. 从用户原话、代码、资料出发；
2. 歧义时列出两三个问题解释、术语和区分信号，说明选择理由；
3. 对适用复杂规划给出8–12个按构建影响排序的关键术语；
4. 每词包括白话释义、用户表达映射、真实系统引用及可向 Agent 提出的要求；
5. 每条引用实际打开并确认语义，未确认则剔除或明确未知；
6. 两三个邻域的可迁移项、类比失效处和带回术语；
7. 遗漏、冲突、未知和隐含前提；
8. 专业版与大白话版业务复述，不替用户批准取舍。

这是对外部 Reframe 方法及本轮用户增补的蒸馏检查表，不声称原文就是八个编号步骤。简单任务主回复压缩、完整分析材料可达；不为了数量制造概念。

唯一正文建议放现有 plan/references，宿主执行协议放现有 goal/references；各包core指向同一正文，支持锁定二进制的 `skills references plan|goal` fallback。不创建无法embed的包外common目录。

宿主循环：固定上下文 → 读取缺项 → 区分技术动作/业务决定/批准/API或能力阻塞 → 加载阶段 → 实际执行 → 证据回读 → 合法推进。连续相同缺项且无新证据时停止空转并checkpoint。

同一宿主可以显式切换实现上下文做maker；独立verify必须真实新上下文。缺并发但能独立时可串行并标注；没有独立reviewer不能换名字凑PASS。

统一router、ProgressiveSkills、生成菜单及插件的当前namespace；显式Skill调用优先，不被业务关键词抢路由。修复CLI参数、旧design/truth change、重复eval ID及无效negative checks。安装一致性检查包含所需reference、metadata、router和遗留managed文件策略。

外部Reframe本地许可证为MIT、版权通知为Lauren Tan；复制、翻译或实质改写前固定来源版本/内容身份，保留适用通知，并验证embed/install携带。本文只是需求描述，未复制Skill正文或执行移植。

## 5. 冻结合同与授权协调

基线已有frozen Q1/Q8/Q10/Q11/Q13；不能以本规划替代或绕过：

| 合同 | 本方案处理 |
| --- | --- |
| Q1 审阅前不得写canonical | 调查先支持候选；根恢复服务于经当前独立审阅后的正式writer |
| Q8 旧模式退出当前交付 | 增量期保留旧回归不能核销Q8；最终封口，或明确获批修改合同 |
| Q10 首次整树HTML/coverage批准 | 保持整树认知审阅；局部执行批准另绑定。首次局部冻结若改变原解释，先change/refreeze批准 |
| Q11 unknown阻塞影响范围 | 闭包外可共存，闭包内阻塞；业务excluded须用户确认 |
| Q13 历史PASS不授予当前verified | baseline accepted不叫当前verified，不借旧报告或gate |

需要先定案并批准：调查run/binding生命周期、局部snapshot与批准等价协议、接手coverage政策、迁移与兼容范围、执行证据及发布批准、并发恢复协议。

本次用户授权的是写方案和GitHub Issue，不是修改冻结truth、gate/release语义、schema迁移或升级真实用户账本；也不包含commit/push/tag/安装/发布。

## 6. 实施任务图与文件接缝

| 任务 | 产物及主要接缝 | 依赖/完成口径 |
| --- | --- | --- |
| T0 合同定案 | 领域、状态、scope、coverage、批准矩阵；协调冻结Q项 | 用户审阅，受保护实施单独授权 |
| T1 统一上下文 | intenttree/run_scope、lineage_resolve；CLI树/goal解析；显式root | T0；一个规范化结果，不隐式latest |
| T2 局部合同快照 | snapshot/run_scope/renderer；合同成员及边界 | T0/T1；未知分支共存但执行闭包有效 |
| T3 运行与账本 | engine/tree_run/workflow；store runs/gates/artifacts/events/checkpoints及迁移 | T0/T1；调查态、immutable binding、mutable runtime、历史保全 |
| T4 Skill与宿主 | 七包正文/core/examples/evals；plan/reframe、goal/host-workflow；router/skills.go/meta/plugin | T0；可与T2/T3并行；仅结构完成不称全链 |
| T5 单叶纵向闭环 | tree-stage、worktree、capture/report/verify、complete/resume及唯一提交入口 | T2/T3/T4；从未冻结调查开始，成功和拒绝均实跑 |
| T6 可恢复初始化 | code2truth intake/output/multi；InitTree锁/journal/migration恢复 | T0/T1；可部分并行，不强求先建框架 |
| T7 生产接手 | canonical adoption读写、撤回、适用性及范围满足消费者 | T0/T2/T3；不改Node.Status，不造PASS |
| T8 架构与工作台 | 技术支持模型、需求映射、统一render/tree serve | T1/T6；真实技术来源与安全写入口 |
| T9 项目级实证 | 一次初始化、确认生产、同树连续两轮迭代、两个宿主trace | T5/T6/T7/T8；用户只输入业务和决定 |
| T10 调度及最终切换 | 多叶/多执行者同步屏障、集成后验证、Q8旧交付封口 | T9；不将单叶PASS扩大并发或多仓结论 |

首个纵向切片：

1. 只读准备一个真实叶的局部候选scope，另有闭包外draft；不授予实现权限。
2. 隔离账本中合法调查run → 实际审阅/批准 → 冻结及binding；未绑定则拒绝执行。
3. 单命名worktree中真实实现、当前候选验证及独立review；正常rollup后scope仍有效。
4. formal verify、只读查询、恢复竞争及精确release批准/complete；缺条件不完成。

fixture中合成批准只证明确定性解析与拒绝，不能登记为真实用户批准。全部实现后再做真实宿主链和两轮迭代。

## 7. 验收清单

- [ ] 无包、无树可开始调查，不造假身份/指纹；后续采用材料不补造历史。
- [ ] 未独立审阅不能写正式树；批准当前内容后才冻结。
- [ ] 初始化重复/中断可恢复，node ID稳定，不覆盖用户既有资料。
- [ ] root/index/tree_nodes/tree_migrations各断点一致，local-only失败可续。
- [ ] 读取、解析、行为覆盖分开，source epoch一致，部分失败/截断不冒充已确认。
- [ ] 粗树与成熟局部范围共存，闭包内未知、零有效叶、遗漏AC拒绝。
- [ ] status/evidence/rollup不误改scope合同；AC/成员/边界变化使授权过期。
- [ ] canonical/delivery version不同的target-run真实成功，不只测lineage文件可读。
- [ ] adoption批量确认、撤回、替代可追溯，不改Node.Status或产生假Red/QA。
- [ ] baseline/current delivery/current regression/blocked明确分型，未知不等于空依赖。
- [ ] #46稳定选择器与执行输入闭合；无关新增测试不强迫改业务合同，旧证据输入不匹配仍拒绝。
- [ ] cross-run/generation/candidate/worktree、过期review及replay target不能混用。
- [ ] admission后supersede，旧执行者返回时拒绝；双tick及文件/DB故障恢复一致。
- [ ] release批准绑定最终候选与所选证据；真确认不能被姓名字符串代替。
- [ ] status/trace/恢复计划纯读；恢复不清未满足人工门、不重复派工。
- [ ] 同树连续两轮真实业务迭代，无需再次初始化。
- [ ] 架构支持实体/关系有来源，映射不是需求权威，unknown不展示为已确认。
- [ ] constraint/折叠/历史节点可定位并复制；跨项目/过期引用明确拒绝，不暴露token。
- [ ] embed/临时install/插件路径/metadata/CLI references/旧managed文件策略真实校验。
- [ ] 两个宿主分别做零技术预填调用、context锁定、引用打开、恢复及阶段执行trace。
- [ ] maker/checker实际独立；缺能力可正确阻塞但不算fullchain成功。
- [ ] 空集合、空白、相对绝对别名、重复key/case、反向生产描述、零评估均覆盖。
- [ ] 实施后执行build/test/vet/E2E/版本一致性/kernel依赖检查，保留真实输出。
- [ ] 最终独立审查固定source commit、binary SHA、skill-pack hash、合同及候选指纹。

### 7.1 测试分层

优先复用真实CLI黑盒、现有tree-native/brownfield/capture/绑定并发fixtures。测试外部行为、拒绝时零未授权写入、身份与内容不变量，不用mirror实现的测试充数。

结构测试、确定性fixture、真实宿主行为评估分别报告。Skill的contains检查、两个session名称或历史shell E2E不能替代真实模型行为、独立性或真并发。

首期可后移：跨机器完整portable证据、精细依赖优化、多仓发布协调。不可后移到首期验收之后：合法接手恢复、支持验证器输入闭合、存量/当前证据分层、节点完整链及两轮真实迭代。

## 8. 多代理复核执行记录

本节是本会话工具回执的摘要，不是完整原始回执文件、注册工件hash或正式Beacon gate。原始报告位于会话Task记录；未伪造JSON回执或其hash。

### 8.1 首轮四代理并行调研

协调者通过同一批并行Task启动以下四个新上下文，范围各自明确。使用共享干净工作区的只读指令约束与首尾Git核查，没有创建隔离worktree，也不声称文件系统强制只读沙箱。

| 范围 | 真实Task ID | 首轮主要结果 |
| --- | --- | --- |
| 树原生运行 | `ses_dd531a000ffe2KDvs7CjrV8ns4` | runtime/gate/worktree/report/verify未闭环；需修订 |
| 生产接手/版本 | `ses_dd5319fe7ffe9dwPARXSsCzAmw` | whole-root限制、差异模型、证据重建边界；需修订 |
| 初始化/架构/UI | `ses_dd5319fdaffeVvhHIPdPnyr0Cp` | 根恢复、扫描边界、稳定身份；需修订 |
| Skill/宿主 | `ses_dd5319fc4ffegreqDDNTpKvFSE` | 完整蒸馏、分发/接口漂移、真实行为验收；需修订 |

各代理未再启动子代理；它们报告中的“没有子代理工具”不影响总协调实际启动四代理的事实。没有将并行文件读取冒充额外代理。

### 8.2 修订与回审

协调者对主要P0/P1源码交叉读取，把已知待实现项、新发现遗漏、待批准合同及运行待证分开。四位代理收到明确修订设计后继续回审，而不是要求未来功能在当前代码中已经存在。

- 运行代理：修订可进入设计实现；补artifact不可偷换归属、execution root、fencing提交、Q8兼容边界。
- 接手代理：修订可进入设计实现；完整portable可后置，但canonical恢复、当前输入闭合和两轮迭代不可省。
- Skill代理：修订可进入设计实现；冻结前goal、完整reference可达性、真实宿主矩阵需固化。
- 初始化代理第二轮保留唯一阻塞：无合法run时进度事实的锚点循环。纳入4.3引导规则及根migration恢复后，最终明确阻塞解除、剩余方案级阻塞为零。

### 8.3 新上下文交叉审查

另启动真实Task `ses_dd52408acffeRSEpTEmE6pels9`，不复制首轮全部探索，而是挑战修订总方案及定点源码。

其四项风险已纳入：独立coverage语义、source epoch一致、唯一writer锁内fencing、finalCandidate精确发布批准。随后补读冻结Q1/Q8/Q10/Q11/Q13并核对方案。

最终结论：**方案可进入详细设计，运行待验；条件可落地，不能保证运行无误。** 无剩余方案级否决项；D0及受保护改动授权仍待取得。

### 8.4 只读核查的真实边界

基线首尾均为上述commit，Git porcelain输出为空。实际使用Git状态/日志/diff查询、Glob/Grep/Read、`gh repo view`、`gh issue list/view`；未写文件/DB/GitHub，未创建worktree，未运行beacon/build/tests/vet/E2E/迁移。

读取测试源码仅证明fixture存在；旧日志只证明其原范围。未重新绑定历史binary SHA到当前commit，不把native create/admit PASS、旧包shell PASS或文案检查扩大为完整交付。

## 9. 固定基线代码索引与同类扫描面

以下路径行号只适用于复核commit，不作为未来API的硬编码要求。

| 接缝/风险 | 基线位置 | 后续入口/拒绝扫描 |
| --- | --- | --- |
| tree stage拒绝 | `internal/orchestrator/engine.go:191–204` | tick/check/bind/worktree/report/verify/complete/resume/trace |
| frozen-only创建与implement投影 | `internal/orchestrator/tree_run.go:264–318,450–455` | draft目标、原话、授权、状态及迁移 |
| schema运行与gate | `internal/store/schema.go:85–105,123–130,185–190` | v1/v2/v3历史、mutable runtime、tree gate、证据归属 |
| whole snapshot与scope绑定 | `internal/intenttree/snapshot.go:57–68`；`run_scope.go:108–117,248–253` | 首次局部成熟、future draft、新成员、target版本 |
| rollup绑定 | `internal/intenttree/verify.go:232–238` | 正常verify→rollup→重新status/admit |
| 合同/执行hash | `internal/intenttree/evidence.go:82–107`；`node.go:222–272` | metadata/状态/结构/输入分别失效 |
| init恢复 | `internal/intenttree/init.go:17–50`；`internal/store/dao_tree.go:64–107` | 文件/节点缓存/migration断点及重复接手 |
| root路径推导 | `internal/intenttree/change_lock.go:5–13`；`internal/cli/tree_binding.go:103–105` | custom docsRoot/worktree/sidecar/锁位置 |
| 扫描和输出 | `internal/orchestrator/code2truth.go:144–214`；`code2truth_output.go:9–73` | 大文件、读失败、alias、续片、revision混读 |
| capture输入/执行根 | `internal/intenttree/capture_evidence.go:67–91,203–208,254–282` | 排除目录输入、satellite与集成候选、旧证据 |
| lineage delta | `internal/intenttree/change_delta.go:5–15`；`change_lineage.go:152–183` | ancestor/业务依赖/执行变化分别处理 |
| 现有HTTP写安全 | `internal/cli/tree_binding.go:82–169` | 所有新写路由、CSRF/Origin/重复字段/陈旧base |
| 发布批准 | `internal/orchestrator/complete.go:229–282` | 同合同新candidate、新产物、旧确认布尔值 |
| Skill分发 | `skills/skills.go:25–26,83–103,286–377` | source/embed/install/CLI/reference/metadata |
| 插件与stage名称 | `.claude-plugin/plugin.json:20–28`；`internal/orchestrator/meta.go:33–42` | namespace、真实路径、历史qa兼容 |
| schema无关新字段 | `internal/intenttree/expand.go:20–61`；`update.go:10–23` | 未知字段静默丢失不得当写成功 |

基线：[GitHub源码](https://github.com/justin-mc-lai/beacon-go/tree/8fad916ba3aa3f53230bed2429dceef43952f8b0)。

## 10. 相关Issue与范围

- [#49](https://github.com/justin-mc-lai/beacon-go/issues/49)：已有源码反推候选树；复用其成果，不重复宣称已完成一次初始化和全链。
- [#46](https://github.com/justin-mc-lai/beacon-go/issues/46)：冻结验证合同与执行输入解耦；discover已部分实现，按真实代码协调。
- [#45](https://github.com/justin-mc-lai/beacon-go/issues/45)：无账本读树，不扩大为无账本证据恢复。
- [#41](https://github.com/justin-mc-lai/beacon-go/issues/41)：monorepo及发布单元；首验固定单仓多模块，不静默扩多仓能力。

不包含：内置Agent/LLM、自动替用户决策/批准、自动git提交/推送/tag、安装发布、未经批准改冻结工件或升级真实账本；克隆新业务节点、完整跨机证据及多仓协调不作为首个纵向切片先决条件。

## 11. 本次文档写入与发布记录

2026-11-30 用户明确要求写入后，进入可写模式。本批仅新增规划文档和创建/回读GitHub Issue，不实现上述产品能力，不改变冻结truth或运行gate。

- 写入前HEAD仍为复核基线，工作区干净。
- 未发现同主题总Issue，相关窄范围Issue见第10节。
- 本文作为Issue正文发布来源，已创建 [#50](https://github.com/justin-mc-lai/beacon-go/issues/50)，标签为 `enhancement`、`needs-triage`。D0详细合同和受保护实施仍待审阅授权，不标记为可无人值守执行的 `ready-for-agent`。后续产品需求变化经intent tree治理，Issue清单不成为独立执行账本。
- 本批验证使用 `/Users/hainagou-laikunqi/.local/opt/go1.27.4/bin` 加入进程 PATH，未修改系统配置或本机安装。真实结果如下。

| 检查 | 真实结果 |
| --- | --- |
| `go build ./...` | 退出0，无输出 |
| `go test ./... -count=1` | 退出0，全部测试包通过；cli 93.333s、orchestrator 129.645s、store 3.499s、skills 2.657s |
| `go vet ./...` | 退出0，无输出 |
| `bash scripts/check_version_consistency.sh` | 退出0：`version-consistency: ok (0.0.1)` |
| `bash scripts/check_kernel_deps.sh` | 退出0：`kernel-deps: ok (no removed surfaces in the binary)` |
| `git diff --check` | 退出0，无输出；新文件另外经Read回读 |
| `bash e2e/run_e2e.sh` | 未运行：本批仅新增方案文档，无端到端实现或CLI合同变化 |

全量Go测试包含仓内Go E2E包，但不能代替本方案要求的未来真实宿主链。本批未创建产品候选二进制验收身份；文档之外源码未改，不能把这些基线回归扩大为方案功能已验收。

后续执行者须先阅读T0及冻结合同协调，不从Issue已创建或产品方向已确认推导实施准入、迁移授权或当前发布通过。
