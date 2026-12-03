"""Native LAB builder tests use public synthetic bytes only."""
import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location("build_setup_loader", ROOT / "scripts/build_setup_loader.py")
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class NativeLoaderTests(unittest.TestCase):
    def fixture(self, directory):
        receipt = directory / "synthetic.receipt.json"
        worker = directory / "synthetic.exe"
        worker.write_bytes(b"public synthetic PE placeholder, never executed")
        config = (ROOT / "installer/preview-wpf/preview.config").read_bytes()
        worker.with_suffix(".exe.config").write_bytes(config)
        companion = {}
        for name in MODULE.NAMES[2:]:
            data = ("public synthetic DLL placeholder: " + name).encode()
            (directory / name).write_bytes(data)
            companion[name] = MODULE.digest(data)
        for name in MODULE.NOTICES:
            data = b"public synthetic notice fixture"
            (directory / name).write_bytes(data)
            companion[name] = MODULE.digest(data)
        data = dict(ui="wpf", signed=False, production_approved=False,
                    setup_secret_channel_approved=False, secret_channel_security_accepted=False,
                    sha256=MODULE.digest(worker.read_bytes()), config_sha256=MODULE.digest(config),
                    companion_sha256=companion)
        receipt.write_text(json.dumps(data), encoding="utf-8")
        return receipt, data

    def test_closed_bundle_and_generated_pins(self):
        with tempfile.TemporaryDirectory() as temporary:
            receipt, _ = self.fixture(Path(temporary))
            payload, pins, notices = MODULE.load_worker(receipt)
            self.assertEqual(tuple(payload), MODULE.NAMES)
            self.assertEqual(len(pins), 8)
            self.assertEqual(set(notices), set(MODULE.NOTICES))
            source = MODULE.generated_source(pins)
            self.assertIn("//go:embed payload/*", source)
            self.assertNotIn(temporary, source)
            for pin in pins:
                self.assertIn(pin["sha256"], source)

    def test_each_resource_corruption_rejected(self):
        for name in MODULE.NAMES:
            with self.subTest(name=name), tempfile.TemporaryDirectory() as temporary:
                directory = Path(temporary)
                receipt, _ = self.fixture(directory)
                path = directory / ("synthetic.exe" if name == MODULE.WORKER else "synthetic.exe.config" if name.endswith(".config") else name)
                path.write_bytes(b"changed synthetic bytes")
                with self.assertRaises(ValueError):
                    MODULE.load_worker(receipt)

    def test_worker_cannot_grant_approval(self):
        for flag in ("signed", "production_approved", "setup_secret_channel_approved", "secret_channel_security_accepted"):
            for value in (True, None, 0):
                with self.subTest(flag=flag, value=value), tempfile.TemporaryDirectory() as temporary:
                    receipt, data = self.fixture(Path(temporary))
                    data[flag] = value
                    receipt.write_text(json.dumps(data))
                    with self.assertRaises(ValueError):
                        MODULE.load_worker(receipt)

    def test_changed_config_rejected_even_with_rebound_hash(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            receipt, data = self.fixture(directory)
            config = b'<configuration><runtime><appDomainManagerAssembly value="synthetic"/></runtime></configuration>'
            (directory / "synthetic.exe.config").write_bytes(config)
            data["config_sha256"] = hashlib.sha256(config).hexdigest()
            receipt.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "CLR startup"):
                MODULE.load_worker(receipt)

    def test_receipt_duplicate_properties_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            receipt, _ = self.fixture(Path(temporary))
            receipt.write_text('{"ui":"wpf","ui":"wpf"}')
            with self.assertRaisesRegex(ValueError, "duplicate"):
                MODULE.load_worker(receipt)

    def test_pe_parser_rejects_arbitrary_truncation(self):
        for length in (0, 2, 63, 64, 1024):
            with self.assertRaises(ValueError):
                MODULE.native_layout(b"MZ" + b"\0" * length, "amd64")

    def test_no_operational_launch_or_managed_dependencies(self):
        code = (ROOT / "cmd/setup-loader/main.go").read_text()
        for forbidden in ("os/exec", "syscall", "unsafe", "ShellExecute", "CreateProcess", "LoadLibrary", "os.Open", "os.WriteFile", "net/http"):
            self.assertNotIn(forbidden, code)
        for flag in ("managed_execution", "elevation_requested", "operational_approved", "custody_accepted"):
            self.assertIn(flag, code)
        self.assertIn(b'level="asInvoker"', MODULE.MANIFEST)
        self.assertIn(b'uiAccess="false"', MODULE.MANIFEST)

    def test_no_arbitrary_notice_files_from_receipt(self):
        with tempfile.TemporaryDirectory() as temporary:
            receipt, data = self.fixture(Path(temporary))
            data["companion_sha256"]["do-not-read.txt"] = "0" * 64
            receipt.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "closed runtime/notice set"):
                MODULE.load_worker(receipt)

    def test_existing_output_is_preserved(self):
        if MODULE.os.name != "nt":
            self.skipTest("Windows builder")
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            receipt, _ = self.fixture(directory)
            with self.assertRaisesRegex(ValueError, "new output"):
                MODULE.build(receipt, directory)
            self.assertTrue(receipt.exists())


if __name__ == "__main__":
    unittest.main()
