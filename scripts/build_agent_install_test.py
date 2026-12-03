"""Build an explicitly unsigned installation-only LAB EXE. NEVER installs it.

Reuses a frozen, hash-verified lab package; does not rebuild agents, sign, import
certificates, contact the ERP/central, start services or access ProgramData.
This is NOT the full installer and never enables its production trust path.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path, PureWindowsPath
import re
import runpy
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def digest(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def metadata(package: Path) -> tuple[dict[str, object], dict[str, Path]]:
    receipt = json.loads((package / "CRMF-Setup-lab.receipt.json").read_text(encoding="utf-8"))
    if receipt.get("lab_only") is not True or receipt.get("signed") is not False or receipt.get("production_approved") is not False:
        raise ValueError("explicit unsigned laboratory input required")
    version = receipt["version"]
    if not isinstance(version, str) or not re.fullmatch(r"[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}", version):
        raise ValueError("invalid laboratory version")
    result = {"mode": "local-installation-test", "version": version, "signed": False,
              "production_approved": False}
    payloads = {}
    for arch in ("amd64", "386"):
        msi, agent, updater = (package / arch / name for name in ("agent.msi", "agent.exe", "updater.exe"))
        for kind, path in (("msi", msi), ("agent", agent)):
            if digest(path) != receipt[f"{arch}_{kind}_sha256"]:
                raise ValueError("frozen laboratory payload hash mismatch")
        result[f"{arch}_msi_sha256"] = digest(msi)
        result[f"{arch}_agent_sha256"] = digest(agent)
        result[f"{arch}_updater_sha256"] = digest(updater)
        payloads[arch] = msi
    return result, payloads


def resume_metadata(report: dict, config: dict, inspections: list[dict]) -> dict:
    """Offline pinning only; operator-run EXE must recheck the protected host."""
    if report.get("mode") != "read-only-installation-diagnostics":
        raise ValueError("dedicated read-only diagnosis required")
    for field in ("installation_or_repair_called", "acl_changed", "service_started", "erp_contacted",
                  "original_state_exists", "binaries_exist", "other_binaries_exist", "service_exists"):
        if report.get(field) is not False:
            raise ValueError("diagnosis does not confirm a clean, unchanged host")
    if report.get("journal_exists") is not True or "diagnostic_error" in report:
        raise ValueError("complete preserved journal diagnosis required")
    attempts = report.get("attempts")
    if not isinstance(attempts, list) or len(attempts) != 1:
        raise ValueError("exactly one original attempt required")
    item = attempts[0]
    directory = PureWindowsPath(item["directory"])
    identity = directory.name
    if not directory.is_absolute() or directory.parent.name != "CRMF-InstallTest" or not re.fullmatch("[a-f0-9]{32}", identity):
        raise ValueError("invalid original attempt directory")
    if set(report.get("root_entries", [])) != {identity, "attempt.lock"} or set(item.get("entries", [])) != {"agent.msi", "attempt.json", "msi-result.json"}:
        raise ValueError("unexpected entry or previous continuation; preserve journal")
    old = item["attempt"]
    arch = old["arch"]
    if (set(old) != {"mode", "arch", "version", "at", "service_start_allowed"}
            or old["mode"] != "local-installation-test" or arch not in ("amd64", "386")
            or old["version"] != config["version"] or old["service_start_allowed"] is not False
            or not isinstance(old["at"], str) or len(old["at"]) > 40):
        raise ValueError("original attempt is not bound to this laboratory build")
    if item.get("msi_result") != {"exit_code": 1619} or item.get("expected_payload") is not True or item.get("msi_sha256") != config[f"{arch}_msi_sha256"]:
        raise ValueError("exact 1619 outcome and frozen MSI required")
    if type(item.get("msi_verify_code")) is not int or item["msi_verify_code"] != 0 or type(item.get("product_state")) is not int or item["product_state"] != -1:
        raise ValueError("MSI must verify and product must be unknown, not installed")
    inspection = inspections[0 if arch == "amd64" else 1]
    if item.get("product_code") != inspection["product_code"]:
        raise ValueError("product code does not match the frozen MSI")
    return {"attempt_id": identity, "arch": arch, "version": old["version"],
            "prior_at": old["at"], "product_code": item["product_code"]}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--package-directory", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--acknowledge-local-install-test", action="store_true", required=True)
    parser.add_argument("--resume-1619-diagnostic", type=Path, help="pin an explicitly inspected, uninstalled 1619 attempt; never clears it")
    args = parser.parse_args()
    config, payloads = metadata(args.package_directory.resolve())
    output = args.output.resolve()
    if output.exists() or output.with_suffix(".receipt.json").exists():
        raise ValueError("preserve existing EXE and receipt; no overwrites")
    inspect = runpy.run_path(str(ROOT / "tests/integration/inspect_agent_msi.py"))["inspect"]
    inspections = [inspect(path) for path in payloads.values()]
    if args.resume_1619_diagnostic:
        if args.resume_1619_diagnostic.stat().st_size > 65536:
            raise ValueError("diagnostic report exceeds limit")
        report = json.loads(args.resume_1619_diagnostic.read_text(encoding="utf-8"))
        config["resume_1619"] = resume_metadata(report, config, inspections)
    windows = Path(os.environ.get("SystemRoot", r"C:\Windows"))
    compiler = windows / "Microsoft.NET/Framework64/v4.0.30319/csc.exe"
    if not compiler.is_file():
        compiler = windows / "Microsoft.NET/Framework/v4.0.30319/csc.exe"
    source = ROOT / "installer/bootstrap/LocalInstallTest.cs"
    with tempfile.TemporaryDirectory(prefix="crmf-install-test-build-", ignore_cleanup_errors=True) as temporary:
        temp = Path(temporary)
        meta = temp / "test.json"
        meta.write_text(json.dumps(config), encoding="utf-8")
        sources = [str(source), str(ROOT / "installer/bootstrap/MsiPayload.cs")]
        common = [str(compiler), "/nologo", "/optimize+", "/platform:anycpu",
                  "/reference:System.Windows.Forms.dll", "/reference:System.Drawing.dll",
                  "/reference:System.Web.Extensions.dll", "/reference:System.ServiceProcess.dll"]
        regression = temp / "msi-read-regression.exe"
        subprocess.run(common + ["/target:exe", f"/out:{regression}", str(ROOT / "tests/integration/MsiPayloadReadTest.cs"), str(ROOT / "installer/bootstrap/MsiPayload.cs")], check=True, cwd=ROOT)
        native_reads = {}
        for arch, path in payloads.items():
            result = subprocess.run([str(regression), str(path), str(temp / arch)], capture_output=True, text=True, check=True, timeout=60)
            native_reads[arch] = json.loads(result.stdout)
        resources = [f"/resource:{meta},test.json"] + [f"/resource:{path},{arch}.msi" for arch, path in payloads.items()]
        test = temp / "read-only-self-test.exe"
        subprocess.run(common + resources + ["/target:exe", f"/out:{test}"] + sources, check=True, cwd=ROOT)
        checked = subprocess.run([str(test), "--self-test"], capture_output=True, text=True, check=True, timeout=60)
        self_test = json.loads(checked.stdout)
        if self_test != {"embedded_msi_hashes": True, "fresh_install_guards": 32, "resume_guard_cases": 864, "installed": False}:
            raise ValueError("read-only self-test failed")
        # A second build deliberately corrupts a declared payload hash; rejection
        # is exercised without executing msiexec or constructing a form.
        bad = dict(config)
        bad["amd64_msi_sha256"] = "0" * 64
        meta.write_text(json.dumps(bad), encoding="utf-8")
        negative = temp / "corrupt-payload-self-test.exe"
        subprocess.run(common + resources + ["/target:exe", f"/out:{negative}"] + sources, check=True, cwd=ROOT)
        rejected = subprocess.run([str(negative), "--self-test"], capture_output=True, check=False, timeout=60)
        if rejected.returncode != 1:
            raise ValueError("corrupt payload was not rejected")
        meta.write_text(json.dumps(config), encoding="utf-8")
        # Native elevation only on the operator's later interactive execution.
        manifest = (ROOT / "installer/bootstrap/app.manifest").read_text(encoding="utf-8").replace('name="CRMF.Setup"', 'name="CRMF.LocalInstallationTest"')
        manifest_path = temp / "test.manifest"
        manifest_path.write_text(manifest, encoding="utf-8")
        output.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(common + resources + ["/target:winexe", f"/out:{output}", f"/win32manifest:{manifest_path}"] + sources, check=True, cwd=ROOT)
    receipt = {**config, "sha256": digest(output), "lab_only": True, "installed": False,
               "self_test": self_test, "corrupt_payload_rejected": True, "msi_inspection": inspections,
               "msi_read_regression": native_reads,
               "network_enabled": False, "erp_configuration_enabled": False,
               "pairing_enabled": False, "service_start_enabled": False,
               "installed_windows_acceptance": False}
    output.with_suffix(".receipt.json").write_text(json.dumps(receipt, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(receipt))


if __name__ == "__main__":
    main()
