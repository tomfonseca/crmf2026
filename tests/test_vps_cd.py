"""Offline CD tests. No production SSH, Docker, database, or credentials."""
import copy
import hashlib
import importlib.util
import io
import json
import re
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, ROOT / path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


receiver = load("receiver", "deploy/vps/receive-release.py")
release_tool = load("release_tool", "scripts/vps_release.py")
SHA = "a" * 40
OLD = "sha256:" + "b" * 64
IMAGE = "sha256:" + "c" * 64


def config(root):
    return {"release_root": str(root.resolve()), "schema_sha256": "d" * 64,
            "groups": [
                {"project": "backend", "env_file": "/private/backend.env", "compose_files": ["/private/backend.yaml"], "services": {"api": "runtime", "devices": "runtime", "installer-v2": "runtime"}},
                {"project": "web", "env_file": "/private/web.env", "compose_files": ["/private/web.yaml"], "services": {"edge": "edge"}},
            ], "probes": [{"url": "https://example.invalid/login", "status": 200}]}


def bundle(cfg, mutate=None):
    image_bytes = b"synthetic Docker archive"
    image = {"id": IMAGE, "sha256": hashlib.sha256(image_bytes).hexdigest()}
    manifest = {"commit": SHA, "edge_base": OLD, "schema_sha256": cfg["schema_sha256"],
                "public_upstreams": ["10.224.58.3:8080", "10.224.58.4:8080", "10.224.58.5:8080"],
                "images": {"runtime": dict(image), "edge": dict(image)}}
    if mutate:
        mutate(manifest)
    stream = io.BytesIO()
    with tarfile.open(fileobj=stream, mode="w") as archive:
        for name, data in [("release.json", json.dumps(manifest).encode()), ("runtime.tar", image_bytes), ("edge.tar", image_bytes)]:
            info = tarfile.TarInfo(name)
            info.size = len(data)
            archive.addfile(info, io.BytesIO(data))
    stream.seek(0)
    return stream


