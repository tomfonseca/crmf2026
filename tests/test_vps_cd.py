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
                {"project": "backend", "env_file": "/private/backend.env", "compose_files": ["/private/backend.yaml"], "services": {"api": "runtime"}},
                {"project": "web", "env_file": "/private/web.env", "compose_files": ["/private/web.yaml"], "services": {"edge": "edge"}},
            ], "probes": [{"url": "https://example.invalid/login", "status": 200}]}


def bundle(cfg, mutate=None):
    image_bytes = b"synthetic Docker archive"
    image = {"id": IMAGE, "sha256": hashlib.sha256(image_bytes).hexdigest()}
    manifest = {"commit": SHA, "edge_base": OLD, "schema_sha256": cfg["schema_sha256"],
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
                    self.assertEqual(images, {"services": {"api": {"image": IMAGE}}})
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
        with patch.object(receiver, "output", side_effect=["container", '["CMD", "/server", "check-ready"]', '["api"]', '["/server"]', OLD]):
            self.assertEqual(receiver.current_images(group), {"api": OLD})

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
        self.assertEqual(args[-1], "api")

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


if __name__ == "__main__":
    unittest.main()
