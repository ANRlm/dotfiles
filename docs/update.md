# 更新

`u`（[fish/functions/u.fish](../fish/functions/u.fish)）更新本机全部软件、skill 与插件。改了 `u.fish` 就运行 [AGENTS.md](../AGENTS.md#测试) 的测试，并同步更新本文件。

## 行为

- 按下面的顺序执行；本机缺失的工具自动跳过，不补装。
- 单步失败不中断，结束时返回失败。
- 不拉取本仓库。

## 顺序

1. **Homebrew**：更新、`brew upgrade --greedy --no-ask`（含自更新 cask 及 `aliyun-cli`、`tccli`、`antigravity-cli`）、清理，并将新装条目追加到 [Brewfile](../Brewfile)。
2. **Node**：更新除 `npm` 外的全局包（npm 随 Homebrew `node` 升级；放行 `@larksuite/cli` 下载二进制与 `bailian-cli` 下载 Wiki 数据的安装脚本，应对 npm 12 默认拦截），清理 pnpm store，在 `$HOME` 下升级全局 mise 工具（不改项目精确版本）。
3. **Agent skill 与插件**（`__u_*` 函数的行为见 [agent-tools.md](agent-tools.md#同步与清理函数)；`~/.agents/skills` 不存在时跳过 1–6、`__u_sync_skills`、`__u_sync_agy_skills`）：
   - 已安装 [Cua Driver](agent-tools.md#computer-use) 时，先执行 `cua-driver update --apply`，关闭安装器的自动接入、交互测试与 PATH 修改。升级会停止驱动进程，请在 Computer Use 空闲时运行。
   1. `__u_update_skills`：`npx skills update -g -y`，并删除上报为上游已移除的 skill。
   2. `__u_add_skill_families`
   3. `npx clawhub … update --all --force`：有 `tccli` 时更新 `tcapi`，覆盖本地改动。
   4. `rex skill setup`：刷新 Rex skill 存根与钩子。
   5. `__u_prune_duplicate_skill_links`
   6. `__u_sanitize_skills`
   7. `aliyun plugin update`：更新 aliyun-cli 全部插件（含 AgentLoop）。
   8. `__u_sync_skills`，再更新 Claude 插件市场与插件：user 作用域直接更新，project/local 作用域进入对应目录更新（目录不存在则跳过）。`claude plugin update` 只比对版本号，所以 user 作用域插件的 `gitCommitSha` 落后于市场 checkout 时自动卸载重装（仅限市场内相对路径插件）。
   9. `codex plugin marketplace upgrade`
   10. `pi update --extensions`：更新 `~/.pi/agent/settings.json` 全部 Pi 包。
   11. `__u_sync_agy_skills`，再检查 `agy plugin list --json` 中含 `.git` 与 `origin` 的插件：用 `git ls-remote` 比对远端 `HEAD`，落后时重跑 `agy plugin install <origin_url>`（重做清单转换并保留启用态）；无 `origin` 的 Marketplace 插件跳过。
4. **Python / uv**：升级全部 `uv` 工具并清理缓存。
5. **Mac App Store**：`mas update`。
6. **Yazi & Mole**：升级 Yazi 插件（最多重试三次），最后运行 `mo clean` 清理。

## 不经 `u` 更新

- `ego lite`、`Rex`、`Orca` 随应用版本更新。`ego-browser upgrade` 可能弹窗重启浏览器，所以不放进 `u`。[Orca CLI 的本地 skill 入口](agent-tools.md#computer-use) 单独维护。
- `lh-eval` 的 CLI 随 Homebrew 升级，内置 skill 需手动运行 `lh-eval skill install` 同步。
- `cchost` skill 由本人在 iCloud Drive 中维护。
- Kami 独立虚拟环境（`~/.local/share/kami/venv`）与字体（`~/.local/share/fonts/kami`），以及写入 `~/.claude/CLAUDE.md` 的 Waza 全局规则块，按 [agent-tools.md](agent-tools.md#5-配置-kami-渲染环境与-mcp) 中的步骤按需重跑更新。

## Brewfile

全量清单，按 `tap`、`brew`、`cask`、`mas` 分组，本机可只装一部分。`u` 只把新条目追加到同类末尾，从不删除，也不记录 npm 全局包；卸载软件后手动删除对应行。
