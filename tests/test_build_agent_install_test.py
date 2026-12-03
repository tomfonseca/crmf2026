"""Pure synthetic package tests; never execute an agent or install anything."""
from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location("build_agent_install_test", ROOT / "scripts/build_agent_install_test.py")
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class LocalInstallTestPackage(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.package = Path(self.temporary.name)
        self.receipt = {"version": "0.1.0", "lab_only": True, "signed": False, "production_approved": False}
        for arch in ("amd64", "386"):
            folder = self.package / arch
            folder.mkdir()
            for kind in ("msi", "agent", "updater"):
                name = "agent.msi" if kind == "msi" else kind + ".exe"
                data = ("synthetic-not-executable-" + arch + kind).encode()
                (folder / name).write_bytes(data)
                self.receipt[f"{arch}_{kind}_sha256"] = hashlib.sha256(data).hexdigest()
        self.save()

    def save(self):
        (self.package / "CRMF-Setup-lab.receipt.json").write_text(json.dumps(self.receipt), encoding="utf-8")

    def test_exact_lab_scope(self):
        result, payloads = MODULE.metadata(self.package)
        self.assertEqual(result["mode"], "local-installation-test")
        self.assertIs(result["signed"], False)
        self.assertIs(result["production_approved"], False)
        self.assertEqual(set(payloads), {"amd64", "386"})
        self.assertNotIn("origin", result)
        self.assertEqual(result["386_updater_sha256"], self.receipt["386_updater_sha256"])

    def test_refuses_promoting_production(self):
        for key, value in (("lab_only", False), ("signed", True), ("production_approved", True), ("signed", 0)):
            with self.subTest(key=key, value=value):
                before = dict(self.receipt)
                self.receipt[key] = value
                self.save()
                with self.assertRaises(ValueError):
                    MODULE.metadata(self.package)
                self.receipt = before

    def test_frozen_payload_changes_rejected(self):
        for arch in ("amd64", "386"):
            for name in ("agent.msi", "agent.exe"):
                with self.subTest(arch=arch, name=name):
                    path = self.package / arch / name
                    before = path.read_bytes()
                    path.write_bytes(before + b"-changed")
                    with self.assertRaises(ValueError):
                        MODULE.metadata(self.package)
                    path.write_bytes(before)

    def test_invalid_version_rejected(self):
        self.receipt["version"] = "../other"
        self.save()
        with self.assertRaises(ValueError):
            MODULE.metadata(self.package)

    def test_msi_source_guard_shared_by_both_entry_points(self):
        for name in ("Setup.cs", "LocalInstallTest.cs"):
            source = (ROOT / "installer/bootstrap" / name).read_text(encoding="utf-8")
            self.assertIn("MsiPayload.ExtractVerified", source)
            self.assertNotIn("FileAccess.ReadWrite", source)

    def resume_fixture(self):
        config, _ = MODULE.metadata(self.package)
        identity = "1" * 32
        product = "{11111111-1111-4111-8111-111111111111}"
        report = {
            "mode": "read-only-installation-diagnostics", "journal_exists": True,
            **{key: False for key in ("installation_or_repair_called", "acl_changed", "service_started", "erp_contacted", "original_state_exists", "binaries_exist", "other_binaries_exist", "service_exists")},
            "root_entries": [identity, "attempt.lock"],
            "attempts": [{"directory": "C:\\ProgramData\\CRMF-InstallTest\\" + identity,
                          "entries": ["agent.msi", "attempt.json", "msi-result.json"],
                          "attempt": {"mode": "local-installation-test", "arch": "amd64", "version": "0.1.0", "at": "2026-01-01T00:00:00.0000000Z", "service_start_allowed": False},
                          "msi_result": {"exit_code": 1619}, "expected_payload": True,
                          "msi_sha256": config["amd64_msi_sha256"], "msi_verify_code": 0,
                          "product_code": product, "product_state": -1}],
        }
        return report, config, [{"product_code": product}, {"product_code": "other"}]

    def test_resume_pins_original_attempt_without_accepting_a_report_as_live_authority(self):
        report, config, inspections = self.resume_fixture()
        pinned = MODULE.resume_metadata(report, config, inspections)
        self.assertEqual(pinned["attempt_id"], "1" * 32)
        self.assertEqual(pinned["product_code"], inspections[0]["product_code"])
        self.assertEqual(pinned["prior_at"], report["attempts"][0]["attempt"]["at"])

    def test_resume_rejects_unsafe_or_uncertain_report(self):
        import copy
        original, config, inspections = self.resume_fixture()
        mutations = [
            lambda r: r.update(service_exists=True),
            lambda r: r.update(original_state_exists=True),
            lambda r: r.update(diagnostic_error="denied"),
            lambda r: r["root_entries"].append("resume-1619.lock"),
            lambda r: r["attempts"].append(copy.deepcopy(r["attempts"][0])),
            lambda r: r["attempts"][0].update(product_state=5),
            lambda r: r["attempts"][0].update(product_state=2),
            lambda r: r["attempts"][0].update(msi_verify_code=False),
            lambda r: r["attempts"][0].update(msi_verify_code=1619),
            lambda r: r["attempts"][0].update(product_code="other"),
            lambda r: r["attempts"][0].update(msi_sha256="0" * 64),
            lambda r: r["attempts"][0].update(msi_result={"exit_code": 1603}),
            lambda r: r["attempts"][0]["attempt"].update(service_start_allowed=True),
            lambda r: r["attempts"][0]["entries"].append("resume-1619-result.json"),
        ]
        for index, mutate in enumerate(mutations):
            with self.subTest(case=index):
                report = copy.deepcopy(original)
                mutate(report)
                with self.assertRaises(ValueError):
                    MODULE.resume_metadata(report, config, inspections)

    def test_diagnostics_never_install_repair_or_change_acl(self):
        source = (ROOT / "installer/bootstrap/InstallTestDiagnostics.cs").read_text(encoding="utf-8")
        for forbidden in ("msiexec.exe", "MsiInstallProduct", "MsiDoAction", "SetAccessControl", "service.Start("):
            self.assertNotIn(forbidden, source)
        self.assertIn("MsiVerifyPackageW", source)
        self.assertIn("FileMode.CreateNew", source)
        self.assertIn("MsiQueryProductStateW", source)

    def test_separate_entry_point_has_no_agent_start_or_configuration(self):
        source = (ROOT / "installer/bootstrap/LocalInstallTest.cs").read_text(encoding="utf-8")
        self.assertNotIn("service.Start(", source)
        self.assertNotIn("setup-init", source)
        self.assertNotIn("sc.exe", source)
        self.assertIn("/norestart REBOOT=ReallySuppress", source)
        self.assertIn("INSTALAR TESTE LOCAL", source)
        self.assertIn("FileMode.CreateNew", source)
        production = (ROOT / "installer/bootstrap/Setup.cs").read_text(encoding="utf-8")
        self.assertIn("!Signed||", production)
        self.assertIn("Setup.Trusted(msi)", production)


if __name__ == "__main__":
    unittest.main()
