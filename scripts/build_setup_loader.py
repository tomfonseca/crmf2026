#!/usr/bin/env python3
"""Offline native LAB inspector, NOT an operational installer/launcher.

Only --inspect-bundle is executed. No extraction, elevation, signing, service,
installed-state inspection, dependency restore or managed worker execution.
"""
from __future__ import annotations

import argparse
import ctypes
import hashlib
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
WORKER = "CRMF-Setup-WPF-worker.exe"
NAMES = (WORKER, WORKER + ".config", "Wpf.Ui.dll", "Wpf.Ui.Abstractions.dll", "System.Memory.dll", "System.Buffers.dll", "System.Numerics.Vectors.dll", "System.Runtime.CompilerServices.Unsafe.dll")
NOTICES = ("WPF-UI-LICENSE.md", "WPF-UI-ThirdPartyNotices.txt", "WPF-UI.Abstractions-LICENSE.md", "WPF-UI.Abstractions-ThirdPartyNotices.txt", "Microsoft-LICENSE.txt")
MAX_FILE = 64 << 20
MAX_TOTAL = 128 << 20
MANIFEST = b'''<?xml version="1.0" encoding="utf-8"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
<trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges>
<requestedExecutionLevel level="asInvoker" uiAccess="false"/>
</requestedPrivileges></security></trustInfo></assembly>'''


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def bounded(path: Path, maximum: int) -> bytes:
    if path.is_symlink() or not path.is_file() or not 0 < path.stat().st_size <= maximum:
        raise ValueError("input absent/redirected/oversized; preserve artifacts")
    with path.open("rb") as stream:
        data = stream.read(maximum + 1)
    if not 0 < len(data) <= maximum:
        raise ValueError("input size unconfirmed")
    return data


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate receipt property")
        result[key] = value
    return result


def load_worker(receipt: Path):
    metadata = json.loads(bounded(receipt, 65536), object_pairs_hook=unique_object)
    if metadata.get("ui") != "wpf" or any(metadata.get(key) is not False for key in ("signed", "production_approved", "setup_secret_channel_approved", "secret_channel_security_accepted")):
        raise ValueError("this builder accepts blocked LAB workers only; no release approval")
    companions = metadata.get("companion_sha256")
    if not isinstance(companions, dict) or set(companions) != set(NAMES[2:]) | set(NOTICES):
        raise ValueError("closed runtime/notice set required")
    if not receipt.name.endswith(".receipt.json"):
        raise ValueError("unexpected worker receipt name")
    executable = receipt.with_name(receipt.name.removesuffix(".receipt.json") + ".exe")
    payload = {}
    pins = []
    for name in NAMES:
        source = executable if name == WORKER else executable.with_suffix(".exe.config") if name == WORKER + ".config" else receipt.parent / name
        data = bounded(source, 65536 if name.endswith(".config") else MAX_FILE)
        expected = metadata.get("sha256") if name == WORKER else metadata.get("config_sha256") if name.endswith(".config") else metadata["companion_sha256"].get(name)
        if digest(data) != expected:
            raise ValueError("worker byte integrity unconfirmed; preserve artifacts")
        if name.endswith(".config") and digest(data) != "f0daf6867870d0be9a2dc775b85d0d73834746a2af5a2e8367e1a9b7da9c6651":
            raise ValueError("unexpected CLR startup configuration")
        payload[name] = data
        pins.append({"name": name, "size": len(data), "sha256": digest(data)})
    if sum(len(data) for data in payload.values()) > MAX_TOTAL:
        raise ValueError("bundle too large")
    notices = {}
    for name, expected in metadata["companion_sha256"].items():
        if name in NAMES:
            continue
        if Path(name).name != name or "/" in name or "\\" in name or ":" in name or not name.endswith((".md", ".txt")):
            raise ValueError("unexpected notice name")
        data = bounded(receipt.parent / name, 65536)
        if digest(data) != expected:
            raise ValueError("notice integrity unconfirmed")
        notices[name] = data
    return payload, pins, notices


def add_manifest(executable: Path):
    # Resource updates target ONLY the new unsigned LAB output, never input EXEs.
    kernel = ctypes.WinDLL("kernel32.dll", use_last_error=True, winmode=0x800)
    kernel.BeginUpdateResourceW.argtypes = [ctypes.c_wchar_p, ctypes.c_int]
    kernel.BeginUpdateResourceW.restype = ctypes.c_void_p
    kernel.UpdateResourceW.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.c_void_p, ctypes.c_ushort, ctypes.c_void_p, ctypes.c_uint]
    kernel.UpdateResourceW.restype = ctypes.c_int
    kernel.EndUpdateResourceW.argtypes = [ctypes.c_void_p, ctypes.c_int]
    kernel.EndUpdateResourceW.restype = ctypes.c_int
    handle = kernel.BeginUpdateResourceW(str(executable), False)
    if not handle:
        raise OSError("cannot set LAB asInvoker manifest")
    try:
        data = ctypes.create_string_buffer(MANIFEST)
        if not kernel.UpdateResourceW(handle, 24, 1, 1033, data, len(MANIFEST)):
            raise OSError("cannot update LAB manifest")
    except BaseException:
        kernel.EndUpdateResourceW(handle, True)
        raise
    if not kernel.EndUpdateResourceW(handle, False):
        raise OSError("cannot commit LAB manifest")


