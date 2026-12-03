"""Synthetic archive/source tests only: no runtime downloads, UI or installation."""
import hashlib
import io
import json
from pathlib import Path
import re
import sys
import tempfile
import unittest
import warnings
import xml.etree.ElementTree as ET
import zipfile

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
from build_installer_wpf_preview import LOCK, MAX_PACKAGE, SOURCE, ensure_new_output, verify_package


class WpfDependencyTests(unittest.TestCase):
    def package(self, *, identity="WPF-UI", version="4.3.0", license="MIT", license_type="expression", group=".NETFramework4.7.2", dependencies="", duplicate=False, doctype=""):
        metadata = (doctype + '<package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata>'
                    f'<id>{identity}</id><version>{version}</version><license type="{license_type}">{license}</license>'
                    f'<dependencies><group targetFramework="{group}">{dependencies}</group></dependencies></metadata></package>')
        stream = io.BytesIO()
        with zipfile.ZipFile(stream, "w") as archive:
            archive.writestr("WPF-UI.nuspec", metadata)
            archive.writestr("lib/net472/Wpf.Ui.dll", b"synthetic-not-executable")
            archive.writestr("lib/net8.0/Wpf.Ui.dll", b"not-selected")
            archive.writestr("LICENSE.md", b"license fixture")
            archive.writestr("ThirdPartyNotices.txt", b"notice fixture")
            archive.writestr("../unexpected.exe", b"not-extracted")
            if duplicate:
                with warnings.catch_warnings():
                    warnings.simplefilter("ignore", UserWarning)
                    archive.writestr("lib/net472/Wpf.Ui.dll", b"duplicate")
        data = stream.getvalue()
        spec = {"id": "WPF-UI", "version": "4.3.0", "size": len(data), "sha256": hashlib.sha256(data).hexdigest(),
                "group": ".NETFramework4.7.2", "assembly": "lib/net472/Wpf.Ui.dll", "dependencies": {}}
        return data, spec

    def test_extracts_only_selected_dll_and_notices(self):
        data, spec = self.package()
        assets = verify_package(data, spec)
        self.assertEqual(set(assets), {"Wpf.Ui.dll", "WPF-UI-LICENSE.md", "WPF-UI-ThirdPartyNotices.txt"})
        self.assertEqual(assets["Wpf.Ui.dll"], b"synthetic-not-executable")

    def test_tamper_truncation_and_extra_bytes_rejected(self):
        data, spec = self.package()
        for changed in (data[:-1], b"X" + data[1:], data + b"extra"):
            with self.assertRaisesRegex(ValueError, "integrity"):
                verify_package(changed, spec)

    def test_wrong_identity_version_or_license_rejected(self):
        for override in ({"identity": "Other"}, {"version": "4.4.0"}, {"license": "Other"}, {"license_type": "file"}):
            with self.subTest(override=override):
                data, spec = self.package(**override)
                with self.assertRaisesRegex(ValueError, "unexpected"):
                    verify_package(data, spec)

    def test_wrong_framework_rejected(self):
        data, spec = self.package(group="net8.0")
        with self.assertRaisesRegex(ValueError, "target framework"):
            verify_package(data, spec)

    def test_unexpected_transitive_dependency_rejected(self):
        data, spec = self.package(dependencies='<dependency id="Other" version="1.0"/>')
        with self.assertRaisesRegex(ValueError, "transitive"):
            verify_package(data, spec)

    def test_exact_transitive_dependency_allowed(self):
        data, spec = self.package(dependencies='<dependency id="Other" version="1.0"/>')
        spec["dependencies"] = {"Other": "1.0"}
        self.assertIn("Wpf.Ui.dll", verify_package(data, spec))

    def test_duplicate_zip_members_rejected(self):
        data, spec = self.package(duplicate=True)
        with self.assertRaisesRegex(ValueError, "duplicate"):
            verify_package(data, spec)

    def test_duplicate_dependencies_rejected(self):
        data, spec = self.package(dependencies='<dependency id="Other" version="1.0"/><dependency id="Other" version="1.0"/>')
        spec["dependencies"] = {"Other": "1.0"}
        with self.assertRaisesRegex(ValueError, "transitive"):
            verify_package(data, spec)

    def test_entities_rejected_before_xml_parse(self):
        data, spec = self.package(doctype='<!DOCTYPE package [<!ENTITY secret "forbidden">]>')
        with self.assertRaisesRegex(ValueError, "entities"):
            verify_package(data, spec)

    def test_closure_is_stable_and_pinned(self):
        lock = json.loads(LOCK.read_text(encoding="utf-8"))
        self.assertEqual(lock["version"], "4.3.0")
        packages = lock["packages"]
        self.assertEqual(len(packages), 6)
        versions = {s["id"]: s["version"] for s in packages}
        for spec in packages:
            self.assertRegex(spec["sha256"], r"^[0-9a-f]{64}$")
            self.assertLess(spec["size"], MAX_PACKAGE)
            self.assertNotIn("-", spec["version"])
            for name, version in spec["dependencies"].items():
                self.assertEqual(versions[name], version)


