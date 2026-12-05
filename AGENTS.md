# AGENTS.md

ANRlm 的 macOS（Apple Silicon）个人配置仓库。各目录通过符号链接部署到应用的配置位置，改仓库文件即改本机配置。

## 规则

- 仓库固定在 `~/dotfiles`，符号链接与 `u` 依赖这个路径。
- 仓库只放配置；凭证、会话、缓存、插件下载留在本机，由 `.gitignore` 排除。
- 配置文件按功能分组，分组标题沿用 [fish/config.fish](fish/config.fish) 的 `# ── 类别 ──…` 样式（Lua 用 `--`）。`fish/config.fish` 只保留分组标题，不写其他注释。
- 登录、密钥、系统授权、覆盖已有配置由本人执行：给出完整命令，等本人确认；凭据不经过 Agent。
- 改了行为就同步更新本文件对应小节。[README.md](README.md) 写给人看，只在目录、安装方式或常用命令变化时修改。
- 文档面向首次阅读的 Agent，只写当前配置、用途、操作与验收标准，不写沿革。
- 「部署 Agent 工具」只在本人要求时执行，不是每台机器都装。
- 每一步满足完成标准再进入下一步。

## 部署新机器

### 1. 安装软件

前提（本人完成）：Homebrew、Git、GitHub SSH 访问、Brewfile 中 Mac App Store 应用的账户登录。

```sh
git clone git@github.com:ANRlm/dotfiles.git ~/dotfiles
brew bundle --file=~/dotfiles/Brewfile
```

**完成标准**：`brew bundle check --file=~/dotfiles/Brewfile` 通过，或未通过条目已交本人确认。

### 2. 创建链接

在 Fish 中运行。目标位置已有配置时，先交本人确认再备份或移走。

```fish
mkdir -p ~/.config "$HOME/Library/Application Support/lazygit"
for dir in fish git helix mise starship yazi
    ln -s ~/dotfiles/$dir ~/.config/$dir
end
# zsh 只从 $HOME 读 .zshenv 和 .zshrc
ln -s ~/dotfiles/zsh/zshenv ~/.zshenv
ln -s ~/dotfiles/zsh/zshrc ~/.zshrc
# lazygit 只链接配置文件，其余状态留在默认位置
ln -s ~/dotfiles/lazygit/config.yml "$HOME/Library/Application Support/lazygit/config.yml"
```

**完成标准**：每个链接存在，`readlink` 指向 `~/dotfiles` 对应路径。

### 3. 安装插件

```fish
ya pkg install
pi install npm:pi-web-access
pi install npm:pi-subagents
pi install npm:pi-btw
pi install npm:@juicesharp/rpiv-ask-user-question
pi install npm:pi-open-tui
```

**完成标准**：以上命令全部返回 0。

### 4. 交给本人

- [git/config](git/config) 写有个人姓名和邮箱，换人使用前修改。
- 设 Fish 为登录 Shell：确认 `command -v fish` 输出在 `/etc/shells` 中，再执行 `chsh -s (command -v fish)`。
- Pi 的模型、设置、凭证与会话不在仓库：在 Pi 中 `/login` 并设默认偏好。
- Antigravity CLI 的登录与设置在 `~/.gemini`，不在仓库：首次运行 `agy` 完成登录。

**完成标准**：本人确认以上事项已处理或不需要。

## 部署 Agent 工具

为 Claude Code、Codex、Pi、Grok、Antigravity CLI（`agy`）部署 skill、插件与配套 CLI。前提：已完成「部署新机器」，当前 Shell 是已加载 `fish/config.fish` 的 Fish。

**按机器选装**：云平台工具——阿里云（`aliyun-cli`、AgentLoop）、腾讯云（`tccli`、`tcapi`）、TokenHub（`thcli`）、百炼（`bl`）与 `ego lite`——只在开发机部署，执行前先确认本机是否需要。不装的机器跳过它们的安装命令、skill、Grok `[skills].disabled` 与对应完成标准；`u` 按对应 CLI 是否存在跳过，不会自动补装。

