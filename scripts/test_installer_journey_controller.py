#!/usr/bin/env python3
"""Compile/exercise only WPF controller + synthetic backend; no native effects."""
from __future__ import annotations
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from build_installer_wpf_preview import load_dependencies

ROOT=Path(__file__).resolve().parents[1]
SOURCES=[ROOT/p for p in (
    'installer/ui/JourneyScreen.cs','installer/ui/JourneyView.cs',
    'installer/application/JourneyController.cs','installer/application/JourneyWindow.cs',
    'installer/application/JourneyControllerTests.cs',
)]
def run(packages:Path,output:Path)->None:
    if os.name!='nt':raise ValueError('Existing Windows WPF compiler/runtime required')
    assets,lock=load_dependencies(packages)
    output.mkdir(parents=True,exist_ok=False)
    framework=Path(os.environ.get('WINDIR',r'C:\Windows'))/'Microsoft.NET/Framework64/v4.0.30319'
    with tempfile.TemporaryDirectory(prefix='crmf-journey-controller-fixture-') as directory:
        scratch=Path(directory)
        for name,data in assets.items():(scratch/name).write_bytes(data)
        references=['System.Xaml.dll','System.Core.dll']+[str(framework/'WPF'/name) for name in ('PresentationFramework.dll','PresentationCore.dll','WindowsBase.dll')]+[str(scratch/name) for name in assets if name.endswith('.dll')]
        common=[str(framework/'csc.exe'),'/nologo','/warnaserror+','/optimize+','/platform:anycpu','/utf8output','/win32manifest:'+str(ROOT/'installer/preview-wpf/preview.manifest')]+['/reference:'+r for r in references]
        library=scratch/'CRMF.Journey.dll'
        subprocess.run(common+['/target:library','/out:'+str(library)]+[str(p) for p in SOURCES[:-1]],cwd=ROOT,check=True,timeout=90)
        fixture=scratch/'CRMF-Journey-Controller-Fixture.exe'
        subprocess.run(common+['/target:exe','/out:'+str(fixture)]+[str(p) for p in SOURCES],cwd=ROOT,check=True,timeout=90)
        shutil.copyfile(ROOT/'installer/preview-wpf/preview.config',str(fixture)+'.config')
        result=subprocess.run([str(fixture)],cwd=scratch,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=60)
        (output/'tests.log').write_bytes(result.stdout)
        result.check_returncode()
        if result.stdout.count(b'PASS ')!=4:raise ValueError('Missing fixture cases')
        shutil.copyfile(library,output/library.name)
    receipt={'scope':'controller/live-input source and synthetic WPF fixture only','executed':True,'cases':4,'native_installer_backend_linked':False,'services_ERP_central_or_installed_state_accessed':False,'certificate_trust_changed':False,'source_sha256':{p.relative_to(ROOT).as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in SOURCES},'dependencies':lock}
    (output/'receipt.json').write_text(json.dumps(receipt,indent=2)+'\n',encoding='utf-8')
    print(json.dumps({'output':str(output),'cases':4,'native_effects':False}))
if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--package-directory',required=True,type=Path)
    parser.add_argument('--output-directory',required=True,type=Path)
    args=parser.parse_args();run(args.package_directory.resolve(),args.output_directory.resolve())
