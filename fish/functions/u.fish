function __u_section
    set_color --bold cyan
    echo ""
    echo "══ $argv ══"
    set_color normal
end

function __u_ok
    set_color green
    echo "  ✓ $argv"
    set_color normal
end

function __u_retry --argument-names max_attempts
    set -e argv[1]
    set -l attempt 1

    while true
        $argv
        set -l status_code $status
        if test $status_code -eq 0; or test $attempt -ge $max_attempts
            return $status_code
        end

        set_color yellow
        echo "  ↻ Retrying update ($attempt/$max_attempts)"
        set_color normal
        sleep 2
        set attempt (math $attempt + 1)
    end
end

function __u_run --no-scope-shadowing --argument-names label
    set -e argv[1]
    $argv
    set -l status_code $status
    if test $status_code -eq 0
        __u_ok "$label"
    else
        set_color red
        echo "  ✗ $label (exit $status_code)"
        set_color normal
        set __u_failures (math $__u_failures + 1)
    end
    return $status_code
end

# Show a noisy command's output only when it fails.
function __u_quiet
    set -l log (mktemp -t u-quiet); or return
    $argv >$log 2>&1
    set -l status_code $status
    test $status_code -eq 0; or cat $log
    rm -f $log
    return $status_code
end

# Skip a step whose tool is missing: the Brewfile and agent tools differ per machine.
function __u_has
    for cmd in $argv
        type -q $cmd; and continue
        echo "  $cmd not installed, skipped"
        return 1
    end
end

# One "id<TAB>scope<TAB>projectPath" line per updatable Claude plugin.
function __u_claude_plugins
    set -l json (claude plugin list --json); or return
    printf '%s\n' $json | jq -sr 'if length != 1 or (.[0] | type) != "array" then error("Expected one plugin array") else .[0] end | [.[] | select((.id | endswith("@skills-dir") or endswith("@builtin") | not) and .scope != "managed") | [.id, (.scope // "user"), (.projectPath // "")] | @tsv] | unique[]'
end

# One "name<TAB>path" line per installed Antigravity plugin.
function __u_agy_plugins
    set -l json (agy plugin list --json); or return
    printf '%s\n' $json | jq -sr 'if length != 1 or (.[0] | type) != "array" then error("Expected one plugin array") else .[0] end | [.[] | select(.name and .path) | [.name, .path] | @tsv] | unique[]'
end

function __u_brewfile_merge --argument-names brewfile
    # Add newly installed entries only; this machine stays leaner than the list.
    # npm globals stay out of the list.
    set -l dump (brew bundle dump --file=- --no-vscode --no-npm --no-describe); or return
    set -l lines (cat $brewfile); or return
    for entry in $dump
        contains -- $entry $lines; and continue
        # Append after the last entry of the same kind (tap, brew, cask, ...).
        set -l kind (string split -m1 ' ' -- $entry)[1]
        set -l at 0
        set -l i 0
        for line in $lines
            set i (math $i + 1)
            string match -q -- "$kind *" $line; and set at $i
        end
        test $at -eq 0; and set at (count $lines)
        set -l merged
        test $at -eq 0; and set merged $entry
        set i 0
        for line in $lines
            set i (math $i + 1)
            set -a merged $line
            test $i -eq $at; and set -a merged $entry
        end
        set lines $merged
        echo "  + $entry"
    end
    printf '%s\n' $lines >$brewfile
end

# Fix upstream SKILL.md descriptions that break Pi YAML parsing or exceed 1024 UTF-16 units.
function __u_sanitize_skills
    ruby -rdate -rjson -rtempfile -ryaml -e '
LIMIT = 1024

def utf16_len(s)
  s.encode("UTF-16LE").bytesize / 2
end

def truncate_utf16(s)
  return s if utf16_len(s) <= LIMIT
  trimmed = s.strip
  return trimmed if utf16_len(trimmed) <= LIMIT
  units = 0
  cut = 0
  trimmed.each_char.with_index do |ch, i|
    w = ch.ord > 0xFFFF ? 2 : 1
    break if units + w > LIMIT - 1
    units += w
    cut = i + 1
  end
  head = trimmed[0, cut]
  ["。", ". ", "；", "; ", "，", ", ", "、", " "].each do |sep|
    pos = head.rindex(sep)
    if pos && pos > [0, head.length - 120].max
      head = head[0, pos]
      break
    end
  end
  head = head.sub(%r{[ \t\r\n,.;:，。；：、/-]+\z}, "")
  head = trimmed[0, cut] if head.empty?
  head + "…"
