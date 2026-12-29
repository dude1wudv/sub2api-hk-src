import unittest
from unittest.mock import patch
import release


class BranchUpgradeTests(unittest.TestCase):
    def test_only_reviewed_8k_migration_can_be_pending_before_upgrade(self):
        source = release.SOURCE / "backend/migrations"
        candidate = {p.name:release.digest(p.read_bytes().replace(b"\r\n", b"\n").strip()) for p in source.glob("*.sql")}
        before = dict(candidate)
        name = "254_allow_8k_image_usage.sql"
        for filename in release.HK_033_MIGRATIONS:
            before.pop(filename)

        def verify(rows, upgrading):
            with patch.object(release, "sql", return_value="\n".join(f"{k}|{v}" for k,v in rows.items())):
                return release.migrations(upgrading=upgrading)

        self.assertEqual(verify(before, True), len(before))
        self.assertEqual(verify(candidate, True), len(candidate))
        self.assertEqual(verify(candidate, False), len(candidate))
        with self.assertRaises(RuntimeError):
            verify(before, False)
        for invalid in ({**before, next(iter(before)): "changed"}, {**before, name: "changed"},
                        {**before, "254_extra.sql": "extra"}, dict(list(before.items())[1:]), {}):
            with self.assertRaises(RuntimeError):
                verify(invalid, True)
