"""Build a LOCAL candidate edge image without starting Caddy or running tests.

Inherits the exact published QG/Dash assets. Only the Caddyfile is replaced.
No pull, deployment, SSH, API call, validation container or source data access.
"""
from __future__ import annotations
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]


def sha(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def main() -> None:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--output", type=Path, required=True)
    p.add_argument("--base-image", required=True)
    p.add_argument("--base-caddyfile", type=Path, required=True)
    p.add_argument("--base-caddy-sha256", required=True)
    args = p.parse_args()
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=False)
    base = args.base_image
    if not base.startswith("sha256:") or len(base) != 71 or any(c not in "0123456789abcdef" for c in base[7:]):
        raise ValueError("immutable LOCAL base image required")
    baseline = args.base_caddyfile.resolve()
    if sha(baseline) != args.base_caddy_sha256:
        raise ValueError("preserve original gateway; baseline differs")
    caddy = baseline.read_text(encoding="utf-8")
    marker = " handle /v1/devices/* {"
    if caddy.count(marker) != 1 or "device_pipeline_routes" in caddy:
        raise ValueError("gateway route order differs; do not guess")
    caddy = caddy.replace(marker, " import device_pipeline_routes\n" + marker)
    snippet = ROOT / "deploy/vps/Caddyfile.device-pipeline"
    # Caddy resolves named snippets in declaration order. Keep the global
    # options first, then declare the snippet BEFORE the API route imports it.
    anchor = "\n(security) {"
    if caddy.count(anchor) != 1:
        raise ValueError("gateway snippet declaration anchor differs")
    caddy = caddy.replace(anchor, "\n" + snippet.read_text(encoding="utf-8") + anchor, 1)
    context = output / "context"
    context.mkdir()
    (context / "Caddyfile").write_text(caddy, encoding="utf-8", newline="\n")
    env = dict(os.environ, MSYS_NO_PATHCONV="1")

    def run(label: str, command: list) -> str:
        with (output / (label + ".stdout.log")).open("xb") as out, (output / (label + ".stderr.log")).open("xb") as err:
            result = subprocess.run([str(x) for x in command], env=env, cwd=ROOT, stdout=out, stderr=err, timeout=180)
        if result.returncode:
            raise RuntimeError("Candidate incomplete; preserve original attempt: " + label)
        return (output / (label + ".stdout.log")).read_text(encoding="utf-8", errors="replace").strip()

    if run("base-metadata", ["docker", "image", "inspect", base, "--format", "{{.Id}}"] ) != base:
        raise ValueError("local edge image differs")
    base_tag = "crmf-first-cycle-edge-base:" + base[7:19]
    run("local-base-tag", ["docker", "tag", base, base_tag])
    (context / "Dockerfile").write_text("FROM " + base_tag + "\nCOPY --chmod=0444 Caddyfile /etc/caddy/Caddyfile\n", encoding="utf-8")
    tag = "crmf-first-cycle-edge:0.1.3-" + output.name.lower()
    run("build-image", ["docker", "build", "--pull=false", "--network=none", "-t", tag, context])
    image = run("image-metadata", ["docker", "image", "inspect", tag, "--format", "{{.Id}}"])
    archive = output / "edge-image.tar"
    run("archive-image", ["docker", "image", "save", "-o", archive, tag])
    receipt = {"version": "0.1.3", "status": "built_unexecuted_unvalidated", "base_image": base, "image": image, "baseline_caddy_sha256": args.base_caddy_sha256, "snippet_sha256": sha(snippet), "caddy_sha256": sha(context / "Caddyfile"), "archive_sha256": sha(archive), "frontend_layers_inherited_unchanged": True, "caddy_started_or_validated": False, "tests_executed": False, "deployed": False}
    with (output / "candidate.json").open("x", encoding="utf-8") as stream:
        json.dump(receipt, stream, indent=2)
        stream.write("\n")
    print(json.dumps(receipt))


if __name__ == "__main__":
    main()
