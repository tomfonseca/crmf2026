"""Bad invocations must stop before any fixture/database initialization."""
import os
from pathlib import Path
import shutil
import subprocess
import unittest

ROOT = Path(__file__).resolve().parents[1]


def bash_path():
    if os.name != "nt":
        return shutil.which("bash")
    # System32/bash.exe can be a WSL launcher, not a usable local shell.
    # Resolve Git Bash explicitly; never start/change a WSL distribution.
    found = shutil.which("bash")
    if found and not {p.lower() for p in Path(found).parts}.intersection(
        {"system32", "syswow64"}
    ):
        return str(Path(found).resolve())
    git = shutil.which("git")
    if git:
        parent = Path(git).resolve().parent
        # Git may live in cmd/, mingw64/bin/ or ucrt64/bin/.
        for root in (parent, *list(parent.parents)[:2]):
            for candidate in (root / "bin/bash.exe", root / "usr/bin/bash.exe"):
                if candidate.is_file():
                    return str(candidate)
    return None


BASH = bash_path()


@unittest.skipUnless(BASH, "local Git Bash/bash not available")
class LinxCursorFixtureInvocation(unittest.TestCase):
    harness = "tests/integration/linxbig-cursor.sh"

    def assert_rejected(self, *args):
        # No BASH_ENV or application/ERP configuration reaches the child.
        env = {"PATH": os.environ.get("PATH", "")}
        if "SYSTEMROOT" in os.environ:
            env["SYSTEMROOT"] = os.environ["SYSTEMROOT"]
        result = subprocess.run(
            [BASH, "--noprofile", "--norc", self.harness, *args],
            cwd=ROOT, env=env, capture_output=True, text=True, timeout=5,
            check=False,
        )
        self.assertEqual(result.returncode, 2, result.stderr)
        self.assertEqual(result.stdout, "")

    def test_no_binary_is_rejected(self):
        self.assert_rejected()

    def test_arbitrary_binary_path_is_rejected(self):
        self.assert_rejected("/not-the-suite")

    def test_extra_arguments_are_rejected(self):
        self.assert_rejected("/suite", "must-not-run")


@unittest.skipUnless(BASH, "local Git Bash/bash not available")
class ParquetDecodeFixtureInvocation(LinxCursorFixtureInvocation):
    harness = "tests/integration/parquet-decode.sh"


@unittest.skipUnless(BASH, "local Git Bash/bash not available")
class ReadGenerationLedgerFixtureInvocation(LinxCursorFixtureInvocation):
    harness = "tests/integration/read-generation-ledger.sh"

    def test_extra_arguments_are_rejected(self):
        self.assert_rejected("/suite", "/fixture.sql", "must-not-run")
