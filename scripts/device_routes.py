"""Fail-closed device route coverage from the OpenAPI contract and Caddy JSON.

Used on the exact adapted installed-image inventory in vps_release (F7).
Only explicitly matched machine routes count, never the human /v1/* fallback.
"""
from pathlib import Path
import fnmatch
import re

ROOT = Path(__file__).resolve().parents[1]
UUID = "01234567-89ab-7cde-8fab-0123456789ab"


def operations():
    path = None
    for line in (ROOT / "api/ingest.openapi.yaml").read_text(encoding="utf-8").splitlines():
        match = re.fullmatch(r"  (/[^:]+):", line)
        if match:
            path = match[1]
        method = re.fullmatch(r"    (get|post|put|patch|delete|head|options):", line)
        if method and path and path.startswith(("/v1/devices/", "/v1/batches")):
            sample = re.sub(r"\{([^}]+)\}", lambda m: "2026-12-02" if m[1] == "day" else UUID, path)
            yield method[1].upper(), sample


def match_route(match, method, path):
    explicit = False
    for key, value in match.items():
        if key == "host":
            if "api.crmfarma.app.br" not in value:
                return False, False
        elif key == "method":
            if method not in value:
                return False, False
        elif key == "path":
            if not any(fnmatch.fnmatchcase(path, pattern) for pattern in value):
                return False, False
            explicit = any(pattern.startswith(("/v1/devices/", "/v1/batches")) for pattern in value)
        elif key == "path_regexp":
            pattern = value["pattern"]
            if not re.search(pattern, path):
                return False, False
            explicit = pattern.startswith(("^/v1/devices", "^/v1/batches"))
        else:
            return False, False
    return True, explicit


def resolve(routes, method, path, explicit=False):
    for route in routes:
        matches = [match_route(m, method, path) for m in route.get("match", [{}])]
        matches = [specific for ok, specific in matches if ok]
        if not matches:
            continue
        specific = explicit or any(matches)
        for handler in route.get("handle", []):
            kind = handler.get("handler")
            if kind == "subroute":
                result = resolve(handler.get("routes", []), method, path, specific)
                if result is not None:
                    return result
            elif kind == "reverse_proxy":
                return specific and bool(handler.get("upstreams")) and not handler.get("dynamic_upstreams")
            elif kind in ("static_response", "file_server", "rewrite"):
                return False
        if route.get("terminal"):
            return False
    return None


def validate(adapted):
    servers = adapted.get("apps", {}).get("http", {}).get("servers", {})
    missing = [f"{method} {path}" for method, path in operations()
               if not any(resolve(server.get("routes", []), method, path) for server in servers.values())]
    if missing:
        raise ValueError("Device routes missing from installed edge: " + ", ".join(missing))


def validate_pipeline():
    # This file is an overlay: authentication/install routes remain inherited.
    # Check every batch operation, not a manually maintained route list.
    config = (ROOT / "deploy/vps/Caddyfile.device-pipeline").read_text(encoding="utf-8")
    pattern = re.search(r"@batch_machine path_regexp batch_machine (.+)", config)[1]
    for method, path in operations():
        if path.startswith("/v1/batches") and not re.fullmatch(pattern, path):
            raise ValueError(f"Pipeline route missing: {method} {path}")
    if "/v1/devices/capture-authorization" not in config or "reverse_proxy 10.224.58.4:8080" not in config:
        raise ValueError("Pipeline capture route/upstream missing")
