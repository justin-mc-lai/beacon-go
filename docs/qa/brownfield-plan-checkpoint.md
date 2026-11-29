# #49 · 拒绝路径检查点

基线：c375eaec456d88a385ed0ee1ef4fb5555a5632e4。
Issue：https://github.com/justin-mc-lai/beacon-go/issues/49。

两轮独立审查均为 block，停止追加功能，改为先统一规范化/预检，再验证不变性。
首次新入口 Red 真实失败，修复后的全仓 build/test/vet/e2e/一致性/依赖检查真实退出 0；
这些绿灯没有覆盖新发现的拒绝路径，因此不作为最终验收。

## 当前必须关闭

1. Proposal 子节点路径与 ID 生成不一致。同标题/不同显式 slug 可在失败前覆盖冻结正文。
   修复方式：同一共享函数预生成全部节点和 ID、验证 prospective index 后，写入口才持久化。
2. JSON 精确重复已拒绝，Title/title、Kind/kind 等解码别名仍覆盖。
   修复方式：按 schema 字段归一化身份校验 key，再执行一次结构化解码。
3. truthPackageLocation 提前 AddVersion/SetCurrent。I/O 拒绝仍改变版本作用域。
   修复方式：先完成输出路径/文件可写性验证，后执行 legacy 创建；复用同一位置解析且不提前改变版本。

## 已关闭的原始复现

- plan intake 无包/无树/partial QA 目录可继续；重复扫描不改正常树。
- 静态文件/目录 symlink 拒绝；hardlink 不覆盖源 inode。
- 输出目录占位导致 legacy I/O 失败时不建包，修复后可重试。
- 非导出函数返回 low-confidence source claim + AMB-003；大 JSON 清单不吞没源码和测试。
- 精确重复 key/子路径、空集合、空白标题、跳级、缺验证叶子拒绝。

## 独立审查

reviewer session：ses_dd91e41f4ffeQWMvVlkKIeDn90。
只读隔离快照：临时目录 opencode/brownfield-review 和 brownfield-review-v2。
最终候选仍未提交/安装/发布，最终独立验收待上述三条关闭后执行。
宿主 LLM 行为评估未验证；不能用 CLI fixture 冒充。

## 收敛结果（2026-11-29）

上述条目是历史检查点，不是当前未关闭问题。最终候选修复身份预计算、字段别名、
只读版本预检及 apply I/O 故障恢复，复用现有树锁和 journal。第四轮独立审查结果 pass；
成功与拒绝、权限故障、DB 故障、未知残留保护及同步并发探针通过。

另行执行一次真实宿主技能试跑：在仅有源码/测试的隔离项目中形成 11 个 draft 节点、
coverage_manifest、行为分析与审阅 HTML，未冻结。只证明这一次宿主运行，不扩大为任意模型保证。
完整命令与最终边界见 `docs/qa/brownfield-plan-repair.md`。
