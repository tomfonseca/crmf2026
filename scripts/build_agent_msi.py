"""Build a LAB-ONLY MSI; never install, sign, adopt services or touch ProgramData.

Production updater application/rollback and installer acceptance remain gated.
No passwords or pairing codes are accepted as MSI properties or command arguments.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess

ROOT = Path(__file__).resolve().parents[1]


def build(architecture: str, version: str, wix: Path, output: Path, binary_directory: Path | None = None) -> dict[str, object]:
    if not re.fullmatch(r"(?:0|[1-9][0-9]{0,4})\.(?:0|[1-9][0-9]{0,4})\.(?:0|[1-9][0-9]{0,4})", version):
        raise ValueError("invalid laboratory package version")
    if any(int(p) > 65535 for p in version.split(".")):
        raise ValueError("invalid laboratory package version")
    if output.exists() or output.with_suffix(".receipt.json").exists():
        raise ValueError("preserve existing MSI and receipt; new output required")
    binaries = binary_directory.resolve() if binary_directory is not None else ROOT / "bin" / f"windows-{architecture}"
    for name in ("agent.exe", "updater.exe"):
        if not (binaries / name).is_file():
            raise ValueError("build agent/updater first: python scripts/tasks.py agent")
    output.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run(
        ["dotnet", str(wix.resolve()), "build", str(ROOT / "installer/agent.wxs"),
         "-arch", "x64" if architecture == "amd64" else "x86",
         "-d", f"Version={version}", "-d", "Label=LABORATORIO-NAO-ASSINADO",
         "-d", f"BinaryDir={binaries}", "-o", str(output.resolve())],
        cwd=ROOT, check=True,
    )
    with output.open("rb") as stream:
        digest = hashlib.file_digest(stream, "sha256").hexdigest()
    receipt = {
        "lab_only": True, "installed": False, "signed": False,
        "production_approved": False, "architecture": architecture,
        "package_version": version, "sha256": digest,
    }
    output.with_suffix(".receipt.json").write_text(json.dumps(receipt, indent=2) + "\n", encoding="utf-8")
    return receipt


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--architecture", choices=("amd64", "386"), required=True)
    parser.add_argument("--version", required=True)
    parser.add_argument("--wix-dll", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--binary-directory", type=Path, help="explicit matching versioned lab binaries; does not overwrite bin/")
    parser.add_argument("--lab-unsigned", action="store_true", required=True)
    args = parser.parse_args()
    print(json.dumps(build(args.architecture, args.version, args.wix_dll, args.output, args.binary_directory)))


if __name__ == "__main__":
    main()
