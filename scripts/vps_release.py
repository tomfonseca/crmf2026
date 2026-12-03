"""Build a narrow, checksummed release bundle; no checkout/secrets sent to VPS."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile


def schema_digest(root):
    digest = hashlib.sha256()
    for path in sorted((root / "migrations").rglob("*.sql")):
        digest.update(path.relative_to(root).as_posix().encode() + b"\0")
        digest.update(hashlib.sha256(path.read_bytes()).digest())
    return digest.hexdigest()


def bundle(commit, output):
    if not re.fullmatch(r"[0-9a-f]{40}", commit):
        raise ValueError("Expected full Git commit SHA")
    output.mkdir(parents=True, exist_ok=True)
    images = {}
    for role in ("runtime", "edge"):
        tag = f"crmf-{role}:{commit}"
        image_id = subprocess.check_output(
            ["docker", "image", "inspect", "--format", "{{.Id}}", tag], text=True
        ).strip()
        archive = output / f"{role}.tar"
        subprocess.run(["docker", "image", "save", "-o", str(archive), tag], check=True)
        with archive.open("rb") as source:
            images[role] = {"id": image_id, "sha256": hashlib.file_digest(source, "sha256").hexdigest()}
    manifest = {"commit": commit, "schema_sha256": schema_digest(Path.cwd()),
                "edge_base": os.environ["CRMF_EDGE_BASE"], "images": images}
    (output / "release.json").write_text(json.dumps(manifest), encoding="utf-8")
    with tarfile.open(output / "release.tar", "w") as archive:
        for name in ("release.json", "runtime.tar", "edge.tar"):
            archive.add(output / name, arcname=name)


if __name__ == "__main__":
    if sys.argv[1:] == ["schema"]:
        print(schema_digest(Path.cwd()))
    elif len(sys.argv) == 3:
        bundle(sys.argv[1], Path(sys.argv[2]))
    else:
        raise SystemExit("Usage: vps_release.py schema | <commit> <output-directory>")
