"""Build an isolated, non-elevated Windows installer visual preview.

No MSI, installed agent, configuration or secrets are used. AntdUI is read from
an explicitly supplied, pinned offline archive; this builder never restores from
network. Native UI self-tests navigate synthetic scenes only. Not production.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from installer_preview_dependency import load_dependency

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "installer/preview/InstallerPreview.cs"
MANIFEST = ROOT / "installer/preview/preview.manifest"


def ensure_new_output(output: Path) -> None:
    for path in (output, output.with_suffix(".receipt.json"), output.parent / "AntdUI.dll",
                 output.parent / "AntdUI-LICENSE.txt"):
        if path.exists():
            raise ValueError("preserve existing preview artifacts")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--render-directory", type=Path)
    parser.add_argument("--antdui-package", type=Path, required=True,
                        help="Offline NuGet archive matching installer/preview/antdui.lock.json")
    args = parser.parse_args()
    output = args.output.resolve()
    ensure_new_output(output)
    if args.render_directory and args.render_directory.exists():
        raise ValueError("preserve existing preview renders")
    pin, assembly, license_text = load_dependency(args.antdui_package)
    windows = Path(os.environ.get("SystemRoot", r"C:\Windows"))
    compiler = windows / "Microsoft.NET/Framework64/v4.0.30319/csc.exe"
    if not compiler.is_file():
        compiler = windows / "Microsoft.NET/Framework/v4.0.30319/csc.exe"
    with tempfile.TemporaryDirectory(prefix="crmf-visual-preview-", ignore_cleanup_errors=True) as temporary:
        temp = Path(temporary)
        dependency = temp / "AntdUI.dll"
        dependency.write_bytes(assembly)
        common = [str(compiler), "/nologo", "/optimize+", "/warnaserror+", "/codepage:65001",
                  "/platform:anycpu", "/reference:System.Windows.Forms.dll", "/reference:System.Drawing.dll",
                  "/reference:System.Design.dll", f"/reference:{dependency}",
                  f"/win32manifest:{MANIFEST}"]
        test = temp / "preview-ui-test.exe"
        subprocess.run(common + ["/target:exe", f"/out:{test}", str(SOURCE)], check=True)
        command = [str(test), "--self-test"]
        if args.render_directory:
            command = [str(test), "--render", str(args.render_directory.resolve())]
        result = subprocess.run(command, check=False, timeout=180, capture_output=True, text=True)
        if result.returncode:
            raise RuntimeError(f"Preview UI test failed ({result.returncode}):\n{result.stdout}\n{result.stderr}")
        validation = json.loads(result.stdout.strip())
        if (not validation["preview_only"] or validation["network_or_installation"]
                or validation["cases"] != validation["scenes"] * 4):
            raise ValueError("preview self-test failed")
        candidate = temp / "CRMF-Previa-Visual.exe"
        subprocess.run(common + ["/target:winexe", f"/out:{candidate}", str(SOURCE)], check=True)
        output.parent.mkdir(parents=True, exist_ok=True)
        # Exclusive creation: never replace an earlier delivery, even across concurrent builds.
        with candidate.open("rb") as src, output.open("xb") as dst:
            shutil.copyfileobj(src, dst)
        with (output.parent / "AntdUI.dll").open("xb") as stream:
            stream.write(assembly)
        with (output.parent / "AntdUI-LICENSE.txt").open("xb") as stream:
            stream.write(license_text)
    receipt = {
        "mode": "installer-visual-preview-only", "signed": False, "production_approved": False,
        "sha256": hashlib.sha256(output.read_bytes()).hexdigest(), "validation": validation,
        "ui_library": pin,
        "source_sha256": hashlib.sha256(SOURCE.read_bytes()).hexdigest(),
        "manifest_sha256": hashlib.sha256(MANIFEST.read_bytes()).hexdigest(),
        "requires_administrator": False, "embeds_msi_or_agent": False,
        "accesses_erp_network_installed_state_or_services": False,
        "writes_runtime_configuration": False,
        "render_directory": str(args.render_directory.resolve()) if args.render_directory else None,
    }
    with output.with_suffix(".receipt.json").open("x", encoding="utf-8") as stream:
        stream.write(json.dumps(receipt, indent=2) + "\n")
    print(json.dumps(receipt))


if __name__ == "__main__":
    main()
