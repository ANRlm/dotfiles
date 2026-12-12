"""Offline tests; only temporary HOME directories are modified."""

import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


UPDATE = Path(__file__).resolve().parents[1] / "functions/u.fish"


class SkillLinkTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="skill sync 'quoted' ")
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name).resolve()
        self.shared = self.home / ".agents/skills"
        self.shared.mkdir(parents=True)
        self.claude = self.home / ".claude"
        self.env = {**os.environ, "HOME": str(self.home), "UPDATE": str(UPDATE)}
        self.env.pop("CLAUDE_CONFIG_DIR", None)

    def skill(self, name):
        directory = self.shared / name
        directory.mkdir(parents=True)
        (directory / "SKILL.md").write_text("---\nname: example\ndescription: Test fixture\n---\n")
        return directory

    def sync(self, success=True):
        result = subprocess.run(
            ["fish", "--no-config", "-c", 'source "$UPDATE"; __u_sync_skills'],
            env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode == 0, success, result.stdout + result.stderr)
        return result

    def test_scoped_skills_and_idempotence(self):
        ordinary = self.skill("ordinary")
        scoped = self.skill("@tencent-adm/tencentcloud-api-skill")
        self.sync()
        self.sync()
        for source in [ordinary, scoped]:
            link = self.claude / "skills" / source.name
            self.assertTrue(link.is_symlink())
            self.assertEqual(link.resolve(), source)
        self.assertFalse((self.home / ".codex/skills").exists())
        self.assertFalse((self.home / ".pi/agent/skills").exists())

    def test_follow_local_skill_symlinks(self):
        source = self.home / "local-skill"
        source.mkdir()
        (source / "SKILL.md").write_text("Local fixture")
        (self.shared / "custom").symlink_to(source)
        self.sync()
        self.assertEqual((self.claude / "skills/custom").resolve(), source)

    def test_existing_equivalent_link_is_preserved(self):
        source = self.skill("existing")
        target = self.claude / "skills"
        target.mkdir(parents=True)
        link = target / source.name
        link.symlink_to(os.path.relpath(source, target))
        before = os.readlink(link)
        self.sync()
        self.assertEqual(os.readlink(link), before)

    def test_conflicting_directory_is_preserved(self):
        self.skill("conflict")
        conflict = self.claude / "skills/conflict"
        conflict.mkdir(parents=True)
        sentinel = conflict / "user-data"
        sentinel.write_text("keep")
        self.assertIn("Skill link conflict:", self.sync(success=False).stderr)
        self.assertEqual(sentinel.read_text(), "keep")

    def test_broken_link_is_preserved_and_reported(self):
        self.skill("broken")
        target = self.claude / "skills"
        target.mkdir(parents=True)
        link = target / "broken"
        link.symlink_to("/nonexistent/test-skill")
        self.assertIn("Skill link conflict:", self.sync(success=False).stderr)
        self.assertEqual(os.readlink(link), "/nonexistent/test-skill")

    def test_inherited_directory_does_not_redirect_sync(self):
        elsewhere = self.home / ".config/claude-elsewhere"
        self.env["CLAUDE_CONFIG_DIR"] = str(elsewhere)
        self.skill("default")
        self.sync()
        self.assertTrue((self.claude / "skills/default").is_symlink())
        self.assertFalse(elsewhere.exists())

    def test_skills_from_user_plugins_are_not_linked(self):
        source = self.skill("from-plugin")
        kept = self.skill("from-project-plugin")
        plugins = self.claude / "plugins"
        for name, scope in [("from-plugin", "user"), ("from-project-plugin", "project")]:
            (plugins / "cache" / name / name).mkdir(parents=True)
            (plugins / "cache" / name / name / "SKILL.md").write_text("Plugin fixture")
        (plugins / "installed_plugins.json").write_text(json.dumps({"version": 2, "plugins": {
            f"{name}@m": [{"scope": scope, "installPath": str(plugins / "cache" / name)}]
            for name, scope in [("from-plugin", "user"), ("from-project-plugin", "project")]}}))
        target = self.claude / "skills"
        target.mkdir(parents=True)
        (target / source.name).symlink_to(source)
        self.sync()
        self.assertFalse((target / source.name).is_symlink())
        self.assertTrue((target / kept.name).is_symlink())

    def test_duplicate_basename_is_reported(self):
        self.skill("@one/duplicate")
        self.skill("@two/duplicate")
        self.assertIn("Skill link conflict:", self.sync(success=False).stderr)


class AgySkillLinkTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="agy skill sync 'quoted' ")
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name).resolve()
        self.shared = self.home / ".agents/skills"
        self.shared.mkdir(parents=True)
        self.agy = self.home / ".gemini/config/skills"
        self.env = {**os.environ, "HOME": str(self.home), "UPDATE": str(UPDATE)}

    def skill(self, name):
        directory = self.shared / name
        directory.mkdir(parents=True)
        (directory / "SKILL.md").write_text("---\nname: example\ndescription: Test fixture\n---\n")
        return directory

    def sync(self, success=True):
        result = subprocess.run(
            ["fish", "--no-config", "-c", 'source "$UPDATE"; __u_sync_agy_skills'],
            env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode == 0, success, result.stdout + result.stderr)
        return result

    def test_only_nested_skills_are_linked_and_idempotent(self):
        top = self.skill("ordinary")
        # A nested example inside a top-level skill must not be linked either.
        example = top / "examples/nested"
        example.mkdir(parents=True)
        (example / "SKILL.md").write_text("Example fixture")
        self.sync()
        self.assertFalse(self.agy.exists())

        scoped = self.skill("@tencent-adm/tencentcloud-api-skill")
        self.sync()
        self.sync()
        link = self.agy / scoped.name
        self.assertTrue(link.is_symlink())
        self.assertEqual(link.resolve(), scoped)
        self.assertFalse((self.agy / top.name).exists())
        self.assertFalse((self.agy / "nested").exists())

    def test_existing_equivalent_link_is_preserved(self):
        source = self.skill("@scope/existing")
        self.agy.mkdir(parents=True)
        link = self.agy / source.name
        link.symlink_to(os.path.relpath(source, self.agy))
        before = os.readlink(link)
        self.sync()
        self.assertEqual(os.readlink(link), before)

    def test_conflicts_are_preserved_and_reported(self):
        self.skill("@scope/conflict")
        conflict = self.agy / "conflict"
        conflict.mkdir(parents=True)
        sentinel = conflict / "user-data"
        sentinel.write_text("keep")
        self.assertIn("Skill link conflict:", self.sync(success=False).stderr)
        self.assertEqual(sentinel.read_text(), "keep")

    def test_broken_link_is_preserved_and_reported(self):
        self.skill("@scope/broken")
        self.agy.mkdir(parents=True)
        link = self.agy / "broken"
        link.symlink_to("/nonexistent/test-skill")
        self.assertIn("Skill link conflict:", self.sync(success=False).stderr)
        self.assertEqual(os.readlink(link), "/nonexistent/test-skill")

    def test_duplicate_nested_and_top_level_collisions_are_reported(self):
        self.skill("@one/duplicate")
        self.skill("@two/duplicate")
        self.assertIn("Skill link conflict:", self.sync(success=False).stderr)

        self.skill("shadowed")
        self.skill("@scope/shadowed")
        self.assertIn("Skill link conflict:", self.sync(success=False).stderr)
        self.assertFalse((self.agy / "shadowed").exists())


DELETED_UPDATE = (
    "Warning: The following skills from mattpocock/skills appear to have been deleted upstream:\n"
    "  \x1b[2m\u2022\x1b[0m ghost-skill\n"
    "  \x1b[2m\u2022\x1b[0m another-gone\n"
    "\n"
    "New skills available:\n"
    "  \u2022 fresh-skill\n"
)


class SkillPruneTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="skill sync 'quoted' ")
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name).resolve()
        self.bin = self.home / "bin"
        self.bin.mkdir()
        self.env = {**os.environ, "HOME": str(self.home), "UPDATE": str(UPDATE)}

    def stub_npx(self, output, code=0):
        # Records removals so the test never needs the network.
        script = self.bin / "npx"
        script.write_text(
            "#!/bin/sh\n"
            f'case "$*" in\n'
            f'  *"skills remove"*) echo "$@" >> "$HOME/removed.txt" ;;\n'
            f'  *"skills update"*) printf %s "$STUB_UPDATE_OUTPUT" ; exit "$STUB_UPDATE_EXIT" ;;\n'
            "esac\n"
            "exit 0\n"
        )
        script.chmod(0o755)
        self.env.update({"STUB_UPDATE_OUTPUT": output, "STUB_UPDATE_EXIT": str(code),
                         "PATH": f"{self.bin}:{os.environ['PATH']}"})

    def update(self, success=True):
        result = subprocess.run(
            ["fish", "--no-config", "-c", 'source "$UPDATE"; __u_update_skills'],
            env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode == 0, success, result.stdout + result.stderr)
        return result

    def test_parser_reads_only_the_warning_block(self):
        result = subprocess.run(
            ["fish", "--no-config", "-c", 'source "$UPDATE"; __u_deleted_skills'],
            input=DELETED_UPDATE, env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.split(), ["ghost-skill", "another-gone"])

    def test_deleted_skills_are_removed_after_update(self):
        self.stub_npx(DELETED_UPDATE)
        self.update()
        self.assertIn("skills remove ghost-skill another-gone", (self.home / "removed.txt").read_text())

    def test_nothing_removed_without_the_warning(self):
        self.stub_npx("\u2713 All global skills are up to date\n")
        self.update()
        self.assertFalse((self.home / "removed.txt").exists())

    def test_failed_update_still_fails(self):
        self.stub_npx(DELETED_UPDATE, code=7)
        self.update(success=False)
        self.assertFalse((self.home / "removed.txt").exists())


class SkillSanitizeTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="skill sanitize 'quoted' ")
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name).resolve()
        self.shared = self.home / ".agents/skills"
        self.shared.mkdir(parents=True)
        self.env = {**os.environ, "HOME": str(self.home), "UPDATE": str(UPDATE)}

    def write_skill(self, directory, content):
        directory.mkdir(parents=True, exist_ok=True)
        manifest = directory / "SKILL.md"
        manifest.write_bytes(content.encode("utf-8"))
        return manifest

    def sanitize(self, success=True):
        result = subprocess.run(
            ["fish", "--no-config", "-c", 'source "$UPDATE"; __u_sanitize_skills'],
            env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode == 0, success, result.stdout + result.stderr)
        return result

    def parse_json_description(self, manifest):
        for line in manifest.read_text(encoding="utf-8").splitlines():
            if line.startswith("description: "):
                return json.loads(line[len("description: "):])
        self.fail(f"No description line in {manifest}")

    def test_unquoted_colon_is_quoted_and_idempotent(self):
        desc = "Works across hosts. Speak as the supercomputer: brief, no narration."
        body = "# Supercomputer\n\nBody text.\n"
        content = f"---\nname: supercomputer\ndescription: {desc}\n---\n\n{body}"
        shared = self.write_skill(self.shared / "supercomputer", content)
        claude = self.write_skill(self.home / ".claude/skills/supercomputer", content)

        first = self.sanitize()
        self.assertIn("~/.agents/skills/supercomputer/SKILL.md (quoted)", first.stdout)
        self.assertIn("~/.claude/skills/supercomputer/SKILL.md (quoted)", first.stdout)
        for manifest in (shared, claude):
            self.assertEqual(self.parse_json_description(manifest), desc)
            self.assertTrue(manifest.read_text(encoding="utf-8").endswith(body))

        second = self.sanitize()
        self.assertEqual(second.stdout, "")

    def test_overlong_symlinked_description_is_truncated_within_utf16_limit(self):
        target_dir = self.home / ".bailian/skills/long-skill"
        chunk = "🚀 模型微调与部署 \"fine-tune\", "
        long_desc = chunk * 60
        manifest = self.write_skill(
            target_dir,
            "---\nname: long-skill\nmetadata:\n  version: \"1.0\"\ndescription: >-\n  "
            + long_desc + "\n---\n\n# Body\n",
        )
        for root in (self.shared, self.home / ".pi/agent/skills"):
            root.mkdir(parents=True, exist_ok=True)
            (root / "long-skill").symlink_to(target_dir)

        first = self.sanitize()
        self.assertEqual(first.stdout.count("Fixed "), 1, first.stdout)
        self.assertIn("truncated", first.stdout)
        self.assertTrue((self.shared / "long-skill").is_symlink())
        self.assertTrue((self.home / ".pi/agent/skills/long-skill").is_symlink())

        parsed = self.parse_json_description(manifest)
        utf16_units = len(parsed.encode("utf-16-le")) // 2
        self.assertLessEqual(utf16_units, 1024)
        self.assertTrue(parsed.endswith("…"))
        self.assertIn("version: \"1.0\"", manifest.read_text(encoding="utf-8"))
        self.assertEqual(self.sanitize().stdout, "")

    def test_valid_and_outside_home_skills_are_untouched(self):
        valid_text = (
            "---\nname: valid\ndescription: >-\n  " + ("a" * 1024) + "\n"
            "metadata:\n  items:\n    - description: \"nested: " + ("b" * 1100) + "\"\n---\n\nBody\n"
        )
        valid = self.write_skill(self.shared / "valid", valid_text)
        doc_dir = self.shared / "docs-only"
        doc_dir.mkdir()
        lowercase_doc = doc_dir / "skill.md"
        lowercase_text = "---\nname: doc\ndescription: bad: unquoted colon\n---\n"
        lowercase_doc.write_text(lowercase_text, encoding="utf-8")

        outside = tempfile.TemporaryDirectory(prefix="skill outside ")
        self.addCleanup(outside.cleanup)
        outside_dir = Path(outside.name).resolve() / "app-skill"
        outside_text = "---\nname: app-skill\ndescription: bad: unquoted colon\n---\n"
        outside_manifest = self.write_skill(outside_dir, outside_text)
        (self.shared / "app-skill").symlink_to(outside_dir)

        result = self.sanitize()
        self.assertEqual(result.stdout, "")
        self.assertEqual(valid.read_text(encoding="utf-8"), valid_text)
        self.assertEqual(lowercase_doc.read_text(encoding="utf-8"), lowercase_text)
        self.assertEqual(outside_manifest.read_text(encoding="utf-8"), outside_text)

    def test_non_description_yaml_error_fails_without_modifying_file(self):
        broken = "---\nname: bad: key\ndescription: Valid text\n---\n"
        manifest = self.write_skill(self.shared / "broken", broken)

        result = self.sanitize(success=False)
        self.assertIn("Failed to sanitize", result.stderr)
        self.assertEqual(manifest.read_text(encoding="utf-8"), broken)

    def test_broken_block_scalar_and_crlf_preserved(self):
        content = "---\r\nname: tabbed\r\ndescription: >-\r\n\tRuns jobs: fast\r\nlicense: MIT\r\n---\r\n\r\nBody\r\n"
        manifest = self.write_skill(self.shared / "tabbed", content)

        result = self.sanitize()
        self.assertIn("(quoted)", result.stdout)
        updated = manifest.read_bytes().decode("utf-8")
        self.assertIn("\r\nlicense: MIT\r\n---\r\n\r\nBody\r\n", updated)
        self.assertEqual(self.parse_json_description(manifest), "Runs jobs: fast")


class BailianSkillUpdateTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="bailian skills 'quoted' ")
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name).resolve()
        self.env = {**os.environ, "HOME": str(self.home), "UPDATE": str(UPDATE)}

    def test_prunes_only_bailian_links_from_gemini_dirs(self):
        bailian = self.home / ".bailian/skills/bailian-cli"
        bailian.mkdir(parents=True)
        (bailian / "SKILL.md").write_text("---\nname: bailian-cli\ndescription: Test\n---\n")

        gemini_skills = self.home / ".gemini/skills"
        agy_cli_skills = self.home / ".gemini/antigravity-cli/skills"
        codex_skills = self.home / ".codex/skills"
        for d in (gemini_skills, agy_cli_skills, codex_skills):
            d.mkdir(parents=True)
            (d / "bailian-cli").symlink_to(bailian)
        (gemini_skills / "bailian-gone").symlink_to(self.home / ".bailian/skills/bailian-gone")

        keep = agy_cli_skills / "custom-skill"
        keep.mkdir()
        (keep / "SKILL.md").write_text("keep")

        result = subprocess.run(
            ["fish", "--no-config", "-c", 'source "$UPDATE"; function bl; echo "BL $argv"; end; __u_update_bailian_skills'],
            env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(result.stdout.strip(), "BL skill init --quiet")
        self.assertFalse(gemini_skills.exists())
        self.assertFalse((agy_cli_skills / "bailian-cli").exists())
        self.assertTrue((keep / "SKILL.md").exists())
        self.assertTrue((codex_skills / "bailian-cli").is_symlink())


class PruneDuplicateSkillLinksTests(unittest.TestCase):
    def test_prunes_links_named_like_top_level_shared_skills(self):
        temp = tempfile.TemporaryDirectory(prefix="prune links 'quoted' ")
        self.addCleanup(temp.cleanup)
        home = Path(temp.name).resolve()
        shared = home / ".agents/skills"
        for name in ("orca-cli", "@scope/nested"):
            (shared / name).mkdir(parents=True)
            (shared / name / "SKILL.md").write_text("x")

        grok = home / ".grok/skills"
        agy = home / ".gemini/config/skills"
        pi = home / ".pi/agent/skills"
        codex = home / ".codex/skills"
        for d in (grok, agy, pi, codex):
            d.mkdir(parents=True)
            (d / "orca-cli").symlink_to(shared / "orca-cli")
        (agy / "nested").symlink_to(shared / "@scope/nested")
        (grok / "own").mkdir()

        result = subprocess.run(
            ["fish", "--no-config", "-c", 'source "$UPDATE"; __u_prune_duplicate_skill_links'],
            env={**os.environ, "HOME": str(home), "UPDATE": str(UPDATE)}, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertFalse((grok / "orca-cli").is_symlink())
        self.assertTrue((grok / "own").is_dir())
        self.assertFalse(pi.exists())
        self.assertEqual([p.name for p in agy.iterdir()], ["nested"])
        self.assertTrue((codex / "orca-cli").is_symlink())


if __name__ == "__main__":
    unittest.main()
