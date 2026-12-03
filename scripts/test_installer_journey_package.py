#!/usr/bin/env python3
"""Package source + read-only OS-parent custody fixtures; no product staging/MSI/SCM/ERP."""
from __future__ import annotations
import argparse, hashlib, json, os, shutil, subprocess
from contextlib import nullcontext
from pathlib import Path
from build_installer_journey_package import SOURCES,ROOT
from build_installer_wpf_preview import load_dependencies

def run(packages,output):
 if os.name!='nt':raise ValueError('Windows fixture required')
 output.mkdir(parents=True,exist_ok=False);assets,lock=load_dependencies(packages)
 framework=Path(os.environ.get('WINDIR',r'C:\Windows'))/'Microsoft.NET/Framework64/v4.0.30319'
 env=dict(os.environ,GOTOOLCHAIN='local',GOPROXY='off',GOSUMDB='off',CGO_ENABLED='0',GOOS='windows')
 for arch,platform in [('amd64','x64'),('386','x86')]:
  # Preserve fixture bytes/evidence. Even after native exit, a cleanup error
  # must not erase the preceding verdict or trigger process control/retry.
  with nullcontext(output/arch) as directory:
   scratch=Path(directory);scratch.mkdir()
   for name,data in assets.items():(scratch/name).write_bytes(data)
   plan=scratch/'CRMF-Public-Plan-Fixture.exe'
   subprocess.run([str(ROOT/'.tools/go/bin/go.exe'),'build','-o',str(plan),'./tests/fixtures/installer-package-plan'],cwd=ROOT,env=dict(env,GOARCH=arch),check=True,timeout=180)
   # Explicit fixture metadata: empty production pin; no operative payload.
   metadata=scratch/'FixtureMetadata.cs';metadata.write_text('namespace CRMF.Installer { internal static class JourneyPackageData { internal static readonly string PublisherPin="",Origin="https://central.example.test",Version="0.1.7",UpdaterHash="",AgentHash="",MSIHash="";internal static readonly string[] RuntimeNames=new string[0],RuntimeHashes=new string[0];}}',encoding='utf-8')
   refs=['System.Core.dll','System.Xaml.dll','System.Web.Extensions.dll']+[str(framework/'WPF'/n) for n in ('PresentationFramework.dll','PresentationCore.dll','WindowsBase.dll')]+[str(scratch/n) for n in assets if n.endswith('.dll')]
   exe=scratch/'CRMF-Package-Source-Fixture.exe'
   command=[str(framework/'csc.exe'),'/nologo','/warnaserror+','/optimize+','/target:exe','/platform:'+platform,'/main:CRMF.Installer.JourneyPackageTests','/out:'+str(exe),'/win32manifest:'+str(ROOT/'installer/preview-wpf/preview.manifest')]+['/reference:'+r for r in refs]+[str(p) for p in SOURCES]+[str(metadata),str(ROOT/'installer/application/JourneyPackageTests.cs')]
   subprocess.run(command,cwd=ROOT,check=True,timeout=90);shutil.copyfile(ROOT/'installer/preview-wpf/preview.config',str(exe)+'.config')
   result=subprocess.run([str(exe),str(plan)],cwd=scratch,capture_output=True,timeout=90);(output/(arch+'.log')).write_bytes(result.stdout+result.stderr);result.check_returncode()
   if result.stdout.count(b'PASS ')!=9:raise ValueError('Missing fixture cases')
 receipt={'scope':'synthetic/public source plus read-only existing OS ProgramData parent custody; no product staging','cases':18,'executed_architectures':['amd64','386'],'positive_publisher_admission_or_privileged_staging_tested':False,'real_host_default_entry_or_MSI_SCM_ERP_central_accessed':False,'dependencies':lock,'sources':{p.relative_to(ROOT).as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in SOURCES+[ROOT/'installer/application/JourneyPackageTests.cs',ROOT/'tests/fixtures/installer-package-plan/main.go']}}
 (output/'receipt.json').write_text(json.dumps(receipt,indent=2)+'\n',encoding='utf-8');print(json.dumps({'cases':18,'product_effects':False}))
if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--package-directory',required=True,type=Path);p.add_argument('--output-directory',required=True,type=Path);a=p.parse_args();run(a.package_directory.resolve(),a.output_directory.resolve())
