# Local development

> Initial production is now planned for HostGator VPS; see
> [VPS-first plan](../implementation/vps-first-plan.md). These are development
> commands only: no Compose/key/ERP copy or public development deployment is
> authorized. Current production adapters still enforce their existing guards
> until the VPS replacements are implemented and accepted.

The `crmf-dev` Compose project is isolated from the restored `crmf-local` ERP.
Keycloak uses host port 18080: port 58080 is reserved by Hyper-V on this Windows
host and silently failed forwarding despite a healthy container. If another
port fails, check Windows excluded TCP port ranges and Rancher forwarding logs;
do not disable firewall or change system reservations to work around it.
Ports are bound to 127.0.0.1. Never run `down -v` unless intentionally discarding
the synthetic local databases. Do not use production passwords in this stack.

Start with `make dev`; inspect `docker compose ps` and `docker compose logs api`.
The role-bootstrap and two migration containers should exit with status 0. The foundation worker
stays idle after validating dependencies. API readiness requires both databases
and an authenticated Blob Storage service-properties request.

Tenant migration files cannot be applied with the global migration CLI.
The M1 [operator provisioner](../implementation/tenant-provisioning.md) now
creates schema-bound roles/connections and applies those migrations explicitly.
No default tenants or final users are created. [QG Redes](../implementation/hq-networks.md)
now dispatches durable jobs to a separate privileged process; API/worker never
receive provisioner URLs or tenant-secret mounts.

Docker does not rerun initdb scripts on existing volumes. M1 adds a separate,
idempotent `postgres-bootstrap` service for application roles, ordered before
migrations. Run `docker compose up -d postgres-bootstrap` and
`docker compose wait postgres-bootstrap` if applying these roles independently.
Apply schema changes with new tracked migrations, not by deleting volumes.
Never point these initializers at the restored ERP. The local role/password
script is not an Azure provisioning script.

The API/worker control pool uses `crmf_core`, not the migrator. The analytics
dependency probe uses `crmf_platform_reader` in the API and
`crmf_platform_writer` in the worker. The context-bound tenant pool module is
available; wiring business routes and device/worker principals remains pending.
Identity access is reserved for `crmf_auth`. See
[M1 implementation status](../implementation/m1-control.md).

Keycloak is an unused legacy M0 dependency, not the authentication selected
by the current specification. Its removal and replacement by Mailpit happens
with the own-authentication implementation (passwords, opaque sessions, MFA,
invites/reset and grants). No business endpoint currently trusts Keycloak or
exposes data without the pending M1 authentication.

## Frontend validation (QG and Dash)

Every QG or Dash change must pass the complete Chromium browser suite, not just
Vitest, before commit/delivery. Run the checks sequentially to avoid local worker
startup timeouts when Chromium and Vitest compete for resources:

```sh
pnpm --dir web lint
pnpm --dir web typecheck
pnpm --dir web test --maxWorkers=1 --pool=threads
pnpm --dir web build
pnpm --dir web test:e2e
```

Install Chromium once with `pnpm --dir web exec playwright install chromium` if
needed. Playwright starts isolated DEV frontends on ports 5175, 5177 and 5178.
Browser fixtures must explicitly declare allowed API methods/routes and reject
unexpected calls; do not enable production fallbacks to satisfy tests.
CI's `web-e2e` job is a deployment dependency, not an optional visual check.

## Own-auth HTTP API (explicit opt-in)

Run `python scripts/tasks.py auth-dev`. This builds the backend and applies
`compose.auth.yaml` and `compose.provision.yaml`; the base `make dev` remains auth-disabled.
The isolated provisioner and River migration container are opt-in. Preserve the
private `crmf-dev_tenant-credentials` Docker volume; never reset it to retry a network. Health probes
continue on port 8080. `GET /v1/me` returns 401 without a valid tenant session
when auth is enabled, and 404 when disabled. Equivalent QG routes live under
`/v1/hq`. No final users are automatically provisioned; use the operator-only
procedure below to create the first administrator. QG login is at
http://localhost:5173/; customer login is at http://localhost:5174/login.
The authenticated QG opens the real [plan catalog](../implementation/hq-plans.md)
and offers [Redes → Nova rede](../implementation/hq-networks.md). Rebuild QG
with `docker compose up -d --build hq` after changing frontend sources.
No commercial plans/prices are pre-created. Admins can mutate plans; support
can only read. Dash business routes now require the real authenticated workspace;
its read backend needs an explicit read-only credential projection, otherwise it
returns 503. See [Dash/API](../implementation/dash-web.md). The synthetic preview
requires `VITE_DASH_DEMO=true` in a separate DEV frontend process and is excluded
from production builds. Store detail now links
to [pairing-code issuance](../implementation/store-pairing-codes.md); migrate
control through 00014 before rebuilding API/HQ. Use no real ERP credentials in
that screen: consumer/MSI/device registration are still M3, not available yet.

