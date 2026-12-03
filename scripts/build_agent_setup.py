"""Build an offline LAB Windows EXE. Never installs, starts services or signs.

Unsigned lab packages deliberately refuse installation. A production release
requires signed payloads, signed outer EXE and disposable-Windows acceptance.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import subprocess
import tempfile
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]


def digest(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--central-origin", required=True)
    for arch in ("amd64", "386"):
        parser.add_argument(f"--{arch}-msi", type=Path, required=True)
        parser.add_argument(f"--{arch}-agent", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--lab-unsigned", action="store_true", required=True)
    parser.add_argument("--ui", choices=("winforms", "wpf"), default="winforms")
    parser.add_argument("--wpf-package-directory", type=Path)
    parser.add_argument("--secret-input-mode", choices=("terminal", "pipe-v1"), default="terminal")
    parser.add_argument("--continuation-1619-baseline", type=Path, help="historical read-only baseline; never authority to modify the installed host")

    parser.add_argument("--defer-runtime-checks", action="store_true", help="build unsigned candidate without executing agents, fixtures or self-tests; never approves operation")
    args = parser.parse_args()
    if not re.fullmatch(r"(?:0|[1-9][0-9]{0,4})\.(?:0|[1-9][0-9]{0,4})\.(?:0|[1-9][0-9]{0,4})", args.version):
        raise ValueError("invalid package version")
    origin = urlsplit(args.central_origin)
    if (origin.scheme != "https" or not origin.hostname or origin.username or origin.password
            or origin.path or origin.query or origin.fragment or "\\" in args.central_origin
            or any(ord(c) < 33 for c in args.central_origin)):
        raise ValueError("canonical HTTPS central origin required")
    if args.secret_input_mode != "terminal" and args.ui != "wpf":
        raise ValueError("graphical pipe input requires WPF")
    metadata: dict[str, object] = {"version": args.version, "origin": args.central_origin, "signed": False, "setup_secret_input": args.secret_input_mode, "setup_secret_channel_approved": False}
    payloads: dict[str, Path] = {}
    for arch in ("amd64", "386"):
        msi = getattr(args, f"{arch}_msi").resolve()
        agent = getattr(args, f"{arch}_agent").resolve()
        if not msi.is_file() or not agent.is_file():
            raise ValueError("build both architectures first")
        payloads[arch] = msi
        metadata[f"{arch}_msi_sha256"] = digest(msi)
        metadata[f"{arch}_agent_sha256"] = digest(agent)
    ui_assets: dict[str, bytes] = {}
    ui_lock = None
    if args.ui == "wpf":
        if args.wpf_package_directory is None:
            raise ValueError("WPF UI requires the six pinned offline packages")
        from build_installer_wpf_preview import load_dependencies
        ui_assets, ui_lock = load_dependencies(args.wpf_package_directory.resolve())
        metadata["ui_runtime_files"] = {name: hashlib.sha256(data).hexdigest() for name, data in ui_assets.items() if name.endswith(".dll")}
        inspect = runpy.run_path(str(ROOT / "tests/integration/inspect_agent_msi.py"))["inspect"]
        inspections = []
        for arch, msi in payloads.items():
            inspection = inspect(msi)
            inspections.append(inspection)
            metadata[f"{arch}_product_code"] = inspection["product_code"]
            metadata[f"{arch}_updater_sha256"] = digest(getattr(args, f"{arch}_agent").resolve().parent / "updater.exe")
        if args.continuation_1619_baseline:
            if args.continuation_1619_baseline.stat().st_size > 65536:
                raise ValueError("continuation baseline exceeds limit")
            from build_agent_install_test import resume_metadata
            report = json.loads(args.continuation_1619_baseline.read_text(encoding="utf-8"))
            pin = resume_metadata(report, metadata, inspections)
            metadata["continuation_baseline"] = {key: pin[key] for key in ("attempt_id", "arch", "prior_at", "product_code")}
    elif args.wpf_package_directory is not None or args.continuation_1619_baseline is not None:
        raise ValueError("WPF dependencies are only accepted with --ui wpf")
    output = args.output.resolve()
    companions = list(ui_assets) + [output.name + ".config", output.with_suffix(".self-test.stderr.bin").name, output.with_suffix(".self-test.stdout.bin").name]
    if (any((output.parent / name).exists() for name in companions) or output.exists() or output.with_suffix(".receipt.json").exists()):
        raise ValueError("refusing to overwrite an existing package or receipt")
    output.parent.mkdir(parents=True, exist_ok=True)
    # Stateless probes only. Old payloads retain configure behavior but cannot
    # advertise the new test-only command; no attempted operational fallback.
    diagnosis_contracts = []
    for arch in (() if args.defer_runtime_checks else ("amd64", "386")):
        probe = subprocess.run([str(getattr(args, f"{arch}_agent").resolve()), "setup-diagnose-capabilities"], timeout=30, capture_output=True)
        try:
            supported = probe.returncode == 0 and json.loads(probe.stdout) == {"protocol": "setup-diagnose/v1", "identity_created": False}
        except (ValueError, UnicodeError):
            supported = False
        diagnosis_contracts.append(supported)
    metadata["connection_test_supported"] = not args.defer_runtime_checks and all(diagnosis_contracts)
    windows = Path(os.environ.get("SystemRoot", r"C:\Windows"))
    compiler = windows / "Microsoft.NET/Framework64/v4.0.30319/csc.exe"
    if not compiler.is_file():
        compiler = windows / "Microsoft.NET/Framework/v4.0.30319/csc.exe"
    source = ROOT / "installer/bootstrap/Setup.cs"
    with tempfile.TemporaryDirectory(prefix="crmf-setup-build-", ignore_cleanup_errors=True) as temporary:
        temp = Path(temporary)
        manifest = temp / "setup.json"
        manifest.write_text(json.dumps(metadata, ensure_ascii=True), encoding="utf-8")
        sources = [str(source), str(ROOT / "installer/bootstrap/SetupPackage.cs"), str(ROOT / "installer/bootstrap/MsiPayload.cs")]
        common = [str(compiler), "/nologo", "/optimize+", "/platform:anycpu",
                  "/reference:System.Windows.Forms.dll", "/reference:System.Drawing.dll",
                  "/reference:System.Web.Extensions.dll", "/reference:System.ServiceProcess.dll",
                  f"/resource:{manifest},setup.json"]
        common += [f"/resource:{path},{arch}.msi" for arch, path in payloads.items()]
        if args.ui == "wpf":
            for name, data in ui_assets.items():
                (temp / name).write_bytes(data)
            sources += [str(ROOT / "installer/ui/SetupCopy.cs")]
            sources += [str(ROOT / "installer/bootstrap" / name) for name in ("SetupFlow.cs", "SetupSecret.cs", "SetupSecretTransport.cs", "SetupChildProcess.cs", "SetupSecretTests.cs", "SetupHandleTests.cs", "NativeSetupEffects.cs", "InstallationAssessment.cs", "NativeInstallationProbe.cs", "WpfSetup.cs", "SetupFlowTests.cs")]
            common += ["/main:CRMF.WpfSetup.Program", "/warnaserror+", "/utf8output", "/reference:System.Xaml.dll"]
            common += ["/reference:" + str(compiler.parent / "WPF" / name) for name in ("PresentationFramework.dll", "PresentationCore.dll", "WindowsBase.dll")]
            common += ["/reference:" + str(temp / name) for name in ui_assets if name.endswith(".dll")]
        workflow = secret_checks = secret_checks_x86 = None
        if not args.defer_runtime_checks:
            # Non-elevated test binary performs parsing/hash tests only. It does not
            # instantiate the native backend, inspect ERP/services or access ProgramData.
            # WPF adds only synthetic in-memory sequencing and synthetic window checks.
            test = temp / "setup-self-test.exe"
            subprocess.run(common + ["/target:exe", "/define:CRMF_SETUP_TEST", f"/out:{test}"] + sources, check=True, cwd=ROOT)
            if args.ui == "wpf":
                (temp / (test.name + ".config")).write_bytes((ROOT / "installer/preview-wpf/preview.config").read_bytes())
            checked = subprocess.run([str(test), "--self-test"], cwd=ROOT,
                                     timeout=120, capture_output=True)
            if checked.returncode:
                output.with_suffix(".self-test.stderr.bin").write_bytes(checked.stderr)
                output.with_suffix(".self-test.stdout.bin").write_bytes(checked.stdout)
                checked.check_returncode()
            lines = checked.stdout.splitlines()
            workflow = None
            if args.ui == "wpf":
                if len(lines) != 2:
                    raise ValueError("unexpected WPF test output")
                workflow = json.loads(lines[1])
                if workflow.get("workflow_checks", 0) < 80 or workflow.get("native_effects_called") is not False:
                    raise ValueError("WPF workflow checks not confirmed")
            # Validate the actual C#-generated profile with BOTH packaged native
            # agents, without credentials, networking, state creation or installation.
            managed = json.loads(lines[0])
            fixture = temp / "managed-profile.json"
            fixture.write_text(json.dumps(managed), encoding="utf-8")
            for arch in ("amd64", "386"):
                agent = getattr(args, f"{arch}_agent").resolve()
                checked_agent = subprocess.run([str(agent), "managed-profile-check", "--profile", str(fixture)],
                                               check=True, timeout=30, capture_output=True, text=True)
                if json.loads(checked_agent.stdout) != {"status": "valid_profile"}:
                    raise ValueError("native agent rejected generated profile")
            secret_checks = None
            secret_checks_x86 = None
            if args.secret_input_mode == "pipe-v1":
                for arch in ("amd64", "386"):
                    agent = getattr(args, f"{arch}_agent").resolve()
                    capability = subprocess.run([str(agent), "setup-input-capabilities"], check=True, timeout=30, capture_output=True)
                    if json.loads(capability.stdout) != {"protocol": "pipe-v1", "password_max_bytes": 1024, "pair_code_bytes": 8}:
                        raise ValueError("packaged agent lacks explicit setup input contract; no fallback")
                protocol = subprocess.run([str(test), "--secret-input-self-test", str(args.amd64_agent.resolve()), str(getattr(args, "386_agent").resolve())], check=True, timeout=120, capture_output=True)
                secret_checks = json.loads(protocol.stdout)
                if secret_checks.get("parent_pointer_bytes") not in (4, 8) or secret_checks.get("secret_channel_checks", 0) < 30 or secret_checks.get("native_effects_called") is not False or secret_checks.get("synthetic_secrets_only") is not True:
                    raise ValueError("setup input contract unconfirmed")
                # Exercise native struct/IntPtr layout with a real 32-bit CLR parent too.
                x86_directory = temp / "synthetic parent space \u00e7"
                x86_directory.mkdir()
                for name, data in ui_assets.items():
                    if name.endswith(".dll"):
                        (x86_directory / name).write_bytes(data)
                x86_fixture = x86_directory / "setup-secret-x86-check.exe"
                x86_common = ["/platform:x86" if arg == "/platform:anycpu" else arg for arg in common]
                subprocess.run(x86_common + ["/target:exe", "/define:CRMF_SETUP_TEST", f"/out:{x86_fixture}"] + sources, check=True, cwd=ROOT)
                (x86_directory / (x86_fixture.name + ".config")).write_bytes((ROOT / "installer/preview-wpf/preview.config").read_bytes())
                x86_protocol = subprocess.run([str(x86_fixture), "--secret-input-self-test", str(args.amd64_agent.resolve()), str(getattr(args, "386_agent").resolve())], check=True, timeout=120, capture_output=True)
                secret_checks_x86 = json.loads(x86_protocol.stdout)
                if secret_checks_x86.get("parent_pointer_bytes") != 4 or secret_checks_x86.get("secret_channel_checks", 0) < 30 or secret_checks_x86.get("native_effects_called") is not False or secret_checks_x86.get("synthetic_secrets_only") is not True:
                    raise ValueError("32-bit parent handle/secret contract unconfirmed")
                release_fixture = temp / "release-entrypoint-check.exe"
                subprocess.run(common + ["/target:exe", f"/out:{release_fixture}"] + sources, check=True, cwd=ROOT)
                (temp / (release_fixture.name + ".config")).write_bytes((ROOT / "installer/preview-wpf/preview.config").read_bytes())
                rejected_probe = subprocess.run([str(release_fixture), "--secret-input-self-test", "no-child", "no-child"], timeout=30, capture_output=True)
                if rejected_probe.returncode != 2:
                    raise ValueError("test-only child probe leaked into operational entrypoint")
                rejected_transport = subprocess.run([str(release_fixture), "--transport-probe", "success"], timeout=30, capture_output=True)
                if rejected_transport.returncode != 2:
                    raise ValueError("transport fixture leaked into operational entrypoint")
                for fixture_option in ("--handle-probe", "--ambient-probe"):
                    rejected_handle = subprocess.run([str(release_fixture), fixture_option, "1"], timeout=30, capture_output=True)
                    if rejected_handle.returncode != 2:
                        raise ValueError("inheritance fixture leaked into operational entrypoint")
        subprocess.run(common + ["/target:winexe", f"/out:{output}",
                                 f"/win32manifest:{ROOT / 'installer/bootstrap/app.manifest'}",
                                 ] + sources, check=True, cwd=ROOT)
        if args.ui == "wpf":
            for name, data in ui_assets.items():
                with (output.parent / name).open("xb") as stream:
                    stream.write(data)
            with (output.parent / (output.name + ".config")).open("xb") as stream:
                stream.write((ROOT / "installer/preview-wpf/preview.config").read_bytes())
    source_hashes = {str(Path(path).relative_to(ROOT)): digest(Path(path)) for path in sources}
    receipt = {**metadata, "sha256": digest(output), "builder_sha256": digest(Path(__file__)), "source_sha256": source_hashes, "lab_only": True,
               "installed": False, "self_test": "deferred" if args.defer_runtime_checks else "passed",
               "runtime_checks_deferred": args.defer_runtime_checks,
               "native_profile_contracts": [] if args.defer_runtime_checks else ["amd64", "386"],
               "production_approved": False, "ui": args.ui}
    if args.ui == "wpf":
        receipt.update({"ui_dependency_lock": ui_lock, "workflow_self_test": workflow,
                        "installed_continuation_supported": args.ui == "wpf",
               "installed_continuation_scope": "same-version-unconfigured-only" if args.ui == "wpf" else None,
               "installed_continuation_homologated": False, "graphical_secret_entry_supported": args.secret_input_mode == "pipe-v1",
                        "secret_channel_self_test": secret_checks, "secret_channel_x86_parent_self_test": secret_checks_x86,
                        "explicit_child_handle_allowlist": args.secret_input_mode == "pipe-v1", "secret_channel_security_accepted": False,
                        "agent_protocol_probes_executed": not args.defer_runtime_checks, "operational_commands_executed": False,
                        "operational_probe_cli_disabled_checked": not args.defer_runtime_checks and args.secret_input_mode == "pipe-v1",
                        "native_effects_executed_by_builder": False,
                        "companion_sha256": {name: digest(output.parent / name) for name in ui_assets},
                        "config_sha256": digest(output.parent / (output.name + ".config")),
                        "production_blockers": ["signing and installed lifecycle", "dependency loading/custody before elevation", "existing-installation continuation lifecycle acceptance", "graphical secret-input channel installed security acceptance"]})
    output.with_suffix(".receipt.json").write_text(json.dumps(receipt, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(receipt))


if __name__ == "__main__":
    main()
