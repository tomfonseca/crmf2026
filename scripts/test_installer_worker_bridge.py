#!/usr/bin/env python3
"""Build/exercise real native pipes + explicit synthetic Go worker/authority only."""
from __future__ import annotations
import argparse,hashlib,json,os,subprocess,tempfile,shutil
from pathlib import Path
from build_installer_wpf_preview import load_dependencies
ROOT=Path(__file__).resolve().parents[1]
SOURCES=[ROOT/p for p in ('installer/ui/JourneyScreen.cs','installer/ui/JourneyView.cs','installer/application/JourneyController.cs','installer/application/JourneyWindow.cs','installer/application/JourneyWorkerBackend.cs','installer/application/JourneyNativeWorker.cs','installer/application/JourneyWorkerCodec.cs','installer/application/JourneyPublisher.cs','installer/bootstrap/SetupChildProcess.cs','installer/bootstrap/SetupSecret.cs')]
def run(packages:Path,output:Path):
 if os.name!='nt':raise ValueError('Windows native fixture required')
 output.mkdir(parents=True,exist_ok=False);assets,lock=load_dependencies(packages)
 framework=Path(os.environ.get('WINDIR',r'C:\Windows'))/'Microsoft.NET/Framework64/v4.0.30319'
 env=os.environ.copy();env.update(GOTOOLCHAIN='local',GOPROXY='off',GOSUMDB='off',CGO_ENABLED='0')
 for arch,platform in [('amd64','x64'),('386','x86')]:
  with tempfile.TemporaryDirectory(prefix='crmf-journey-bridge-fixture-') as directory:
   scratch=Path(directory)
   for name,data in assets.items():(scratch/name).write_bytes(data)
   wire=scratch/'CRMF-Journey-Wire-Fixture.exe'
   subprocess.run([str(ROOT/'.tools/go/bin/go.exe'),'build','-o',str(wire),'./tests/fixtures/installer-journey-worker'],cwd=ROOT,env=dict(env,GOARCH=arch,GOOS='windows'),check=True,timeout=180)
   refs=['System.Core.dll','System.Xaml.dll','System.Web.Extensions.dll']+[str(framework/'WPF'/n) for n in ('PresentationFramework.dll','PresentationCore.dll','WindowsBase.dll')]+[str(scratch/n) for n in assets if n.endswith('.dll')]
   common=[str(framework/'csc.exe'),'/nologo','/warnaserror+','/optimize+','/platform:'+platform,'/utf8output','/win32manifest:'+str(ROOT/'installer/preview-wpf/preview.manifest')]+['/reference:'+r for r in refs]
   library=output/('CRMF.Journey.'+arch+'.dll')
   subprocess.run(common+['/target:library','/out:'+str(library)]+[str(p) for p in SOURCES],cwd=ROOT,check=True,timeout=90)
   exe=scratch/'CRMF-Journey-Bridge-Fixture.exe'
   subprocess.run(common+['/target:exe','/out:'+str(exe)]+[str(p) for p in SOURCES]+[str(ROOT/'installer/application/JourneyWorkerBridgeTests.cs')],cwd=ROOT,check=True,timeout=90)
   shutil.copyfile(ROOT/'installer/preview-wpf/preview.config',str(exe)+'.config')
   probe=dict(env,CRMF_JOURNEY_INHERITANCE_PROBE='public-test-marker',COMPLUS_JOURNEY_PROBE='public-test-marker',SystemDrive='Z:')
   result=subprocess.run([str(exe),str(wire),str(scratch/'public-fixture-plans')],cwd=scratch,env=probe,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=90)
   (output/(arch+'.log')).write_bytes(result.stdout);result.check_returncode()
   if result.stdout.count(b'PASS ')!=7:raise ValueError('Missing bridge cases')
 receipt={'scope':'production bridge source, native stdio/EOF/process-exit guards and explicit synthetic Go wire fixture ONLY','cases_per_arch':7,'executed_architectures':['amd64','386'],'operational_authority_linked':False,'SCM_MSI_ERP_central_or_active_installation_accessed':False,'publisher_gate_unchanged':True,'sources':{p.relative_to(ROOT).as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in SOURCES+[ROOT/'installer/application/JourneyWorkerBridgeTests.cs',ROOT/'tests/fixtures/installer-journey-worker/main.go',ROOT/'tests/fixtures/installer-journey-worker/known_folders_windows.go']},'dependencies':lock}
 (output/'receipt.json').write_text(json.dumps(receipt,indent=2)+'\n',encoding='utf-8');print(json.dumps({'output':str(output),'cases':14,'native_product_effects':False}))
if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--package-directory',type=Path,required=True);p.add_argument('--output-directory',type=Path,required=True);a=p.parse_args();run(a.package_directory.resolve(),a.output_directory.resolve())
