"""Structural scope checks; real custody acceptance still needs disposable Windows."""
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]


class SetupStageSafetyTests(unittest.TestCase):
    def test_inspector_does_not_import_operational_stage(self):
        source = (ROOT / "cmd/setup-loader/main.go").read_text()
        self.assertNotIn("setupstage", source)
        for text in ("--inspect-bundle", "OperationalApproved", "ElevationRequested"):
            self.assertIn(text, source)

    def test_no_cleanup_elevation_shell_or_ambient_environment(self):
        files = (ROOT / "internal/setupstage").glob("*.go")
        source = "\n".join(p.read_text() for p in files if not p.name.endswith("_test.go"))
        for forbidden in ("os.Remove", "RemoveAll", "os.Chmod", "SetNamedSecurityInfo", "SetSecurityInfo(", "ShellExecute", "TerminateProcess", ".Kill(", "os.Environ", "os.Getenv", "sc.exe", "msiexec", "net/http"):
            self.assertNotIn(forbidden, source)

    def test_new_admission_and_explicit_native_process(self):
        source = (ROOT / "internal/setupstage/native_windows.go").read_text()
        for text in ("CRMF-Loader-Admission-v1.json", "windows.CREATE_NEW", "windows.FOLDERID_ProgramData", "IsElevated()", "windows.DRIVE_FIXED", '"NTFS"', "windows.FILE_FLAG_OPEN_REPARSE_POINT", "setuppublisher.AdmitWorker(ctx, worker)", "nil, nil, false, windows.CREATE_UNICODE_ENVIRONMENT"):
            self.assertIn(text, source)
        self.assertLess(source.index("admissionPath :="), source.index("staged.newDirectory(staged.root)"))

    def test_acl_is_admin_system_and_not_current_user(self):
        source = (ROOT / "internal/setupstage/native_windows.go").read_text()
        self.assertIn('"O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"', source)
        self.assertIn('"O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)"', source)
        for forbidden in ("GetTokenUser", "LookupSID", "CRMFAgent"):
            self.assertNotIn(forbidden, source)

    def test_pins_are_retained_and_uncertain_exit_cannot_close(self):
        source = (ROOT / "internal/setupstage/stage.go").read_text()
        for text in ("uncertain.Store(l, process)", "ErrActive", "l.started = true", "go l.observe(process)", "handoff-intent.json", "handoff-result.json"):
            self.assertIn(text, source)
        self.assertLess(source.index("l.started = true"), source.index('"handoff-intent.json"'))

    def test_publisher_self_admission_precedes_native_factory(self):
        source = (ROOT / "internal/setupstage/stage.go").read_text()
        self.assertLess(source.index("setuppublisher.AdmitSelf(ctx)"), source.index("nativeFactory(report)"))
        self.assertIn("admission: admission", source)

    def test_publisher_not_selected_from_runtime_input(self):
        source = (ROOT / "internal/setuppublisher/admit.go").read_text()
        self.assertIn('const publisherCertificateSHA256 = ""', source)
        self.assertNotIn("os.Getenv", source)
        self.assertNotIn("ReadFile", source)
        self.assertNotIn("CryptQueryObject", (ROOT / "internal/setuppublisher/native_windows.go").read_text().split("func verifyCertificate")[1])

    def test_native_tests_use_synthetic_worker_and_same_lock_primitives(self):
        source = (ROOT / "internal/setupstage/process_windows_test.go").read_text()
        for text in ('"CRMF-worker-fixture.exe"', "openReadGuard(path)", "openDirectory(dir)", "launch(context.Background(), executable, temp)", "PeekNamedPipe"):
            self.assertIn(text, source)
        self.assertNotIn("nativeFactory(", source)
        self.assertNotIn(".start(", source)


if __name__ == "__main__":
    unittest.main()
