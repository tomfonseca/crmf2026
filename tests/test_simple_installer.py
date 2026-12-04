"""Installer contract only: never registers or starts a host service."""
from pathlib import Path
import unittest
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parents[1]
NS = {"w": "http://wixtoolset.org/schemas/v4/wxs"}


class SimpleInstallerRobustnessTests(unittest.TestCase):
    def setUp(self):
        self.xml = ET.parse(ROOT / "installer/simple/CrmfAgente.wxs")

    def test_recovery_and_logs_are_elevated_checked_preconditions(self):
        for action, command in (
            ("CrmfServiceRecovery", "setup-service-recovery"),
            ("CrmfPrepareLogs", 'setup-logs --state "[CommonAppDataFolder]CRMF"'),
        ):
            node = self.xml.find(f".//w:CustomAction[@Id='{action}']", NS)
            self.assertEqual(node.get("Execute"), "deferred")
            self.assertEqual(node.get("Impersonate"), "no")
            self.assertEqual(node.get("Return"), "check")
            self.assertEqual(node.get("ExeCommand"), command)
        sequence = self.xml.find(".//w:InstallExecuteSequence", NS)
        actions = {n.get("Action"): n for n in sequence}
        self.assertEqual(actions["CrmfServiceRecovery"].get("After"), "InstallServices")
        self.assertEqual(actions["CrmfPrepareLogs"].get("After"), "CrmfServiceRecovery")
        for name in ("CrmfServiceRecovery", "CrmfPrepareLogs"):
            self.assertIn("REMOVE", actions[name].get("Condition"))
        self.assertFalse(self.xml.findall(".//w:ServiceConfigFailureActions", NS))

    def test_setup_owns_start_after_preconditions_and_state_close(self):
        sequence = self.xml.find(".//w:InstallExecuteSequence", NS)
        actions = {n.get("Action"): n for n in sequence}
        self.assertEqual(actions["CrmfSetup"].get("After"), "CrmfPrepareLogs")
        control = self.xml.find(".//w:ServiceControl", NS)
        self.assertEqual(control.get("Stop"), "both")
        self.assertEqual(control.get("Wait"), "yes")
        self.assertIsNone(control.get("Start"))
        source = (ROOT / "cmd/agent/setup_windows.go").read_text(encoding="utf-8")
        self.assertIn("return waitSetupService(ctx", source)
        self.assertIn("q.State == svc.Running", source)
        wait = (ROOT / "cmd/agent/setup_service_wait.go").read_text(encoding="utf-8")
        self.assertIn("90 * time.Second", wait)

    def test_application_events_have_registered_source(self):
        key = r"SYSTEM\CurrentControlSet\Services\EventLog\Application\CRMFAgent"
        registry = {
            node.get("Name"): node
            for node in self.xml.findall(".//w:RegistryValue", NS)
            if node.get("Key") == key
        }
        self.assertEqual(registry["TypesSupported"].get("Value"), "7")
        self.assertEqual(registry["EventMessageFile"].get("Type"), "expandable")
        self.assertEqual(registry["EventMessageFile"].get("Value"), r"%SystemRoot%\System32\EventCreate.exe")
        self.assertEqual(registry["CustomSource"].get("Value"), "1")
