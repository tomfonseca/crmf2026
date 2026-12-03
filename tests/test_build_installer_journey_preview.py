"""Presentation/build boundaries only; never execute an installer or native effect."""
import importlib.util
from pathlib import Path
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
SPEC = importlib.util.spec_from_file_location("journey_preview_builder", ROOT / "scripts/build_installer_journey_preview.py")
builder = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(builder)


class JourneyPresentationTests(unittest.TestCase):
    def test_exactly_forty_unique_numbered_scenes(self):
        scenes = builder.names()
        self.assertEqual(len(scenes), 40)
        self.assertEqual([s[:2] for s in scenes], [f"{n:02}" for n in range(1, 41)])
        self.assertEqual(scenes[-1], "40-interromper")

    def test_compilation_allowlist_has_no_operational_adapter(self):
        self.assertEqual(len(builder.SOURCES), 4)
        for source in builder.SOURCES:
            self.assertNotIn("bootstrap", source.parts)
            text = source.read_text(encoding="utf-8")
            for forbidden in ("Process.Start(", "ServiceController", "RegistryKey", "NativeSetupEffects", "System.Net", "MySqlConnection", "DllImport("):
                self.assertNotIn(forbidden, text)
        view = (ROOT / "installer/ui/JourneyView.cs").read_text(encoding="utf-8")
        self.assertNotIn("BitmapImage", view)
        self.assertIn("ActionRequested", view)
        self.assertIn("IsReadOnly = !editable", view)
        self.assertIn("JourneyView(bool editableInputs = false)", view)
        self.assertIn("store && i==1", view)
        self.assertIn("Ui.PasswordBox", view)

    def test_default_window_is_installer_not_gallery(self):
        source = (ROOT / "installer/preview-journey/JourneyPreview.cs").read_text(encoding="utf-8")
        live = source.split("internal static class ReferenceRenderer", 1)[0]
        for gallery_control in ("ComboBox", "Viewbox", "BuildCanvas", "Anterior", "Próxima", "ItemsSource"):
            self.assertNotIn(gallery_control, live)
        self.assertIn("Content = root; root.Children.Add(view)", live)
        self.assertIn("view.Width = Double.NaN; view.Height = Double.NaN", live)
        self.assertIn("WindowStyle = WindowStyle.None", live)
        self.assertIn("protected override void SetWindowChrome()", live)
        self.assertIn("WindowChrome.SetWindowChrome", live)
        self.assertIn("new JourneyView(true)", live)
        self.assertIn("view.ClearDraft()", live)
        self.assertIn("ShowDialog()", live)
        self.assertIn("app.Run(new PreviewWindow())", source)

    def test_footer_auto_sizes_and_titlebar_only_closes(self):
        view = (ROOT / "installer/ui/JourneyView.cs").read_text(encoding="utf-8")
        host = (ROOT / "installer/preview-journey/JourneyPreview.cs").read_text(encoding="utf-8")
        self.assertIn("Height = GridLength.Auto, MinHeight = 64", view)
        self.assertNotIn("new GridLength(60)", view)
        self.assertNotIn('"minimize"', host)
        self.assertNotIn('"maximize"', host)
        self.assertIn("ResizeMode = ResizeMode.NoResize", host)
        self.assertNotIn('"minimize"', view)
        self.assertNotIn('"maximize"', view)

    def test_manifest_does_not_request_elevation(self):
        manifest = (builder.PREVIEW / "preview.manifest").read_text(encoding="utf-8")
        self.assertIn('level="asInvoker"', manifest)
        self.assertNotIn("requireAdministrator", manifest)

    def test_offline_gallery_has_forty_selectors_and_comparison(self):
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp)
            builder.gallery(output, builder.names(), True)
            page = (output / "PREVIA-DAS-TELAS.html").read_text(encoding="utf-8")
            self.assertEqual(page.count("data-scene="), 40)
            self.assertIn("Comparar com a referência", page)
            self.assertIn("Content-Security-Policy", page)
            self.assertNotIn("https://", page)


if __name__ == "__main__":
    unittest.main()
