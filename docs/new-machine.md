# 部署新机器

把本仓库部署到一台新的 macOS（Apple Silicon）机器。按顺序执行，每一步满足完成标准再进入下一步。

## 1. 安装软件

前提（本人完成）：Homebrew、Git、GitHub SSH 访问、Brewfile 中 Mac App Store 应用的账户登录。

```sh
git clone git@github.com:ANRlm/dotfiles.git ~/dotfiles
brew bundle --file=~/dotfiles/Brewfile
```

**完成标准**：`brew bundle check --file=~/dotfiles/Brewfile` 通过，或未通过条目已交本人确认。

## 2. 创建链接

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

## 3. 安装插件

Yazi 插件与 Pi 基础扩展（各扩展的作用见 [agent-tools.md](agent-tools.md#pi-扩展)）：

```fish
ya pkg install
pi install npm:pi-web-access
pi install npm:pi-subagents
pi install npm:pi-btw
pi install npm:@juicesharp/rpiv-ask-user-question
pi install npm:pi-open-tui
```

**完成标准**：以上命令全部返回 0。

## 4. 交给本人

- [git/config](../git/config) 写有个人姓名和邮箱，换人使用前修改。
- 设 Fish 为登录 Shell：确认 `command -v fish` 输出在 `/etc/shells` 中，再执行 `chsh -s (command -v fish)`。
- Pi 的模型、设置、凭证与会话不在仓库：在 Pi 中 `/login` 并设默认偏好。
- Antigravity CLI 的登录与设置在 `~/.gemini`，不在仓库：首次运行 `agy` 完成登录。

**完成标准**：本人确认以上事项已处理或不需要。

## 之后

Agent 的 skill、插件与配套 CLI 是选装项，本人要求时按 [agent-tools.md](agent-tools.md) 部署。