end

def desc_span(lines)
  idx = lines.index { |l| l.match?(/\Adescription:[ \t]*/) }
  return nil unless idx
  j = idx + 1
  j += 1 while j < lines.length && (lines[j].strip.empty? || lines[j].start_with?(" ", "\t"))
  end_idx = j
  end_idx -= 1 while end_idx > idx + 1 && lines[end_idx - 1].strip.empty?
  [idx, end_idx]
end

def raw_desc(lines, idx, end_idx)
  head = lines[idx].sub(/\Adescription:[ \t]*/, "").strip
  parts = head.match?(/\A[>|](?:[1-9]?[-+]?|[-+]?[1-9]?)(?:[ \t]+#.*)?\z/) && end_idx > idx + 1 ? [] : [head]
  parts.concat(lines[(idx + 1)...end_idx].map(&:strip))
  out = []
  blanks = 0
  parts.each do |s|
    if s.empty?
      blanks += 1 unless out.empty?
    else
      unless out.empty?
        out << (blanks > 0 ? "\n" * blanks : " ")
        blanks = 0
      end
      out << s
    end
  end
  out.join
end

def parse_fm(text)
  YAML.safe_load(text + "\n", permitted_classes: [Date, Time], aliases: true)
end

def write_atomic(path, content)
  mode = File.stat(path).mode & 0o777
  tmp = Tempfile.new([".SKILL.md.", ".tmp"], File.dirname(path))
  tmp_path = tmp.path
  begin
    tmp.binmode
    tmp.write(content.encode("UTF-8"))
    tmp.close
    File.chmod(mode, tmp_path)
    File.rename(tmp_path, path)
  rescue Exception
    tmp.close unless tmp.closed?
    File.unlink(tmp_path) if File.exist?(tmp_path)
    raise
  end
end

def sanitize_file(rp, home_real)
  raw = File.read(rp, mode: "rb", encoding: "UTF-8")
  m = raw.match(/\A(\uFEFF?---[ \t]*\r?\n)(.*?)(\r?\n---[ \t]*(?:\r?\n|\z))/m)
  return unless m
  eol = m[1].include?("\r\n") ? "\r\n" : "\n"
  fm_norm = m[2].gsub("\r\n", "\n").gsub("\r", "\n")
  fm_lines = fm_norm.split("\n", -1)
  span = desc_span(fm_lines)
  return unless span
  idx, end_idx = span

  needs_quote = false
  begin
    data = parse_fm(fm_norm)
    return unless data.is_a?(Hash) && data.key?("description")
    desc = data["description"]
    unless desc.is_a?(String)
      desc = raw_desc(fm_lines, idx, end_idx)
      needs_quote = true
    end
  rescue Psych::SyntaxError
    desc = raw_desc(fm_lines, idx, end_idx)
    needs_quote = true
  end
  return if desc.empty?

  orig_len = utf16_len(desc)
  too_long = orig_len > LIMIT
  return unless needs_quote || too_long

  new_desc = too_long ? truncate_utf16(desc) : desc
  new_lines = fm_lines.dup
  new_lines[idx...end_idx] = ["description: " + new_desc.to_json]
  parse_fm(new_lines.join("\n"))

  updated = m[1] + new_lines.join(eol) + raw[m.begin(3)..-1]
  write_atomic(rp, updated)
  reasons = []
  reasons << "quoted" if needs_quote
  reasons << "truncated #{orig_len}->#{utf16_len(new_desc)}" if too_long
  shown = rp.start_with?(home_real + File::SEPARATOR) ? "~/" + rp[(home_real.length + 1)..-1] : rp
  puts "  Fixed #{shown} (#{reasons.join(", ")})"
end

home = File.expand_path("~")
home_real = File.realpath(home)
roots = [
  File.join(home, ".agents", "skills"),
  File.join(home, ".pi", "agent", "skills"),
  File.join(home, ".claude", "skills"),
]
seen_files = {}
failed = 0
roots.each do |root|
  next unless Dir.exist?(root)
  stack = [root]
  seen_dirs = {}
  while (dir = stack.pop)
    rdir = File.realpath(dir) rescue next
    next if seen_dirs[rdir]
    seen_dirs[rdir] = true
    entries = Dir.children(dir) rescue next
    skill = File.join(dir, "SKILL.md")
    if entries.include?("SKILL.md") && File.file?(skill)
      rp = File.realpath(skill) rescue next
      next if seen_files[rp]
      seen_files[rp] = true
      next unless rp == home_real || rp.start_with?(home_real + File::SEPARATOR)
      begin
        sanitize_file(rp, home_real)
      rescue => err
        warn "  Failed to sanitize #{rp}: #{err.message}"
        failed = 1
      end
    else
      entries.sort.reverse_each do |e|
        next if e.start_with?(".")
        full = File.join(dir, e)
        stack << full if File.directory?(full)
      end
    end
  end
end
exit failed
'
end

function __u_sync_skills
    set -l shared "$HOME/.agents/skills"
    test -d "$shared"; or return 1
    set -l target "$HOME/.claude/skills"
    mkdir -p "$target"; or return
    # Follow local skill links and discover scoped packages such as @tencent-adm.
    set -l manifests (find -L "$shared" -type f -name SKILL.md -print); or return
    # Skills that a user-scope Claude plugin ships would load twice through a link.
    set -l plugin_skills
    set -l installed "$HOME/.claude/plugins/installed_plugins.json"
    if test -f "$installed"
        set -l dirs (jq -r '.plugins[][] | select(.scope == "user") | .installPath' "$installed"); or return
        for dir in $dirs
            test -d "$dir"; or continue
            for plugin_manifest in (find -L "$dir" -type f -name SKILL.md -print)
                set -a plugin_skills (path basename (path dirname "$plugin_manifest"))
            end
        end
    end
    set -l failed 0
    for manifest in $manifests
        set -l source (path dirname "$manifest")
        set -l name (path basename "$source")
        set -l link "$target/$name"
        if contains -- "$name" $plugin_skills
            # Drop only a link this function made; anything else stays.
            if test -L "$link"; and test (path resolve "$link") = (path resolve "$source")
                rm "$link"; or set failed 1
            end
            continue
        end
        if test -e "$link"; or test -L "$link"
            set -l resolved (path resolve "$link")
            set -l expected (path resolve "$source")
            if not test -L "$link"; or test "$resolved" != "$expected"
                echo "  Skill link conflict: $link (expected $source)" >&2
                set failed 1
            end
        else
            ln -s "$source" "$link"; or set failed 1
        end
    end
    return $failed
end

# Antigravity discovers ~/.agents/skills one level deep; link deeper scoped skills
# (such as @tencent-adm/tencentcloud-api-skill) into ~/.gemini/config/skills.
function __u_sync_agy_skills
    set -l shared "$HOME/.agents/skills"
    test -d "$shared"; or return 1
    set -l target "$HOME/.gemini/config/skills"
    set -l manifests
    for entry in "$shared"/*
        test -d "$entry"; or continue
        test -f "$entry/SKILL.md"; and continue
        set -l found (find -L "$entry" -type f -name SKILL.md -print); or return
        set -a manifests $found
    end
    test (count $manifests) -eq 0; and return 0
    mkdir -p "$target"; or return
    set -l failed 0
    for manifest in $manifests
        set -l source (path dirname "$manifest")
        set -l name (path basename "$source")
        set -l link "$target/$name"
        if test -f "$shared/$name/SKILL.md"
            echo "  Skill link conflict: $link (conflicts with $shared/$name)" >&2
            set failed 1
            continue
        end
        if test -e "$link"; or test -L "$link"
            set -l resolved (path resolve "$link")
            set -l expected (path resolve "$source")
            if not test -L "$link"; or test "$resolved" != "$expected"
                echo "  Skill link conflict: $link (expected $source)" >&2
                set failed 1
            end
        else
            ln -s "$source" "$link"; or set failed 1
        end
    end
    return $failed
end

# Names that `skills update` reported as deleted upstream.
function __u_deleted_skills
    awk 'BEGIN { esc = sprintf("%c", 27) }
        { gsub(esc "\\[[0-9;]*[A-Za-z]", "") }
        /deleted upstream:/ { warned = 1; next }
        warned && NF == 0 { next }
        warned && /^[[:space:]]*•/ { sub(/^[[:space:]]*•[[:space:]]*/, ""); print; next }
        warned { exit }'