class WpfPreviewBoundaryTests(unittest.TestCase):
    def test_new_output_refuses_prior_delivery(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "preview"
            ensure_new_output(output)
            sentinel = output / "original.txt"
            sentinel.write_bytes(b"preserve")
            with self.assertRaises(FileExistsError):
                ensure_new_output(output)
            self.assertEqual(sentinel.read_bytes(), b"preserve")

    def test_not_elevated(self):
        manifest = ET.parse(SOURCE / "preview.manifest")
        node = manifest.find(".//{urn:schemas-microsoft-com:asm.v3}requestedExecutionLevel")
        self.assertEqual(node.attrib, {"level": "asInvoker", "uiAccess": "false"})

    def test_real_wpf_ui_not_winforms_restyling(self):
        source = (SOURCE / "WpfPreview.cs").read_text(encoding="utf-8")
        for token in ("Ui.FluentWindow", "Ui.TitleBar", "new Ui.Card", "new Ui.InfoBar", "new Ui.TextBox", "new Ui.Button", "new ControlsDictionary", "ApplicationThemeManager.Apply", 'Color("#0867BB")', 'button.Foreground = SystemParameters.HighContrast ? SystemColors.HighlightTextBrush : Brushes.White'):
            self.assertIn(token, source)
        for token in ("System.Windows.Forms", "AntdUI", "ServiceController", "System.Diagnostics", "DllImport", "HttpClient", "WebClient", "Registry", "managed.Create", "Directory.Enumerate"):
            self.assertNotIn(token, source)

    def test_pairing_code_is_larger_and_bold_without_changing_other_fields(self):
        source = (SOURCE / "WpfPreview.cs").read_text(encoding="utf-8")
        self.assertIn('bool pairingCode = false', source)
        self.assertEqual(source.count('pairingCode: true'), 1)
        self.assertIn('"DEMO-NÃO-VÁLIDO", pairingCode: true', source)
        for token in ('input.FontSize = 24', 'input.FontWeight = FontWeights.Bold', 'input.MinHeight = 48', 'Pairing code typography missing'):
            self.assertIn(token, source)

    def test_all_scenes_and_destinations(self):
        source = (SOURCE / "WpfPreview.cs").read_text(encoding="utf-8")
        scenes = re.findall(r'new Scene\("([a-z-]+)"[^\n]+, (null|"[a-z-]+")\)', source)
        self.assertEqual(len(scenes), 34)
        ids = {id for id, _ in scenes}
        self.assertEqual(len(ids), 34)
        for _, target in scenes:
            if target != "null":
                self.assertIn(target.strip('"'), ids)
        for terminal in ("uncertain", "config-uncertain", "requirements", "requirements-pending", "existing-blocked"):
            self.assertEqual(dict(scenes)[terminal], "null")
        self.assertIn('actions.Children.Count != 1', source)

    def test_native_fixture_exercises_default_enter_and_new_export_only(self):
        source = (SOURCE / "WpfPreview.cs").read_text(encoding="utf-8")
        for token in ('AccessKeyManager.ProcessKey(PresentationSource.FromVisual(this), "\\r", false)', 'IsDefault = primary', 'FileMode.CreateNew', 'Directory.Exists(destination)', 'scroll.ExtentWidth > scroll.ViewportWidth', 'Footer outside window'):
            self.assertIn(token, source)
        self.assertEqual(source.count("new FileStream("), 1)
        self.assertIn('IsReadOnly = true', source)

    def test_preview_covers_item_one_without_new_operational_authority(self):
        source = (SOURCE / "WpfPreview.cs").read_text(encoding="utf-8")
        shared = (ROOT / "installer/ui/SetupCopy.cs").read_text(encoding="utf-8")
        for token in ('"requirements-pending"', '"requirements-ready"', '"bank-dirty"', '"saving"', '"saved"', '"config-uncertain"', '"existing-blocked"', '"diagnostics"', '"exit"', '"busy-close"', 'destinationConfirm.IsChecked = true', 'SetupCopy.Welcome', 'SetupCopy.Prerequisites', 'SetupCopy.Uncertain', 'Closing +='):
            self.assertIn(token, source)
        for token in ('não salva identidade', 'Pendente', 'Incompatível', 'Não apague', 'não é parado'):
            self.assertIn(token, shared)
        for forbidden in ('System.IO', 'System.Net', 'Process', 'DllImport', 'Microsoft.Win32'):
            self.assertNotIn(forbidden, shared)
        bootstrap = (ROOT / "installer/bootstrap/WpfSetup.cs").read_text(encoding="utf-8")
        for token in ('SetupCopy.Welcome', 'SetupCopy.Prerequisites', 'SetupCopy.Recovery', 'CloseMessage()', 'MessageBoxResult.No', 'pending || flow.Busy'):
            self.assertIn(token, bootstrap)

    def test_offline_builder_without_runtime_installs(self):
        source = (ROOT / "scripts/build_installer_wpf_preview.py").read_text(encoding="utf-8")
        for token in ("urllib", "requests.", "nuget.exe", "dotnet restore", "msiexec", "build_agent", "installer_preview_dependency"):
            self.assertNotIn(token, source)
        self.assertIn('result.check_returncode()', source)
        self.assertIn('"/warnaserror+"', source)


if __name__ == "__main__":
    unittest.main()
