#!/usr/bin/env python3
"""Offline WPF UI visual-only preview; never calls installer/agent/service tools."""
from __future__ import annotations

import argparse
import hashlib
import io
import json
import os
import re
from pathlib import Path
import shutil
import subprocess
import tempfile
import xml.etree.ElementTree as ET
import zipfile

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "installer" / "preview-wpf"
LOCK = SOURCE / "wpfui.lock.json"
MAX_PACKAGE = 32 * 1024 * 1024


def sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def verify_package(data: bytes, spec: dict) -> dict[str, bytes]:
    """Verify bytes before bounded metadata parsing; extract only explicit members."""
    if len(data) > MAX_PACKAGE or len(data) != spec["size"] or sha(data) != spec["sha256"]:
        raise ValueError("WPF UI package integrity mismatch; preserve original artifacts")
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        names = archive.namelist()
        if len(names) != len(set(names)):
            raise ValueError("duplicate package members")

        def member(name: str, maximum: int) -> bytes:
            info = archive.getinfo(name)
            if info.file_size > maximum:
                raise ValueError("oversized package member")
            return archive.read(info)

        nuspecs = [n for n in names if n.endswith(".nuspec") and "/" not in n]
        if len(nuspecs) != 1:
            raise ValueError("ambiguous package metadata")
        xml = member(nuspecs[0], 128 * 1024)
        if b"<!DOCTYPE" in xml.upper() or b"<!ENTITY" in xml.upper():
            raise ValueError("entities forbidden")
        root = ET.fromstring(xml)
        ns = {"n": root.tag.split("}")[0].strip("{")}
        meta = root.find("n:metadata", ns)
        if meta is None:
            raise ValueError("missing package metadata")
        for key, expected in (("id", spec["id"]), ("version", spec["version"]), ("license", "MIT")):
            if meta.findtext("n:" + key, namespaces=ns) != expected:
                raise ValueError("unexpected package identity/version/license")
        license_node = meta.find("n:license", ns)
        if license_node is None or license_node.get("type") != "expression":
            raise ValueError("unexpected license type")
        groups = [g for g in meta.findall("n:dependencies/n:group", ns) if g.get("targetFramework") == spec["group"]]
        if len(groups) != 1:
            raise ValueError("missing or duplicate target framework")
        declared = [(d.get("id"), d.get("version")) for d in groups[0]]
        if len(declared) != len(set(d[0] for d in declared)) or dict(declared) != spec["dependencies"]:
            raise ValueError("unexpected transitive dependencies")
        assembly = spec["assembly"]
        if not assembly.startswith("lib/") or not assembly.endswith(".dll") or ".." in assembly:
            raise ValueError("unsafe assembly member")
        assets = {Path(assembly).name: member(assembly, 32 * 1024 * 1024)}
        for name in ("LICENSE.md", "ThirdPartyNotices.txt"):
            if name in names:
                assets[spec["id"] + "-" + name] = member(name, 256 * 1024)
        return assets


def load_dependencies(directory: Path) -> tuple[dict[str, bytes], dict]:
    lock = json.loads(LOCK.read_text(encoding="utf-8"))
    packages = lock["packages"]
    identities = {s["id"]: s["version"] for s in packages}
    if len(identities) != len(packages):
        raise ValueError("duplicate dependency identity")
    assets: dict[str, bytes] = {}
    for spec in packages:
        for name, version in spec["dependencies"].items():
            if identities.get(name) != version:
                raise ValueError("dependency closure not pinned")
        name = (spec["id"] + "." + spec["version"] + ".nupkg").lower()
        package = directory / name
        if package.stat().st_size > MAX_PACKAGE:
            raise ValueError("oversized package archive")
        selected = verify_package(package.read_bytes(), spec)
        if assets.keys() & selected.keys():
            raise ValueError("duplicate runtime filename")
        assets.update(selected)
    assets["Microsoft-LICENSE.txt"] = (SOURCE / "Microsoft-LICENSE.txt").read_bytes()
    return assets, lock


def ensure_new_output(output: Path) -> None:
    output.mkdir(parents=True, exist_ok=False)


