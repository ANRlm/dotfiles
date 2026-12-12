# Agent 工具

五个 Agent——Claude Code、Codex、Pi、Grok、Antigravity CLI（`agy`）——的 skill、插件与配套 CLI：布局规则、清单、部署步骤。

- **只在本人要求时部署**，不是每台机器都装。
- **云平台工具按机器选装**：阿里云（`aliyun-cli`、AgentLoop）、腾讯云（`tccli`、`tcapi`）、TokenHub（`thcli`）、百炼（`bl`）与 `ego lite` 只在开发机部署，执行前先确认本机是否需要。不装的机器跳过它们的安装命令、skill、Grok `[skills].disabled` 与对应完成标准。

## 布局

### skill 的位置

skill 统一放在共享目录 `~/.agents/skills`，每个 Agent 只从一处读到每个 skill：

| Agent | 读取方式 | 私有 skill 目录 |
| --- | --- | --- |
| Claude Code | 读 `~/.claude/skills`，其中是 `__u_sync_skills` 建的、指向共享目录的链接 | `~/.claude/skills` |
| Codex | 直接读共享目录 | `~/.codex/skills` |
| Pi | 直接读共享目录 | `~/.pi/agent/skills` |
| Grok | 直接读共享目录；另通过 Claude 兼容层读 `~/.claude` 中的 skill、插件、Hook 与 MCP | `~/.grok/skills` |
| Antigravity CLI | 直接读共享目录，只读一层；嵌套 skill（如 `@tencent-adm/tencentcloud-api-skill`）由 `__u_sync_agy_skills` 链到 `~/.gemini/config/skills` | `~/.gemini/config/skills`、`~/.gemini/skills`、`~/.gemini/antigravity-cli/skills` |

**私有目录保持无重复**：除上表写明的链接外，私有目录里没有与共享 skill 同名的链接或副本，否则同一个 skill 会加载两次。因此安装 skill 时目标只选 `-a claude-code -a codex -a pi`（不用 `-a antigravity-cli`）。`bl`、Orca、`ego lite` 的安装程序会自行往私有目录建链接，由 `__u_prune_duplicate_skill_links` 清掉。两处例外：Codex 的 `.system/`，以及 `bl` 在 `~/.codex/skills` 建的、指向 `~/.bailian/skills` 的链接（Codex 按真实路径去重）。

### 原则

- **一致**：五个 Agent 的 skill 与插件内容、版本保持一致。
- **跟随上游**：skill 范围按上游官方清单；按上游推荐方式安装，且必须能由 `u` 更新。上游有插件装插件；只发 skill 的用 `npx skills add <来源> -g -a claude-code -a codex -a pi -y`（写入共享目录、给 Claude 建链接、记入 `~/.agents/.skill-lock.json`）。
- **单份**：插件自带的 skill 只由插件提供，共享目录里没有它的副本；Pi、Grok、Antigravity CLI 用各自的包或插件装同一份。

### 命令路由

- `claude`、`codex`、`grok` 解析到 `~/.local/bin` 中的 cchost 包装脚本：`claude`、`grok` 只走 cchost；`codex` 走 cchost，`codex official` 用官方 ChatGPT 登录。
- cchost 管理默认目录 `~/.claude`、`~/.grok`，Claude 全局状态在 `~/.claude.json`；Codex 使用独立 cchost Profile。`fish/config.fish` 与包装脚本均清除 `CLAUDE_CONFIG_DIR`、`GROK_HOME`。
- `pi`、`agy` 直接运行 Homebrew 安装的命令并使用各自登录。
- `jq` 使用 macOS 自带的 `/usr/bin/jq`，供 `u` 解析 Claude 与 Antigravity CLI 的插件列表。

## 清单

### 配套 CLI 与应用

