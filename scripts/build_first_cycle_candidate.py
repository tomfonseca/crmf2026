"""Build an unexecuted 0.1.6 candidate. No tests, install, network probe or deploy.

Requires existing offline Go/WiX/WPF tools. Every attempt uses a NEW directory.
Unsigned WPF/updater admission remains blocked. Never runs built executables.
"""
from __future__ import annotations

import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
VERSION = "0.1.6"


def sha(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def snapshot() -> dict[str, str]:
    files = [ROOT / "go.mod", ROOT / "go.sum"]
    for name in ("cmd", "internal", "installer", "api", "migrations", "connectors", "scripts", "deploy/vps"):
        files.extend(p for p in (ROOT / name).rglob("*") if p.is_file() and "__pycache__" not in p.parts)
    return {p.relative_to(ROOT).as_posix(): sha(p) for p in sorted(set(files))}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--runtime-base-image", help="optional existing LOCAL immutable sha256 image; never pull")
    args = parser.parse_args()
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=False)
    env = dict(os.environ, GOTOOLCHAIN="local", GOPROXY="off", GOSUMDB="off", GOMAXPROCS="2", CGO_ENABLED="0", PYTHONDONTWRITEBYTECODE="1", MSYS_NO_PATHCONV="1")
    go = ROOT / ".tools/go/bin/go.exe"
    env["PATH"] = str(go.parent) + os.pathsep + env.get("PATH", "")
    before = snapshot()
    journal = output / "build-events.jsonl"

    def record(event: dict) -> None:
        with journal.open("a", encoding="utf-8") as stream:
            stream.write(json.dumps({"at": datetime.datetime.now(datetime.timezone.utc).isoformat(), **event}) + "\n")
            stream.flush()
            os.fsync(stream.fileno())

    def run(label: str, command: list, extra: dict | None = None, timeout: int = 300) -> str:
        record({"stage": label, "state": "started"})
        with (output / (label + ".stdout.log")).open("xb") as stdout, (output / (label + ".stderr.log")).open("xb") as stderr:
            p = subprocess.run([str(x) for x in command], cwd=ROOT, env={**env, **(extra or {})}, stdout=stdout, stderr=stderr, timeout=timeout)
        record({"stage": label, "state": "returned", "exit_code": p.returncode})
        if p.returncode:
            raise RuntimeError(f"Build stopped at {label}; preserve this attempt and logs, use a NEW output after correction")
        return (output / (label + ".stdout.log")).read_text(encoding="utf-8", errors="replace").strip()

    record({"state": "candidate_started", "version": VERSION, "tests_authorized": False, "operational_effects_authorized": False})
    (output / "source-before.json").write_text(json.dumps(before, indent=2) + "\n", encoding="utf-8")
    shutil.copyfile(ROOT / "go.mod", output / "build.mod")
    shutil.copyfile(ROOT / "go.sum", output / "build.sum")
    options = ["-mod=mod", "-modfile=" + str(output / "build.mod"), "-trimpath", "-ldflags=-s -w -X main.version=" + VERSION]
    try:
        for arch in ("amd64", "386"):
            binaries = output / "windows" / arch
            binaries.mkdir(parents=True)
            for component in ("agent", "updater"):
                run(f"build-{component}-{arch}", [go, "build", *options, "-o", binaries / (component + ".exe"), "./cmd/" + component], {"GOOS": "windows", "GOARCH": arch})
            run("msi-" + arch, [sys.executable, ROOT / "scripts/build_agent_msi.py", "--architecture", arch, "--version", VERSION, "--wix-dll", ROOT / ".tools/wix-4.0.6-runtime/tools/net6.0/any/wix.dll", "--binary-directory", binaries, "--output", binaries / "agent.msi", "--lab-unsigned"])
        command = [sys.executable, ROOT / "scripts/build_agent_setup.py", "--version", VERSION, "--central-origin", "https://api.crmfarma.app.br", "--ui", "wpf", "--wpf-package-directory", ROOT / ".tools/wpfui-packages", "--secret-input-mode", "pipe-v1", "--defer-runtime-checks", "--lab-unsigned", "--output", output / ("setup/CRMF-Setup-" + VERSION + "-CANDIDATO-BLOQUEADO.exe")]
        for arch in ("amd64", "386"):
            command += ["--" + arch + "-msi", output / "windows" / arch / "agent.msi", "--" + arch + "-agent", output / "windows" / arch / "agent.exe"]
        run("build-wpf-no-execution", command)
        central = output / "central"
        central.mkdir()
        for component in ("server", "crmfctl"):
            run("build-linux-" + component, [go, "build", *options, "-o", central / component, "./cmd/" + component], {"GOOS": "linux", "GOARCH": "amd64"})
        image = None
        if args.runtime_base_image:
            base = args.runtime_base_image
            if not base.startswith("sha256:") or len(base) != 71 or any(c not in "0123456789abcdef" for c in base[7:]):
                raise ValueError("explicit immutable LOCAL runtime image required")
            found = run("base-image-metadata", ["docker", "image", "inspect", base, "--format", "{{.Id}}"])
            if found != base:
                raise ValueError("local base image differs")
            tag = "crmf-first-cycle-base:" + base[7:19]
            run("base-image-local-tag", ["docker", "tag", base, tag])
            (central / "Dockerfile").write_text("FROM " + tag + "\nCOPY --chmod=0555 server /server\nCOPY --chmod=0555 crmfctl /crmfctl\n", encoding="utf-8")
            built = "crmf-first-cycle:" + VERSION + "-" + output.name.lower()
            run("build-central-image", ["docker", "build", "--pull=false", "--network=none", "-t", built, central])
            image = run("central-image-metadata", ["docker", "image", "inspect", built, "--format", "{{.Id}}"])
            run("archive-central-image", ["docker", "image", "save", "-o", output / "central-image.tar", built])
        after = snapshot()
        if before != after:
            raise RuntimeError("Source changed during build; preserve candidate as unconfirmed")
        excluded = {"candidate.json", "build-events.jsonl"}
        artifacts = {p.relative_to(output).as_posix(): {"sha256": sha(p), "bytes": p.stat().st_size} for p in sorted(output.rglob("*")) if p.is_file() and p.name not in excluded and not p.name.endswith(".log")}
        receipt = {"version": VERSION, "status": "built_unexecuted_unsigned_blocked", "tests_executed": False, "built_executables_launched": False, "installed": False, "deployed": False, "erp_or_central_contacted": False, "source_unchanged_during_build": True, "existing_installation_untouched": True, "automatic_upgrade_supported": False, "central_image": image, "signed": False, "production_approved": False, "artifacts": artifacts}
        with (output / "candidate.json").open("x", encoding="utf-8") as stream:
            json.dump(receipt, stream, indent=2)
            stream.write("\n")
        record({"state": "candidate_built_unexecuted", "version": VERSION})
        print(json.dumps({"output": str(output), "version": VERSION, "central_image": image, "tests_executed": False, "installed": False, "deployed": False}))
    except BaseException as error:
        record({"state": "candidate_incomplete_preserve_original_attempt", "error_type": type(error).__name__})
        raise


if __name__ == "__main__":
    main()