def build(package_directory: Path, output: Path, render: bool) -> dict:
    if os.name != "nt":
        raise ValueError("Windows WPF compiler/runtime required; do not install global tools")
    assets, lock = load_dependencies(package_directory)
    ensure_new_output(output)
    framework = Path(os.environ.get("WINDIR", r"C:\Windows")) / "Microsoft.NET/Framework64/v4.0.30319"
    compiler = framework / "csc.exe"
    with tempfile.TemporaryDirectory(prefix="crmf-wpf-visual-") as directory:
        scratch = Path(directory)
        for name, data in assets.items():
            (scratch / name).write_bytes(data)
        refs = ["System.Xaml.dll", "System.Core.dll"]
        refs += [str(framework / "WPF" / name) for name in ("PresentationFramework.dll", "PresentationCore.dll", "WindowsBase.dll")]
        refs += [str(scratch / name) for name in assets if name.endswith(".dll")]
        common = [str(compiler), "/nologo", "/warnaserror+", "/optimize+", "/platform:anycpu", "/utf8output",
                  "/win32manifest:" + str(SOURCE / "preview.manifest")]
        common += ["/reference:" + ref for ref in refs]
        fixture = scratch / "CRMF-WPFUI-check.exe"
        executable = scratch / "CRMF-Previa-WPFUI.exe"
        for target, kind in ((fixture, "exe"), (executable, "winexe")):
            subprocess.run(common + ["/target:" + kind, "/out:" + str(target), str(SOURCE / "WpfPreview.cs"), str(ROOT / "installer/ui/SetupCopy.cs")], check=True, timeout=90)
            shutil.copyfile(SOURCE / "preview.config", str(target) + ".config")
        result = subprocess.run([str(fixture), "--self-test"], timeout=180, capture_output=True)
        if result.returncode:
            (output / "native-self-test.stdout.bin").write_bytes(result.stdout)
            (output / "native-self-test.stderr.bin").write_bytes(result.stderr)
            result.check_returncode()
        checks = json.loads(result.stdout.strip())
        scene_count = len(re.findall(r'new Scene\("[a-z-]+"', (SOURCE / "WpfPreview.cs").read_text(encoding="utf-8")))
        if checks.get("scenes") != scene_count or checks.get("cases") != scene_count * 4 or checks.get("close_cases") != 6 or checks.get("ui_library") != "WPF UI" or checks.get("network_or_installation") is not False:
            raise ValueError("unexpected native fixture result")
        if render:
            subprocess.run([str(fixture), "--render", str(output / "telas")], check=True, timeout=240)
        shutil.copyfile(executable, output / executable.name)
        shutil.copyfile(str(executable) + ".config", output / (executable.name + ".config"))
        for name in assets:
            shutil.copyfile(scratch / name, output / name)
    files = {p.name: {"sha256": sha(p.read_bytes()), "size": p.stat().st_size} for p in output.iterdir() if p.is_file()}
    receipt = {"preview_only": True, "unsigned": True, "ui_library": "WPF UI", "dependencies": lock,
               "source_sha256": sha((SOURCE / "WpfPreview.cs").read_bytes()),
               "shared_copy_sha256": sha((ROOT / "installer/ui/SetupCopy.cs").read_bytes()),
               "manifest_sha256": sha((SOURCE / "preview.manifest").read_bytes()),
               "config_sha256": sha((SOURCE / "preview.config").read_bytes()), "files": files, "self_test": checks,
               "limits": ["human DPI/accessibility/keyboard acceptance pending", "NuGet signature-chain/security audit not performed", "no operational installer integration"]}
    (output / "CRMF-Previa-WPFUI.receipt.json").write_text(json.dumps(receipt, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(json.dumps({"output": str(output), "self_test": checks}, ensure_ascii=False))
    return receipt


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--package-directory", type=Path, required=True, help="offline directory with all six pinned nupkg archives")
    parser.add_argument("--output-directory", type=Path, required=True, help="new directory; existing deliveries are never replaced")
    parser.add_argument("--render", action="store_true", help="export synthetic scenes to the new output/telas directory")
    args = parser.parse_args()
    build(args.package_directory.resolve(), args.output_directory.resolve(), args.render)


if __name__ == "__main__":
    main()
