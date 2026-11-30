# T9 初始化记录（portfolio / ym2.0）

日期：2026-11-30。临时二进制与隔离账本；未修改目标仓库 tracked 文件，未提交任何目标仓库。

- 二进制：从当前工作区构建（含 `plan initialize --local-only`）。
- 隔离账本：`BEACON_STORE_PATH=<tmp>/t9-beacon.db`。
- 版本：`v0.0.1`；`--local-only`（忽略 `.beacon/` 与 `docs/beacon/`，使用 `.git/info/exclude`，不改 tracked `.gitignore`）。

## portfolio

命令：

```
beacon projects register --path /Users/hainagou-laikunqi/Developer/personal/portfolio --version v0.0.1
beacon plan initialize --project .../portfolio --version v0.0.1 --feature portfolio --target .../portfolio --by codex --local-only
```

结果（manifest）：

- `intake`: done（`.beacon/code2truth/portfolio/intake.json|md`）
- `architecture`: pending（未提供模型）
- `adoption`: pending（未请求）
- `candidate_tree`: pending（宿主重建，内核不伪造）
- `source_sig`: `714526b0...`

intake：

- `source_epoch`: `a44def15fe7c96189b2427b64d1b7b00b3d4e24c8df6224e75ecd8d1bd29be76`
- files 500，`truncated: true`；skipped 2；oversized 0；unreadable 0
- claims 20；ambiguity 无

git：

- `git status` 无 `.beacon`、`docs/beacon/v0.0.1` 条目。
- `git check-ignore`：`.beacon/config` 命中既有 `.gitignore`；`docs/beacon/v0.0.1/tree` 命中 `.git/info/exclude`。
- 仓库中已有一个既有的 dirty 文件（`docs/beacon/v0.1.8/reconstruction-20261129/README.md`），非本次改动。

## ym2.0（海纳购）

命令同上，路径 `/Users/hainagou-laikunqi/Developer/hainagou/ym2.0`，feature `ym2`。

结果（manifest）：

- `intake`: done（`.beacon/code2truth/ym2/intake.json|md`）
- `architecture`/`adoption`/`candidate_tree`: pending
- `source_sig`: `a51b6a8a...`

intake：

- `source_epoch`: `9ef809214645a8b50369f9d0a8fc6cf82e39709ff561d1db533e3320f3f7282c`
- files 500，`truncated: true`；skipped 0；oversized 0；unreadable 0
- claims 20；ambiguity 无

git（海纳购要求：需求树不进 git）：

- `git status` 无 `.beacon`、`docs/beacon/v0.0.1`。
- `.git/info/exclude` 含 `.beacon/` 与 `docs/beacon/`。
- `git check-ignore`：`.beacon/config` 与 `docs/beacon/v0.0.1/tree` 均命中 `.git/info/exclude`。

## 边界

- 两项目扫描均 `truncated: true`（500 文件上限），覆盖不完整；宿主须分片继续并产出 coverage_manifest，不能把截断当选“已调查完”。
- `candidate_tree` 仍 pending：候选需求树由 `beacon-go-plan` 宿主重建，内核未伪造。
- T9 的“两轮真实业务迭代 + 两个真实宿主 trace”尚未执行（需真实宿主/模型，不以 fixture 冒充）。
- 目标仓库未被修改 tracked 文件、未被提交；隔离账本位于临时路径。

## 全量重扫（--max-files 0，--force）

为消除 500 文件截断，用 `plan initialize --force --max-files 0` 重扫两项目（新增 `--max-files`，`0`=不限）。

| 项目 | file_count | total_candidates | truncated | claims | source_epoch |
| --- | --- | --- | --- | --- | --- |
| portfolio | 1228 | 2276 | false | 20 | `874ee26e…` |
| ym2.0 | 631 | 1119 | false | 20 | `a51b6a8a…` |

说明：
- `total_candidates` 是全部常规文件；`file_count` 是进入清单的行数（`other` 且非源码扩展名的候选被排除，不属于截断）。`truncated=false` 表示没有因上限丢弃文件。
- claims 仍为 20 是因为证据表（entry/symbol/route/model/state）有独立的 200 条上限，属于候选线索的边界，不是文件截断；宿主仍须读代码重建行为。
- 海纳购 ym2.0：`git status` 仍无 `.beacon`/`docs/beacon/v0.0.1`，树未进 git。