The helper provisions an ignored persistent development key only when no
encrypted legacy or passkey state exists. Back up `.tools/local-secrets/mfa.key` securely;
never print, commit or rotate it by deleting it. Startup fails on missing or
invalid keys. Windows file permissions also depend on the workstation ACLs.
Production rejects file keys and requires a version-pinned Key Vault reference
plus managed identity. Never point this override at Azure or real ERP.

Cookies stay Secure even locally. Browser development must use trusted
localhost/HTTPS behavior; do not disable cookie security as a workaround.
Current allowed local Origins are `http://localhost:5174` (tenant) and
`http://localhost:5173` (platform), with `credentials: include` and
`X-CRMF-Request: 1` on mutations. No bearer login is enabled in phase 1.

Proxy headers are ignored by default. In Azure, explicitly restrict backend
ingress to the configured trusted proxy networks and set
`AUTH_TRUSTED_PROXIES` to those CIDRs, never all addresses. A trusted proxy
must append the client chain. Review this against the actual ingress before
deployment; do not trust arbitrary X-Forwarded-For headers.

## Initial platform administrator

After `python scripts/tasks.py auth-dev`, an authorized human can run:

```sh
MSYS_NO_PATHCONV=1 docker compose -f compose.yaml -f compose.auth.yaml exec api /crmfctl user create-admin \
  --email operator@example.invalid --name "Administrador local"
```

Replace the example identity before executing. `MSYS_NO_PATHCONV=1` prevents
Git Bash from rewriting `/crmfctl` as a Windows path. On PowerShell/Linux,
omit this environment-prefix syntax (or set the variable using the native
shell). In Git Bash/Mintty, insert `winpty` before `docker` if Docker cannot
attach a native TTY; alternatively use a supported native terminal. The password is requested twice without echo. Do not pass
it through flags, environment variables, shell history or a pipe. The command
rejects noninteractive password input. Never send passwords to the agent.

The native CLI can also be built with `go build -o bin/crmfctl.exe ./cmd/crmfctl`
on Windows (omit `.exe` on Linux), then run from an interactive terminal with
`AUTH_DATABASE_URL` securely supplied for the isolated auth role. Do not use
the migration role or point this procedure at the ERP. No default administrator
or password exists. `/crmfctl version` and `/crmfctl help` do not create users.

Successful bootstrap prints only the new UUID and instructions that MFA is
mandatory. It does not create a session, enroll a passkey or print recovery codes.
Open http://localhost:5173/ for the first QG login, enter your email/password,
then click **Criar passkey**. Complete the native browser/Windows Hello prompt
with your device PIN, biometrics or a compatible security key. These proofs
require user verification; do not share your device PIN or credentials with the
agent. Save the one-time recovery codes privately, then acknowledge them.
Later logins use **Usar passkey**, not an authenticator's six-digit code.
Use the exact `localhost` URL, not `127.0.0.1`: WebAuthn RP IDs cannot be IP
literals. Production requires DNS-hosted HTTPS frontend origins.
Customer login uses a separate realm and does not accept platform sessions.
See [web-auth scope and tests](../implementation/authentication-web.md).

After the passkey upgrade, rebuild the frontend containers too:
`docker compose up -d --no-deps --build hq dash`. Existing users retain their
passwords; do not repeat bootstrap. Refresh login to replace an old challenge.
Migration 00007 rejects installations with legacy enrolled MFA instead of
silently resetting factors; arrange an authorized migration for those installs.
The existing `mfa.key` now seals passkey state too: keep it, never regenerate it.

Bootstrap is not an upsert, user-promotion command or password-recovery tool.
It refuses initialized platforms and existing emails. The durable marker stays
after the original identity is disabled/deleted; do not delete it or reset
volumes to regain access. A deliberate administrator-recovery procedure is
still pending. Integration tests never reset a real marker; their disposable
synthetic marker cleanup uses the local test migrator only.

## Local auth-email capture (separate opt-in)

Run `python scripts/tasks.py mail-dev` to start only Mailpit at
http://localhost:18025. It does not change the running API, administrator,
passkeys, secrets or databases. No external relay is configured; messages live
in the container's temporary filesystem, capped at 100/1h. Do not publish this
UI/API, connect production email or enable SMTP forwarding.

See [local email contract and test](../implementation/local-auth-mail.md).
Templates and delivery are implemented; forgot/reset/invite HTTP/frontend and
production ACS delivery remain pending. The legacy Keycloak stays unchanged
until the complete cutover.

All dependencies are locked by go.sum, pnpm-lock.yaml and Terraform lockfiles.
Generated files are committed; `make gen` must produce no diff in CI.
