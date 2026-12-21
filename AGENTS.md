# AGENTS.md

ANRlm 的 macOS（Apple Silicon）个人配置仓库。各目录通过符号链接部署到应用的配置位置，改仓库文件即改本机配置。

## 规则

- 仓库固定在 `~/dotfiles`，符号链接与 `u` 依赖这个路径。
- 仓库只放配置；凭证、会话、缓存、插件下载留在本机，由 `.gitignore` 排除。
- 登录、密钥、系统授权、覆盖已有配置由本人执行：给出完整命令，等本人确认；凭据不经过 Agent。
- 配置文件按功能分组，分组标题沿用 [fish/config.fish](fish/config.fish) 的 `# ── 类别 ──…` 样式（Lua 用 `--`）。`fish/config.fish` 的注释只有分组标题。
- 按步骤执行的文档，每一步满足完成标准再进入下一步。
- 改了 [fish/functions/u.fish](fish/functions/u.fish)、[fish/config.fish](fish/config.fish) 或 [zsh/zshenv](zsh/zshenv) 就运行「测试」。

## 文档

按任务读对应文档；下表之外的事只需要本文件。

| 任务 | 文档 |
| --- | --- |
| 在新机器上部署本仓库 | [docs/new-machine.md](docs/new-machine.md) |
| 安装、增删、排查四个 Agent（Claude Code、Codex、Pi、Antigravity CLI）的 skill、插件、MCP Server、全局规则、配套 CLI 或 Pi 扩展 | [docs/agent-tools.md](docs/agent-tools.md) |
| 改 `u`、排查更新失败、增删 Brewfile 条目 | [docs/update.md](docs/update.md) |

维护文档时：

- 改了行为就同步更新对应文档。
- 每条事实只写在一处，别处用链接指过去。
- 面向首次阅读的 Agent，只写当前状态：配置、用途、操作、完成标准。变更历史留在 git 提交信息里。
- [README.md](README.md) 写给人看，只在目录、安装方式或常用命令变化时修改。

## 配置要点

配置文件里看不出来的原因与约束。改对应配置前先读。

### Shell 与 Node

- **Fish / Zsh**：Fish 缩写与函数在 [fish/config.fish](fish/config.fish) 与 [fish/functions/](fish/functions/)。PATH 在 `fish/config.fish` 顶部设定，对所有 Fish Shell 生效，`~/.local/bin` 在最前（[zsh/zshrc](zsh/zshrc) 同样将 `~/.local/bin` 置顶），确保 cchost 包装脚本优先于 Homebrew 同名命令。[fish/conf.d/mise.fish](fish/conf.d/mise.fish) 设 `MISE_FISH_AUTO_ACTIVATE 0`，跳过 Homebrew 提前激活，让 `fish/config.fish` 在 `brew shellenv` 重排 PATH 后再激活 `mise`。
- **遥测关闭**：`fish/config.fish` 与 [zsh/zshenv](zsh/zshenv) 统一导出 `HOMEBREW_NO_ANALYTICS=1`、`DO_NOT_TRACK=1`、`DISABLE_TELEMETRY=1`、`DISABLE_ERROR_REPORTING=1`（覆盖 Homebrew、`bl`、`npx skills`、`bun`、Claude Code 等）。本机各工具同时在各自配置中关闭遥测：`brew analytics off`、`gh config set telemetry disabled`、`~/.codex/config.toml`（`[analytics]` / `[feedback]`）、`~/.pi/agent/settings.json`（`enableInstallTelemetry: false`）、`~/.bailian/config.json`（`telemetry: false`）。
- **1Password 服务账号**：`fish/config.fish` 的 Agents 节与 [zsh/zshenv](zsh/zshenv) 在检测到 `CLAUDECODE`、`CODEX_THREAD_ID` 或 `ANTIGRAVITY_AGENT` 时，从钥匙串读取 `op-service-account` 导出为 `OP_SERVICE_ACCOUNT_TOKEN`；本人交互 Shell 不导出，`op` 走 App 集成。
- **Node / npm / pnpm / mise**：全局 Node、npm、pnpm 来自 Homebrew；npm 随 Homebrew `node` 升级；pnpm 版本跟随 `package.json` 的 `packageManager`。交互式 Shell 中 `mise` 按项目的 `.node-version` / `.nvmrc` 切换 Node，缺版本时在项目目录运行 `mise install`。[mise/config.toml](mise/config.toml) 设 `activate_shims = false`，shims 不进 PATH（避免在临时 `HOME` 测试下触发未信任配置报错）。

### 终端工具

- **Helix**：复制写入系统剪贴板。普通模式 `h`/`l` 停在行首/行尾不跨行；通过命令组合实现，多光标时只保留一个光标（`h` 留最下，`l` 留最上），多光标移动用 `←`/`→`。
- **Starship**：基于官方 `plain-text-symbols` 预设（纯 ASCII 文本符号，不依赖 Nerd Font），可用 `starship preset plain-text-symbols` 重新生成。
- **Git**：全局忽略 `.env`、`.env.*`、`*.key`、`*.pem` 等凭证文件，放行 `.env.example`、`.env.template`。
- **lazygit**：不读 `core.pager`，Delta 在 [lazygit/config.yml](lazygit/config.yml) 单独配置。Diff 视图关闭自动换行，避免续行从第 0 列覆盖 Delta 行号栏。

## 测试

全部离线，仅用临时目录与 mock：

```sh
fish --no-config --no-execute fish/functions/u.fish
python3 fish/tests/runtime.test.py
python3 fish/tests/sync-skills.test.py
```

**完成标准**：语法检查无输出，两个测试文件均以 `OK` 结束。