def native_layout(data: bytes, architecture: str):
    """Bounded PE inspection; no LoadLibrary or managed image execution."""
    def unpack(fmt, offset):
        size = struct.calcsize(fmt)
        if offset < 0 or offset + size > len(data):
            raise ValueError("truncated PE")
        return struct.unpack_from(fmt, data, offset)
    if data[:2] != b"MZ":
        raise ValueError("not PE")
    pe, = unpack("<I", 0x3C)
    if not 64 <= pe <= 1048576 or data[pe:pe + 4] != b"PE\0\0":
        raise ValueError("invalid PE header")
    machine, sections = unpack("<HH", pe + 4)
    optional_size, = unpack("<H", pe + 20)
    optional = pe + 24
    magic, = unpack("<H", optional)
    if (machine, magic) != {"amd64": (0x8664, 0x20B), "386": (0x14C, 0x10B)}[architecture] or not 1 <= sections <= 96:
        raise ValueError("PE architecture unconfirmed")
    directory = optional + (112 if magic == 0x20B else 96)
    if optional_size < directory - optional + 16 * 8:
        raise ValueError("PE directories absent")
    if unpack("<II", directory + 14 * 8) != (0, 0):
        raise ValueError("managed outer entry forbidden")
    table = optional + optional_size
    def offset(rva, size):
        for i in range(sections):
            row = table + i * 40
            virtual_size, va, raw_size, raw = unpack("<IIII", row + 8)
            if va <= rva and rva - va + size <= raw_size:
                value = raw + rva - va
                if value + size <= len(data):
                    return value
        raise ValueError("PE RVA outside section")
    imports_rva, imports_size = unpack("<II", directory + 8)
    if not imports_rva or imports_size < 20:
        raise ValueError("PE import table absent")
    imports = []
    for i in range(min(128, imports_size // 20)):
        descriptor = unpack("<IIIII", offset(imports_rva + i * 20, 20))
        if not any(descriptor):
            break
        name_offset = offset(descriptor[3], 1)
        name = data[name_offset:name_offset + 260].split(b"\0", 1)[0].decode("ascii")
        imports.append(name.lower())
    else:
        raise ValueError("PE imports unbounded")
    if imports != ["kernel32.dll"]:
        raise ValueError("unexpected native imports")
    resource_rva, resource_size = unpack("<II", directory + 2 * 8)
    resource = offset(resource_rva, resource_size)
    cursor = 0
    for resource_id in (24, 1, 1033):
        if cursor + 16 > resource_size:
            raise ValueError("truncated resource")
        named, numbered = unpack("<HH", resource + cursor + 12)
        if named + numbered > 32 or cursor + 16 + 8 * (named + numbered) > resource_size:
            raise ValueError("resource table unbounded")
        found = None
        for i in range(named + numbered):
            key, value = unpack("<II", resource + cursor + 16 + i * 8)
            if key == resource_id:
                found = value
        if found is None or bool(found & 0x80000000) != (resource_id != 1033):
            raise ValueError("manifest resource absent")
        cursor = found & 0x7FFFFFFF
    if cursor + 16 > resource_size:
        raise ValueError("manifest entry truncated")
    rva, size = unpack("<II", resource + cursor)
    if size != len(MANIFEST) or data[offset(rva, size):offset(rva, size) + size] != MANIFEST:
        raise ValueError("asInvoker manifest unconfirmed")
    return {"machine": machine, "clr_directory_absent": True, "imports": imports, "execution_level": "asInvoker"}


def generated_source(pins):
    rows = [f'{{Name:{json.dumps(pin["name"])}, Size:{pin["size"]}, SHA256:{json.dumps(pin["sha256"])}}},' for pin in pins]
    return '''package main
import (
 "embed"
 "io/fs"
 "github.com/crmf/crmf/internal/setupbundle"
)
//go:embed payload/*
var embedded embed.FS
func init() {
 var err error
 payload, err = fs.Sub(embedded, "payload")
 if err != nil { panic("embedded payload unavailable") }
 pins = []setupbundle.Entry{
''' + "\n".join(rows) + "\n}\n}\n"


def build(receipt: Path, output: Path):
    if os.name != "nt":
        raise ValueError("Windows resource builder required; no fallback")
    payload, pins, notices = load_worker(receipt)
    if output.exists():
        raise ValueError("new output directory required; preserve prior artifacts")
    output.mkdir(parents=True)
    env = dict(os.environ, GOTOOLCHAIN="local", GOPROXY="off", GOMAXPROCS="2", CGO_ENABLED="0", GOOS="windows")
    go = ROOT / ".tools/go/bin/go.exe"
    # Keep build input in this module so internal imports remain valid; never bin/.
    with tempfile.TemporaryDirectory(prefix="native-loader-build-", dir=ROOT / ".tools", ignore_cleanup_errors=True) as temporary:
        source = Path(temporary)
        (source / "main.go").write_bytes((ROOT / "cmd/setup-loader/main.go").read_bytes())
        (source / "payload_generated.go").write_text(generated_source(pins), encoding="utf-8")
        (source / "payload").mkdir()
        for name, data in payload.items():
            (source / "payload" / name).write_bytes(data)
        results = {}
        for architecture in ("amd64", "386"):
            executable = output / f"CRMF-Loader-Inspect-{architecture}-lab.exe"
            subprocess.run([str(go), "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", str(executable), str(source)], cwd=ROOT, env=dict(env, GOARCH=architecture), check=True, timeout=180)
            add_manifest(executable)
            layout = native_layout(bounded(executable, MAX_TOTAL), architecture)
            inspected = subprocess.run([str(executable), "--inspect-bundle"], check=True, capture_output=True, timeout=30)
            result = json.loads(inspected.stdout)
            fingerprint = b"CRMF-WPF-EMBEDDED-BUNDLE/v1\0" + b"".join((f'{p["name"]}\0{p["size"]}\0{p["sha256"]}\n').encode() for p in pins)
            expected = dict(files=8, bytes=sum(p["size"] for p in pins), bundle_sha256=digest(fingerprint), managed_execution=False, elevation_requested=False, operational_approved=False, custody_accepted=False)
            if result != expected or inspected.stderr:
                raise ValueError("native inspection unconfirmed")
            # Well-formed CLR-only configuration and invalid WPF DLL are not loaded.
            # These are fresh, private test outputs, not installed or preview files.
            sidecar = executable.with_suffix(".exe.config")
            sidecar.write_bytes(b'<configuration><runtime><appDomainManagerAssembly value="CRMF.Synthetic.Never.Load"/><appDomainManagerType value="CRMF.Synthetic.Never.Load"/></runtime></configuration>')
            sentinel = output / "Wpf.Ui.dll"
            if not sentinel.exists():
                sentinel.write_bytes(b"CRMF public synthetic sentinel, NOT a loadable assembly")
            poisoned = subprocess.run([str(executable), "--inspect-bundle"], check=True, capture_output=True, timeout=30)
            if poisoned.stdout != inspected.stdout or poisoned.stderr:
                raise ValueError("adjacent data influenced native inspector")
            # Separate negative control: Windows SxS parses malformed .config
            # even for native images. This is a remaining pre-entry availability risk.
            control = output / f"CRMF-SxS-Malformed-Control-{architecture}.exe"
            shutil.copyfile(executable, control)
            control.with_suffix(".exe.config").write_bytes(b"<invalid-synthetic-CLR-config")
            try:
                subprocess.run([str(control), "--inspect-bundle"], capture_output=True, timeout=30)
            except OSError as error:
                if error.winerror != 14001:
                    raise
            else:
                raise ValueError("Windows SxS negative control changed; review before continuing")
            for args in ([], ["--elevate"], ["--stage"], ["--inspect-bundle", "outside"]):
                denied = subprocess.run([str(executable), *args], capture_output=True, timeout=30)
                if denied.returncode != 2 or denied.stdout:
                    raise ValueError("unexpected operational entry")
            results[architecture] = dict(sha256=digest(executable.read_bytes()), pe=layout, inspection=result, well_formed_clr_sidecar_and_wpf_sentinel_ignored=True, malformed_xml_blocks_os_activation=True, operational_options_rejected=True)
        for name, data in notices.items():
            (output / name).write_bytes(data)
        source_paths = [ROOT / "cmd/setup-loader/main.go", ROOT / "internal/setupbundle/verify.go", Path(__file__)]
        record = dict(kind="native_lab_inspection_only", source_sha256={str(p.relative_to(ROOT)): digest(p.read_bytes()) for p in source_paths}, worker_receipt_sha256=digest(receipt.read_bytes()), pins=pins, results=results, elevation_implemented=False, protected_staging_implemented=False, worker_handoff_implemented=False, production_approved=False, installed_state_inspected=False, operational_worker_executed=False, synthetic_sidecars_retained=True)
        (output / "loader.receipt.json").write_text(json.dumps(record, indent=2) + "\n", encoding="utf-8")
        print(json.dumps(record))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--worker-receipt", type=Path, required=True)
    parser.add_argument("--output-directory", type=Path, required=True)
    args = parser.parse_args()
    build(args.worker_receipt.resolve(), args.output_directory.resolve())
