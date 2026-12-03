#!/usr/bin/env python3
"""Restricted SSH entrypoint. Install root-owned; config NEVER comes from CI.

Only image replacement is automated. Compose files, custody, migrations, routing,
projects, networks and persistent volumes remain under the VPS operator's control.
"""
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shlex
import shutil
import subprocess
import sys
import tarfile
import tempfile
import urllib.error
import urllib.request

CONFIG = Path("/etc/crmf/cd.json")


def run(*args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)


def output(*args):
    return subprocess.check_output(args, text=True).strip()


def validate_config(config):
    groups = config["groups"]
    if not Path(config["release_root"]).is_absolute():
        raise ValueError("Release root must be absolute")
    if not groups or sum(list(g["services"].values()).count("edge") for g in groups) != 1:
        raise ValueError("Configure exactly one existing edge and at least one runtime service")
    roles = []
    for group in groups:
        if not group["compose_files"] or not group["services"]:
            raise ValueError("Empty Compose group")
        for path in [group["env_file"], *group["compose_files"]]:
            if not PurePosixPath(path).is_absolute():
                raise ValueError("Compose paths must be absolute")
        for service, role in group["services"].items():
            if not re.fullmatch(r"[a-zA-Z0-9_-]+", service) or role not in ("edge", "runtime"):
                raise ValueError("Invalid service/image role")
            roles.append(role)
    if "runtime" not in roles or not re.fullmatch(r"[0-9a-f]{64}", config["schema_sha256"]):
        raise ValueError("Runtime services and approved schema fingerprint required")
    if not config["probes"]:
        raise ValueError("Public HTTPS probes required")
    for probe in config["probes"]:
        if not probe["url"].startswith("https://") or not 200 <= probe["status"] <= 499:
            raise ValueError("HTTPS probe with explicit status required")


def compose(group, override=None):
    args = ["docker", "compose", "--project-name", group["project"], "--env-file", group["env_file"]]
    for path in group["compose_files"]:
        args += ["-f", path]
    if override:
        args += ["-f", str(override)]
    return args


def current_images(group):
    images = {}
    for service in group["services"]:
        container = output(*compose(group), "ps", "-q", service)
        if not container or "\n" in container:
            raise ValueError("Each configured service must already have one running container")
        healthcheck = output("docker", "inspect", "--format", "{{if .Config.Healthcheck}}{{json .Config.Healthcheck.Test}}{{end}}", container)
        if not healthcheck or json.loads(healthcheck) in (None, [], ["NONE"]):
            raise ValueError("Every deployment target must have an existing real healthcheck")
        if group["services"][service] == "runtime":
            command = json.loads(output("docker", "inspect", "--format", "{{json .Config.Cmd}}", container))
            entrypoint = json.loads(output("docker", "inspect", "--format", "{{json .Config.Entrypoint}}", container))
            if command not in (["api"], ["devices"], ["worker"], ["auth-mail"]) or entrypoint != ["/server"]:
                raise ValueError("Only existing application processes may be deployed; never migrators, provisioners or installers")
        images[service] = output("docker", "inspect", "--format", "{{.Image}}", container)
    return images


def override_file(path, images):
    # JSON is valid YAML; only override image, never custody/ports/commands/mounts.
    path.write_text(json.dumps({"services": {name: {"image": value} for name, value in images.items()}}), encoding="utf-8")


def apply(group, override):
    run(*compose(group, override), "up", "-d", "--no-deps", "--no-build", "--pull", "never",
        "--wait", "--wait-timeout", "120", *group["services"], stdin=subprocess.DEVNULL)


def probe_https(probes):
    # No credentials, mutations, TLS bypass, or redirect to an unchecked host.
    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self, *args, **kwargs):
            return None
    opener = urllib.request.build_opener(NoRedirect)
    for probe in probes:
        try:
            response = opener.open(probe["url"], timeout=15)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            if response.code != probe["status"]:
                raise RuntimeError("Public HTTPS probe failed")


def unpack(stream, release):
    expected = {"release.json": 65536, "runtime.tar": 1024**3, "edge.tar": 1024**3}
    seen = set()
    with tarfile.open(fileobj=stream, mode="r|") as archive:
        for member in archive:
            if member.name not in expected or member.name in seen or not member.isfile():
                raise ValueError("Unexpected/duplicate/non-regular bundle entry")
            if not 0 < member.size <= expected[member.name]:
                raise ValueError("Invalid bundle entry size")
            seen.add(member.name)
            with archive.extractfile(member) as source, (release / member.name).open("xb") as dest:
                shutil.copyfileobj(source, dest)
    if seen != set(expected):
        raise ValueError("Incomplete release bundle")
    return json.loads((release / "release.json").read_text(encoding="utf-8"))


