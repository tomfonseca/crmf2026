"""Static policy regressions complement real Go/C# frame and process tests."""
from pathlib import Path
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
from build_agent_msi import build  # noqa: E402


class SecretChannelTests(unittest.TestCase):
    def test_transport_is_local_child_stdio_without_secret_arguments(self):
        code = (ROOT / "installer/bootstrap/SetupSecretTransport.cs").read_text(encoding="utf-8")
        for text in ("SetupChildProcess.Start(executable, nonsecretArguments)", "process.Input", "process.Output", "process.Error", "secret.WriteFrame(pipe, action)", "secret.Dispose()", "WaitForExit(120000)"):
            self.assertIn(text, code)
        for text in ("EnvironmentVariables", ".Kill(", "NamedPipeServerStream", "TcpListener", "File.Write", "GetString", "StandardInput.Write", "secret.ToString"):
            self.assertNotIn(text, code)

    def test_native_child_uses_only_explicit_stdio_handle_list(self):
        code = (ROOT / "installer/bootstrap/SetupChildProcess.cs").read_text(encoding="utf-8")
        for text in ("CreateProcessW(executable", "PROC_THREAD_ATTRIBUTE_HANDLE_LIST", "new IntPtr(0x00020002)", "new IntPtr(3 * IntPtr.Size)", "0x08080000", "STARTF_USESTDHANDLES", "DuplicateHandle", "DeleteProcThreadAttributeList", "DllImportSearchPath.System32", "Path.GetFullPath(executable) != executable"):
            self.assertIn(text, code)
        for forbidden in ("Process.Start", "cmd.exe", "powershell", "TerminateProcess", "CreateProcessAsUser", "ShellExecute", "NamedPipeServerStream", "catch {"):
            self.assertNotIn(forbidden, code)

    def test_ambient_positive_control_is_test_only_and_both_parent_layouts_tested(self):
        code = (ROOT / "installer/bootstrap/SetupHandleTests.cs").read_text(encoding="utf-8")
        self.assertLess(code.index("#if CRMF_SETUP_TEST"), code.index("class SetupHandleTests"))
        for text in ("PeekNamedPipe", "PositiveControl(fixture, number)", "exit != 23", "Ambient handle inherited by curated child"):
            self.assertIn(text, code)
        builder = (ROOT / "scripts/build_agent_setup.py").read_text(encoding="utf-8")
        for text in ('"/platform:x86"', 'secret_channel_x86_parent_self_test', '"--handle-probe"', '"--ambient-probe"', 'rejected_handle.returncode != 2'):
            self.assertIn(text, builder)

    def test_authenticode_import_is_system32_only_not_an_elevation_claim(self):
        code = (ROOT / "installer/bootstrap/Setup.cs").read_text(encoding="utf-8")
        self.assertIn('[DefaultDllImportSearchPaths(DllImportSearchPath.System32)]\n [DllImport("wintrust.dll"', code)
        native = (ROOT / "installer/bootstrap/SetupChildProcess.cs").read_text(encoding="utf-8")
        self.assertEqual(native.count('[DllImport("kernel32.dll"'), native.count('[DefaultDllImportSearchPaths(DllImportSearchPath.System32)]'))

    def test_owned_buffers_zeroed_without_plaintext_wpf_string(self):
        secret = (ROOT / "installer/bootstrap/SetupSecret.cs").read_text(encoding="utf-8")
        for text in ("SecureString", "Marshal.ZeroFreeGlobalAllocUnicode", "Array.Clear(chars", "Array.Clear(bytes", "consumed = true", "bytes.Length >> 8"):
            self.assertIn(text, secret)
        ui = (ROOT / "installer/bootstrap/WpfSetup.cs").read_text(encoding="utf-8")
        self.assertIn(".SecurePassword", ui)
        self.assertNotRegex(ui, r"\b(?:password|pairingSecret)\.Password\b")
        self.assertIn("finally { ClearSecrets(); }", ui)
        self.assertIn("pairingSecret.FontSize = 24", ui)

    def test_channel_requires_separate_operational_acceptance(self):
        code = (ROOT / "installer/bootstrap/NativeSetupEffects.cs").read_text(encoding="utf-8")
        self.assertIn('"setup_secret_channel_approved"', code)
        self.assertIn("Setup input channel not accepted for operational use", code)
        self.assertIn("if (pipeMode && sensitive)", code)
        self.assertIn("else if (secret != null)", code)
        builder = (ROOT / "scripts/build_agent_setup.py").read_text(encoding="utf-8")
        self.assertIn('"setup_secret_channel_approved": False', builder)
        self.assertIn('"signed": False', builder)
        self.assertIn('default="terminal"', builder)
        self.assertIn('"setup-input-capabilities"', builder)
        self.assertIn('"/define:CRMF_SETUP_TEST"', builder)
        self.assertIn('rejected_probe.returncode != 2', builder)
        ui = (ROOT / "installer/bootstrap/WpfSetup.cs").read_text(encoding="utf-8")
        guarded = ui.split('#if CRMF_SETUP_TEST', 1)[1].split('#endif', 1)[0]
        self.assertIn('--secret-input-self-test', guarded)

    def test_frame_read_precedes_open_and_has_no_console_fallback(self):
        code = (ROOT / "cmd/agent/managed.go").read_text(encoding="utf-8")
        self.assertLess(code.index("supplied, err = deps.setupInput"), code.index("store, e = managed.Open"))
        self.assertLess(code.index("supplied, err = deps.setupInput"), code.index("store, e = managed.Create"))
        self.assertIn('inputMode != "" && inputMode != "pipe-v1"', code)
        self.assertIn("defer clear(supplied)", code)

    def test_contract_probes_never_open_agent_state(self):
        code = (ROOT / "cmd/agent/setup_input.go").read_text(encoding="utf-8")
        for text in ("managed.Open", "managed.Create", "exec.Command", "log.Print"):
            self.assertNotIn(text, code)
        self.assertIn("os.ModeNamedPipe", code)
        self.assertIn("defer clear(secret)", code)
        fixture = (ROOT / "installer/bootstrap/SetupSecretTests.cs").read_text(encoding="utf-8")
        for text in ('"setup-init ', '"pair --state', "new NativeSetupEffects"):
            self.assertNotIn(text, fixture)
        self.assertIn("setup-input-check --purpose", fixture)

    def test_msi_builder_refuses_overwrite_before_tool_or_binary_access(self):
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp) / "preserved.msi"
            output.write_bytes(b"synthetic immutable payload")
            with self.assertRaisesRegex(ValueError, "preserve existing MSI"):
                build("amd64", "0.1.1", Path("absent-wix"), output, Path("absent-binaries"))
            self.assertEqual(output.read_bytes(), b"synthetic immutable payload")


if __name__ == "__main__":
    unittest.main()
