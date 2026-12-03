#!/usr/bin/env python3
"""Build/render the 40-screen installer presentation only, offline and asInvoker."""
from __future__ import annotations
import argparse
import hashlib
import html
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

from build_installer_wpf_preview import load_dependencies

ROOT = Path(__file__).resolve().parents[1]
SOURCES = [ROOT / p for p in (
    "installer/ui/JourneyScreen.cs", "installer/ui/JourneyView.cs",
    "installer/preview-journey/PreviewScenes.cs", "installer/preview-journey/JourneyPreview.cs",
)]
PREVIEW = ROOT / "installer/preview-wpf"

def sha(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()

def names() -> list[str]:
    source = SOURCES[2].read_text(encoding="utf-8")
    result = re.findall(r'"(\d{2}-[a-z-]+)"', source)
    if len(result) != 40 or len(set(result)) != 40:
        raise ValueError("Expected exactly forty independently selectable scenes")
    return result

def gallery(output: Path, scenes: list[str], references: bool) -> None:
    buttons = "\n".join(f'<button data-scene="{i}">{html.escape(name.replace("-", " "))}</button>' for i, name in enumerate(scenes))
    data = json.dumps(scenes)
    page = """<!doctype html><html lang="pt-BR"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src 'self' file:; style-src 'unsafe-inline'; script-src 'unsafe-inline'">
<title>CRMF · 40 telas do instalador · etapa visual</title>
<style>*{box-sizing:border-box}body{margin:0;background:#edf0f4;color:#273241;font:14px 'Segoe UI',sans-serif}header{background:#fff;border-bottom:1px solid #dce1e7;padding:18px 24px}h1{font-size:21px;margin:0 0 7px}p{margin:0;color:#647084}main{display:grid;grid-template-columns:290px 1fr;height:calc(100vh - 91px)}nav{overflow:auto;background:white;padding:10px;border-right:1px solid #dce1e7}nav button{display:block;text-align:left;border:0;background:white;color:#4a5565;padding:10px;border-radius:5px;width:100%;cursor:pointer;font:13px 'Segoe UI'}nav button.active{background:#e6f1fc;color:#0067bd;font-weight:600}section{overflow:auto;padding:18px}aside{display:flex;gap:12px;align-items:center;margin-bottom:12px}aside button{padding:8px 13px;background:white;border:1px solid #ccd3dc;border-radius:5px;cursor:pointer}img{width:100%;height:auto;border-radius:7px;display:block}.pair{display:grid;grid-template-columns:1fr;gap:18px}.pair.compare{grid-template-columns:1fr 1fr}figure{margin:0}figcaption{margin-bottom:8px;color:#647084;font-size:12px}#reference{display:none}.compare #reference{display:block}@media(max-width:850px){main{grid-template-columns:210px 1fr}.pair.compare{grid-template-columns:1fr}}
</style><header><h1>CRMF · nova jornada do instalador</h1><p>Etapa 1 · 40 telas WPF reais · dados fictícios · sem instalação, serviços, banco ou rede</p></header>
<main><nav>BUTTONS</nav><section><aside><button id="previous">← Anterior</button><button id="next">Próxima →</button><label><input type="checkbox" id="compare"> Comparar com a referência</label><strong id="count"></strong></aside><div class="pair" id="pair"><figure><figcaption>Implementação WPF · PRÉVIA</figcaption><img id="render" alt="Tela renderizada do instalador"></figure><figure id="reference"><figcaption>Referência fornecida</figcaption><img id="original" alt="Referência fornecida pelo usuário"></figure></div></section></main>
<script>const scenes=SCENES;let current=0;const buttons=[...document.querySelectorAll('[data-scene]')];function show(i){current=(i+scenes.length)%scenes.length;document.querySelector('#render').src='telas/'+scenes[current]+'.png';document.querySelector('#original').src='referencias/'+scenes[current]+'.png';document.querySelector('#count').textContent=String(current+1).padStart(2,'0')+' / 40';buttons.forEach((b,j)=>b.classList.toggle('active',j===current));}buttons.forEach((b,i)=>b.onclick=()=>show(i));document.querySelector('#previous').onclick=()=>show(current-1);document.querySelector('#next').onclick=()=>show(current+1);document.querySelector('#compare').onchange=e=>document.querySelector('#pair').classList.toggle('compare',e.target.checked);show(0);</script></html>"""
    page = page.replace("BUTTONS", buttons).replace("SCENES", data)
    if not references:
        page = page.replace('type="checkbox" id="compare"', 'type="checkbox" id="compare" disabled')
    (output / "PREVIA-DAS-TELAS.html").write_text(page, encoding="utf-8")

def build(package_directory: Path, output: Path, render: bool, reference: Path | None) -> dict:
    if os.name != "nt":
        raise ValueError("Existing Windows WPF compiler/runtime required; no installation performed")
    scenes = names()
    assets, lock = load_dependencies(package_directory)
    # Dependency hashes are checked by the existing pinned offline loader.
    # Sources are an explicit allowlist: no operational bootstrap/adapters/payloads.
    output.mkdir(parents=True, exist_ok=False)
    framework = Path(os.environ.get("WINDIR", r"C:\Windows")) / "Microsoft.NET/Framework64/v4.0.30319"
    with tempfile.TemporaryDirectory(prefix="crmf-journey-visual-") as directory:
        scratch = Path(directory)
        for name, data in assets.items():
            (scratch / name).write_bytes(data)
        references = ["System.Xaml.dll", "System.Core.dll"]
        references += [str(framework / "WPF" / n) for n in ("PresentationFramework.dll", "PresentationCore.dll", "WindowsBase.dll")]
        references += [str(scratch / n) for n in assets if n.endswith(".dll")]
        common = [str(framework / "csc.exe"), "/nologo", "/warnaserror+", "/optimize+", "/platform:anycpu", "/utf8output", "/win32manifest:" + str(PREVIEW / "preview.manifest")]
        common += ["/reference:" + r for r in references]
        exe = scratch / "CRMF-Previa-Instalador.exe"
        renderer = scratch / "CRMF-Journey-Renderer.exe"
        for target, kind in ((exe, "winexe"), (renderer, "exe")):
            subprocess.run(common + ["/target:" + kind, "/out:" + str(target)] + [str(p) for p in SOURCES], check=True, timeout=90)
            shutil.copyfile(PREVIEW / "preview.config", str(target) + ".config")
        if render:
            run = subprocess.run([str(renderer), "--render", str(output / "telas")], capture_output=True, timeout=240)
            if run.returncode:
                (output / "render.stdout.bin").write_bytes(run.stdout)
                (output / "render.stderr.bin").write_bytes(run.stderr)
                run.check_returncode()
            if sorted(p.stem for p in (output / "telas").glob("*.png")) != sorted(scenes):
                raise ValueError("Missing or unexpected rendered scene")
            direct = subprocess.run([str(renderer), "--render-window", str(output / "janela")], capture_output=True, timeout=120)
            if direct.returncode:
                (output / "window-render.stdout.bin").write_bytes(direct.stdout)
                (output / "window-render.stderr.bin").write_bytes(direct.stderr)
                direct.check_returncode()
            if len(list((output / "janela").glob("*.png"))) != 12:
                raise ValueError("Missing direct application-window captures")
        shutil.copyfile(exe, output / exe.name)
        shutil.copyfile(str(exe) + ".config", output / (exe.name + ".config"))
        for name in assets:
            shutil.copyfile(scratch / name, output / name)
    if reference is not None:
        (output / "referencias").mkdir()
        for name in scenes:
            shutil.copyfile(reference / (name + ".png"), output / "referencias" / (name + ".png"))
    if render:
        gallery(output, scenes, reference is not None)
    receipt = {"preview_only": True, "stage": "visual_only", "scenes": len(scenes), "rendered": render,
               "default_launch": "direct_installer_window", "gallery_in_executable": False,
               "navigation": "simulated_wizard_buttons_and_timer", "direct_window_captures": 12 if render else 0,
               "editable_demo_inputs": True, "demo_draft_storage": "memory_only", "database_test": "simulated_no_connection",
               "backend_connected": False, "operational_executables_run": False, "tests_executed": False,
               "asInvoker": True, "unsigned": True, "dependencies": lock,
               "source_sha256": {p.relative_to(ROOT).as_posix(): sha(p) for p in SOURCES},
               "files": {p.relative_to(output).as_posix(): sha(p) for p in output.rglob("*") if p.is_file()},
               "limits": ["Not an operational installer", "Native flow remains unchanged", "No service/account/DPAPI/API/ERP actions", "Human visual/DPI/accessibility acceptance pending", "Version, destinations, facts and ETA are synthetic reference copy, not operational assertions"]}
    (output / "visual-preview.receipt.json").write_text(json.dumps(receipt, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"output": str(output), "scenes": len(scenes), "rendered": render, "preview_only": True}))
    return receipt

def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--package-directory", required=True, type=Path)
    parser.add_argument("--output-directory", required=True, type=Path)
    parser.add_argument("--reference-directory", type=Path)
    parser.add_argument("--render", action="store_true")
    args = parser.parse_args()
    build(args.package_directory.resolve(), args.output_directory.resolve(), args.render,
          args.reference_directory.resolve() if args.reference_directory else None)

if __name__ == "__main__":
    main()