class VPSTests(unittest.TestCase):
    def test_configuration_requires_existing_services_https_and_schema(self):
        cfg = config(Path("."))
        receiver.validate_config(cfg)
        for change in [lambda c: c.update(schema_sha256="unknown"),
                       lambda c: c.update(probes=[]),
                       lambda c: c["probes"][0].update(url="http://example.invalid"),
                       lambda c: c["groups"][0]["services"].update(api="database"),
                       lambda c: c.update(release_root="relative")]:
            invalid = copy.deepcopy(cfg)
            change(invalid)
            with self.assertRaises(ValueError):
                receiver.validate_config(invalid)

    def test_tar_paths_links_and_duplicates_are_refused(self):
        for entries in [[("../outside", tarfile.REGTYPE)], [("edge.tar", tarfile.SYMTYPE)],
                        [("edge.tar", tarfile.REGTYPE), ("edge.tar", tarfile.REGTYPE)]]:
            stream = io.BytesIO()
            with tarfile.open(fileobj=stream, mode="w") as archive:
                for name, kind in entries:
                    info = tarfile.TarInfo(name)
                    info.type = kind
                    info.size = 1
                    archive.addfile(info, io.BytesIO(b"x"))
            stream.seek(0)
            with tempfile.TemporaryDirectory() as directory, self.assertRaises(ValueError):
                receiver.unpack(stream, Path(directory))

    def exercise_deploy(self, failure=None, mutate=None):
        with tempfile.TemporaryDirectory() as directory:
            cfg = config(Path(directory))
            calls = []
            def apply(group, override):
                calls.append((group["project"], override.name))
                if failure == group["project"] and override.name.startswith("images-"):
                    raise RuntimeError("synthetic readiness failure")
            with patch.object(receiver, "current_images", side_effect=lambda g: {s: OLD for s in g["services"]}), \
                    patch.object(receiver, "run") as docker, \
                    patch.object(receiver, "output", return_value=SHA), \
                    patch.object(receiver, "validate_public_release"), \
                    patch.object(receiver, "apply", side_effect=apply), \
                    patch.object(receiver, "probe_https", side_effect=RuntimeError("HTTPS failed") if failure == "https" else None):
                if failure or mutate:
                    with self.assertRaises((RuntimeError, ValueError)):
                        receiver.deploy(cfg, SHA, bundle(cfg, mutate))
                    self.assertFalse((Path(directory) / "current").exists())
                    self.assertEqual(list(Path(directory).rglob("*.tar")), [])
                else:
                    receiver.deploy(cfg, SHA, bundle(cfg))
                    active = Path((Path(directory) / "current").read_text().strip())
                    self.assertTrue((active / "rollback-0.json").is_file())
                    self.assertFalse((active / "runtime.tar").exists())
                    images = json.loads((active / "images-0.json").read_text())
                    self.assertEqual(images, {"services": {s: {"image": IMAGE} for s in cfg["groups"][0]["services"]}})
                return calls, docker.call_count

    def test_success_publishes_runtime_then_edge_and_keeps_rollback(self):
        calls, count = self.exercise_deploy()
        self.assertEqual(calls, [("backend", "images-0.json"), ("web", "images-1.json")])
        self.assertEqual(count, 2)

    def test_partial_backend_failure_rolls_it_back_without_touching_edge(self):
        calls, _ = self.exercise_deploy(failure="backend")
        self.assertEqual(calls, [("backend", "images-0.json"), ("backend", "rollback-0.json")])

    def test_edge_or_https_failure_restores_both_groups(self):
        for failure in ("web", "https"):
            calls, _ = self.exercise_deploy(failure=failure)
            self.assertEqual(calls[-2:], [("web", "rollback-1.json"), ("backend", "rollback-0.json")])

    def test_schema_commit_checksum_and_concurrent_edge_changes_block_before_load(self):
        for mutate in [lambda m: m.update(schema_sha256="0" * 64),
                       lambda m: m.update(commit="0" * 40),
                       lambda m: m.update(edge_base=IMAGE),
                       lambda m: m["images"]["runtime"].update(sha256="0" * 64)]:
            calls, count = self.exercise_deploy(mutate=mutate)
            self.assertEqual((calls, count), ([], 0))

    def test_archive_digest_supports_the_vps_python_310_and_chunked_reads(self):
        data = b"synthetic archive" * 100000
        self.assertEqual(receiver.sha256_file(io.BytesIO(data)), hashlib.sha256(data).hexdigest())

    def test_schema_fingerprint_uses_names_and_content_not_mtime(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "migrations").mkdir()
            migration = root / "migrations/001.sql"
            migration.write_text("SELECT 1;")
            before = release_tool.schema_digest(root)
            migration.touch()
            self.assertEqual(before, release_tool.schema_digest(root))
            migration.write_text("SELECT 2;")
            self.assertNotEqual(before, release_tool.schema_digest(root))

    def test_no_healthcheck_cannot_be_mistaken_for_readiness(self):
        group = config(Path("."))["groups"][0]
        for check in ("", "null", "[]", '["NONE"]'):
            with patch.object(receiver, "output", side_effect=["container", check]):
                with self.assertRaises(ValueError):
                    receiver.current_images(group)
        replies = []
        for service in group["services"]:
            command = "api" if service == "api" else "devices"
            replies += ["container", '["CMD", "/server", "check-ready"]', json.dumps([command]), '["/server"]', OLD]
        with patch.object(receiver, "output", side_effect=replies):
            self.assertEqual(receiver.current_images(group), {s: OLD for s in group["services"]})

    def test_migrators_provisioners_and_installers_cannot_be_deployment_targets(self):
        group = config(Path("."))["groups"][0]
        for command in (["migrate", "--scope", "control"], ["provisioner"], ["setup.exe"], ["api", "migrate"]):
            with patch.object(receiver, "output", side_effect=["container", '["CMD", "ready"]', json.dumps(command), '["/server"]']):
                with self.assertRaises(ValueError):
                    receiver.current_images(group)

    def test_vps_workflow_does_not_build_or_publish_msi(self):
        workflow = (ROOT / ".github/workflows/deploy-vps.yml").read_text()
        for command in ("build_simple_installer", "wix", "msbuild", "agent-release", "gh release", "installer/"):
            self.assertNotIn(command, workflow.lower())
        runtime = (ROOT / "deploy/Dockerfile").read_text()
        self.assertNotIn("./cmd/agent", runtime)
        self.assertNotIn("installer/", runtime)

    def test_apply_cannot_build_restart_dependencies_or_pull_mutable_images(self):
        group = config(Path("."))["groups"][0]
        with patch.object(receiver, "run") as command:
            receiver.apply(group, Path("images.json"))
        args = command.call_args.args
        for flag in ("--no-deps", "--no-build", "--wait"):
            self.assertIn(flag, args)
        self.assertEqual(args[args.index("--pull") + 1], "never")
        self.assertEqual(args[-3:], ("api", "devices", "installer-v2"))

    def test_ci_calls_deploy_only_after_all_gates(self):
        ci = (ROOT / ".github/workflows/ci.yml").read_text()
        # Every other CI job is a gate: a job added later but missing from
        # `needs` would let a deploy start without it.
        jobs = re.findall(r"^  ([a-z][a-z0-9-]*):\n", ci.split("\njobs:\n", 1)[1], re.M)
        gates = {job for job in jobs if job != "deploy-vps"}
        needs = re.search(r"^    needs: \[([^\]]+)\]", ci, re.M)
        self.assertGreaterEqual(len(gates), 5)
        self.assertEqual({name.strip() for name in needs.group(1).split(",")}, gates)
        self.assertIn("if: github.event_name == 'push' && github.ref == 'refs/heads/main'", ci)
        workflow = (ROOT / ".github/workflows/deploy-vps.yml").read_text()
        self.assertNotIn("pull_request_target", workflow)
        self.assertIn("cancel-in-progress: false", workflow)
        self.assertIn("StrictHostKeyChecking=yes", workflow)
        self.assertIn('if [[ "$head" != "$GITHUB_SHA" ]]', workflow)
        self.assertEqual(workflow.count("ignore-unfixed: true"), 2)
        self.assertNotIn("StrictHostKeyChecking=no", workflow)


