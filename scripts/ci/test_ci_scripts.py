import os
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import prepare_production
import update_deployment


class UpdateStagingTagTests(unittest.TestCase):
    def setUp(self):
        self.temporary_directory = tempfile.TemporaryDirectory()
        self.path = Path(self.temporary_directory.name) / "values.yaml"
        self.path.write_text('image:\n  tag: "sha-abcdef0"\n')
        self.addCleanup(self.temporary_directory.cleanup)

    @patch("update_deployment.is_ancestor", side_effect=[False, True])
    @patch("update_deployment.resolve_commit", side_effect=["old", "new"])
    def test_updates_tag_when_incoming_commit_is_newer(self, _resolve, _ancestor):
        updated = update_deployment.update_staging_tag(
            self.path, Path("platform"), "new-sha", "staging-newsha"
        )

        self.assertTrue(updated)
        self.assertIn('tag: "staging-newsha"', self.path.read_text())

    @patch("update_deployment.is_ancestor", return_value=True)
    @patch("update_deployment.resolve_commit", side_effect=["new", "old"])
    def test_skips_stale_tag_without_rewriting_values(self, _resolve, _ancestor):
        original = self.path.read_text()

        updated = update_deployment.update_staging_tag(
            self.path, Path("platform"), "old-sha", "staging-oldsha"
        )

        self.assertFalse(updated)
        self.assertEqual(self.path.read_text(), original)


class ProductionTagTests(unittest.TestCase):
    def setUp(self):
        self.temporary_directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary_directory.cleanup)
        root = Path(self.temporary_directory.name)
        self.platform = root / "platform"
        self.deployment = root / "deployment"
        self.platform.mkdir()
        self.deployment.mkdir()
        self._git("init", "-b", "main")
        self._git("config", "user.name", "CI Test")
        self._git("config", "user.email", "ci-test@example.com")
        self._commit("initial")
        self._git("switch", "-c", "staging")
        self._commit("staged")
        self.previous_sha = self._git("rev-parse", "HEAD")
        self._git("switch", "main")
        self._git("merge", "--no-ff", "staging", "-m", "production merge")
        self.production_merge_sha = self._git("rev-parse", "HEAD")
        self._git("switch", "staging")
        self._commit("next")
        self.source_sha = self._git("rev-parse", "HEAD")
        self.values = self.deployment / "helm-charts" / "core" / "values.yaml"
        self.values.parent.mkdir(parents=True)

    def _git(self, *args):
        return subprocess.check_output(
            ["git", "-C", str(self.platform), *args],
            text=True,
        ).strip()

    def _commit(self, content):
        (self.platform / "source.txt").write_text(content)
        self._git("add", "source.txt")
        subprocess.run(
            ["git", "-C", str(self.platform), "commit", "-m", content],
            check=True,
            stdout=subprocess.DEVNULL,
        )

    def _run_prepare(self, current_sha):
        self.values.write_text(
            f'image:\n  tag: "production-{current_sha[:12]}"\n'
        )
        output = self.deployment / "github-output"
        environment = {
            "SOURCE_SHA": self.source_sha,
            "PLATFORM_DIR": str(self.platform),
            "DEPLOYMENT_DIR": str(self.deployment),
            "CHANGED_CORE": "true",
            "CHANGED_WEB": "false",
            "GITHUB_OUTPUT": str(output),
        }
        with patch.dict(os.environ, environment, clear=False):
            prepare_production.main()
        return output.read_text()

    def test_prepares_environment_tags_for_exact_staging_commit(self):
        output = self._run_prepare(self.previous_sha)

        self.assertIn("promote_core=true", output)
        self.assertIn(f"core_source=staging-{self.source_sha[:12]}", output)
        self.assertIn(f"core_target=production-{self.source_sha[:12]}", output)
        self.assertIn("promote_web=false", output)

    def test_accepts_existing_production_merge_with_staging_ancestor(self):
        output = self._run_prepare(self.production_merge_sha)

        self.assertIn("promote_core=true", output)
        self.assertIn(f"core_target=production-{self.source_sha[:12]}", output)

    def test_skips_production_tag_already_at_source_commit(self):
        output = self._run_prepare(self.source_sha)

        self.assertIn("promote_core=false", output)
        self.assertNotIn("core_target=", output)


if __name__ == "__main__":
    unittest.main()
