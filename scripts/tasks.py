"""Cross-platform implementations of the repository's Make targets."""
from pathlib import Path
import os
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parent.parent
ENV = os.environ.copy()
ENV["PATH"] = str(ROOT / ".tools/go/bin") + os.pathsep + ENV.get("PATH", "")
ENV["MSYS_NO_PATHCONV"] = "1"
TOOLS = {
    "oapi-codegen": "github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0",
    "sqlc": "github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1",
    "golangci-lint": "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0",
    "govulncheck": "golang.org/x/vuln/cmd/govulncheck@v1.10.0",
}


def run(*args, env=None):
    print("+", " ".join(str(arg) for arg in args), flush=True)
    command = [str(arg) for arg in args]
    executable = shutil.which(command[0], path=(env or ENV)["PATH"])
    if executable is None:
        raise RuntimeError(f"Required tool not found: {command[0]}")
    command[0] = executable
    subprocess.run(command, cwd=ROOT, env=env or ENV, check=True)


def tool(name, *args):
    version = TOOLS[name].rsplit("@", 1)[1]
    suffix = ".exe" if os.name == "nt" else ""
    binary = ROOT / ".tools/bin" / f"{name}-{version}{suffix}"
    if binary.exists():
        run(binary, *args)
    else:
        run("go", "run", TOOLS[name], *args)


def gen():
    tool("sqlc", "generate")
    for contract in ("app", "ingest"):
        tool("oapi-codegen", "-config", f"api/{contract}.codegen.yaml", f"api/{contract}.openapi.yaml")
    # A locally built oapi-codegen reports "(devel)"; CI's `go run` reports the
    # pinned version. Normalize so both produce identical generated files.
    version = TOOLS["oapi-codegen"].rsplit("@", 1)[1]
    for generated in ("internal/server/httpapi/appcontract/generated.go",
                      "internal/shared/apiclient/ingestcontract/generated.go"):
        path = ROOT / generated
        text = path.read_text(encoding="utf-8")
        path.write_text(text.replace("version (devel) DO NOT EDIT", f"version {version} DO NOT EDIT"), encoding="utf-8", newline="")
    run("pnpm", "--dir", "web", "gen")
    gofmt()


def gofmt():
    paths = ["cmd", "internal", "migrations"]
    run("gofmt", "-w", *paths)


def wait_http(url, seconds=120):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        try:
            with urllib.request.urlopen(url, timeout=5) as response:
                if response.status == 200:
                    return
        except (OSError, urllib.error.URLError):
            time.sleep(2)
    raise RuntimeError(f"Service did not become ready: {url}")


def dev():
    run("docker", "compose", "up", "-d", "--build", "--wait", "--wait-timeout", "240")
    for url in ("http://localhost:8080/readyz", "http://localhost:5173", "http://localhost:5174",
                "http://localhost:18080/realms/crmf/.well-known/openid-configuration"):
        wait_http(url)
    print("Ready: API :8080 | QG :5173 | Dash :5174 | OIDC :18080")


def mail_dev():
    # Only starts the isolated local capture service, not API/ERP/auth bootstrap.
    run("docker", "compose", "-f", "compose.yaml", "-f", "compose.mail.yaml",
        "up", "-d", "--wait", "--wait-timeout", "60", "mailpit")
    wait_http("http://localhost:18025/readyz", seconds=15)
    print("Local mail capture: http://localhost:18025; no external delivery or auth links issued.")


def recovery_dev():
    # No key creation/bootstrap, migrations, database restart or volume reset.
    key = ROOT / ".tools/local-secrets/mfa.key"
    if key.is_symlink() or not key.is_file():
        raise RuntimeError("Recover the original local authentication key before enabling capture")
    run("docker", "compose", "-f", "compose.yaml", "-f", "compose.auth.yaml",
        "-f", "compose.provision.yaml", "-f", "compose.mail.yaml", "-f", "compose.recovery.yaml",
        "up", "-d", "--no-deps", "--build", "--wait", "--wait-timeout", "120",
        "mailpit", "api", "auth-mail", "hq", "dash")
    wait_http("http://localhost:18025/readyz", seconds=15)
    wait_http("http://localhost:8080/readyz", seconds=15)
    print("Local recovery capture opted in; UUID@example.invalid only. No operator recovery or external mail.")