end

# Update global skills, then drop the copies whose upstream stopped shipping them.
# `skills update -y` only warns about those, so the pruning happens here.
function __u_update_skills
    set -l log (mktemp -t u-skills)
    npx -y skills update -g -y 2>&1 | tee $log
    set -l code $pipestatus[1]
    set -l names (__u_deleted_skills <$log)
    rm -f $log
    test $code -eq 0; or return $code
    test (count $names) -eq 0; and return 0
    echo "  Removing skills deleted upstream: $names"
    npx -y skills remove $names -g -y
end

# Skill names printed by `skills add <source> --list`.
function __u_listed_skills
    awk 'BEGIN { esc = sprintf("%c", 27) }
        { gsub(esc "\\[[0-9;]*[A-Za-z]", "") }
        /^│    [a-z0-9][a-z0-9._-]*[[:space:]]*$/ { print $2 }'
end

# `skills update` only refreshes names already installed, so sources taken whole
# are added again to pick up skills that upstream added since.
function __u_add_skill_families
    set -l opts -g -a claude-code -a codex -a pi -y
    set -l lark_source https://open.feishu.cn/lark-cli/skills/regular
    set -l lark (npx -y skills add $lark_source --list </dev/null | __u_listed_skills)
    if test (count $lark) -eq 0
        echo "  No Lark skills listed in $lark_source" >&2
        return 1
    end
    __u_quiet npx -y skills add $lark_source --skill $lark $opts </dev/null; or return
    # AgentLoop skills drive the aliyun CLI; machines without it skip them.
    type -q aliyun; or return 0
    set -l repo aliyun/alibabacloud-aiops-skills
    set -l agentloop (npx -y skills add $repo --full-depth --list </dev/null | __u_listed_skills | string match -- 'alibabacloud-agentloop-*')
    if test (count $agentloop) -eq 0
        echo "  No AgentLoop skills listed in $repo" >&2
        return 1
    end
    __u_quiet npx -y skills add $repo --skill alibabacloud-cli-guidance $agentloop --full-depth $opts </dev/null