| 工具 | 安装 | 首次配置（本人执行） |
| --- | --- | --- |
| `aliyun-cli` | Brewfile；再 `aliyun plugin install --names agentloop` | `aliyun configure` |
| `tccli` | Brewfile | `tccli auth login` |
| `lark-cli` | `npm install -g --allow-scripts=@larksuite/cli @larksuite/cli` | 登录命令见 `lark-shared` skill |
| `thcli`（TokenHub） | `npm install -g tencent-tokenhub-cli` | `thcli auth login` |
| `bl`（百炼） | `npm install -g --allow-scripts=bailian-cli bailian-cli`（用 npm，不用 pnpm） | `bl auth login --console`，再 `bl auth status --output json` 确认 |
| `ego lite` | 从[官网](https://lite.ego.app/)下载 `ego lite.app` | 应用内完成首次引导，自动将 `ego-browser` 放进 `~/.local/bin` |
| `Rex` | 安装 `Rex Beta.app` | 打开一次应用，`rex` 命令随应用提供 |
| `agy-auth`（非官方） | `npm install -g @fikrilal/agy-auth` | 见下 |

**`agy-auth`（Antigravity CLI 多账号切换）**：已登录 `agy` 时运行 `agy-auth add --alias <别名>` 保存当前账号，`agy-auth login --via-agy --alias <别名>` 添加其他账号；切换执行 `agy-auth switch <别名> --target=cli` 后重启 `agy`。账号快照位于 `~/Library/Application Support/agy-auth`，其中 `encryption.key` 由本人另行备份。

### Skill

全部在共享目录，五个 Agent 共用。

| Skill | 来源与说明 |
| --- | --- |
| `show-me` | `humanlayer/skills`；仅手动调用（`/show-me`） |
| `answer-me-with-html` | 将回答渲染为 HTML 页面，需要 Node 20+；配置用 `/answer-me-with-html config`。上游只给 Claude Code 发插件，所以 Claude 用插件，其余 Agent 用这份 skill |
| `lark-*` | 飞书官方清单全部 skill，由 `__u_add_skill_families` 安装 |
| `alibabacloud-cli-guidance`、`alibabacloud-agentloop-*` | `aliyun/alibabacloud-aiops-skills`；装了 `aliyun` 时由 `__u_add_skill_families` 一并安装 |
| `thcli-*` | TokenHub skill，随 `thcli` 提供 |
| `bailian-*` | 百炼仓库全部 `bailian-*`，实体在 `~/.bailian/skills`，由 `bl skill init` 安装 |
| `tcapi` | 腾讯云 API，依赖 `tccli`；官方仅在 ClawHub 发布（GitHub 同名仓库为非官方翻译版），目录为 `@tencent-adm/tencentcloud-api-skill` |
| `ego-browser` | `ego lite` 首次引导时自动将 `~/.agents/skills/ego-browser` 链到应用内置 skill |
| `orca-cli`、`orca-computer-use`、`orchestration` | 随 `Orca.app` 提供，由应用写入共享目录并随应用更新 |
| `lh-eval` | LightHouser Eval 平台 CLI 的 skill，随 `lh-eval`（Homebrew `lighthouser-agent/tap`）提供，用 `lh-eval skill` 管理 |
| `rex` | 存根，内容按次从 `rex` 命令读取；`rex skill setup` 同时为 Claude Code、Codex 安装会话启动钩子 |
| `cchost` | 本人维护，源码在 iCloud Drive `Agent Skills/cchost`（不在本仓库、不由 `u` 更新） |

带 `disable-model-invocation: true` 的 skill（如 `show-me`）不出现在模型自动选择清单中，这不代表未加载。

### 插件

| 插件 | 安装范围 | 说明 |
| --- | --- | --- |
| `mattpocock` | 全部五个 Agent | 只装稳定版（`skills/engineering/`、`skills/productivity/`，27 个 skill），全部从作者仓库安装（`claude-plugins-official` 中的版本固定在较早提交） |
| `modern-web-guidance` | 全部五个 Agent | 现代 Web 平台最佳实践（Chrome/Edge/Firefox/MDN 维护，含 `modern-web-guidance`、`chrome-extensions` 两个 skill，需 Node 22+） |
| `answer-me-with-html` | 仅 Claude Code | Grok 通过兼容层加载这份插件；其余三个 Agent 用共享 skill |

### Pi 扩展

扩展装在 `~/.pi/agent/npm/`（Git 包在 `~/.pi/agent/git/`），条目在 `~/.pi/agent/settings.json` 的 `packages` 中，不带版本号。基础扩展的安装命令在 [new-machine.md](new-machine.md#3-安装插件)；`mattpocock`、`modern-web-guidance` 属于上面的插件。

| 包 | 作用 |
| --- | --- |
| `pi-btw` | `/btw <问题>`（别名 `/side`）开带工具的并行子会话，不打断主线程；`/btw:tangent` 不继承上下文，`/btw:ask` 只读，`/btw:inject` / `/btw:summarize` 注回主对话 |
| `pi-web-access` | 联网（`web_search`、`fetch_content`、`get_search_content`、`source_check`）；配置读 `~/.pi/agent/web-search.json`，缓存在 `~/.pi/agent/web-search-cache/` |
| `pi-subagents` | `subagent` 委派子会话，配 `bg_wait`、`contact_supervisor`、`subagent_supervisor`，附 `council-mode`、`pi-subagents` skill（用法见包内 `docs/` 与 `/subagents-guide`） |
| `@juicesharp/rpiv-ask-user-question` | `ask_user_question` 结构化选项弹窗（最多四题，支持自定义答案）；会带入 `@juicesharp/rpiv-config`（非独立条目） |
| `pi-open-tui` | 终端 UI 增强（头部信息、响应式 footer、带框编辑器、隐藏思考预览、耗时与速率统计、可选紧凑工具视图）；用 `/open-tui` 配置，保存在 `~/.pi/agent/open-tui.json` |

`@narumitw/pi-plan-mode` 不装：它默认拦截其他扩展工具，进入 `/plan` 后 `ask_user_question` 失效（除非在 `/plan tools` 中启用）。

## 部署步骤

前提：已完成 [new-machine.md](new-machine.md)，当前 Shell 是已加载 `fish/config.fish` 的 Fish。每一步满足完成标准再进入下一步。

### 1. 检查命令路由

**完成标准**：`command -v claude codex pi grok agy node jq` 每项有输出（装云平台工具的机器还有 `aliyun tccli`）；`claude`、`codex`、`grok` 分别为 `~/.local/bin/claude`、`~/.local/bin/codex`、`~/.local/bin/grok`；`set -q CLAUDE_CONFIG_DIR` 与 `set -q GROK_HOME` 均返回 1。

### 2. 安装配套 CLI 与应用

按「[配套 CLI 与应用](#配套-cli-与应用)」表的安装列执行，首次配置列交本人。

**完成标准**：`aliyun version`、`tccli --version`、`lark-cli --version`、`thcli --version`、`bl --version`、`agy-auth version` 均可运行；`aliyun plugin list` 含 `aliyun-cli-agentloop`；`command -v ego-browser rex` 有输出；本人已确认首次配置。

### 3. 安装 skill

`cchost` 的链接须等 iCloud 同步完成后再建。`__u_*` 函数的行为见「[同步与清理函数](#同步与清理函数)」。

```fish
npx skills add humanlayer/skills --skill show-me -g -a claude-code -a codex -a pi -y
# Claude 用 answer-me-with-html 插件，这份 skill 给其他四个 Agent
npx skills add QingYunA/answer-me-with-html -g -a codex -a pi -y
source ~/dotfiles/fish/functions/u.fish
__u_add_skill_families
thcli +connect --target ~/.agents/skills
__u_update_bailian_skills
npx clawhub --workdir ~/.agents --dir skills install @tencent-adm/tencentcloud-api-skill
rex skill setup
ln -s "$HOME/Library/Mobile Documents/com~apple~CloudDocs/Agent Skills/cchost" ~/.agents/skills/cchost
__u_prune_duplicate_skill_links
__u_sanitize_skills
__u_sync_skills
__u_sync_agy_skills
```

**完成标准**：

- 以上命令全部返回 0。
- `npx skills ls -g` 不含 mattpocock 与 `bailian-*`；`bl skill list` 中 `bailian-*` 均为 `installed`。
- `~/.agents/skills/@tencent-adm/tencentcloud-api-skill/.clawhub/origin.json` 的 `ownerHandle` 为 `tencent-adm`。
- `rex skill status` 中 Claude Code、Codex 的 skill 与 hook 均为 `current`。
- 共享目录中除 Claude 插件自带 skill 外，每个 skill 在 `~/.claude/skills` 都有同名有效链接，无坏链接。
- 私有目录符合「[skill 的位置](#skill-的位置)」：`~/.codex/skills`、`~/.pi/agent/skills`、`~/.grok/skills` 无与共享 skill 同名的链接（两处 Codex 例外除外）；`~/.gemini/config/skills` 只含嵌套 skill 的有效链接（无嵌套 skill 时可不存在）；`~/.gemini/skills`、`~/.gemini/antigravity-cli/skills` 不存在或无重复 skill。

### 4. 安装插件

```fish
# Claude Code
claude plugin marketplace add mattpocock/skills
claude plugin install mattpocock-skills@mattpocock
claude plugin marketplace add GoogleChrome/modern-web-guidance
claude plugin install modern-web-guidance@googlechrome
claude plugin marketplace add QingYunA/answer-me-with-html
claude plugin install answer-me-with-html@answer-me-with-html

# Codex
codex plugin marketplace add mattpocock/skills
codex plugin add mattpocock-skills@mattpocock
codex plugin marketplace add GoogleChrome/modern-web-guidance
codex plugin add modern-web-guidance@googlechrome

# Pi
pi install git:github.com/mattpocock/skills
pi install npm:modern-web-guidance

# Grok
grok plugin install mattpocock/skills --trust
grok plugin enable mattpocock-skills
grok plugin install https://github.com/GoogleChrome/modern-web-guidance --trust
grok plugin enable modern-web-guidance

# Antigravity CLI（自动转换 .claude-plugin/plugin.json，mattpocock 只装稳定 skill）
agy plugin install https://github.com/mattpocock/skills
agy plugin install https://github.com/GoogleChrome/modern-web-guidance
```

Pi 会递归发现整个 mattpocock 仓库，装完后把 `~/.pi/agent/settings.json` 中 `packages` 的对应条目改为：

```json
{
  "source": "git:github.com/mattpocock/skills",
  "skills": ["skills/engineering/*", "skills/productivity/*"]
}
```

**完成标准**：

- `claude plugin list` 的 user 作用域（不含 `@builtin`）只有 `mattpocock-skills`、`modern-web-guidance`、`answer-me-with-html`；`~/.claude/skills` 无这些插件自带 skill 的链接。
- `codex plugin list` 中 `mattpocock-skills@mattpocock`、`modern-web-guidance@googlechrome` 为 `installed, enabled`。
- `pi list` 含 `git:github.com/mattpocock/skills (filtered)`、`npm:modern-web-guidance`。
- `agy plugin list --json` 含 `mattpocock-skills`、`modern-web-guidance`，均为 `enabled: true`。
- `~/.claude/plugins/installed_plugins.json` 中 user 作用域插件的 `gitCommitSha` 等于 `~/.claude/plugins/marketplaces/<市场>` 的 `git rev-parse HEAD`；`mattpocock`、`modern-web-guidance` 的 `SKILL.md` 在五个 Agent 中无差异。

### 5. 配置 Grok

在 `~/.grok/config.toml` 中设置：

```toml
[skills]
# Bailian doc pages named skill.md, not real skills (macOS paths ignore case).
disabled = ["reference", "agent-store"]
ignore = ["~/.agents/skills/answer-me-with-html"]

[compat.claude]
hooks = false
```

- `disabled`：百炼 skill 含名为 `skill.md` 的文档页，macOS 路径不区分大小写，Grok 会把它们识别为 skill（其余 Agent 只认 `SKILL.md`）。
- `ignore`：Grok 已通过兼容层加载 Claude 的 `answer-me-with-html` 插件，忽略共享目录的同名 skill，只留一份。
- `hooks = false`：Grok 不支持 Claude 额度 Hook 中的 `async`；额度由 Grok 状态栏显示。
- 同名插件优先使用 Grok 自身的 user 作用域版本。

**完成标准**：在 Git 仓库外运行 `grok inspect`——Skills 列出共享目录全部 skill，`reference`、`agent-store` 为 `[disabled]`；Plugins 含 `mattpocock-skills`、`modern-web-guidance`（来自 `~/.grok/installed-plugins`）与 `answer-me-with-html`（来自 `~/.claude/plugins`），均为 `user`、`enabled`。

### 6. 收尾

重启 Claude Code、Codex、Grok、Antigravity CLI 会话（Antigravity CLI 可用 `/skills reload`）；在 Pi 中执行 `/reload`。Codex 的 Rex 会话启动钩子由本人在 `/hooks` 中信任。

**完成标准**：五个 Agent 都能看到清单中的 skill 和插件；钩子信任、登录、系统权限已由本人确认。

## 同步与清理函数

定义在 [fish/functions/u.fish](../fish/functions/u.fish)，部署与 `u` 更新共用。冲突（同名目录、指向别处的链接、坏链接）一律报错并返回失败、不覆盖，交本人确认。

- **`__u_add_skill_families`**：按上游 `--list` 重装飞书整组（有 `aliyun` 时含 `alibabacloud-cli-guidance` 与 AgentLoop 整组），以补齐新增 skill；输出仅在失败时显示。
- **`__u_update_bailian_skills`**：运行 `bl skill init` 重装全部 `bailian-*`（`bl skill update` 不修复本地改过的文件，所以用 `init`），再清理 `~/.gemini/skills` 与 `~/.gemini/antigravity-cli/skills` 中指向 `~/.bailian/skills` 的链接。
- **`__u_prune_duplicate_skill_links`**：在 `~/.pi/agent/skills`、`~/.grok/skills`、`~/.gemini/skills`、`~/.gemini/antigravity-cli/skills`、`~/.gemini/config/skills` 中删除与共享目录顶层 skill 同名的符号链接；实体目录与嵌套 skill 的链接保留，目录清空后一并删除。
- **`__u_sanitize_skills`**：扫描 `~/.agents/skills`、`~/.pi/agent/skills`、`~/.claude/skills` 中 `$HOME` 内的 `SKILL.md`（区分大小写、按真实路径去重，跳过 `$HOME` 外文件），用系统 `ruby` 将导致 YAML 解析失败或非字符串的 `description` 改为 JSON 引号串，并将超过 1024 UTF-16 码元的 `description` 截断加 `…`，消除 Pi 启动警告。
- **`__u_sync_skills`**：递归查找共享目录的 `SKILL.md`（含 `@tencent-adm/...` 等作用域目录），在 `~/.claude/skills` 建同名链接；已有正确链接不动，目标固定为默认目录，不受继承的 `CLAUDE_CONFIG_DIR` 影响。跳过并删除 user 作用域 Claude 插件自带 skill 的链接。
- **`__u_sync_agy_skills`**：跳过共享目录中直接含 `SKILL.md` 的顶层目录，在其他子目录递归查找 `SKILL.md` 并链到 `~/.gemini/config/skills`；无嵌套 skill 时不创建目标目录。与顶层 skill 同名也算冲突。