### 约定

skill 统一放在共享目录 `~/.agents/skills`：

| Agent | 读取方式 | 注意 |
| --- | --- | --- |
| Codex、Pi、Grok | 直接读共享目录 | 不在 `~/.codex/skills`、`~/.pi/agent/skills`、`~/.grok/skills` 建指向共享目录的链接，避免重复加载。Grok 同时通过 Claude 兼容层读取 `~/.claude` 中的 skill、插件、Hook 与 MCP |
| Antigravity CLI | 直接读共享目录（一层） | 不往 `~/.gemini/config/skills`、`~/.gemini/skills`、`~/.gemini/antigravity-cli/skills` 建顶层 skill 链接或复制文件，不用 `npx skills add -a antigravity-cli`。二层及以上嵌套 skill（如 `@tencent-adm/tencentcloud-api-skill`）由 `__u_sync_agy_skills` 链到 `~/.gemini/config/skills` |
| Claude Code | 读取 `~/.claude/skills` | 由 `__u_sync_skills` 补齐指向共享目录的链接；同步目标固定为默认目录 |

- **一致性与来源**：五个 Agent 的 skill 与插件内容、版本保持一致；skill 范围按上游官方清单，不另行增删；按上游推荐方式安装，且必须能由 `u` 更新。上游有插件装插件；只发 skill 的用 `npx skills add <来源> -g -a claude-code -a codex -a pi -y`（写入共享目录、给 Claude 建链接、记入 `~/.agents/.skill-lock.json`）。
- **单份原则**：插件自带的 skill 不放进共享目录；Pi、Grok、Antigravity CLI 用各自的包或插件装同一份；`__u_sync_skills` 跳过 Claude 插件自带 skill；Codex 和 Pi 按真实路径去重。
- **路由与目录**：`claude`、`codex`、`grok` 解析到 `~/.local/bin` 中的 cchost 包装脚本（`claude`、`grok` 只走 cchost；`codex` 走 cchost，`codex official` 用官方 ChatGPT 登录）。cchost 管理默认目录 `~/.claude`、`~/.grok`，Claude 全局状态在 `~/.claude.json`；Codex 使用独立 cchost Profile。`fish/config.fish` 与包装脚本均清除 `CLAUDE_CONFIG_DIR`、`GROK_HOME`。`pi`、`agy` 直接运行 Homebrew 安装的命令并使用各自登录。
- **依赖**：`jq` 使用 macOS 自带的 `/usr/bin/jq`，供 `u` 解析 Claude 与 Antigravity CLI 的插件列表。

**完成标准**：`command -v claude codex pi grok agy node jq` 每项有输出（装了云平台工具的机器还有 `aliyun tccli`）；`claude`、`codex`、`grok` 分别为 `~/.local/bin/claude`、`~/.local/bin/codex`、`~/.local/bin/grok`；`set -q CLAUDE_CONFIG_DIR` 与 `set -q GROK_HOME` 均返回 1。

### A1. 命令行工具与应用

