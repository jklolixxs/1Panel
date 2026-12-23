import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import migrate


class PersonalUpgradeVersionTest(unittest.TestCase):
    def test_accepts_newer_personal_release_with_matching_database_version(self):
        marker = migrate.check_source(
            "v2.6.1-xray.3", "v2.6.1-xray.3", "v2.6.1-xray.4"
        )

        self.assertEqual(marker, "from-xray")

    def test_rejects_database_version_mismatch(self):
        with self.assertRaisesRegex(RuntimeError, "版本与面板记录不一致"):
            migrate.check_source(
                "v2.6.1-xray.3", "v2.6.1-xray.2", "v2.6.1-xray.4"
            )

    def test_rejects_same_or_older_target_release(self):
        for target in ("v2.6.1-xray.3", "v2.6.1-xray.2"):
            with self.subTest(target=target):
                with self.assertRaisesRegex(RuntimeError, "必须高于"):
                    migrate.check_source("v2.6.1-xray.3", "v2.6.1-xray.3", target)

    def test_orders_upstream_versions_before_personal_build_numbers(self):
        self.assertLess(
            migrate.version_key("v2.6.1-xray.99"),
            migrate.version_key("v2.6.2-xray.1"),
        )


if __name__ == "__main__":
    unittest.main()
