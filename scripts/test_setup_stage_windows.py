#!/usr/bin/env python3
"""Compile/run isolated non-elevated stage tests, never protected staging or WPF.

Uses only synthetic descriptors, in-memory stores and Go test-worker copies in
private test temp directories, plus read-only retention of existing OS ProgramData
ancestors and a read-only CLR KnownFolder helper under the real closed environment. Does not create product staging or call nativeFactory/native start. Public
Prepare is exercised ONLY to prove unconfigured publisher rejection before I/O.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess

from build_setup_loader import add_manifest, native_layout

ROOT = Path(__file__).resolve().parents[1]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def run(output, package="setupstage"):
    if package not in ("setupstage", "setuppublisher"):
        raise ValueError("only isolated stage/publisher suites permitted")
    if os.name != "nt" or output.exists():
        raise ValueError("Windows and NEW output directory required")
    output.mkdir(parents=True)
    env = dict(os.environ, GOTOOLCHAIN="local", GOPROXY="off", GOMAXPROCS="2", GOOS="windows", CGO_ENABLED="0")
    results = {}
    for architecture in ("amd64", "386"):
        executable = output / f"CRMF-{package}-Tests-{architecture}.exe"
        compiled = subprocess.run([str(ROOT / ".tools/go/bin/go.exe"), "test", "-mod=readonly", "-c", "-o", str(executable), f"./internal/{package}"], cwd=ROOT, env=dict(env, GOARCH=architecture), capture_output=True, timeout=120)
        (output / f"compile-{architecture}.log").write_bytes(compiled.stdout + compiled.stderr)
        compiled.check_returncode()
        # Explicit supported non-elevation request BEFORE ever executing the test.
        # No runas, trust-root import, ACL modification or security-policy bypass.
        add_manifest(executable)
        pe = native_layout(executable.read_bytes(), architecture)
        tests = subprocess.run([str(executable), "-test.v"], capture_output=True, timeout=120)
        (output / f"tests-{architecture}.log").write_bytes(tests.stdout + tests.stderr)
        tests.check_returncode()
        if not tests.stdout.rstrip().endswith(b"PASS"):
            raise ValueError("test outcome unconfirmed")
        results[architecture] = dict(sha256=sha(executable), pe=pe, passed=True, skipped_tests=tests.stdout.count(b"--- SKIP:"), passed_cases_and_subcases=tests.stdout.count(b"--- PASS:"))
    inputs = list((ROOT / "internal/setupstage").glob("*.go")) + list((ROOT / "internal/setuppublisher").glob("*.go")) + [Path(__file__), ROOT / "scripts/build_setup_loader.py", ROOT / "installer/application/JourneyPackagePlan.cs", ROOT / "tests/fixtures/installer-known-folders/Fixture.cs", ROOT / "installer/preview-wpf/preview.manifest"]
    record = dict(kind="non_elevated_stage_publisher_source_primitives_and_readonly_OS_parents", existing_OS_ProgramData_parents_read_only=(package == "setupstage"), managed_known_folder_helper_read_only=(package == "setupstage"), package=package, results=results, source_sha256={str(p.relative_to(ROOT)): sha(p) for p in inputs}, elevated_operations_tested=False, protected_native_staging_executed=False, operational_wpf_worker_executed=False, service_or_erp_operations=False, production_approved=False)
    (output / "tests.receipt.json").write_text(json.dumps(record, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(record))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output-directory", type=Path, required=True)
    parser.add_argument("--package", choices=("setupstage", "setuppublisher"), default="setupstage")
    args = parser.parse_args()
    run(args.output_directory.resolve(), args.package)