end

# `bl skill init` also links into ~/.gemini/skills and ~/.gemini/antigravity-cli/skills;
# Antigravity already reads ~/.agents/skills, so drop those duplicate links.
function __u_update_bailian_skills
    bl skill init --quiet; or return
    set -l bailian_dir "$HOME/.bailian/skills"
    set -l bailian_root (path resolve "$bailian_dir")
    for dir in "$HOME/.gemini/skills" "$HOME/.gemini/antigravity-cli/skills"
        test -d "$dir"; or continue
        for entry in "$dir"/*
            test -L "$entry"; or continue
            set -l resolved (path resolve "$entry")
            set -l raw (readlink "$entry")
            if string match -q -- "$bailian_root/*" "$resolved"
                or string match -q -- "$bailian_dir/*" "$raw"
                rm "$entry"; or return
            end
        end
        rmdir "$dir" 2>/dev/null
    end
    return 0
end

# Installers (bl, Orca, ego lite) link shared skills into agent-private dirs;
# those agents already read ~/.agents/skills, so drop links named like a top-level shared skill.
function __u_prune_duplicate_skill_links
    set -l shared "$HOME/.agents/skills"
    test -d "$shared"; or return 1
    for dir in "$HOME/.pi/agent/skills" "$HOME/.grok/skills" "$HOME/.gemini/skills" "$HOME/.gemini/antigravity-cli/skills" "$HOME/.gemini/config/skills"
        test -d "$dir"; or continue
        for entry in "$dir"/*
            test -L "$entry"; or continue
            test -f "$shared/"(path basename "$entry")/SKILL.md; or continue
            rm "$entry"; or return
        end
        rmdir "$dir" 2>/dev/null
    end
    return 0
end

# Global packages except npm itself, which ships with Homebrew's node.
function __u_npm_update
    set -l root (npm root -g); or return
    set -l listing (npm ls -g --depth=0 --parseable); or return
    set -l packages (string replace -f -- "$root/" '' $listing | string match -v -- npm)
    test (count $packages) -eq 0; and return 0
    # npm 12 blocks install scripts: lark-cli's fetches its binary, bl's its wiki data.
    npm update -g --allow-scripts=@larksuite/cli,bailian-cli $packages
end

# Project and local scopes keep their own copy, updated from inside that project.
# Claude updates only on a new version string; a user-scope plugin built from its marketplace checkout can lag at the same version.
function __u_claude_plugin_stale --argument-names plugin
    set -l root ~/.claude/plugins
    set -l id (string split -m1 @ -- $plugin)
    set -l market (jq -r --arg m $id[2] '.[$m].installLocation // empty' $root/known_marketplaces.json 2>/dev/null)
    test -n "$market"; or return 1
    jq -e --arg n $id[1] 'any(.plugins[]; .name == $n and (.source | type) == "string")' $market/.claude-plugin/marketplace.json >/dev/null 2>&1; or return 1
    set -l head (git -C $market rev-parse HEAD 2>/dev/null); or return 1
    set -l sha (jq -r --arg p $plugin '.plugins[$p][]? | select(.scope == "user") | .gitCommitSha // empty' $root/installed_plugins.json 2>/dev/null)
    test -n "$sha" -a "$sha" != "$head"
end

function __u_claude_plugin_update --argument-names plugin scope dir
    set -l here $PWD
    test -z "$dir"; or cd $dir; or return
    claude plugin update $plugin --scope $scope
    set -l code $status
    cd $here
    test $code -eq 0 -a "$scope" = user; and __u_claude_plugin_stale $plugin; or return $code
    echo "  $plugin lags its marketplace at the same version, reinstalling"
    claude plugin uninstall $plugin --scope user; and claude plugin install $plugin --scope user
end

# Reinstall a git-backed Antigravity plugin when its origin HEAD advances.
# Reinstalling re-runs manifest conversion (e.g. Claude plugins) and keeps enabled state.
function __u_agy_plugin_update --argument-names dir url
    set -l local_head (git -C "$dir" rev-parse HEAD 2>/dev/null); or return
    set -l remote_out (git ls-remote "$url" HEAD); or return
    set -l remote_head (printf '%s\n' $remote_out | awk '$2 == "HEAD" { print $1; exit }')
    test -n "$remote_head"; or return 1
    test "$local_head" = "$remote_head"; and return 0
    agy plugin install "$url"
end

function u --description "Update global tools, applications and plugins"
    if set -q argv[1]
        echo "Usage: u" >&2
        return 2
    end

    set -f __u_failures 0
    set -l shared $HOME/.agents/skills

    # ── Homebrew ──────────────────────────────────────────────────────

    __u_section Homebrew
    if __u_run "Homebrew metadata updated" brew update
        # --greedy also upgrades casks that update themselves.
        __u_run "Homebrew packages upgraded" brew upgrade --greedy --no-ask
    end
    __u_run "Homebrew dependencies cleaned" brew autoremove
    __u_run "Homebrew cache cleaned" brew cleanup --prune=all
    __u_run "Brewfile updated" __u_brewfile_merge "$HOME/dotfiles/Brewfile"

    # ── Node ──────────────────────────────────────────────────────────

    __u_section Node
    __u_has npm; and __u_run "npm packages updated" __u_npm_update
    __u_has pnpm; and __u_run "pnpm store pruned" pnpm --dir "$HOME" store prune
    # Run from $HOME so a project's mise.toml is never upgraded in place.
    __u_has mise; and __u_run "mise tools upgraded" mise -C "$HOME" upgrade

    # ── Agent skills & plugins ────────────────────────────────────────

    # Shared skills live in ~/.agents/skills: Codex, Pi, Grok and Antigravity CLI read it directly
    # (Antigravity CLI scans one level deep, so deeper scoped skills are symlinked into ~/.gemini/config/skills),
    # and Claude Code reads per-skill symlinks in ~/.claude/skills.
    __u_section "Agent skills & plugins"
    if test -d $shared
        if __u_has npx
            __u_run "Shared skills updated" __u_update_skills
            __u_run "Lark (and AgentLoop) skill sets completed" __u_add_skill_families
            # tcapi is published only on ClawHub and drives tccli; --force replaces locally edited files.
            __u_has tccli; and __u_run "ClawHub skills updated" npx -y clawhub --workdir $HOME/.agents --dir skills --no-input update --all --force
        end
        __u_has thcli; and __u_run "TokenHub skills updated" thcli +connect --target $shared </dev/null
        # init, not update: update leaves locally edited files as they are
        __u_has bl; and __u_run "Bailian skills updated" __u_update_bailian_skills
        # The skill text follows the rex CLI; setup only refreshes the stub and session hooks.
        __u_has rex; and __u_run "Rex agent setup refreshed" rex skill setup </dev/null
        __u_run "Duplicate skill links pruned" __u_prune_duplicate_skill_links
        __u_run "Skill manifests sanitized" __u_sanitize_skills
    else
        echo "  $shared not found, shared skills skipped"
    end
    # AgentLoop and other product commands ship as aliyun CLI plugins.
    __u_has aliyun; and __u_run "Aliyun CLI plugins updated" aliyun plugin update </dev/null
    if __u_has claude
        test -d $shared; and __u_run "Claude skill links synced" __u_sync_skills
        if __u_run "Claude marketplaces updated" claude plugin marketplace update
            set -l plugins (__u_claude_plugins)
            if test $status -eq 0
                for entry in $plugins
                    set -l plugin (string split \t -- $entry)
                    if test -z "$plugin[3]"
                        __u_run "Claude plugin $plugin[1] updated" __u_claude_plugin_update $plugin
                    else if test -d "$plugin[3]"
                        __u_run "Claude plugin $plugin[1] updated in $plugin[3]" __u_claude_plugin_update $plugin
                    else
                        echo "  Claude plugin $plugin[1] skipped: $plugin[3] is gone"
                    end
                end
            else
                __u_run "Claude plugin list read" false
            end
        end
    end
    __u_has codex; and __u_run "Codex marketplaces upgraded" codex plugin marketplace upgrade
    __u_has pi; and __u_run "Pi packages updated" pi update --extensions
    __u_has grok; and __u_run "Grok plugins updated" grok plugin update
    if __u_has agy
        test -d $shared; and __u_run "Antigravity nested skill links synced" __u_sync_agy_skills
        set -l plugins (__u_agy_plugins)
        if test $status -eq 0
            for entry in $plugins
                set -l plugin (string split \t -- $entry)
                set -l url ""
                if test -e "$plugin[2]/.git"
                    set url (git -C "$plugin[2]" remote get-url origin 2>/dev/null)
                end
                if test -n "$url"
                    __u_run "Antigravity plugin $plugin[1] updated" __u_agy_plugin_update $plugin[2] $url
                else
                    echo "  Antigravity plugin $plugin[1] skipped: no git origin"
                end
            end
        else
            __u_run "Antigravity plugin list read" false
        end
    end

    # ── Python (uv) ───────────────────────────────────────────────────

    __u_section "Python / uv"
    __u_has uv; and __u_run "uv tools upgraded" uv tool upgrade --all
    __u_has uv; and __u_run "uv cache pruned" uv cache prune

    # ── Mac App Store ─────────────────────────────────────────────────

    __u_section "Mac App Store"
    __u_has mas; and __u_run "MAS updated" mas update

    # ── Yazi ──────────────────────────────────────────────────────────

    __u_section Yazi
    __u_has ya; and __u_run "Yazi plugins updated" __u_retry 3 ya pkg upgrade

    # ── Mole ──────────────────────────────────────────────────────────

    __u_section Mole
    # Piped so Mole skips its clear-screen and keeps earlier results visible.
    __u_has mo; and __u_run "Mole cleaned" bash -o pipefail -c 'mo clean </dev/null | cat'

    # ── Done ──────────────────────────────────────────────────────────

    echo ""
    if test $__u_failures -eq 0
        set_color --bold green
        echo "✓ All updated"
    else
        set_color --bold red
        echo "✗ Update finished with $__u_failures failure(s)"
    end
    set_color normal

    test $__u_failures -eq 0
end
