"""Preview scope and packaging regressions; no installation or host inspection."""
from __future__ import annotations

import importlib.util
from pathlib import Path
import re
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
SPEC = importlib.util.spec_from_file_location("build_installer_preview", ROOT / "scripts/build_installer_preview.py")
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class InstallerVisualPreviewTests(unittest.TestCase):
    def test_manifest_is_separate_and_never_elevates(self):
        doc = ET.parse(MODULE.MANIFEST)
        ns = {"a": "urn:schemas-microsoft-com:asm.v1", "t": "urn:schemas-microsoft-com:asm.v3"}
        self.assertEqual(doc.find(".//t:requestedExecutionLevel", ns).attrib["level"], "asInvoker")
        self.assertEqual(doc.find("a:assemblyIdentity", ns).attrib["name"], "CRMF.InstallerVisualPreview")
        original = ET.parse(ROOT / "installer/bootstrap/app.manifest")
        self.assertEqual(original.find(".//t:requestedExecutionLevel", ns).attrib["level"], "requireAdministrator")

    def test_does_not_link_installer_agent_or_mutation_apis(self):
        source = MODULE.SOURCE.read_text(encoding="utf-8")
        # Regression checks, not a security sandbox or runtime I/O trace.
        for forbidden in ("DllImport", "Process.Start", "ServiceController", "Microsoft.Win32", "System.Net",
                          "HttpClient", "WebClient", "System.Management", "Assembly.Load", "msiexec",
                          "Environment.GetFolderPath", "GetEnvironmentVariable", "File.Read", "File.Write",
                          "Directory.GetFiles", "Clipboard.", "MsiPayload", "CRMF.Agent"):
            with self.subTest(forbidden=forbidden):
                self.assertNotIn(forbidden, source)
        builder = (ROOT / "scripts/build_installer_preview.py").read_text(encoding="utf-8")
        self.assertNotIn("/resource:", builder)
        self.assertNotIn("bootstrap/Setup.cs", builder)
        self.assertIn('"/warnaserror+"', builder)

    def test_all_scenes_are_unique_and_routes_resolve(self):
        source = MODULE.SOURCE.read_text(encoding="utf-8")
        scenes = re.findall(r'new Scene\("([^"]+)"[^\n]+, (null|"[^"]+")\)', source)
        ids = [scene[0] for scene in scenes]
        self.assertEqual(len(ids), 23)
        self.assertEqual(len(ids), len(set(ids)))
        for _, target in scenes:
            if target != "null":
                self.assertIn(target.strip('"'), ids)
        for required in ("existing", "uncertain", "expired", "invalid", "used", "bank-error",
                         "failed-before", "failed-after", "test-fail", "success"):
            self.assertIn(required, ids)

    def test_inputs_are_fake_and_noneditable(self):
        source = MODULE.SOURCE.read_text(encoding="utf-8")
        self.assertIn("ReadOnly = true", source)
        self.assertIn("UseSystemPasswordChar = secret", source)
        self.assertIn("Não informe credenciais reais", source)
        self.assertIn('Field("Código fictício', source)
        self.assertIn("DEMO-NÃO-VÁLIDO", source)
        self.assertIn("ingest.synthetic.invalid", source)
        self.assertNotIn("crmfarma.app.br", source)

    def test_no_automatic_retry_or_destructive_failure_action(self):
        source = MODULE.SOURCE.read_text(encoding="utf-8")
        self.assertIn('Current.Id == "uncertain" && actions.Controls.Count != 1', source)
        self.assertIn("não gere outra chave", source)
        self.assertNotIn("new Timer", source)
        self.assertIn("ProcessDialogKey(Keys.Enter)", source)
        self.assertIn("SystemInformation.HighContrast", source)
        self.assertIn("viewport.AutoScroll = true", source)

    def test_antdui_is_used_not_just_restyled_native_controls(self):
        source = MODULE.SOURCE.read_text(encoding="utf-8")
        for control in ("AntdUI.Steps", "AntdUI.Input", "AntdUI.Alert", "AntdUI.Progress", "AntdUI.Button"):
            self.assertIn("new " + control, source)
        self.assertIn('TextTitle = failure ? "Atenção" : "Informação"', source)
        self.assertIn("AntdUI.Config.Animation = false", source)
        self.assertIn("CountControls<AntdUI.Input>", source)

    def test_does_not_replace_existing_delivery_or_receipt(self):
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp) / "preview.exe"
            MODULE.ensure_new_output(output)
            for path in (output, output.with_suffix(".receipt.json"), output.parent / "AntdUI.dll",
                         output.parent / "AntdUI-LICENSE.txt"):
                path.write_bytes(b"preserve")
                with self.assertRaisesRegex(ValueError, "preserve"):
                    MODULE.ensure_new_output(output)
                self.assertEqual(path.read_bytes(), b"preserve")
                path.unlink()


if __name__ == "__main__":
    unittest.main()
