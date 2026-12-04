"""CI gate for new SQL; historical exceptions are pinned, never name-only."""
import hashlib
import json
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[1]
MANUAL = "-- crmf:manual-migration"


def violations(text):
    if text.splitlines()[:1] == [MANUAL]:
        return []
    # Goose Down is not executed by CD. Keep dollar-quoted function bodies:
    # destructive SQL inside a new function still requires explicit review.
    up = re.split(r"(?mi)^\s*--\s*\+goose\s+Down\s*$", text, maxsplit=1)[0]
    up = re.sub(r"/\*.*?\*/|--[^\n]*", " ", up, flags=re.S)
    return re.findall(r"\b(?:DROP\s+(?:TABLE|COLUMN)|RENAME|ALTER\s+COLUMN\b[^;]*?\bTYPE|TRUNCATE|DELETE\s+FROM)\b", up, re.I)


class MigrationPolicyTests(unittest.TestCase):
    def test_destructive_up_requires_first_line_manual_marker(self):
        for sql in ("DROP TABLE x;", "ALTER TABLE x DROP COLUMN y;", "ALTER TABLE x RENAME TO y;",
                    "ALTER TABLE x ALTER COLUMN y TYPE bigint;", "TRUNCATE x;", "DELETE\nFROM x;",
                    "DROP /* comment */ TABLE x;", "delete -- comment\n from x;"):
            with self.subTest(sql=sql):
                self.assertTrue(violations("-- +goose Up\n" + sql))
                self.assertFalse(violations(MANUAL + "\n-- +goose Up\n" + sql))
                self.assertTrue(violations("\n" + MANUAL + "\n" + sql))

    def test_down_comments_and_additive_sql_are_allowed(self):
        self.assertFalse(violations("-- +goose Up\n-- DROP TABLE x;\nCREATE TABLE x(id int);\n"
                                    "/* DELETE FROM x; */\n-- +goose Down\nDROP TABLE x;"))

    def test_repository_migrations(self):
        historical = json.loads((ROOT / "tests/fixtures/migration-policy-history.json").read_text())
        for path in sorted((ROOT / "migrations").rglob("*.sql")):
            with self.subTest(path=path):
                data = path.read_bytes()
                name = path.relative_to(ROOT).as_posix()
                if name in historical:
                    self.assertEqual(hashlib.sha256(data).hexdigest(), historical[name],
                                     "Historical SQL changed; append a new migration instead")
                else:
                    self.assertFalse(violations(data.decode("utf-8")),
                                     "Destructive Up SQL requires first-line " + MANUAL)


if __name__ == "__main__":
    unittest.main()
