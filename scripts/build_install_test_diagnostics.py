"""Build operator-run installation diagnostics. Never elevates or runs diagnostics.

The only agent-executed self-test validates embedded hashes; no ProgramData reads.
"""
from __future__ import annotations
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--package-directory", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    receipt = json.loads((args.package_directory / "CRMF-Setup-lab.receipt.json").read_text(encoding="utf-8"))
    expected = {a: receipt[f"{a}_msi_sha256"] for a in ("amd64", "386")}
    output = args.output.resolve()
    if output.exists() or output.with_suffix(".receipt.json").exists():
        raise ValueError("preserve existing diagnostic artifacts")
    windows = Path(os.environ.get("SystemRoot", r"C:\Windows"))
    compiler = windows / "Microsoft.NET/Framework64/v4.0.30319/csc.exe"
    if not compiler.is_file():
        compiler = windows / "Microsoft.NET/Framework/v4.0.30319/csc.exe"
    source = ROOT / "installer/bootstrap/InstallTestDiagnostics.cs"
    with tempfile.TemporaryDirectory(prefix="crmf-diagnostic-build-", ignore_cleanup_errors=True) as temporary:
        temp = Path(temporary)
        meta = temp / "expected.json"
        meta.write_text(json.dumps(expected), encoding="utf-8")
        common = [str(compiler), "/nologo", "/optimize+", "/platform:anycpu",
                  "/reference:System.Windows.Forms.dll", "/reference:System.Web.Extensions.dll",
                  f"/resource:{meta},expected.json"]
        test = temp / "metadata-only-test.exe"
        subprocess.run(common + ["/target:exe", f"/out:{test}", str(source)], check=True)
        result = subprocess.run([str(test), "--self-test"], check=True, timeout=30, capture_output=True, text=True)
        assert json.loads(result.stdout) == {"diagnostic_metadata": True, "host_inspected": False}
        manifest = temp / "diagnostic.manifest"
        manifest.write_text((ROOT / "installer/bootstrap/app.manifest").read_text(encoding="utf-8").replace('name="CRMF.Setup"', 'name="CRMF.InstallTestDiagnostics"'), encoding="utf-8")
        output.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(common + ["/target:winexe", f"/out:{output}", f"/win32manifest:{manifest}", str(source)], check=True)
    with output.open("rb") as f:
        sha = hashlib.file_digest(f, "sha256").hexdigest()
    result = {"mode": "read-only-installation-diagnostics", "signed": False, "sha256": sha,
              "elevated_or_executed_by_agent": False, "installs_repairs_resets": False,
              "modifies_acl_or_services": False, "writes_only_new_report": True,
              "metadata_self_test": "passed", "production_approved": False}
    output.with_suffix(".receipt.json").write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(result))


if __name__ == "__main__":
    main()
