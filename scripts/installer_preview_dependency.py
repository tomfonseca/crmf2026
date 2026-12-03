"""Verify the pinned visual dependency offline; never restore or execute packages."""
from __future__ import annotations

import hashlib
import io
import json
from pathlib import Path
import xml.etree.ElementTree as ET
import zipfile

ROOT = Path(__file__).resolve().parents[1]
LOCK = ROOT / "installer/preview/antdui.lock.json"


def verify_archive(data: bytes, pin: dict) -> bytes:
    if len(data) != pin["package_size"] or hashlib.sha256(data).hexdigest() != pin["package_sha256"]:
        raise ValueError("AntdUI package integrity mismatch; preserve original artifacts")
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        if len(archive.namelist()) != len(set(archive.namelist())):
            raise ValueError("duplicate package entries")
        metadata = archive.getinfo("AntdUI.nuspec")
        if metadata.file_size > 65536:
            raise ValueError("invalid dependency metadata")
        doc = ET.fromstring(archive.read(metadata))
        ns = {"n": "http://schemas.microsoft.com/packaging/2012/06/nuspec.xsd"}
        meta = doc.find("n:metadata", ns)
        if (meta is None or meta.findtext("n:id", namespaces=ns) != pin["id"]
                or meta.findtext("n:version", namespaces=ns) != pin["version"]
                or meta.findtext("n:license", namespaces=ns) != pin["license"]):
            raise ValueError("unexpected dependency identity or license")
        group = meta.find("n:dependencies/n:group[@targetFramework='.NETFramework4.0']", ns)
        if group is None or len(group):
            raise ValueError("unexpected transitive dependencies")
        info = archive.getinfo(pin["assembly_entry"])
        if info.file_size != pin["assembly_size"] or info.file_size > 8 * 1024 * 1024:
            raise ValueError("unexpected assembly size")
        assembly = archive.read(info)
    if hashlib.sha256(assembly).hexdigest() != pin["assembly_sha256"]:
        raise ValueError("AntdUI assembly integrity mismatch")
    return assembly


def load_dependency(package: Path) -> tuple[dict, bytes, bytes]:
    pin = json.loads(LOCK.read_text(encoding="utf-8"))
    if package.stat().st_size > 16 * 1024 * 1024:
        raise ValueError("oversized dependency archive")
    assembly = verify_archive(package.read_bytes(), pin)
    license_text = (LOCK.parent / pin["license_file"]).read_bytes()
    if not license_text.startswith(b"Apache License"):
        raise ValueError("dependency license missing")
    return pin, assembly, license_text
