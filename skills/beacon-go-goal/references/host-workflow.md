# Goal 宿主执行协议

`beacon-go-goal` 只编排，不写产品代码、不自我验收、不发布。内核不调 LLM、不跑 agent；
真正的调查、执行、审查由宿主完成，`goal tick --by` 只记录宿主已完成的真实动作。

“用户只给节点和业务描述”能成立的前提，是宿主按本协议把技术动作自动补齐。
本协议不豁免独立审查、人类批准和能力阻塞；它只规定宿主在每一轮怎么推进。

## 每轮循环

1. **锁定上下文（只解析一次）**：固定 `project_root + resolved_version + node/scope + snapshot/fingerprint + run_id + binary SHA + skill-pack identity`。后续不得因 `current` 变化或路由关键词静默换版本/换 run；多版本或多 run 真有业务歧义时才让用户选。
2. **读缺项，不猜**：`goal workflow check --run-id <id>` 返回 next/missing；只根据当前 run 的真实状态推进。
3. **给缺项分类**（这一步防止“把技术缺项推给用户”或“把业务决定偷偷替用户做”）：
   - 宿主可自动补齐：读代码/资料、生成材料、绑定指纹、准备 proposal、跑真实命令。
   - 真实业务决定：目标、范围取舍、冲突处置 → 一次问一个问题并给建议。
   - 批准边界：需求内容批准、生产接手确认、发布批准 → 只能登记真实的人，不能代签。
   - API/能力硬缺失：树原生阶段未实现、无独立 reviewer、无浏览器等 → 如实阻塞并说明缺什么。
4. **加载对应阶段能力**：plan/truth/implement/verify/release 各自的 Skill 与 reference；不要在一轮里靠猜跨阶段。
5. **实际执行**：宿主在真实的执行上下文里做工作（必要时切换到 implement 执行上下文，用 worktree）；确实具备子代理能力时启动 worker 或独立 reviewer，并保留宿主侧 task/session 回执。
6. **回读与登记**：动作完成后重新读取状态、登记真实证据/回执，而不是只写一段“下一步”文案。
7. **满足退出条件才 tick**：`goal tick --run-id <id> --by <identity>`。文档 status、prepare 成功、文件存在都不算阶段完成。
8. **停顿规则**：同一缺项、没有新证据时停止重复 `check/tick`，保存 checkpoint，报告具体阻塞与责任人；只在真实业务决定、批准、能力/权限硬缺失或预算边界停下。

## 独立审查与并发

- maker 与 checker 必须是真实不同的上下文；换名字、作者自审都不算独立审查。
- 宿主不支持独立 reviewer 时：可以继续允许的调查/材料/实现进度，但**不能**宣称独立验收通过；把它记为阻塞。
- 宿主不支持并发但能独立执行时：串行执行并标 `execution_mode=sequential`；不得把串行说成并行。
- 声称并行时要有两个真实执行者的同步屏障证据，不以两个 session 名或时间戳代替。

## 阶段衔接（与树原生运行时对齐）

- 允许从**未冻结的业务描述 + 节点**开始：plan 调查 → 用户确认 → truth 形成并冻结本轮范围 → implement → verify → release。
- 若内核尚未支持树原生阶段推进（例如仍返回 `tree_run_stage_not_supported`），**如实报告阻塞**，不得回退到旧 feature-package 链来冒充完成。
- 合同变化使旧批准失效时，走显式 supersede/successor，不自动刷新 current 掩盖漂移。

## 宿主能力档案

一次初始化记录已观察到的宿主能力（是否支持独立 reviewer、并发、浏览器、子代理、可执行命令）。
这是“已观察能力”，不是永久承诺；实际工具不可用时按上面的“能力硬缺失”如实阻塞。

## 输出（每轮）

- `run_id`、`current_stage`、`existing_artifacts`、`next_action`、`owner`。
- 本轮实际完成的动作与真实回执；阻塞写 `reason_code`，未验证写“未验证”。
- `next`：`goal|plan|truth|implement|verify|release|stop`。
- `plain_summary`：一句话，非工程人员能懂。
