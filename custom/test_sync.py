"""Check upstream merges in temporary local repositories, without network access."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock

import sync


def git(repo, *args):
    return subprocess.check_output(["git", *args], cwd=repo, text=True).strip()


def put(root, path, text):
    file = root / path
    file.parent.mkdir(exist_ok=True, parents=True)
    file.write_text(text + "\n", encoding="utf-8", newline="\n")


def commit(repo):
    git(repo, "add", ".")
    git(repo, "commit", "-qm", "fixture")
    return git(repo, "rev-parse", "HEAD")


class SyncTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        self.fork, self.up, self.tree = (root / name for name in ("fork", "upstream", "candidate"))
        for directory in (self.up, self.fork):
            directory.mkdir()
            git(directory, "init", "-q", "-b", "main")
            git(directory, "config", "user.name", "Fixture")
            git(directory, "config", "user.email", "fixture@localhost.invalid")
            git(directory, "config", "core.autocrlf", "false")
            git(directory, "config", "commit.gpgsign", "false")
        original = sync.call

        def local(*args, directory=self.fork, **kw):
            if args[0] != "git" or "push" in args:
                self.fail("Unexpected write or non-git executable")
            return original(*args, directory=directory, **kw)

        for key, value in {"PANEL": str(self.up), "INSTALLER": str(self.up), "ROOT": self.fork, "call": local}.items():
            patch = mock.patch.object(sync, key, value)
            patch.start()
            self.addCleanup(patch.stop)
        put(self.up, "app.txt", "base")
        first = commit(self.up)
        self.before = dict(panel=first, installer=first, version="v1.0.0-custom.1", tag="v1.0.0")
        put(self.fork, "app.txt", "base")
        put(self.fork, "custom/installer/app.txt", "base")
        put(self.fork, "custom/installer/1pctl", "ORIGINAL_VERSION=v1.0.0-custom.1")
        put(self.fork, "custom/installer/quick_start.sh", "version=$" + "{PANEL_CUSTOM_VERSION:-v1.0.0-custom.1}")
        put(self.fork, "custom/upstream.json", json.dumps(self.before))
        put(self.fork, "custom/edge/serve.mjs", "personal")
        put(self.fork, "frontend/src/views/custom/edge/index.vue", "personal ui")

    def stage(self, kind):
        main = commit(self.fork)
        git(self.fork, "worktree", "add", "-q", "--detach", str(self.tree), "HEAD")
        after = dict(self.before, tag="v1.1.0")
        after[kind] = commit(self.up)
        try:
            sync.stage(self.tree, kind, self.before, after, dict(self.before))
        finally:
            self.assertEqual(git(self.fork, "rev-parse", "main"), main)
            self.assertEqual(git(self.fork, "status", "--porcelain"), "")
            self.assertEqual((self.fork/"custom/edge/serve.mjs").read_text(), "personal\n")

    def test_panel_protects_custom_code_and_actions(self):
        put(self.up, "app.txt", "official patch")
        put(self.up, "custom/edge/serve.mjs", "replace")
        put(self.up, "frontend/src/views/custom/edge/index.vue", "replace ui")
        put(self.up, ".github/workflows/other.yml", "replace actions")
        self.stage("panel")
        self.assertEqual((self.tree/"app.txt").read_text(), "official patch\n")
        self.assertEqual((self.tree/"custom/edge/serve.mjs").read_text(), "personal\n")
        self.assertEqual((self.tree/"frontend/src/views/custom/edge/index.vue").read_text(), "personal ui\n")
        self.assertFalse((self.tree/".github/workflows/other.yml").exists())
        self.assertIn(b"v1.1.0-custom.1\n", (self.tree/"custom/installer/1pctl").read_bytes())
        self.assertIn(b"v1.1.0-custom.1}", (self.tree/"custom/installer/quick_start.sh").read_bytes())

    def test_conflict_stops_without_changing_main(self):
        put(self.fork, "app.txt", "personal change")
        put(self.up, "app.txt", "different upstream change")
        with self.assertRaises(subprocess.CalledProcessError):
            self.stage("panel")
        self.assertIn("app.txt", git(self.tree, "diff", "--name-only", "--diff-filter=U"))

    def test_installer_is_confined(self):
        put(self.up, "app.txt", "new installer")
        put(self.up, ".github/workflows/other.yml", "fixture only")
        self.stage("installer")
        self.assertEqual((self.tree/"custom/installer/app.txt").read_text(), "new installer\n")
        self.assertFalse((self.tree/".github").exists())
        self.assertEqual((self.tree/"app.txt").read_text(), "base\n")

    def test_destination_and_commit_validation(self):
        with mock.patch.dict(os.environ, {"GITHUB_REPOSITORY": "unrelated/fork", "GITHUB_REF": "refs/heads/main"}):
            with self.assertRaises(SystemExit):
                sync.ensure_destination()
        with mock.patch.dict(os.environ, {"GITHUB_REPOSITORY": sync.FORK, "GITHUB_REF": "refs/heads/main"}):
            git(self.fork, "remote", "add", "origin", "DISABLED")
            with self.assertRaises(SystemExit):
                sync.ensure_destination()
        for ref in ("main", "0" * 39, "-x", "0"*40+"\n"):
            with self.assertRaises(ValueError):
                sync.sha(ref)


if __name__ == "__main__":
    unittest.main()
