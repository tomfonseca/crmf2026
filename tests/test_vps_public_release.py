"""Installed Caddy inventory vs release targets; all Docker calls are synthetic."""
import copy
import importlib.util
import json
from pathlib import Path
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("cd_tests", Path(__file__).with_name("test_vps_cd.py"))
cd = importlib.util.module_from_spec(spec)
spec.loader.exec_module(cd)
r = cd.receiver


def adapted(*dials):
    return {"apps": {"http": {"servers": {"public": {"routes": [
        {"handle": [{"handler": "reverse_proxy", "upstreams": [{"dial": d}]}]}
        for d in dials]}}}}}


class PublicReleaseTests(unittest.TestCase):
    def test_reads_installed_config_not_candidate_file(self):
        cfg = cd.config(Path("."))
        with patch.object(r, "output", side_effect=["edge-id", json.dumps(adapted("10.224.58.5:8080"))]) as output:
            self.assertEqual(r.public_upstreams(cfg), {"10.224.58.5:8080"})
        self.assertEqual(output.call_args.args, ("docker", "exec", "edge-id", "/usr/bin/caddy", "adapt",
                                               "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"))

    def test_every_public_service_must_be_published(self):
        cfg = cd.config(Path("."))
        public = {f"10.224.58.{i}:8080" for i in (3, 4, 5)}
        def output(*args):
            if "ps" in args:
                return args[-1]
            service = args[-1]
            ip = {"api": 3, "devices": 4, "installer-v2": 5}[service]
            return json.dumps({"ingress": {"IPAddress": f"10.224.58.{ip}", "Aliases": [service]}})
        for missing in (None, "api", "devices", "installer-v2"):
            with self.subTest(missing=missing):
                candidate = copy.deepcopy(cfg)
                if missing:
                    del candidate["groups"][0]["services"][missing]
                with patch.object(r, "public_upstreams", return_value=public), patch.object(r, "output", side_effect=output):
                    if missing:
                        with self.assertRaisesRegex(ValueError, "missing from release"):
                            r.validate_public_release(candidate, {"public_upstreams": sorted(public)})
                    else:
                        r.validate_public_release(candidate, {"public_upstreams": sorted(public)})

    def test_changed_routes_unknown_and_dynamic_targets_fail_closed(self):
        for route in [{"handler": "reverse_proxy", "dynamic_upstreams": {"source": "srv"}},
                      {"handler": "reverse_proxy", "upstreams": [{"dial": "{host}:8080"}]}]:
            with self.assertRaises(ValueError):
                r.upstreams(route)
        with patch.object(r, "public_upstreams", return_value={"10.224.58.5:8080"}), patch.object(r, "output") as output:
            with self.assertRaises(ValueError):
                r.validate_public_release(cd.config(Path(".")), {"public_upstreams": []})
            output.assert_not_called()

    def test_inventory_gate_precedes_image_load_and_migrations(self):
        import tempfile
        with tempfile.TemporaryDirectory() as directory:
            cfg = cd.config(Path(directory))
            with patch.object(r, "current_images", side_effect=lambda g: {s: cd.OLD for s in g["services"]}), \
                 patch.object(r, "validate_public_release", side_effect=ValueError("missing installer")), \
                 patch.object(r, "load_image") as load, patch.object(r, "apply_migrations") as migrations, \
                 patch.object(r, "apply") as apply:
                with self.assertRaises(ValueError):
                    r.deploy(cfg, cd.SHA, cd.bundle(cfg))
                load.assert_not_called()
                migrations.assert_not_called()
                apply.assert_not_called()

    def test_partial_installer_failure_restores_each_original_image(self):
        import tempfile
        old = {"api": cd.OLD, "devices": cd.IMAGE, "installer-v2": "sha256:" + "e" * 64}
        calls = []
        def apply(group, override):
            images = json.loads(override.read_text())["services"]
            calls.append((group["project"], images))
            if override.name.startswith("images-"):
                self.assertEqual({s: v["image"] for s, v in images.items()}, {s: cd.IMAGE for s in old})
                raise RuntimeError("installer readiness failed after partial recreation")
        with tempfile.TemporaryDirectory() as directory:
            cfg = cd.config(Path(directory))
            with patch.object(r, "current_images", side_effect=lambda g: old if g["project"] == "backend" else {"edge": cd.OLD}), \
                 patch.object(r, "validate_public_release"), patch.object(r, "load_image"), patch.object(r, "apply", side_effect=apply):
                with self.assertRaises(RuntimeError):
                    r.deploy(cfg, cd.SHA, cd.bundle(cfg))
            self.assertEqual(len(calls), 2)
            self.assertEqual(calls[-1], ("backend", {s: {"image": image} for s, image in old.items()}))
            self.assertFalse((Path(directory) / "current").exists())

    def test_bundle_inventories_the_inherited_edge_image(self):
        import tempfile
        missing_cold = False
        def output(args, **kwargs):
            if args[:3] == ["docker", "image", "inspect"]:
                return cd.IMAGE
            self.assertIn("--read-only", args)
            self.assertEqual(args[args.index("--network") + 1], "none")
            self.assertIn(cd.IMAGE, args)
            inventory = adapted("10.224.58.3:8080", "10.224.58.4:8080", "10.224.58.5:8080")
            inventory["apps"]["http"]["servers"]["public"]["routes"][0]["match"] = [
                {"path": ["/v1/devices/*", "/v1/batches", "/v1/batches/*"]}]
            if missing_cold:
                inventory["apps"]["http"]["servers"]["public"]["routes"][0]["match"] = [
                    {"path": ["/v1/devices/*", "/v1/batches", "/v1/batches/inline"]}]
            return json.dumps(inventory)
        def save(args, **kwargs):
            Path(args[args.index("-o") + 1]).write_bytes(b"synthetic Docker image")
        with tempfile.TemporaryDirectory() as directory, \
             patch.object(cd.release_tool.subprocess, "check_output", side_effect=output), \
             patch.object(cd.release_tool.subprocess, "run", side_effect=save), \
             patch.dict(cd.release_tool.os.environ, {"CRMF_EDGE_BASE": cd.OLD}):
            cd.release_tool.bundle(cd.SHA, Path(directory))
            manifest = json.loads((Path(directory) / "release.json").read_text())
            self.assertEqual(manifest["public_upstreams"], [f"10.224.58.{i}:8080" for i in (3, 4, 5)])
            self.assertEqual(manifest["commit"], cd.SHA)
            self.assertEqual(set(manifest["images"]), {"runtime", "edge"})
            missing_cold = True
            with self.assertRaisesRegex(ValueError, r"POST /v1/batches/cold"):
                cd.release_tool.bundle(cd.SHA, Path(directory))

    def test_isolated_installer_is_runtime_with_exec_healthcheck(self):
        cfg = json.loads((cd.ROOT / "deploy/vps/cd.example.json").read_text())
        self.assertEqual(cfg["groups"][0]["services"]["installer-v2"], "runtime")
        compose = (cd.ROOT / "deploy/vps/compose.installer.yaml").read_text()
        self.assertIn("image: ${CRMF_API_IMAGE:", compose)
        self.assertIn("test: [CMD, /server, check-ready]", compose)
        self.assertIn("DEVICE_INSTALLER_V1: \"1\"", compose)
        self.assertNotIn("CMD-SHELL", compose)
        self.assertNotIn("ANALYTICS_DATABASE_URL", compose)
        self.assertNotIn("DEVICE_RAW_ROOT", compose)


if __name__ == "__main__":
    unittest.main()
