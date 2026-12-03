"""Gera o instalador simplificado do Agente CRMF (um MSI por arquitetura).

Uso (no Windows, na raiz do repositório):

    python scripts/build_simple_installer.py --version 0.2.0
    python scripts/build_simple_installer.py --version 0.2.0 --architecture 386

Saída: dist/CRMF-Agente-<versão>-<x64|x86>.msi

Precisa de Go (ou .tools/go) e do runtime .NET usado pelo WiX em
.tools/wix-4.0.6-runtime. Não instala nada nem assina o MSI.
"""
from __future__ import annotations

import argparse
import hashlib
import os
from pathlib import Path
import re
import shutil
import subprocess

ROOT = Path(__file__).resolve().parents[1]
WIX = ROOT / ".tools/wix-4.0.6-runtime/tools/net6.0/any/wix.dll"
DEFAULT_ORIGIN = "https://api.crmfarma.app.br"


def go_executable() -> str:
    portable = ROOT / ".tools/go/bin" / ("go.exe" if os.name == "nt" else "go")
    if portable.is_file():
        return str(portable)
    found = shutil.which("go")
    if not found:
        raise SystemExit("Go não encontrado (instale ou use .tools/go).")
    return found


def build(version: str, architecture: str, origin: str) -> Path:
    if not re.fullmatch(r"(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})", version):
        raise SystemExit("Versão inválida: use X.Y.Z (ex.: 0.2.0).")
    if not origin.startswith("https://"):
        raise SystemExit("A origem da central precisa começar com https://")
    wix_arch = "x64" if architecture == "amd64" else "x86"
    work = ROOT / "bin" / "simple-installer" / f"{version}-{wix_arch}"
    work.mkdir(parents=True, exist_ok=True)
    agent = work / "agent.exe"

    env = dict(os.environ, GOOS="windows", GOARCH=architecture, CGO_ENABLED="0")
    ldflags = f"-s -w -X main.version={version} -X main.defaultOrigin={origin}"
    subprocess.run([go_executable(), "build", "-trimpath", f"-ldflags={ldflags}", "-o", str(agent), "./cmd/agent"],
                   cwd=ROOT, env=env, check=True)

    dist = ROOT / "dist"
    dist.mkdir(exist_ok=True)
    msi = dist / f"CRMF-Agente-{version}-{wix_arch}.msi"
    if not WIX.is_file():
        raise SystemExit(f"WiX não encontrado em {WIX}")
    subprocess.run(["dotnet", str(WIX), "build", str(ROOT / "installer/simple/CrmfAgente.wxs"),
                    "-arch", wix_arch,
                    "-d", f"Version={version}",
                    "-d", f"AgentExe={agent}",
                    "-d", f"Origin={origin}",
                    "-o", str(msi)],
                   cwd=ROOT, check=True)
    with msi.open("rb") as stream:
        digest = hashlib.file_digest(stream, "sha256").hexdigest()
    print(f"{msi}\nSHA256 {digest}")
    return msi


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--version", required=True)
    parser.add_argument("--architecture", choices=("amd64", "386"), default="amd64")
    parser.add_argument("--origin", default=DEFAULT_ORIGIN, help="URL da central (padrão: produção)")
    args = parser.parse_args()
    build(args.version, args.architecture, args.origin)


if __name__ == "__main__":
    main()
