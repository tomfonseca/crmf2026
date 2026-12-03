"""Pure synthetic archive checks; never load/execute a third-party assembly."""
import hashlib
import io
import json
from pathlib import Path
import sys
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
from installer_preview_dependency import verify_archive


class PreviewDependencyTests(unittest.TestCase):
    def package(self, *, identity="AntdUI", version="2.4.21", license="Apache-2.0", dependencies="", duplicate=False):
        assembly = b"synthetic-non-executable-assembly"
        meta = ('<package xmlns="http://schemas.microsoft.com/packaging/2012/06/nuspec.xsd"><metadata>'
                f'<id>{identity}</id><version>{version}</version><license>{license}</license>'
                '<dependencies><group targetFramework=".NETFramework4.0">'
                f'{dependencies}</group></dependencies></metadata></package>')
        stream = io.BytesIO()
        with zipfile.ZipFile(stream, "w") as archive:
            archive.writestr("AntdUI.nuspec", meta)
            archive.writestr("lib/net40/AntdUI.dll", assembly)
            if duplicate:
                import warnings
                with warnings.catch_warnings():
                    warnings.simplefilter("ignore", UserWarning)
                    archive.writestr("lib/net40/AntdUI.dll", assembly)
        data = stream.getvalue()
        pin = {"id": "AntdUI", "version": "2.4.21", "license": "Apache-2.0",
               "package_size": len(data), "package_sha256": hashlib.sha256(data).hexdigest(),
               "assembly_entry": "lib/net40/AntdUI.dll", "assembly_size": len(assembly),
               "assembly_sha256": hashlib.sha256(assembly).hexdigest()}
        return data, pin, assembly

    def test_exact_pinned_archive(self):
        data, pin, assembly = self.package()
        self.assertEqual(verify_archive(data, pin), assembly)

    def test_archive_tampering_or_truncation_rejected(self):
        data, pin, _ = self.package()
        for changed in (data + b"extra", data[:-1], b"x" + data[1:]):
            with self.assertRaises(ValueError):
                verify_archive(changed, pin)

    def test_wrong_identity_version_or_license_rejected(self):
        for override in ({"identity": "Other"}, {"version": "2.4.22"}, {"license": "Other"}):
            with self.subTest(override=override):
                data, pin, _ = self.package(**override)
                with self.assertRaisesRegex(ValueError, "identity or license"):
                    verify_archive(data, pin)

    def test_unexpected_transitive_dependencies_rejected(self):
        data, pin, _ = self.package(dependencies='<dependency id="Other" version="1.0" />')
        with self.assertRaisesRegex(ValueError, "transitive"):
            verify_archive(data, pin)

    def test_duplicate_zip_entries_rejected(self):
        data, pin, _ = self.package(duplicate=True)
        with self.assertRaisesRegex(ValueError, "duplicate"):
            verify_archive(data, pin)

    def test_assembly_hash_and_size_pinned(self):
        for key, value in (("assembly_sha256", "0" * 64), ("assembly_size", 1)):
            data, pin, _ = self.package()
            pin[key] = value
            with self.assertRaises(ValueError):
                verify_archive(data, pin)

    def test_release_lock_is_stable_and_bounded(self):
        pin = json.loads((ROOT / "installer/preview/antdui.lock.json").read_text(encoding="utf-8"))
        self.assertEqual(pin["version"], "2.4.21")
        self.assertNotIn("-", pin["version"])
        self.assertTrue(pin["url"].startswith("https://api.nuget.org/v3-flatcontainer/antdui/2.4.21/"))
        self.assertEqual(pin["framework"], "net40")
        self.assertEqual(len(pin["package_sha256"]), 64)
        self.assertLess(pin["package_size"], 16 * 1024 * 1024)
        self.assertTrue((ROOT / "installer/preview" / pin["license_file"]).is_file())


if __name__ == "__main__":
    unittest.main()