def sha256_file(source):
    # Ubuntu's installed Python 3.10 has no hashlib.file_digest (3.11+).
    digest = hashlib.sha256()
    for block in iter(lambda: source.read(1024 * 1024), b""):
        digest.update(block)
    return digest.hexdigest()


def verify(manifest, commit, config, release):
    if manifest["commit"] != commit or manifest["schema_sha256"] != config["schema_sha256"]:
        raise ValueError("Commit mismatch or unapplied schema change; operator approval required")
    if set(manifest["images"]) != {"runtime", "edge"}:
        raise ValueError("Unexpected image roles")
    for role, image in manifest["images"].items():
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", image["id"]):
            raise ValueError("Invalid immutable image ID")
        with (release / f"{role}.tar").open("rb") as source:
            if sha256_file(source) != image["sha256"]:
                raise ValueError("Image archive checksum mismatch")


def deploy(config, commit, stream):
    root = Path(config["release_root"])
    root.mkdir(mode=0o700, parents=True, exist_ok=True)
    # Unique attempts; retrying a failed SHA never overwrites rollback evidence.
    release = Path(tempfile.mkdtemp(prefix=commit + "-", dir=root))
    try:
        activate(config, commit, stream, release)
    finally:
        # Preserve metadata/rollback but never accumulate GiB of failed uploads.
        for role in ("runtime", "edge"):
            (release / f"{role}.tar").unlink(missing_ok=True)


def activate(config, commit, stream, release):
    root = release.parent
    manifest = unpack(stream, release)
    verify(manifest, commit, config, release)
    groups = sorted(config["groups"], key=lambda g: "edge" in g["services"].values())
    previous = [current_images(group) for group in groups]
    edge_index = next(i for i, g in enumerate(groups) if "edge" in g["services"].values())
    edge_service = next(s for s, role in groups[edge_index]["services"].items() if role == "edge")
    if previous[edge_index][edge_service] != manifest["edge_base"]:
        raise ValueError("Installed edge changed since build; rebuild from its current configuration")
    for role, image in manifest["images"].items():
        run("docker", "image", "load", "-i", str(release / f"{role}.tar"), stdout=subprocess.DEVNULL, stdin=subprocess.DEVNULL)
        if output("docker", "image", "inspect", "--format", '{{index .Config.Labels "org.opencontainers.image.revision"}}', image["id"]) != commit:
            raise ValueError("Image revision label mismatch")
    for index, images in enumerate(previous):
        override_file(release / f"rollback-{index}.json", images)
    changed = []
    try:
        for index, group in enumerate(groups):
            override = release / f"images-{index}.json"
            override_file(override, {name: manifest["images"][role]["id"] for name, role in group["services"].items()})
            # Include the failing group: Compose may have partially recreated it.
            changed.append(index)
            apply(group, override)
        probe_https(config["probes"])
        # Journal the exact image overrides for subsequent operational restarts.
        pointer = root / "current.tmp"
        pointer.write_text(str(release) + "\n", encoding="utf-8")
        pointer.replace(root / "current")
    except Exception:
        rollback_failed = False
        for index in reversed(changed):
            try:
                apply(groups[index], release / f"rollback-{index}.json")
            except Exception:
                rollback_failed = True
        if rollback_failed:
            print("ROLLBACK FAILED: operator intervention required", file=sys.stderr)
        raise
    print(f"Deployed {commit}; readiness and public HTTPS passed")


def main():
    import fcntl  # VPS is Linux; unit tests can import pure functions on Windows.
    os.umask(0o077)
    metadata = CONFIG.stat()
    if metadata.st_uid != 0 or metadata.st_mode & 0o022:
        raise ValueError("CD configuration must be root-owned and not group/world writable")
    config = json.loads(CONFIG.read_text(encoding="utf-8"))
    validate_config(config)
    command = shlex.split(os.environ.get("SSH_ORIGINAL_COMMAND", ""))
    with Path("/run/lock/crmf-cd.lock").open("w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        if command == ["export-edge"]:
            group = next(g for g in config["groups"] if "edge" in g["services"].values())
            images = current_images(group)
            service = next(s for s, role in group["services"].items() if role == "edge")
            run("docker", "image", "save", images[service], stdin=subprocess.DEVNULL)
        elif len(command) == 2 and command[0] == "deploy" and re.fullmatch(r"[0-9a-f]{40}", command[1]):
            deploy(config, command[1], sys.stdin.buffer)
        else:
            raise ValueError("Only export-edge and deploy <full-commit-sha> are allowed")


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        # Never dump Compose config/env, request bodies, or credential files.
        print(f"CD refused/failed ({type(error).__name__}); inspect private VPS release metadata", file=sys.stderr)
        raise SystemExit(1)
