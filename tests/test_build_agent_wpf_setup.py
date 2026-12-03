"""Offline/static bootstrap guards. Behavior runs in the C# in-memory fixture."""
from pathlib import Path
import subprocess
import sys
import unittest

ROOT = Path(__file__).resolve().parents[1]
BOOT = ROOT / "installer/bootstrap"


class WpfBootstrapTests(unittest.TestCase):
    def test_ui_selection_is_explicit_and_legacy_default_preserved(self):
        result = subprocess.run([sys.executable, str(ROOT / "scripts/build_agent_setup.py"), "--help"], capture_output=True, check=True)
        self.assertIn(b"--ui {winforms,wpf}", result.stdout)
        self.assertIn(b"--wpf-package-directory", result.stdout)
        builder = (ROOT / "scripts/build_agent_setup.py").read_text(encoding="utf-8")
        self.assertIn('default="winforms"', builder)
        self.assertIn('"signed": False', builder)
        self.assertIn('"production_approved": False', builder)

    def test_wpf_uses_same_package_profile_and_native_contracts(self):
        ui = (BOOT / "WpfSetup.cs").read_text(encoding="utf-8")
        flow = (BOOT / "SetupFlow.cs").read_text(encoding="utf-8")
        builder = (ROOT / "scripts/build_agent_setup.py").read_text(encoding="utf-8")
        self.assertIn('Setup.SelfTest()', ui)
        self.assertIn('Setup.Profile(raw)', flow)
        self.assertIn('Setup.ManagedProfile(profile', flow)
        self.assertIn('managed-profile-check', builder)
        self.assertIn('load_dependencies', builder)
        self.assertIn('workflow.get("native_effects_called") is not False', builder)

    def test_secret_entry_is_masked_and_never_in_process_parameters(self):
        ui = (BOOT / "WpfSetup.cs").read_text(encoding="utf-8")
        backend = (BOOT / "NativeSetupEffects.cs").read_text(encoding="utf-8")
        self.assertIn('code.IsReadOnly = true', ui)
        self.assertIn('code.FontSize = 24', ui)
        self.assertIn('code.FontWeight = FontWeights.Bold', ui)
        self.assertIn('PasswordBox', ui)
        self.assertIn('.SecurePassword', ui)
        self.assertIn('ClearSecrets()', ui)
        self.assertNotRegex(ui, r'\b(?:password|pairingSecret)\.Password\b')
        for token in ('PAIRING_CODE', 'DB_PASSWORD', 'EnvironmentVariables', '"--password', '"--code'):
            self.assertNotIn(token, backend)
        self.assertIn('"pair --state', backend)

    def test_native_effects_keep_signature_and_fresh_state_gates(self):
        source = (BOOT / "NativeSetupEffects.cs").read_text(encoding="utf-8")
        for token in ('if (!Approved', 'Setup.Trusted(Assembly.GetExecutingAssembly().Location)', 'Setup.Trusted(msi)', 'Setup.Trusted(Agent)', 'MsiPayload.ExtractVerified', 'CRMF-InstallTest', 'CRMF-Setup-*', 'FileMode.CreateNew', 'Global\\CRMF-Setup-Wpf', 'ui_runtime_files'):
            self.assertIn(token, source)
        for token in ('Directory.Delete', 'File.Delete', 'Reset', 'Restart', 'Stop()', 'MsiInstallProduct'):
            self.assertNotIn(token, source)

    def test_uncertain_effects_are_terminal_and_original_profile_preserved(self):
        source = (BOOT / "SetupFlow.cs").read_text(encoding="utf-8")
        self.assertIn('lock (sync) stage = SetupStage.Unconfirmed', source)
        self.assertIn('return stage == SetupStage.Paired', source)
        self.assertIn('if (busy) return false', source)
        self.assertIn('action == SetupAction.Pair && !destinationConfirmed', source)
        self.assertIn('new Dictionary<string, object>(profile)', source)
        self.assertNotIn('Thread.Sleep', source)
        self.assertNotIn('while (', source)

    def test_fixtures_have_no_native_adapter_or_host_inspection(self):
        source = (BOOT / "SetupFlowTests.cs").read_text(encoding="utf-8")
        for token in ('new NativeSetupEffects', 'HasExisting()', 'ServiceController', 'Process.Start', 'Registry.GetValue', 'WinVerifyTrust'):
            self.assertNotIn(token, source)
        self.assertIn('new MemoryEffects()', source)
        self.assertIn('ManualResetEventSlim', source)
        self.assertIn('window.Validate()', source)

    def test_builder_never_executes_operational_executable(self):
        source = (ROOT / "scripts/build_agent_setup.py").read_text(encoding="utf-8")
        self.assertNotIn('subprocess.run([str(output)', source)
        self.assertIn('"/target:exe"', source)
        self.assertIn('"/target:winexe"', source)
        self.assertIn('ui_assets.items()', source)
        self.assertIn('"installed_continuation_supported": args.ui == "wpf"', source)
        self.assertIn('"installed_continuation_homologated": False', source)
        self.assertIn('"graphical_secret_entry_supported": args.secret_input_mode == "pipe-v1"', source)
        self.assertIn('"setup_secret_channel_approved": False', source)
        self.assertIn('"secret_channel_security_accepted": False', source)
        self.assertNotIn('urllib.request', source)


if __name__ == "__main__":
    unittest.main()