def auth_dev():
    # Explicit one-time local provisioning, never an API startup fallback.
    import base64
    import secrets
    key = ROOT / ".tools" / "local-secrets" / "mfa.key"
    key.parent.mkdir(parents=True, exist_ok=True)
    if not key.exists():
        # Never silently replace a lost key while encrypted MFA state exists.
        run("docker", "compose", "up", "-d", "--wait", "postgres")
        def scalar(sql):
            result = subprocess.run(["docker", "compose", "exec", "-T", "postgres",
                                     "psql", "-U", "crmf_migrator", "-d", "crmf_control",
                                     "-At", "-v", "ON_ERROR_STOP=1", "-c", sql],
                                    cwd=ROOT, env=ENV, check=True, capture_output=True, text=True)
            return result.stdout.strip()
        for table, column in (("users", "mfa_secret_enc"), ("login_challenges", "secret_enc"),
                              ("passkey_credentials", "credential_enc"), ("passkey_challenges", "session_enc"),
                              ("recovery_requests", "recipient_enc"), ("recovery_requests", "recipient_key"),
                              ("recovery_limits", "key"), ("invitation_deliveries", "payload_enc"),
                              ("invitation_deliveries", "custody_id")):
            if scalar(f"SELECT to_regclass('auth.{table}') IS NOT NULL") == "t":
                if scalar(f"SELECT count(*) FROM auth.{table} WHERE {column} IS NOT NULL") != "0":
                    raise RuntimeError("Authentication key missing but encrypted state exists; recover the original key")
    try:
        with key.open("xb") as output:
            output.write(base64.b64encode(secrets.token_bytes(32)) + b"\n")
        key.chmod(0o600)
    except FileExistsError:
        pass
    try:
        decoded = base64.b64decode(key.read_bytes().strip(), validate=True)
    except (ValueError, OSError):
        raise RuntimeError("Invalid local MFA key; refusing replacement") from None
    if len(decoded) != 32:
        raise RuntimeError("Invalid local MFA key; refusing replacement")
    run("docker", "compose", "-f", "compose.yaml", "-f", "compose.auth.yaml", "-f", "compose.provision.yaml", "up", "-d", "--build", "api", "worker", "provisioner")
    wait_http("http://localhost:8080/readyz")
    print("Own-auth API enabled locally; no final users are provisioned. Business dashboards remain mocked.")


def test_backend():
    run("go", "test", "./...")
    run("python", "-m", "unittest", "discover", "-s", "tests", "-v")


def test_web():
    run("pnpm", "--dir", "web", "test")


def test():
    test_backend()
    test_web()


def lint_backend():
    result = subprocess.run([shutil.which("gofmt", path=ENV["PATH"]), "-l", "cmd", "internal", "migrations"],
                            cwd=ROOT, env=ENV, capture_output=True, text=True, check=True)
    if result.stdout.strip():
        raise RuntimeError("Unformatted Go files:\n" + result.stdout)
    tool("golangci-lint", "run", "--timeout", "5m")
    run("python", "scripts/check_connector_sql.py")
    run("terraform", "fmt", "-check", "-recursive", "infra")


def lint_web():
    # oxlint (correctness + typescript + react) and prettier, then the type check.
    run("pnpm", "--dir", "web", "lint")
    run("pnpm", "--dir", "web", "typecheck")


def lint():
    lint_backend()
    lint_web()


def integration():
    run("docker", "compose", "up", "-d", "--wait", "postgres", "mariadb", "azurite")
    run("docker", "compose", "up", "-d", "postgres-bootstrap")
    run("docker", "compose", "wait", "postgres-bootstrap")
    run("go", "test", "-p", "1", "-tags=integration", "./tests/integration", "./internal/server/auth", "./internal/server/httpapi", "-count=1", "-v")


def agent():
    for arch in ("amd64", "386"):
        env = dict(ENV, GOOS="windows", GOARCH=arch, CGO_ENABLED="0")
        run("go", "build", "-trimpath", "-ldflags=-s -w -X main.version=dev",
            "-o", f"bin/windows-{arch}/agent.exe", "./cmd/agent", env=env)


def installer():
    run("python", "scripts/build_simple_installer.py", "--version", "0.3.2")
    run("python", "scripts/build_simple_installer.py", "--version", "0.3.2", "--architecture", "386")


def build_backend():
    run("go", "build", "./...")


def build_web():
    run("pnpm", "--dir", "web", "build")


def build():
    build_backend()
    build_web()


def fmt():
    gofmt()
    run("pnpm", "--dir", "web", "format")
    run("terraform", "fmt", "-recursive", "infra")


def security_backend():
    tool("govulncheck", "./...")


def security_web():
    run("pnpm", "--dir", "web", "audit", "--audit-level=high")


def security():
    security_backend()
    security_web()


def check():
    lint()
    test()
    build()
    agent()


if __name__ == "__main__":
    commands = {"dev": dev, "auth-dev": auth_dev, "mail-dev": mail_dev, "recovery-dev": recovery_dev, "stop": lambda: run("docker", "compose", "stop"), "test": test,
                "test-backend": test_backend, "test-web": test_web,
                "lint-backend": lint_backend, "lint-web": lint_web,
                "build-backend": build_backend, "build-web": build_web,
                "security-backend": security_backend, "security-web": security_web,
                "integration": integration, "gen": gen, "lint": lint, "fmt": fmt,
                "agent": agent, "installer": installer, "build": build, "check": check, "security": security}
    if len(sys.argv) != 2 or sys.argv[1] not in commands:
        raise SystemExit("Usage: python scripts/tasks.py " + "|".join(commands))
    try:
        commands[sys.argv[1]]()
    except (subprocess.CalledProcessError, RuntimeError) as error:
        print(str(error), file=sys.stderr)
        raise SystemExit(1) from error
