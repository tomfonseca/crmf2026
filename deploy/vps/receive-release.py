#!/usr/bin/env python3
"""Restricted SSH entrypoint. Install root-owned; config NEVER comes from CI.

Image replacement and explicitly enabled additive migrations are automated.
Compose files, custody, routing, projects, networks and volumes stay operator-owned.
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
    if "migrations" in config:
        validate_migrations(config)
    if not config["probes"]:
        raise ValueError("Public HTTPS probes required")
    for probe in config["probes"]:
        if not probe["url"].startswith("https://") or not 200 <= probe["status"] <= 499:
            raise ValueError("HTTPS probe with explicit status required")


def migration_versions(files):
    if not isinstance(files, dict) or not files:
        raise ValueError("Approved migration inventory required")
    versions = {scope: set() for scope in ("control", "platform", "tenant")}
    for name, digest in files.items():
        match = re.fullmatch(r"migrations/(control|platform|tenant)/([0-9]+)_[a-zA-Z0-9_-]+\.sql", name)
        if not match or not isinstance(digest, str) or not re.fullmatch(r"[0-9a-f]{64}", digest):
            raise ValueError("Invalid migration inventory")
        scope, number = match[1], int(match[2])
        if number < 1 or number in versions[scope]:
            raise ValueError("Duplicate/invalid migration version")
        versions[scope].add(number)
    if not all(versions.values()):
        raise ValueError("All migration scopes required")
    return {scope: max(numbers) for scope, numbers in versions.items()}


def inventory_digest(files):
    digest = hashlib.sha256()
    for name, checksum in sorted(files.items()):
        digest.update(name.encode() + b"\0")
        digest.update(bytes.fromhex(checksum))
    return digest.hexdigest()


def validate_migrations(config):
    cfg = config["migrations"]
    migration_versions(config["schema_files"])
    if inventory_digest(config["schema_files"]) != config["schema_sha256"]:
        raise ValueError("Approved inventory fingerprint mismatch")
    for key in ("operator_env_file", "tenant_custody_dir", "backup_recipient", "age_binary", "backup_root"):
        if not isinstance(cfg[key], str) or not PurePosixPath(cfg[key]).is_absolute():
            raise ValueError("Migration paths must be absolute")
    for key in ("operator_compose_files", "custody_hash_files"):
        if not isinstance(cfg[key], list) or not cfg[key] or any(
                not isinstance(p, str) or not PurePosixPath(p).is_absolute() for p in cfg[key]):
            raise ValueError("Nonempty absolute migration path lists required")
    if not re.fullmatch(r"[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}", cfg["tenant_custody_id"]):
        raise ValueError("Explicit tenant custody UUID required")
    if sum(g["services"].get("api") == "runtime" for g in config["groups"]) != 1:
        raise ValueError("Exactly one API group required for migrations")


def schema_changes(manifest, config):
    if "migrations" not in config:
        if manifest["schema_sha256"] != config["schema_sha256"]:
            raise ValueError("Unapplied schema change; operator approval required")
        return set()
    old, new = config["schema_files"], manifest["schema_files"]
    latest = migration_versions(old)
    migration_versions(new)
    if inventory_digest(new) != manifest["schema_sha256"]:
        raise ValueError("Release inventory fingerprint mismatch")
    if any(new.get(name) != digest for name, digest in old.items()):
        raise ValueError("Approved migration changed/removed; operator approval required")
    manual = manifest["schema_manual"]
    if not isinstance(manual, list) or any(name not in new for name in manual):
        raise ValueError("Invalid manual migration inventory")
    added = set(new) - set(old)
    if added.intersection(manual):
        raise ValueError("Manual migration requires operator approval")
    scopes = set()
    for name in added:
        _, scope, filename = name.split("/")
        if int(filename.split("_", 1)[0]) <= latest[scope]:
            raise ValueError("Migration must append a higher version in its scope")
        scopes.add(scope)
    return scopes


def compose(group, override=None):
    args = ["docker", "compose", "--project-name", group["project"], "--env-file", group["env_file"]]
    for path in group["compose_files"]:
        args += ["-f", path]
    if override:
        args += ["-f", str(override)]
    return args


def public_upstreams(config):
    """Read the INSTALLED edge config, never repository routing candidates."""
    group = next(g for g in config["groups"] if "edge" in g["services"].values())
    service = next(s for s, role in group["services"].items() if role == "edge")
    container = output(*compose(group), "ps", "-q", service)
    adapted = json.loads(output("docker", "exec", container, "/usr/bin/caddy", "adapt",
                                "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"))
    return upstreams(adapted)


def upstreams(node):
    result = set()
    if isinstance(node, dict):
        if node.get("handler") == "reverse_proxy":
            if node.get("dynamic_upstreams") or not node.get("upstreams"):
                raise ValueError("Static public upstream inventory required")
            for upstream in node["upstreams"]:
                dial = upstream.get("dial", "")
                if not re.fullmatch(r"[a-zA-Z0-9_.-]+:[0-9]+", dial):
                    raise ValueError("Unsupported public upstream")
                result.add(dial)
        for value in node.values():
            result.update(upstreams(value))
    elif isinstance(node, list):
        for value in node:
            result.update(upstreams(value))
    return result


def validate_public_release(config, manifest):
    installed = public_upstreams(config)
    if not installed or installed != set(manifest["public_upstreams"]):
        raise ValueError("Installed and bundled public upstream inventories differ")
    # Resolve only explicitly published containers. An omitted service (including
    # an old installer replica) cannot be silently left behind. No container env
    # or credentials are read or logged.
    published = set()
    for group in config["groups"]:
        for service, role in group["services"].items():
            if role != "runtime":
                continue
            container = output(*compose(group), "ps", "-q", service)
            networks = json.loads(output("docker", "inspect", "--format",
                                         "{{json .NetworkSettings.Networks}}", container))
            for endpoint in networks.values():
                hosts = [endpoint["IPAddress"], *(endpoint.get("Aliases") or [])]
                # All approved application listeners currently use port 8080.
                published.update(f"{host}:8080" for host in hosts if host)
    if not installed.issubset(published):
        raise ValueError("Public upstream missing from release groups")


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
                raise ValueError("Only existing application processes may be deployed; never migrators, provisioners or Windows installers")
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
    if manifest["commit"] != commit:
        raise ValueError("Commit mismatch")
    schema_changes(manifest, config)
    if set(manifest["images"]) != {"runtime", "edge"}:
        raise ValueError("Unexpected image roles")
    for role, image in manifest["images"].items():
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", image["id"]):
            raise ValueError("Invalid immutable image ID")
        with (release / f"{role}.tar").open("rb") as source:
            if sha256_file(source) != image["sha256"]:
                raise ValueError("Image archive checksum mismatch")


def load_image(manifest, role, release):
    run("docker", "image", "load", "-i", str(release / f"{role}.tar"),
        stdout=subprocess.DEVNULL, stdin=subprocess.DEVNULL)
    if output("docker", "image", "inspect", "--format",
              '{{index .Config.Labels "org.opencontainers.image.revision"}}', manifest["images"][role]["id"]) != manifest["commit"]:
        raise ValueError("Image revision label mismatch")


def postgres_state(container):
    return output("docker", "inspect", "--format", "{{.Id}} {{.State.StartedAt}}", container)


def sql(container, database, query):
    return output("docker", "exec", "--user", "999:999", container, "psql", "-X", "--no-password",
                  "-U", "postgres", "-d", database, "-At", "-v", "ON_ERROR_STOP=1", "-c", query)


def encrypted_backup(container, database, cfg, work):
    # Stream plaintext only through a pipe. Check BOTH processes (pipefail),
    # keep incomplete ciphertext on failure, and never publish a partial dump.
    partial = work / f"{database}.dump.age.incomplete"
    with partial.open("xb") as dest:
        dump = subprocess.Popen(["docker", "exec", "--user", "999:999", container, "pg_dump",
                                 "--no-password", "--format=custom", "--host=/run/postgresql",
                                 "--username=postgres", "--dbname=" + database],
                                stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, stdin=subprocess.DEVNULL)
        try:
            run(cfg["age_binary"], "-R", cfg["backup_recipient"], stdin=dump.stdout,
                stdout=dest, stderr=subprocess.DEVNULL, timeout=180)
            dump.stdout.close()
            if dump.wait(timeout=180) != 0:
                raise RuntimeError("Database backup failed")
            dest.flush()
            os.fsync(dest.fileno())
        finally:
            dump.stdout.close()
            if dump.poll() is None:
                dump.kill()
            dump.wait()
    if partial.stat().st_size <= 256:
        raise ValueError("Encrypted backup too small")
    partial.chmod(0o400)
    partial.replace(work / f"{database}.dump.age")


def custody_hashes(paths):
    result = {}
    for name in paths:
        with Path(name).open("rb") as source:
            result[name] = sha256_file(source)
    return result


def approve_schema(config, manifest):
    updated = dict(config, schema_sha256=manifest["schema_sha256"], schema_files=manifest["schema_files"])
    # Same filesystem; durable file contents, root ownership and mode precede rename.
    fd, name = tempfile.mkstemp(prefix=".cd-", dir=CONFIG.parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as dest:
            json.dump(updated, dest, indent=2)
            dest.write("\n")
            os.fchmod(dest.fileno(), 0o600)
            os.fchown(dest.fileno(), 0, 0)
            dest.flush()
            os.fsync(dest.fileno())
        os.replace(name, CONFIG)
    finally:
        Path(name).unlink(missing_ok=True)
    config.update(updated)


def ready_tenants(container):
    # JSON preserves spaces, Unicode, NULL CNPJ and embedded separators exactly.
    return json.loads(sql(container, "crmf_control", """SELECT COALESCE(json_agg(r ORDER BY r.slug),'[]'::json) FROM (
 SELECT t.slug,t.legal_name,COALESCE(t.cnpj,'') AS cnpj,s.plan_id,t.schema_name,t.schema_version,t.status
 FROM core.tenants t JOIN core.tenant_provisioning p ON p.tenant_id=t.id
 JOIN core.subscriptions s ON s.tenant_id=t.id WHERE p.state='ready') r"""))


def apply_migrations(config, manifest, release, scopes):
    cfg = config["migrations"]
    api = next(g for g in config["groups"] if g["services"].get("api") == "runtime")
    container = output(*compose(api), "ps", "-q", "postgres")
    if not container or "\n" in container:
        raise ValueError("One existing PostgreSQL container required")
    before_pg = postgres_state(container)
    backup_root = Path(cfg["backup_root"])
    backup_root.mkdir(mode=0o700, parents=True, exist_ok=True)
    work = backup_root / release.name
    work.mkdir(mode=0o700)
    # Private step journal survives all failures. No command argv/env/SQL output.
    with (work / "migration.log").open("x", encoding="utf-8") as log:
        def step(name):
            log.write(name + "\n")
            log.flush()
        try:
            step("a: encrypted backups")
            for database in ("crmf_control", "crmf_analytics"):
                encrypted_backup(container, database, cfg, work)
            step("b: custody hashes")
            before = custody_hashes(cfg["custody_hash_files"])
            (work / "custody.before.json").write_text(json.dumps(before), encoding="utf-8")
            (work / "cd.json.before").write_text(json.dumps(config), encoding="utf-8")
            step("c: runtime load/revision")
            load_image(manifest, "runtime", release)
            override = work / "operator-image.json"
            override_file(override, {s: manifest["images"]["runtime"]["id"] for s in ("migrate", "operator-root")})
            # Control uses the API's existing compose/env; provisioning has its
            # separately bounded operator configuration, exactly as the manual window.
            migrate = compose(api, override) + ["--profile", "operator", "run", "--rm", "--no-deps", "-T",
                                                "--pull", "never", "migrate", "migrate", "--scope"]
            step("d: control")
            run(*migrate, "control", stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            if "platform" in scopes:
                step("e: platform")
                run(*migrate, "platform", stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            latest = migration_versions(manifest["schema_files"])
            tenants = ready_tenants(container)
            if len({t["slug"] for t in tenants}) != len(tenants):
                raise ValueError("Ambiguous tenant subscription")
            if "tenant" in scopes:
                step("f: tenants")
                operator = dict(api, env_file=cfg["operator_env_file"], compose_files=cfg["operator_compose_files"])
                for tenant in tenants:
                    if tenant["schema_version"] >= latest["tenant"]:
                        continue
                    if tenant["status"] not in ("trial", "active"):
                        raise ValueError("Ready tenant cannot be identically provisioned")
                    run(*compose(operator, override), "--profile", "operator", "run", "--rm", "--no-deps", "-T",
                        "--pull", "never", "--entrypoint", "/crmfctl",
                        "-e", "TENANT_VPS_CUSTODY_DIR=" + cfg["tenant_custody_dir"],
                        "-e", "TENANT_VPS_CUSTODY_ID=" + cfg["tenant_custody_id"],
                        "operator-root", "tenant", "provision", "--slug", tenant["slug"],
                        "--legal-name", tenant["legal_name"], "--cnpj", tenant["cnpj"], "--plan-id", tenant["plan_id"],
                        stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            step("g: versions/custody/PostgreSQL")
            for scope, database in (("control", "crmf_control"), ("platform", "crmf_analytics")):
                version = sql(container, database, "SELECT max(version_id) FROM public.goose_db_version WHERE is_applied")
                if version != str(latest[scope]):
                    raise ValueError("Database version mismatch")
            after_tenants = ready_tenants(container)
            if {t["slug"] for t in after_tenants} != {t["slug"] for t in tenants}:
                raise ValueError("Ready tenant set changed")
            for tenant in after_tenants:
                schema = tenant["schema_name"].replace('"', '""')
                version = sql(container, "crmf_analytics",
                              f'SELECT max(version_id) FROM "{schema}".goose_db_version WHERE is_applied')
                if tenant["schema_version"] != latest["tenant"] or version != str(latest["tenant"]):
                    raise ValueError("Tenant version mismatch")
            if (custody_hashes(cfg["custody_hash_files"]) != before
                    or output(*compose(api), "ps", "-q", "postgres") != container
                    or postgres_state(container) != before_pg):
                raise ValueError("Custody changed or PostgreSQL replaced/restarted")
            step("h: approve schema")
            approve_schema(config, manifest)
            step("schema approved; continuing image activation")
        except Exception as error:
            step("FAILED: " + type(error).__name__)
            raise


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
    validate_public_release(config, manifest)
    scopes = schema_changes(manifest, config)
    if scopes:
        apply_migrations(config, manifest, release, scopes)
    for role in manifest["images"]:
        if role != "runtime" or not scopes:
            load_image(manifest, role, release)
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
    command = shlex.split(os.environ.get("SSH_ORIGINAL_COMMAND", ""))
    with Path("/run/lock/crmf-cd.lock").open("w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        # A previous lock holder may have approved migrations while we waited.
        config = json.loads(CONFIG.read_text(encoding="utf-8"))
        validate_config(config)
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