class MigrationTests(unittest.TestCase):
    def migration_config(self, root):
        cfg = config(root)
        cfg["schema_files"] = {f"migrations/{s}/00001_baseline.sql": "1" * 64
                               for s in ("control", "platform", "tenant")}
        cfg["schema_sha256"] = receiver.inventory_digest(cfg["schema_files"])
        custody = root / "custody.json"
        custody.write_text("immutable custody")
        cfg["migrations"] = {
            "operator_env_file": "/private/control.env", "operator_compose_files": ["/private/operator.yaml"],
            "tenant_custody_dir": "/custody/tenants", "tenant_custody_id": "12345678-1234-1234-1234-123456789abc",
            "backup_recipient": "/private/recipient.pub", "age_binary": "/private/age",
            "backup_root": str((root / "backups").resolve()).replace("\\", "/"),
            "custody_hash_files": [str(custody.resolve()).replace("\\", "/")]}
        return cfg

    def manifest(self, cfg, scopes=("control", "platform", "tenant")):
        files = dict(cfg["schema_files"])
        files.update({f"migrations/{s}/00002_additive.sql": "2" * 64 for s in scopes})
        return {"schema_files": files, "schema_sha256": receiver.inventory_digest(files), "schema_manual": []}

    def test_inventory_gate_refuses_changes_removals_manual_and_backfill(self):
        with tempfile.TemporaryDirectory() as directory:
            cfg = self.migration_config(Path(directory))
            self.assertEqual(receiver.schema_changes(self.manifest(cfg), cfg), {"control", "platform", "tenant"})
            for kind in ("changed", "removed", "manual", "backfill", "duplicate", "fingerprint"):
                with self.subTest(kind=kind):
                    m = self.manifest(cfg)
                    name = "migrations/control/00001_baseline.sql"
                    if kind == "changed":
                        m["schema_files"][name] = "3" * 64
                    elif kind == "removed":
                        del m["schema_files"][name]
                    elif kind == "manual":
                        m["schema_manual"] = ["migrations/tenant/00002_additive.sql"]
                    elif kind in ("backfill", "duplicate"):
                        m["schema_files"]["migrations/control/00001_other.sql"] = "3" * 64
                        if kind == "backfill":
                            m["schema_files"].pop(name)
                    m["schema_sha256"] = receiver.inventory_digest(m["schema_files"])
                    if kind == "fingerprint":
                        m["schema_sha256"] = "0" * 64
                    with self.assertRaises(ValueError):
                        receiver.schema_changes(m, cfg)

    def test_backfill_into_a_version_gap_is_not_an_append(self):
        with tempfile.TemporaryDirectory() as directory:
            cfg = self.migration_config(Path(directory))
            cfg["schema_files"]["migrations/control/00003_later.sql"] = "3" * 64
            cfg["schema_sha256"] = receiver.inventory_digest(cfg["schema_files"])
            with self.assertRaises(ValueError):
                receiver.schema_changes(self.manifest(cfg, scopes=("control",)), cfg)

    def test_rejected_inventory_never_reaches_docker_or_services(self):
        for kind in ("changed", "removed", "manual"):
            with self.subTest(kind=kind), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                cfg = self.migration_config(root)
                m = self.manifest(cfg)
                name = "migrations/control/00001_baseline.sql"
                if kind == "changed":
                    m["schema_files"][name] = "3" * 64
                elif kind == "removed":
                    del m["schema_files"][name]
                else:
                    m["schema_manual"] = ["migrations/control/00002_additive.sql"]
                m["schema_sha256"] = receiver.inventory_digest(m["schema_files"])
                with patch.object(receiver, "run") as run, patch.object(receiver, "current_images") as images:
                    with self.assertRaises(ValueError):
                        receiver.deploy(cfg, SHA, bundle(cfg, lambda manifest: manifest.update(m)))
                    run.assert_not_called()
                    images.assert_not_called()

    def test_configuration_validates_all_migration_fields(self):
        with tempfile.TemporaryDirectory() as directory:
            cfg = self.migration_config(Path(directory))
            # Production is POSIX; the offline executor also runs on Windows.
            cfg["migrations"].update(backup_root="/private/backups", custody_hash_files=["/private/custody"])
            receiver.validate_config(cfg)
            for key in cfg["migrations"]:
                invalid = copy.deepcopy(cfg)
                invalid["migrations"][key] = [] if isinstance(invalid["migrations"][key], list) else "relative"
                with self.subTest(key=key), self.assertRaises(ValueError):
                    receiver.validate_config(invalid)
            invalid = copy.deepcopy(cfg)
            invalid["schema_files"]["migrations/control/00001_baseline.sql"] = "0" * 64
            with self.assertRaises(ValueError):
                receiver.validate_config(invalid)

    def exercise(self, failure=None, scopes=("control", "platform", "tenant"), current=False, image_failure=False):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            cfg = self.migration_config(root)
            m = self.manifest(cfg, scopes)
            latest = receiver.migration_versions(m["schema_files"])
            target = root / "cd.json"
            original = json.dumps(cfg)
            target.write_text(original)
            events = []
            tenants = [{"slug": "demo", "legal_name": "Rede Unicode ç | name", "cnpj": "", "plan_id": "plan-id",
                        "schema_name": "t_demo", "schema_version": latest["tenant"] if current else 1, "status": "trial"}]
            def event(name):
                events.append(name)
                if name == failure:
                    raise RuntimeError("synthetic failure")
            def backup(pg, db, settings, work):
                event("a:" + db)
                (work / (db + ".dump.age")).write_bytes(b"ciphertext")
            def command(*args, **kwargs):
                if "load" in args:
                    event("c:" + Path(args[-1]).stem)
                elif "--scope" in args:
                    scope = args[-1]
                    event("d:control" if scope == "control" else "e:platform")
                    self.assertEqual(args[args.index("-f") + 1], "/private/backend.yaml")
                    self.assertIn("--no-deps", args)
                    overrides = [args[i + 1] for i, value in enumerate(args) if value == "-f"]
                    self.assertEqual(json.loads(Path(overrides[-1]).read_text()),
                                     {"services": {s: {"image": IMAGE} for s in ("migrate", "operator-root")}})
                elif "provision" in args:
                    event("f:tenant")
                    self.assertIn("/private/control.env", args)
                    self.assertIn("/private/operator.yaml", args)
                    self.assertEqual(args[args.index("--legal-name") + 1], tenants[0]["legal_name"])
                    self.assertEqual(args[args.index("--cnpj") + 1], "")
                    self.assertIn("TENANT_VPS_CUSTODY_DIR=/custody/tenants", args)
                    tenants[0]["schema_version"] = latest["tenant"]
                else:
                    self.fail("Unexpected mutation: " + repr(args))
            inspections = 0
            def output(*args):
                nonlocal inspections
                if "ps" in args:
                    return "pg-container"
                if ".State.StartedAt" in " ".join(args):
                    inspections += 1
                    event("pg-check")
                    return "same" if failure != "pg-restarted" or inspections == 1 else "restarted"
                event("revision")
                return "wrong" if failure == "revision-mismatch" else SHA
            hashes = 0
            def custody(paths):
                nonlocal hashes
                hashes += 1
                event("b:custody" if hashes == 1 else "g:custody")
                return {"file": "changed" if hashes == 2 and failure == "custody-changed" else "original"}
            def query(pg, db, query):
                scope = "tenant" if '"t_demo"' in query else "control" if db == "crmf_control" else "platform"
                event("g:" + scope)
                return "999" if failure == "version-mismatch" else str(latest[scope])
            def activate(group, override):
                event("i:" + group["project"])
                if image_failure and override.name.startswith("images-"):
                    raise RuntimeError("image readiness failed")
            fail = failure is not None or image_failure
            with patch.object(receiver, "CONFIG", target), \
                 patch.object(receiver.os, "fchmod", create=True), patch.object(receiver.os, "fchown", create=True) as chown, \
                 patch.object(receiver, "encrypted_backup", side_effect=backup), \
                 patch.object(receiver, "custody_hashes", side_effect=custody), \
                 patch.object(receiver, "run", side_effect=command), patch.object(receiver, "output", side_effect=output), \
                 patch.object(receiver, "validate_public_release"), \
                 patch.object(receiver, "sql", side_effect=query), \
                 patch.object(receiver, "ready_tenants", side_effect=lambda pg: copy.deepcopy(tenants)), \
                 patch.object(receiver, "current_images", side_effect=lambda g: {s: OLD for s in g["services"]}), \
                 patch.object(receiver, "apply", side_effect=activate), patch.object(receiver, "probe_https"):
                if fail:
                    with self.assertRaises((ValueError, RuntimeError)):
                        receiver.deploy(cfg, SHA, bundle(cfg, lambda manifest: manifest.update(m)))
                else:
                    receiver.deploy(cfg, SHA, bundle(cfg, lambda manifest: manifest.update(m)))
                if failure:
                    self.assertEqual(target.read_text(), original)
                    chown.assert_not_called()
                    self.assertFalse(any(e.startswith("i:") for e in events))
                    self.assertFalse((root / "current").exists())
                    logs = list((root / "backups").rglob("migration.log"))
                    self.assertEqual(len(logs), 1)
                    self.assertIn("FAILED", logs[0].read_text())
                else:
                    self.assertEqual(json.loads(target.read_text())["schema_files"], m["schema_files"])
                    if scopes:
                        chown.assert_called_once()
                    else:
                        chown.assert_not_called()
                        self.assertFalse((root / "backups").exists())
                self.assertNotIn("Down", events)
                return events

    def test_additions_follow_backup_to_activation_order(self):
        events = self.exercise()
        ordered = ["a:crmf_control", "a:crmf_analytics", "b:custody", "c:runtime", "d:control", "e:platform",
                   "f:tenant", "g:control", "g:platform", "g:tenant", "g:custody", "c:edge", "i:backend", "i:web"]
        self.assertEqual([e for e in events if e in ordered], ordered)

    def test_each_pre_activation_failure_preserves_config_and_services(self):
        for failure in ("a:crmf_control", "a:crmf_analytics", "b:custody", "c:runtime", "revision-mismatch",
                        "d:control", "e:platform", "f:tenant", "g:control", "g:platform", "g:tenant",
                        "version-mismatch", "g:custody", "custody-changed", "pg-restarted"):
            with self.subTest(failure=failure):
                self.exercise(failure=failure)

    def test_unchanged_enabled_schema_does_not_repeat_migrations(self):
        events = self.exercise(scopes=())
        self.assertEqual(events, ["c:runtime", "revision", "c:edge", "revision", "i:backend", "i:web"])

    def test_ready_tenant_identity_is_loaded_as_json_without_loss(self):
        rows = [{"slug": "demo", "legal_name": "Rede ç | name", "cnpj": "", "plan_id": "original"}]
        with patch.object(receiver, "output", return_value=json.dumps(rows)) as command:
            self.assertEqual(receiver.ready_tenants("pg"), rows)
        args = command.call_args.args
        self.assertIn("ON_ERROR_STOP=1", args)
        self.assertIn("COALESCE(t.cnpj,'')", args[-1])
        self.assertIn("WHERE p.state='ready'", args[-1])

    def test_current_tenant_is_not_reprovisioned(self):
        self.assertNotIn("f:tenant", self.exercise(current=True))

    def test_control_only_skips_platform_and_tenant_mutations(self):
        events = self.exercise(scopes=("control",))
        self.assertNotIn("e:platform", events)
        self.assertNotIn("f:tenant", events)

    def test_image_rollback_does_not_unapprove_or_down_migrations(self):
        self.exercise(image_failure=True)

    def test_encrypted_backup_checks_both_pipeline_processes(self):
        from unittest.mock import MagicMock
        for failure in (None, "dump", "age", "small"):
            with self.subTest(failure=failure), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                process = MagicMock()
                process.stdout = io.BytesIO(b"plaintext only in pipe")
                process.wait.return_value = 1 if failure == "dump" else 0
                process.poll.return_value = None if failure == "age" else 0
                def age(*args, **kwargs):
                    kwargs["stdout"].write(b"ciphertext" * (1 if failure == "small" else 50))
                    if failure == "age":
                        raise RuntimeError("synthetic encrypt failure")
                with patch.object(receiver.subprocess, "Popen", return_value=process) as dump, \
                     patch.object(receiver, "run", side_effect=age):
                    call = lambda: receiver.encrypted_backup("pg", "crmf_control",
                                {"age_binary": "/private/age", "backup_recipient": "/private/public"}, root)
                    if failure:
                        with self.assertRaises((ValueError, RuntimeError)):
                            call()
                        self.assertFalse((root / "crmf_control.dump.age").exists())
                        self.assertTrue((root / "crmf_control.dump.age.incomplete").exists())
                    else:
                        call()
                        self.assertTrue((root / "crmf_control.dump.age").exists())
                    self.assertIn("--format=custom", dump.call_args.args[0])
                    if failure == "age":
                        process.kill.assert_called_once()

    def test_atomic_approval_failure_preserves_previous_config(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            cfg = self.migration_config(root)
            target = root / "cd.json"
            original = json.dumps(cfg)
            target.write_text(original)
            with patch.object(receiver, "CONFIG", target), \
                 patch.object(receiver.os, "fchmod", create=True), \
                 patch.object(receiver.os, "fchown", create=True, side_effect=PermissionError("synthetic")):
                with self.assertRaises(PermissionError):
                    receiver.approve_schema(cfg, self.manifest(cfg))
            self.assertEqual(target.read_text(), original)
            self.assertEqual(list(root.glob(".cd-*")), [])

    def test_python_310_syntax(self):
        import ast
        ast.parse((ROOT / "deploy/vps/receive-release.py").read_text(), feature_version=(3, 10))

    def test_manifest_lists_hashes_and_manual_markers(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "migrations/control").mkdir(parents=True)
            file = root / "migrations/control/00001_one.sql"
            file.write_text("-- crmf:manual-migration\nSELECT 1;", encoding="utf-8")
            self.assertEqual(release_tool.schema_manual(root), ["migrations/control/00001_one.sql"])
            self.assertEqual(receiver.inventory_digest(release_tool.schema_files(root)), release_tool.schema_digest(root))


if __name__ == "__main__":
    unittest.main()
