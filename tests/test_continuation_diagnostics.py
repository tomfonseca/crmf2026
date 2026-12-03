"""Synthetic receipt guards and static no-effects checks; never inspect Windows."""
import copy
from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
from build_continuation_diagnostics import metadata  # noqa: E402

BOOT = ROOT / "installer/bootstrap"


def receipt():
    result = {"ui": "wpf", "version": "0.1.0", "signed": False, "lab_only": True, "production_approved": False}
    for arch, number in (("amd64", "1"), ("386", "2")):
        for kind in ("agent", "updater", "msi"):
            result[f"{arch}_{kind}_sha256"] = number * 64
        result[f"{arch}_product_code"] = "{" + number * 8 + "-" + number * 4 + "-4" + number * 3 + "-8" + number * 3 + "-" + number * 12 + "}"
    result["continuation_baseline"] = {"attempt_id": "a" * 32, "arch": "amd64", "prior_at": "2026-01-01T00:00:00Z", "product_code": result["amd64_product_code"]}
    return result


class ContinuationTests(unittest.TestCase):
    def test_valid_receipt_is_downscoped_not_an_authorization(self):
        original = receipt()
        original["origin"] = "https://synthetic.invalid"
        config = metadata(original)
        self.assertNotIn("origin", config)
        self.assertIs(config["signed"], False)
        self.assertIs(config["production_approved"], False)
        self.assertEqual(config["continuation_baseline"], original["continuation_baseline"])
        self.assertIsNot(config["continuation_baseline"], original["continuation_baseline"])

    def test_lab_and_ui_claims_must_be_explicit(self):
        for key, values in {"ui": ("winforms", None), "signed": (True, None), "production_approved": (True, None), "lab_only": (False, None)}.items():
            for value in values:
                with self.subTest(key=key, value=value):
                    data = receipt(); data[key] = value
                    with self.assertRaises(ValueError): metadata(data)

    def test_all_payload_hashes_are_required(self):
        for arch in ("amd64", "386"):
            for kind in ("msi", "agent", "updater"):
                for value in (None, True, "a" * 63, "G" * 64, "a" * 64 + "\n"):
                    with self.subTest(arch=arch, kind=kind, value=value):
                        data = receipt(); data[f"{arch}_{kind}_sha256"] = value
                        with self.assertRaises(ValueError): metadata(data)

    def test_product_identity_is_not_optional_or_nil(self):
        for value in (None, "", "{00000000-0000-0000-0000-000000000000}", "-" * 36):
            data = receipt(); data["amd64_product_code"] = value
            with self.assertRaises(ValueError): metadata(data)

    def test_original_attempt_pin_cannot_be_rebound_or_expanded(self):
        mutations = (lambda p: p.update(attempt_id="../different"), lambda p: p.update(arch="arm64"),
                     lambda p: p.update(prior_at="x" * 41), lambda p: p.update(product_code=receipt()["386_product_code"]),
                     lambda p: p.update(configuration_authorized=True), lambda p: p.pop("prior_at"))
        for mutate in mutations:
            data = copy.deepcopy(receipt()); mutate(data["continuation_baseline"])
            with self.assertRaises(ValueError): metadata(data)

    def test_version_format_and_absent_legacy_pin(self):
        for value in (None, "0.1", "0.1.0 --anything", True):
            data = receipt(); data["version"] = value
            with self.assertRaises(ValueError): metadata(data)
        data = receipt(); del data["continuation_baseline"]
        self.assertNotIn("continuation_baseline", metadata(data))

    def test_read_only_probe_never_runs_agent_or_modifies_state(self):
        source = (BOOT / "NativeInstallationProbe.cs").read_text(encoding="utf-8")
        for token in ("Process.Start", "MsiInstallProduct", "MsiConfigureProduct", "Win32_Product", "SetAccessControl", "CreateDirectory", "FileMode.Create", "File.Delete", "Directory.Delete", ".Start()", ".Stop()", "managed.Open"):
            self.assertNotIn(token, source)
        for token in ("FileAccess.Read", "FileShare.Read", "DriveType.Fixed", '"NTFS"', "ReparsePoint", "MsiQueryProductStateW", "MsiGetProductInfoW", '"VersionString"', '"resume-1619-result.json"', "64 * 1024 * 1024"):
            self.assertIn(token, source)

    def test_diagnostic_links_only_read_only_components(self):
        builder = (ROOT / "scripts/build_continuation_diagnostics.py").read_text(encoding="utf-8")
        for name in ('"SetupPackage.cs"', '"InstallationAssessment.cs"', '"NativeInstallationProbe.cs"', '"ContinuationDiagnostics.cs"'):
            self.assertIn(name, builder)
        for name in ('"Setup.cs"', '"NativeSetupEffects.cs"', '"WpfSetup.cs"', '"MsiPayload.cs"'):
            self.assertNotIn(name, builder)
        self.assertNotIn('subprocess.run([str(output)', builder)
        diagnostic = (BOOT / "ContinuationDiagnostics.cs").read_text(encoding="utf-8")
        self.assertIn("FileMode.CreateNew", diagnostic)
        self.assertIn('{"configuration_authorized",false}', diagnostic)
        self.assertLess(diagnostic.index('args[0] == "--self-test"'), diagnostic.index("NativeInstallationProbe.Read()"))

    def test_continuation_is_explicit_signed_and_live_rechecked(self):
        flow = (BOOT / "SetupFlow.cs").read_text(encoding="utf-8")
        effects = (BOOT / "NativeSetupEffects.cs").read_text(encoding="utf-8")
        self.assertIn("return approved && stage == SetupStage.Existing && profile != null", flow)
        self.assertIn("case SetupAction.ContinueExisting: stage = SetupStage.Installed", flow)
        self.assertIn("InstallationAssessment.Compatible(NativeInstallationProbe.Read())", effects)
        self.assertIn("InstallationAssessment.Compatible(NativeInstallationProbe.Read(scratch))", effects)
        self.assertIn('"installed_continuation_homologated": False', (ROOT / "scripts/build_agent_setup.py").read_text(encoding="utf-8"))
        admission = effects.split("case SetupAction.ContinueExisting:", 1)[1].split("case SetupAction.Install:", 1)[0]
        self.assertNotIn("Scratch();", admission)
        self.assertNotIn("Run(", admission)
        self.assertNotIn("ContinuationDiagnostics", effects)


if __name__ == "__main__":
    unittest.main()
