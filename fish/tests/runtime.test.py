"""Offline regressions: temporary HOME, mocked integrations, no real updates."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
UPDATE_SCRIPT = r'''
source "$AUDIT_ROOT/fish/functions/u.fish"
for name in brew npm pnpm mise npx aliyun tccli rex codex pi uv mas ya mo bash __u_brewfile_merge __u_sync_skills __u_sync_agy_skills __u_add_skill_families __u_sanitize_skills
    eval "function $name; return 0; end"
end
# Pretend the CLIs in $MISSING are not installed, even if the machine has them.
function type
    contains -- $argv[-1] (string split ' ' -- "$MISSING"); and return 1
    builtin type $argv
end
function cua-driver
    echo "CUA $argv $CUA_DRIVER_NO_CONNECT $CUA_DRIVER_NO_TEST $CUA_DRIVER_RS_NO_MODIFY_PATH"
end
function claude
    if test "$argv[2]" = list
        printf '%s\n' "$CLAUDE_LIST"
        return $CLAUDE_EXIT
    end
    test "$argv[2]" != update; or echo "UPDATED claude $argv[3] $argv[5] in $PWD"
    return 0
end
function agy
    if test "$argv[2]" = list
        printf '%s\n' "$AGY_LIST"
        return $AGY_EXIT
    end
    test "$argv[2]" != install; or echo "INSTALLED agy $argv[3]"
    return 0
end
u
'''


class RuntimeTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name)
        (self.home / '.agents/skills').mkdir(parents=True)
        self.env = dict(os.environ, HOME=temp.name, XDG_CONFIG_HOME=temp.name + '/config',
                        TERM='xterm-256color', AUDIT_ROOT=str(ROOT),
                        CLAUDE_LIST='[]', CLAUDE_EXIT='0',
                        AGY_LIST='[]', AGY_EXIT='0')

    def update(self, **overrides):
        return subprocess.run(['fish', '--no-config', '-c', UPDATE_SCRIPT],
                              env={**self.env, **overrides}, capture_output=True, text=True, timeout=20)

    def test_cua_driver_updates_without_agent_setup(self):
        result = self.update()
        self.assertIn('CUA update --apply 1 1 1', result.stdout)
        missing = self.update(MISSING='cua-driver')
        self.assertEqual(missing.returncode, 0, missing.stderr)
        self.assertNotIn('CUA update', missing.stdout)

    def test_plugin_query_and_parse_failures_reach_final_status(self):
        for overrides in ({'CLAUDE_EXIT': '42'}, {'CLAUDE_LIST': '{broken'},
                          {'CLAUDE_LIST': ''}, {'CLAUDE_LIST': '{}'},
                          {'CLAUDE_LIST': 'null'}):
            with self.subTest(overrides=overrides):
                result = self.update(**overrides)
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertIn('1 failure(s)', result.stdout)
                self.assertNotIn('All updated', result.stdout)

    def test_empty_lists_succeed_and_plugins_are_deduplicated(self):
        empty = self.update()
        self.assertEqual(empty.returncode, 0, empty.stderr)
        self.assertIn('Skill manifests sanitized', empty.stdout)
        result = self.update(CLAUDE_LIST='[{"id":"a@market"},{"id":"a@market"},{"id":"local@skills-dir"},{"id":"cc-plugin-verbs@builtin","scope":"user"},{"id":"orca-agent-view@inline","scope":"session"}]')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.count('UPDATED claude a@market'), 1)
        self.assertNotIn('UPDATED claude local', result.stdout)
        self.assertNotIn('UPDATED claude cc-plugin-verbs', result.stdout)
        self.assertNotIn('UPDATED claude orca-agent-view', result.stdout)

    def test_project_scope_plugins_update_inside_their_project(self):
        project = self.home / 'project'
        project.mkdir()
        listing = ('[{"id":"a@m","scope":"user"},{"id":"a@m","scope":"project","projectPath":"%s"},'
                   '{"id":"a@m","scope":"project","projectPath":"%s/gone"},{"id":"b@m","scope":"managed"}]'
                   % (project, self.home))
        result = subprocess.run(['fish', '--no-config', '-c', 'cd $HOME; ' + UPDATE_SCRIPT + '; pwd'],
                                env={**self.env, 'CLAUDE_LIST': listing}, capture_output=True, text=True, timeout=20)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn(f'UPDATED claude a@m user in {self.home}', result.stdout)
        self.assertIn(f'UPDATED claude a@m project in {project}', result.stdout)
        self.assertIn('is gone', result.stdout)
        self.assertNotIn('b@m', result.stdout)
        self.assertTrue(result.stdout.rstrip().endswith(str(self.home)), result.stdout)

    def test_same_version_plugin_lagging_marketplace_is_reinstalled(self):
        root = self.home / '.claude/plugins'
        market = root / 'marketplaces/m'
        (market / '.claude-plugin').mkdir(parents=True)
        git = ['git', '-C', str(market), '-c', 'user.name=t', '-c', 'user.email=t@t']
        subprocess.run(git + ['init', '-q'], check=True)
        subprocess.run(git + ['commit', '-q', '--allow-empty', '-m', 'x'], check=True)
        head = subprocess.run(git + ['rev-parse', 'HEAD'], capture_output=True, text=True, check=True).stdout.strip()
        (root / 'known_marketplaces.json').write_text('{"m":{"installLocation":"%s"}}' % market)
        (root / 'installed_plugins.json').write_text(
            '{"plugins":{"local@m":[{"scope":"user","gitCommitSha":"old"}],'
            '"fresh@m":[{"scope":"user","gitCommitSha":"%s"}],'
            '"remote@m":[{"scope":"user","gitCommitSha":"old"}]}}' % head)
        (market / '.claude-plugin/marketplace.json').write_text(
            '{"plugins":[{"name":"local","source":"./"},{"name":"fresh","source":"./"},{"name":"remote","source":{"source":"github"}}]}')
        script = ('source "$AUDIT_ROOT/fish/functions/u.fish"; function claude; echo "CLAUDE $argv"; end; '
                  'for p in local@m fresh@m remote@m; __u_claude_plugin_update $p user ""; end')
        result = subprocess.run(['fish', '--no-config', '-c', script], env=self.env,
                                capture_output=True, text=True, timeout=20)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('CLAUDE plugin uninstall local@m --scope user', result.stdout)
        self.assertIn('CLAUDE plugin install local@m --scope user', result.stdout)
        self.assertEqual(result.stdout.count('uninstall'), 1, result.stdout)

    def test_listed_skill_names_are_parsed(self):
        listing = ('\x1b[2m│\x1b[0m\n│    lark-im\n│\n│      Files: 30\n│      Description text\n'
                   '│    alibabacloud-agentloop-dataset\n└  Run without --list to install\n')
        result = subprocess.run(['fish', '--no-config', '-c',
                                 'source "$AUDIT_ROOT/fish/functions/u.fish"; printf "$LISTING" | __u_listed_skills'],
                                env={**self.env, 'LISTING': listing}, capture_output=True, text=True, timeout=20)
        self.assertEqual(result.stdout.split(), ['lark-im', 'alibabacloud-agentloop-dataset'])

    def test_missing_cloud_skill_clis_are_skipped(self):
        result = self.update(MISSING='aliyun tccli rex')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('tccli not installed, skipped', result.stdout)
        self.assertNotIn('ClawHub skills updated', result.stdout)
        self.assertIn('aliyun not installed, skipped', result.stdout)
        self.assertIn('rex not installed, skipped', result.stdout)

    def test_agentloop_skills_need_aliyun(self):
        script = r'''
source "$AUDIT_ROOT/fish/functions/u.fish"
function npx
    echo "NPX $argv" >>$HOME/npx.calls
    contains -- --list $argv; or return 0
    if string match -q -- '*lark-cli*' $argv
        printf '│    %s\n' lark-im lark-vc-agent
    else
        printf '│    %s\n' alibabacloud-agentloop-dataset
    end
end
function type
    contains -- $argv[-1] (string split ' ' -- "$MISSING"); and return 1
    builtin type $argv
end
function aliyun; end
__u_add_skill_families
'''
        calls_file = self.home / 'npx.calls'
        for missing, expected in (('aliyun', False), ('', True)):
            with self.subTest(missing=missing):
                calls_file.unlink(missing_ok=True)
                result = subprocess.run(['fish', '--no-config', '-c', script],
                                        env={**self.env, 'MISSING': missing}, capture_output=True, text=True, timeout=20)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                self.assertEqual(result.stdout + result.stderr, '')
                calls = calls_file.read_text()
                lark = [line for line in calls.splitlines() if 'lark-cli' in line and '--list' not in line]
                self.assertEqual(len(lark), 1, calls)
                self.assertIn('--skill lark-im lark-vc-agent -g', lark[0])
                self.assertNotIn('remove', calls)
                self.assertEqual('alibabacloud-aiops-skills' in calls, expected, calls)

    def test_empty_lark_listing_fails_without_installing(self):
        script = 'source "$AUDIT_ROOT/fish/functions/u.fish"; function npx; echo "NPX $argv" >>$HOME/npx.calls; end; __u_add_skill_families'
        result = subprocess.run(['fish', '--no-config', '-c', script], env=self.env,
                                capture_output=True, text=True, timeout=20)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('No Lark skills listed', result.stderr)
        self.assertNotIn('--skill', (self.home / 'npx.calls').read_text())

    def test_quiet_output_shows_only_on_failure(self):
        for code, expected in ((0, ''), (3, 'noisy\n')):
            with self.subTest(code=code):
                result = subprocess.run(['fish', '--no-config', '-c',
                                         f'source "$AUDIT_ROOT/fish/functions/u.fish"; __u_quiet sh -c "echo noisy; exit {code}"'],
                                        env=self.env, capture_output=True, text=True, timeout=20)
                self.assertEqual(result.returncode, code)
                self.assertEqual(result.stdout, expected)

    def test_npm_update_leaves_npm_to_homebrew(self):
        script = r'''
source "$AUDIT_ROOT/fish/functions/u.fish"
function npm
    switch $argv[1]
        case root
            echo /prefix/lib/node_modules
        case ls
            printf '%s\n' /prefix/lib (string split ' ' -- $GLOBALS)
        case update
            echo "NPM $argv"
    end
end
__u_npm_update
'''
        for globals, expected in (
                ('/prefix/lib/node_modules/@larksuite/cli /prefix/lib/node_modules/npm /linked/pkg',
                 'NPM update -g --allow-scripts=@larksuite/cli,bailian-cli @larksuite/cli'),
                ('/prefix/lib/node_modules/npm', '')):
            with self.subTest(globals=globals):
                result = subprocess.run(['fish', '--no-config', '-c', script], env={**self.env, 'GLOBALS': globals},
                                        capture_output=True, text=True, timeout=20)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.stdout.strip(), expected)

    def test_machine_without_agent_tools_succeeds(self):
        (self.home / '.agents/skills').rmdir()
        result = self.update(MISSING='claude codex pi agy aliyun uv mas ya mo')
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn('shared skills skipped', result.stdout)
        self.assertNotIn('Skill manifests sanitized', result.stdout)
        for name in ('claude', 'codex', 'pi', 'agy', 'mo'):
            self.assertIn(f'{name} not installed, skipped', result.stdout)
        self.assertNotIn('UPDATED claude', result.stdout)

    def test_agy_plugin_query_and_parse_failures_reach_final_status(self):
        for overrides in ({'AGY_EXIT': '42'}, {'AGY_LIST': '{broken'},
                          {'AGY_LIST': ''}, {'AGY_LIST': '{}'},
                          {'AGY_LIST': 'null'}):
            with self.subTest(overrides=overrides):
                result = self.update(**overrides)
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertIn('1 failure(s)', result.stdout)
                self.assertNotIn('All updated', result.stdout)

    def test_agy_git_plugins_reinstall_only_when_origin_advances(self):
        origin = self.home / 'origin-repo'
        origin.mkdir()
        git_origin = ['git', '-C', str(origin), '-c', 'user.name=t', '-c', 'user.email=t@t']
        subprocess.run(git_origin + ['init', '-q'], check=True)
        subprocess.run(git_origin + ['commit', '-q', '--allow-empty', '-m', 'v1'], check=True)

        stale = self.home / 'plugins/stale'
        subprocess.run(['git', 'clone', '-q', str(origin), str(stale)], check=True)

        subprocess.run(git_origin + ['commit', '-q', '--allow-empty', '-m', 'v2'], check=True)
        fresh = self.home / 'plugins/fresh'
        subprocess.run(['git', 'clone', '-q', str(origin), str(fresh)], check=True)

        marketplace = self.home / 'plugins/marketplace'
        marketplace.mkdir(parents=True)

        listing = json.dumps([
            {'name': 'stale', 'path': str(stale)},
            {'name': 'fresh', 'path': str(fresh)},
            {'name': 'marketplace', 'path': str(marketplace)},
        ])
        result = self.update(AGY_LIST=listing)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(result.stdout.count(f'INSTALLED agy {origin}'), 1, result.stdout)
        self.assertIn('Antigravity plugin marketplace skipped: no git origin', result.stdout)

        broken = self.home / 'plugins/broken'
        subprocess.run(['git', 'clone', '-q', str(origin), str(broken)], check=True)
        subprocess.run(['git', '-C', str(broken), 'remote', 'set-url', 'origin', str(self.home / 'missing-repo')],
                       check=True)
        failed = self.update(AGY_LIST=json.dumps([{'name': 'broken', 'path': str(broken)}]))
        self.assertNotEqual(failed.returncode, 0, failed.stdout)
        self.assertIn('1 failure(s)', failed.stdout)

    def test_antigravity_agent_exports_op_service_account_token(self):
        fake_bin = self.home / 'bin'
        fake_bin.mkdir()
        security = fake_bin / 'security'
        security.write_text('#!/bin/sh\necho fake-op-token\n')
        security.chmod(0o755)
        base_env = {**self.env, 'PATH': f'{fake_bin}:{os.environ["PATH"]}'}
        for key in ('CLAUDECODE', 'CODEX_THREAD_ID', 'ANTIGRAVITY_AGENT', 'OP_SERVICE_ACCOUNT_TOKEN'):
            base_env.pop(key, None)

        fish_set = subprocess.run(
            ['fish', '--no-config', '-c', 'source "$AUDIT_ROOT/fish/config.fish"; printf %s "$OP_SERVICE_ACCOUNT_TOKEN"'],
            env={**base_env, 'ANTIGRAVITY_AGENT': '1'}, capture_output=True, text=True, timeout=20)
        self.assertEqual(fish_set.returncode, 0, fish_set.stderr)
        self.assertEqual(fish_set.stdout, 'fake-op-token')

        zsh_set = subprocess.run(
            ['zsh', '-f', '-c', 'source "$AUDIT_ROOT/zsh/zshenv"; printf %s "$OP_SERVICE_ACCOUNT_TOKEN"'],
            env={**base_env, 'ANTIGRAVITY_AGENT': '1'}, capture_output=True, text=True, timeout=20)
        self.assertEqual(zsh_set.returncode, 0, zsh_set.stderr)
        self.assertEqual(zsh_set.stdout, 'fake-op-token')

        zsh_unset = subprocess.run(
            ['zsh', '-f', '-c', 'source "$AUDIT_ROOT/zsh/zshenv"; printf %s "$OP_SERVICE_ACCOUNT_TOKEN"'],
            env=base_env, capture_output=True, text=True, timeout=20)
        self.assertEqual(zsh_unset.returncode, 0, zsh_unset.stderr)
        self.assertEqual(zsh_unset.stdout, '')

    def test_mise_node_remains_first_after_config_initialization(self):
        node = self.home / 'mise/bin/node'
        node.parent.mkdir(parents=True)
        node.write_text('#!/bin/sh\necho selected-project-node\n')
        node.chmod(0o755)
        script = r'''
function mise
    if test "$argv[1]" = activate
        echo 'set -gx PATH "$HOME/mise/bin" $PATH'
    end
    return 0
end
function starship; end
function zoxide; end
function fzf; end
source "$AUDIT_ROOT/fish/config.fish"
command -s node
'''
        result = subprocess.run(['fish', '--no-config', '-i', '-c', script], env=self.env,
                                capture_output=True, text=True, timeout=20)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(Path(result.stdout.strip()).resolve(), node.resolve())


if __name__ == '__main__':
    unittest.main()
