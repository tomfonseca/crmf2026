"""Build a standalone read-only continuation diagnostic. Never inspect the host.

Links only metadata, the pure assessment and the read-only probe. No WPF or
operational installer/effects, MSI payload, agent execution or trust override.
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
from uuid import UUID

from build_agent_setup import digest

ROOT = Path(__file__).resolve().parents[1]


def metadata(receipt: dict) -> dict:
    if (not isinstance(receipt, dict) or receipt.get("ui") != "wpf" or receipt.get("lab_only") is not True
            or receipt.get("signed") is not False or receipt.get("production_approved") is not False):
        raise ValueError("explicit WPF laboratory receipt required")
    version = receipt.get("version")
    if not isinstance(version, str) or not re.fullmatch(r"[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}", version):
        raise ValueError("invalid version")
    result = {"version": version, "signed": False, "production_approved": False}
    for arch in ("amd64", "386"):
        for kind in ("agent", "updater", "msi"):
            key = f"{arch}_{kind}_sha256"
            if not isinstance(receipt.get(key), str) or not re.fullmatch("[a-f0-9]{64}", receipt[key]):
                raise ValueError("missing pinned payload hash")
            result[key] = receipt[key]
        key = f"{arch}_product_code"
        value = receipt.get(key)
        if not isinstance(value, str) or not re.fullmatch(r"\{[0-9A-Fa-f-]{36}\}", value) or UUID(value).int == 0:
            raise ValueError("missing product code")
        result[key] = value
    if "continuation_baseline" in receipt:
        pin = receipt["continuation_baseline"]
        if (not isinstance(pin, dict) or set(pin) != {"attempt_id", "arch", "prior_at", "product_code"}
                or not isinstance(pin["attempt_id"], str) or not re.fullmatch("[a-f0-9]{32}", pin["attempt_id"])
                or pin["arch"] not in ("amd64", "386") or not isinstance(pin["prior_at"], str)
                or not 1 <= len(pin["prior_at"]) <= 40 or pin["product_code"] != result[f'{pin["arch"]}_product_code']):
            raise ValueError("invalid original continuation baseline")
        result["continuation_baseline"] = dict(pin)
    return result


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bootstrap-receipt", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--acknowledge-read-only", action="store_true", required=True)
    args = parser.parse_args()
    if args.bootstrap_receipt.stat().st_size > 65536:
        raise ValueError("receipt exceeds limit")
    source_receipt = json.loads(args.bootstrap_receipt.read_text(encoding="utf-8"))
    config = metadata(source_receipt)
    output = args.output.resolve()
    if output.exists() or output.with_suffix(".receipt.json").exists() or Path(str(output) + ".config").exists():
        raise ValueError("preserve existing artifacts; new output required")
    framework = Path(os.environ.get("SystemRoot", r"C:\Windows")) / "Microsoft.NET/Framework64/v4.0.30319"
    if not (framework / "csc.exe").exists():
        framework = framework.parent.parent / "Framework/v4.0.30319"
    source = ROOT / "installer/bootstrap"
    sources = [source / name for name in ("SetupPackage.cs", "InstallationAssessment.cs", "NativeInstallationProbe.cs", "ContinuationDiagnostics.cs")]
    with tempfile.TemporaryDirectory(prefix="crmf-continuation-diagnostic-", ignore_cleanup_errors=True) as directory:
        temp = Path(directory)
        (temp / "setup.json").write_text(json.dumps(config), encoding="utf-8")
        common = [str(framework / "csc.exe"), "/nologo", "/warnaserror+", "/optimize+", "/platform:anycpu", "/utf8output",
                  "/reference:System.Windows.Forms.dll", "/reference:System.Web.Extensions.dll", "/reference:System.ServiceProcess.dll",
                  "/main:CRMF.WpfSetup.ContinuationDiagnostics", "/resource:" + str(temp / "setup.json") + ",setup.json"]
        fixture = temp / "metadata-only.exe"
        subprocess.run(common + ["/target:exe", "/out:" + str(fixture)] + [str(path) for path in sources], check=True, timeout=90)
        tested = subprocess.run([str(fixture), "--self-test"], check=True, capture_output=True, timeout=30)
        checks = json.loads(tested.stdout)
        if checks != {"metadata_verified": True, "host_inspected": False, "configuration_authorized": False}:
            raise ValueError("unexpected diagnostic self-test")
        manifest = (source / "app.manifest").read_text(encoding="utf-8").replace('name="CRMF.Setup"', 'name="CRMF.ContinuationDiagnostics"')
        (temp / "diagnostic.manifest").write_text(manifest, encoding="utf-8")
        output.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(common + ["/target:winexe", "/out:" + str(output), "/win32manifest:" + str(temp / "diagnostic.manifest")] + [str(path) for path in sources], check=True, timeout=90)
    receipt = {"mode": "read-only-continuation-diagnostics", "sha256": digest(output), "signed": False,
               "source_sha256": {str(path.relative_to(ROOT)): digest(path) for path in sources},
               "baseline_receipt_sha256": digest(args.bootstrap_receipt), "self_test": checks,
               "host_inspected_by_builder": False, "operational_effects_linked": False,
               "agent_state_contents_read": False, "service_actions": False, "erp_or_pairing": False,
               "configuration_authorized": False, "production_approved": False}
    output.with_suffix(".receipt.json").write_text(json.dumps(receipt, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(receipt))


if __name__ == "__main__":
    main()