| 工具 | 安装 | 首次配置（本人执行） |
| --- | --- | --- |
| `aliyun-cli` | Brewfile；再 `aliyun plugin install --names agentloop` | `aliyun configure` |
| `tccli` | Brewfile | `tccli auth login` |
| `lark-cli` | `npm install -g --allow-scripts=@larksuite/cli @larksuite/cli` | 登录命令见 `lark-shared` skill |
| `thcli`（TokenHub） | `npm install -g tencent-tokenhub-cli` | `thcli auth login` |
| `bl`（百炼） | `npm install -g --allow-scripts=bailian-cli bailian-cli`（不用 pnpm） | `bl auth login --console`，再 `bl auth status --output json` 确认 |
| `ego lite` | 从[官网](https://lite.ego.app/)下载 `ego lite.app` | 应用内完成首次引导，自动将 `ego-browser` 放进 `~/.local/bin` |
| `Rex` | 安装 `Rex Beta.app` | 打开一次应用，`rex` 命令随应用提供 |
| `agy-auth`（非官方） | `npm install -g @fikrilal/agy-auth` | 见下方说明 |

- **`agy-auth`（Antigravity CLI 多账号切换）**：已登录 `agy` 时运行 `agy-auth add --alias <别名>` 保存当前账号，`agy-auth login --via-agy --alias <别名>` 添加其他账号；切换执行 `agy-auth switch <别名> --target=cli` 后重启 `agy`。账号快照位于 `~/Library/Application Support/agy-auth`，其中 `encryption.key` 由本人另行备份。

**完成标准**：`aliyun version`、`tccli --version`、`lark-cli --version`、`thcli --version`、`bl --version`、`agy-auth version` 均可运行；`aliyun plugin list` 含 `aliyun-cli-agentloop`；`command -v ego-browser rex` 有输出；本人已确认首次配置。

### A2. Skill

```fish
npx skills add humanlayer/skills --skill show-me -g -a claude-code -a codex -a pi -y
# Claude 用 answer-me-with-html 插件（A3），这份 skill 给其他四个 Agent
npx skills add QingYunA/answer-me-with-html -g -a codex -a pi -y
source ~/dotfiles/fish/functions/u.fish
__u_add_skill_families
thcli +connect --target ~/.agents/skills
__u_update_bailian_skills
npx clawhub --workdir ~/.agents --dir skills install @tencent-adm/tencentcloud-api-skill
rex skill setup
ln -s "$HOME/Library/Mobile Documents/com~apple~CloudDocs/Agent Skills/cchost" ~/.agents/skills/cchost
__u_sanitize_skills
__u_sync_skills
__u_sync_agy_skills
```

| Skill / 来源 | 说明 |
| --- | --- |
| `show-me` | 仅手动调用（`/show-me`） |
| `answer-me-with-html` | 将回答渲染为 HTML 页面，需要 Node 20+；配置用 `/answer-me-with-html config` |
| `__u_add_skill_families` | 飞书官方清单全部 skill；装了 `aliyun` 时一并装 `aliyun/alibabacloud-aiops-skills` 的 `alibabacloud-cli-guidance` 与全部 `alibabacloud-agentloop-*` |
| `thcli-*` | TokenHub skill，随 `thcli` 提供 |
| `bailian-*` | 百炼仓库全部 `bailian-*`，实体在 `~/.bailian/skills`；`__u_update_bailian_skills` 在 `bl skill init` 后清理 `~/.gemini/skills` 与 `~/.gemini/antigravity-cli/skills` 的重复链接 |
| `tcapi` | 腾讯云 API，依赖 `tccli`；官方仅在 ClawHub 发布（GitHub 同名仓库为非官方翻译版） |
| `ego-browser` | `ego lite` 首次引导时自动将 `~/.agents/skills/ego-browser` 链到应用内置 skill |
| `cchost` | 本人维护，源码在 iCloud Drive `Agent Skills/cchost`（不在本仓库、不由 `u` 更新）；建链接前须等待 iCloud 同步完成 |
| `rex` | 存根，内容按次从 `rex` 命令读取；`rex skill setup` 同时为 Claude Code、Codex 安装会话启动钩子（Codex 钩子由本人在 `/hooks` 信任） |

**同步与清理函数**（定义在 [fish/functions/u.fish](fish/functions/u.fish)）：

- **`__u_sync_skills`**：递归查找共享目录的 `SKILL.md`（含 `@tencent-adm/...` 等作用域目录），在 `~/.claude/skills` 建同名链接（已有正确链接不动，不受继承的 `CLAUDE_CONFIG_DIR` 影响）。跳过并删除 user 作用域 Claude 插件自带 skill 的链接；跳过 FirstMate 管理的 `no-mistakes`。遇到同名目录、指向别处的链接或坏链接时报错并返回失败，不覆盖，冲突交本人确认。
- **`__u_sync_agy_skills`**：跳过共享目录中直接含 `SKILL.md` 的顶层目录，在其他子目录递归查找 `SKILL.md` 并链到 `~/.gemini/config/skills`；无嵌套 skill 时不创建目标目录。遇到与顶层 skill 同名、同名目录、指向别处的链接或坏链接时报错并返回失败，冲突交本人确认。
- **`__u_sanitize_skills`**：扫描 `~/.agents/skills`、`~/.pi/agent/skills`、`~/.claude/skills` 中 `$HOME` 内的 `SKILL.md`（区分大小写、按真实路径去重，跳过 `$HOME` 外文件与 `no-mistakes`），用系统 `ruby` 将导致 YAML 解析失败或非字符串的 `description` 改为 JSON 引号串，并将超过 1024 UTF-16 码元的 `description` 截断加 `…`，消除 Pi 启动警告。

**Grok 排除百炼文档页**：百炼 skill 含名为 `skill.md` 的文档页，macOS 路径不区分大小写，Grok 会误将其识别为 skill（其余 Agent 只认 `SKILL.md`）。在 `~/.grok/config.toml` 添加：

```toml
[skills]
# Bailian doc pages named skill.md, not real skills (macOS paths ignore case).
disabled = ["reference", "agent-store"]
```

**完成标准**：

- 以上命令全部返回 0。
- `npx skills ls -g` 不含 mattpocock 与 `bailian-*`；`bl skill list` 中 `bailian-*` 均为 `installed`。
- `~/.agents/skills/@tencent-adm/tencentcloud-api-skill/.clawhub/origin.json` 的 `ownerHandle` 为 `tencent-adm`。
- `rex skill status` 中 Claude Code、Codex 的 skill 与 hook 均为 `current`。
- 共享目录中除 Claude 插件自带 skill 外，每个 skill 在 `~/.claude/skills` 都有同名有效链接，无坏链接。
- `~/.codex/skills`、`~/.pi/agent/skills`、`~/.grok/skills` 无指向 `~/.agents/skills` 的链接（Codex 的 `.system/` 与 `bl` 指向 `~/.bailian/skills` 的链接除外）。
- `~/.gemini/config/skills` 只含嵌套 skill 的有效链接（无嵌套 skill 时可不存在），无顶层共享 skill 的链接或副本；`~/.gemini/skills`、`~/.gemini/antigravity-cli/skills` 不存在或无重复 skill。
- 在 Git 仓库外运行 `grok inspect`：Skills 列出共享目录全部 skill，`reference`、`agent-store` 为 `[disabled]`。

### A3. 插件

| 插件 | 安装范围 | 说明 |
| --- | --- | --- |
| `ponytail` | 全部五个 Agent | 常驻模式依赖会话启动钩子或 Pi 扩展，必须装插件而非 `npx skills add` |
| `mattpocock` | 全部五个 Agent | 只装稳定版（`skills/engineering/`、`skills/productivity/`），全部从作者仓库安装（不用 `claude-plugins-official` 中固定在较早提交的版本） |
| `modern-web-guidance` | 全部五个 Agent | 现代 Web 平台最佳实践（Chrome/Edge/Firefox/MDN 维护，含 `modern-web-guidance`、`chrome-extensions` 两个 skill，需 Node 22+） |
| `answer-me-with-html` | 仅 Claude Code | Grok 通过兼容层加载，无需独立安装；其他三个 Agent 用 A2 的共享 skill |

**按 Agent 安装**：

```fish
# Claude Code
claude plugin marketplace add DietrichGebert/ponytail
claude plugin install ponytail@ponytail
claude plugin marketplace add mattpocock/skills
claude plugin install mattpocock-skills@mattpocock
claude plugin marketplace add GoogleChrome/modern-web-guidance
claude plugin install modern-web-guidance@googlechrome
claude plugin marketplace add QingYunA/answer-me-with-html
claude plugin install answer-me-with-html@answer-me-with-html

# Codex
codex plugin marketplace add DietrichGebert/ponytail
codex plugin add ponytail@ponytail
codex plugin marketplace add mattpocock/skills
codex plugin add mattpocock-skills@mattpocock
codex plugin marketplace add GoogleChrome/modern-web-guidance
codex plugin add modern-web-guidance@googlechrome

# Pi
pi install npm:@dietrichgebert/ponytail
pi install git:github.com/mattpocock/skills
pi install npm:modern-web-guidance

# Grok
grok plugin install DietrichGebert/ponytail --trust
grok plugin enable ponytail
grok plugin install mattpocock/skills --trust
grok plugin enable mattpocock-skills
grok plugin install https://github.com/GoogleChrome/modern-web-guidance --trust
grok plugin enable modern-web-guidance

# Antigravity CLI
agy plugin install https://github.com/DietrichGebert/ponytail
agy plugin install https://github.com/mattpocock/skills
agy plugin install https://github.com/GoogleChrome/modern-web-guidance
```

**补充配置与说明**：

- **`ponytail`**：Codex 安装后由本人在 `/hooks` 中信任钩子并新开会话。Grok 钩子不支持注入指令，Antigravity 尚无上游钩子或 `rules/AGENTS.md`，因此在这两者中不常驻，靠模型调用或手动 `/ponytail`。`fish/config.fish` 设 `PONYTAIL_HIDE_STATUS=1` 隐藏 Pi 状态条（规则照常生效，`/ponytail status` 查级别，改后重开 Pi）。
- **`mattpocock`**：`agy plugin install` 会自动转换 `.claude-plugin/plugin.json` 并只装 27 个稳定 skill。Pi 会递归发现整个仓库，须把 `~/.pi/agent/settings.json` 中 `packages` 对应条目改为：

  ```json
  {
    "source": "git:github.com/mattpocock/skills",
    "skills": ["skills/engineering/*", "skills/productivity/*"]
  }
  ```

- **Grok 兼容层配置**：同名插件优先使用 Grok 自身的 user 作用域版本。在 `~/.grok/config.toml` 中配置忽略共享目录的 `answer-me-with-html`（只加载插件提供的同名 skill），并关闭 Claude 兼容钩子（Grok 不支持 Claude 额度 Hook 中的 `async`，额度由 Grok 状态栏显示）：

  ```toml
  [skills]
  ignore = ["~/.agents/skills/answer-me-with-html"]

  [compat.claude]
  hooks = false
  ```

**完成标准**：

- `claude plugin list` 的 user 作用域（不含 `@builtin`）只有 `ponytail`、`mattpocock-skills`、`modern-web-guidance`、`answer-me-with-html`；`~/.claude/skills` 无这些插件自带 skill 的链接。
- `codex plugin list` 中 `ponytail@ponytail`、`mattpocock-skills@mattpocock`、`modern-web-guidance@googlechrome` 为 `installed, enabled`。
- `pi list` 含 `npm:@dietrichgebert/ponytail`、`git:github.com/mattpocock/skills (filtered)`、`npm:modern-web-guidance`。
- `agy plugin list --json` 含 `ponytail`、`mattpocock-skills`、`modern-web-guidance`，均为 `enabled: true`。
- `~/.claude/plugins/installed_plugins.json` 中 user 作用域插件的 `gitCommitSha` 等于 `~/.claude/plugins/marketplaces/<市场>` 的 `git rev-parse HEAD`；`ponytail`、`mattpocock`、`modern-web-guidance` 的 `SKILL.md` 在五个 Agent 中无差异。
- 在 Git 仓库外运行 `grok inspect`：Plugins 含 `ponytail`、`mattpocock-skills`、`modern-web-guidance`（来自 `~/.grok/installed-plugins`）与 `answer-me-with-html`（来自 `~/.claude/plugins`），均为 `user`、`enabled`。

### A4. 收尾

重启 Claude Code、Codex、Grok、Antigravity CLI 会话（Antigravity CLI 可用 `/skills reload`）；在 Pi 中执行 `/reload`。带 `disable-model-invocation: true` 的 skill（如 `show-me`）不会出现在模型自动选择清单中，不代表未加载。

**完成标准**：五个 Agent 都能看到上述 skill 和插件；钩子信任、登录、系统权限已由本人确认。

## 配置与工具说明

### Shell 与 Node

- **Fish 配置**：缩写与函数在 [fish/config.fish](fish/config.fish) 与 [fish/functions/](fish/functions/)。PATH 在 `fish/config.fish` 顶部设定，对所有 Fish Shell 生效，`~/.local/bin` 在最前，确保 cchost 包装脚本优先于 Homebrew 同名命令。
- **遥测关闭**：`fish/config.fish` 与 [zsh/zshenv](zsh/zshenv) 统一导出 `HOMEBREW_NO_ANALYTICS=1`、`DO_NOT_TRACK=1`、`DISABLE_TELEMETRY=1`、`DISABLE_ERROR_REPORTING=1`（覆盖 Homebrew、`modern-web-guidance`、`bl`、`npx skills`、`bun`、Claude Code、Grok 等）。本机各工具同时在各自配置中关闭遥测：`brew analytics off`、`gh config set telemetry disabled`、`~/.codex/config.toml`（`[analytics]` / `[feedback]`）、`~/.grok/config.toml`（`[features].telemetry` / `[telemetry].trace_upload` / `[diagnostics].error_reporting`）、`~/.bailian/config.json`（`telemetry: false`）。
- **1Password 服务账号**：`fish/config.fish` 的 Agents 节与 [zsh/zshenv](zsh/zshenv) 在检测到 `CLAUDECODE`、`CODEX_THREAD_ID` 或 `ANTIGRAVITY_AGENT` 时，从钥匙串读取 `op-service-account` 导出为 `OP_SERVICE_ACCOUNT_TOKEN`；本人交互 Shell 不导出，`op` 走 App 集成。
- **Node / npm / pnpm / mise**：全局 Node、npm、pnpm 来自 Homebrew；npm 随 Homebrew `node` 升级，`u` 不单独更新它；pnpm 版本跟随 `package.json` 的 `packageManager`。交互式 Shell 中 `mise` 按项目的 `.node-version` / `.nvmrc` 切换 Node，缺版本时在项目目录运行 `mise install`。[mise/config.toml](mise/config.toml) 设 `activate_shims = false`，shims 不进 PATH（避免在临时 `HOME` 测试下触发未信任配置报错）。

### 终端工具

- **Helix**：复制写入系统剪贴板。普通模式 `h`/`l` 停在行首/行尾不跨行；通过命令组合实现，多光标时只保留一个光标（`h` 留最下，`l` 留最上），多光标移动用 `←`/`→`。
- **Starship**：官方 `nerd-font-symbols` 预设，可用 `starship preset nerd-font-symbols` 重新生成；终端须使用 Nerd Font（Brewfile 含 JetBrains Mono、Meslo Nerd Font）。
- **Git**：全局忽略 `.env`、`.env.*`、`*.key`、`*.pem` 等凭证文件，放行 `.env.example`、`.env.template`。
- **lazygit**：不读 `core.pager`，Delta 在 [lazygit/config.yml](lazygit/config.yml) 单独配置。Diff 视图关闭自动换行，避免续行从第 0 列覆盖 Delta 行号栏。

### fm-todos

[fm-todos/](fm-todos/) 是 FirstMate（`~/firstmate`）的只读终端看板（Go + Bubble Tea），按需在装了 FirstMate 的机器上构建。编译产物 `fm-todos/fm-todos` 由 `.gitignore` 排除，通过 `~/.local/bin/fm-todos` 暴露：

```sh
cd ~/dotfiles/fm-todos && mise exec go -- go build -ldflags="-s -w" -o fm-todos .
ln -sfn ~/dotfiles/fm-todos/fm-todos ~/.local/bin/fm-todos
```

- **视图与架构图**：宽屏展示 2D 拓扑架构图与右侧详情面板，窄屏自动切为竖屏分组清单（`m` 手动切换）。所有未结束任务直接展示（含待合并、待收尾），每个 Second Mate 占一列；First Mate 直属任务不算 Second Mate，有 Second Mate 时按组织架构图「助理位」排在主干两侧（位于 Second Mate 行上方），无 Second Mate 时按网格展开在 First Mate 下方。标题栏显示「待你处理 / 进行中 / 排期」计数与「N前更新」；连线和卡片边框与背景对比度 ≥ 3:1；每组末尾有「排期 N 项」块；同列阻塞依赖用紫色虚线括出，跨列依赖在卡片上以「⛓ 等」标注。
- **按键**：`?` 查看全部快捷键，底栏只显示当前节点可用操作；与 yazi 共有的操作兼容 yazi 键位（`Tab` 开关详情、`J`/`K` 滚动详情、`f` 过滤、`[`/`]` 切换清单分组标签），不新增原本没有的操作。`Enter` 开关详情（打开时 `j`/`k` 移动选中、详情跟随）；`f`/`/` 实时过滤（匹配 ID、标题、仓库、状态、agent，空格分多词，`Esc` 清除）；`o` 打开 PR 或报告；`y` 复制 PR 链接、报告路径或 ID（`pbcopy`）；`t` 跳到任务所在终端，按 meta 的 `backend` 调用 `rex`（先 `session.select` 切 Rex App 再 `focus`）、`herdr tab focus` 或 `tmux switch-client` / `select-window`。
- **刷新与完成判定**：通过 `fsnotify` 监听本地 home 的 `data/`、`state/`（变化后约 0.3 秒刷新），辅以 15 秒心跳兜底（覆盖远端 home 与超时检测）。读取失败、FirstMate 未运行、心跳滞后或数据超 5 分钟未刷新时，标题下分隔线变为黄色告警条。完成状态以 backlog 为准：backlog 中已落地（如 `[x] … (merged …)`）的任务及 PR 不会作为「待合并」出现在 Captain 待办里（FirstMate PR 台账依赖缓存观测，外部合并后可能有延迟）。
- **参数**：`--version` 输出构建时 Go 写入的 git 提交号（`-dirty` 表示有未提交改动）；`--theme auto|dark|light` 覆盖终端背景色检测。
- **代码职责**：`model.go`（类型）、`source.go`（读 FirstMate 文件）、`classify.go`（任务状态与 `Badge*` 徽章常量，比较徽章统一用常量）、`topology.go`（组装拓扑）、`layout.go` / `canvas.go`（架构图布局与绘制）、`list_view.go`、`inspector.go`、`ui.go`、`filter.go`、`actions.go`、`watch.go`。

### Pi

扩展装在 `~/.pi/agent/npm/`（Git 包在 `~/.pi/agent/git/`），条目在 `~/.pi/agent/settings.json` 的 `packages` 中，不带版本号。`ponytail`、`mattpocock`、`modern-web-guidance` 见 A3。

| 包 | 作用 |
| --- | --- |
| `pi-btw` | `/btw <问题>`（别名 `/side`）开带工具的并行子会话，不打断主线程；`/btw:tangent` 不继承上下文，`/btw:ask` 只读，`/btw:inject` / `/btw:summarize` 注回主对话 |
| `pi-web-access` | 联网（`web_search`、`fetch_content`、`get_search_content`、`source_check`）；配置读 `~/.pi/agent/web-search.json`，缓存在 `~/.pi/agent/web-search-cache/` |
| `pi-subagents` | `subagent` 委派子会话，配 `bg_wait`、`contact_supervisor`、`subagent_supervisor`，附 `council-mode`、`pi-subagents` skill（用法见包内 `docs/` 与 `/subagents-guide`） |
| `@juicesharp/rpiv-ask-user-question` | `ask_user_question` 结构化选项弹窗（最多四题，支持自定义答案）；会带入 `@juicesharp/rpiv-config`（非独立条目） |
| `pi-open-tui` | 终端 UI 增强（头部信息、响应式 footer、带框编辑器、隐藏思考预览、耗时与速率统计、可选紧凑工具视图）；用 `/open-tui` 配置，保存在 `~/.pi/agent/open-tui.json` |

- 不用 `@narumitw/pi-plan-mode`：默认拦截其他扩展工具，进入 `/plan` 后 `ask_user_question` 失效（除非在 `/plan tools` 中启用）。

## 更新

`u`（[fish/functions/u.fish](fish/functions/u.fish)）按以下顺序执行；本机缺失的工具自动跳过，单步失败不中断、结束时返回失败；不拉取本仓库。

1. **Homebrew**：更新、`brew upgrade --greedy --no-ask`（含自更新 cask 及 `aliyun-cli`、`tccli`、`antigravity-cli`）、清理，并将新装条目追加到 [Brewfile](Brewfile)。
2. **Node**：更新除 `npm` 外的全局包（放行 `@larksuite/cli` 下载二进制与 `bailian-cli` 下载 Wiki 数据的安装脚本，应对 npm 12 默认拦截），清理 pnpm store，在 `$HOME` 下升级全局 mise 工具（不改项目精确版本）。
3. **Agent skill 与插件**（`~/.agents/skills` 不存在时跳过 1–7、`__u_sync_skills`、`__u_sync_agy_skills`）：
   1. `__u_update_skills`：`npx skills update -g -y`，并删除上报为上游已移除的 skill。
   2. `__u_add_skill_families`：按 `--list` 重装飞书整组（有 `aliyun` 时含 AgentLoop 整组）以补齐新增 skill；输出仅在失败时显示。
   3. `npx clawhub … update --all --force`：有 `tccli` 时更新 `tcapi`，覆盖本地改动。
   4. `thcli +connect --target ~/.agents/skills`
   5. `__u_update_bailian_skills`：跑 `bl skill init` 重装全部 `bailian-*` 并清重复链接（`bl skill update` 不修复本地改过的文件，不用）。
   6. `rex skill setup`：刷新 Rex skill 存根与钩子。
   7. `__u_sanitize_skills`：修正 `$HOME` 内 `SKILL.md` 的 `description`（详见 A2）。
   8. `aliyun plugin update`：更新 aliyun-cli 全部插件（含 AgentLoop）。
   9. `__u_sync_skills`，再更新 Claude 插件市场与插件：user 作用域直接更新，project/local 作用域进入对应目录更新（目录不存在则跳过）。因 `claude plugin update` 只比对版本号，user 作用域插件的 `gitCommitSha` 落后于市场 checkout 时自动卸载重装（仅限市场内相对路径插件）。
   10. `codex plugin marketplace upgrade`
   11. `pi update --extensions`：更新 `~/.pi/agent/settings.json` 全部 Pi 包。
   12. `grok plugin update`
   13. `__u_sync_agy_skills`，再检查 `agy plugin list --json` 中含 `.git` 与 `origin` 的插件：用 `git ls-remote` 比对远端 `HEAD`，落后时重跑 `agy plugin install <origin_url>`（重做清单转换并保留启用态）；无 `origin` 的 Marketplace 插件跳过。
4. **Python / uv**：升级全部 `uv` 工具并清理缓存。
5. **Mac App Store**：`mas update`。
6. **Yazi & Mole**：升级 Yazi 插件（最多重试三次），最后运行 `mo clean` 清理。

**例外与 Brewfile 规则**：

- **不经 `u` 更新**：`ego lite` 和 `Rex` 随应用版本更新（`ego-browser upgrade` 可能弹窗重启浏览器，不放进 `u`）；`no-mistakes` 由 FirstMate 自带脚本维护，`u` 不更新也不同步。
- **Brewfile**：全量清单，按 `tap`、`brew`、`cask`、`mas` 分组，本机可只装一部分。`u` 只把新条目追加到同类末尾，从不删除，也不记录 npm 全局包；卸载软件后需手动删除对应行。

## 测试

改了 `u.fish` 就运行（全部离线，仅用临时目录与 mock）：

```sh
fish --no-config --no-execute fish/functions/u.fish
python3 fish/tests/runtime.test.py
python3 fish/tests/sync-skills.test.py
```

改了 `fm-todos` 就运行（需要 `~/firstmate` 与 `mise` 中的 Go）：

```sh
cd ~/dotfiles/fm-todos && mise exec go -- go test ./... && python3 test_panel.py
```
