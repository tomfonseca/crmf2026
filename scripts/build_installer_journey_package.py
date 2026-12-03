#!/usr/bin/env python3
"""Offline INTERNAL managed-host candidate; never sign, elevate, install or run UI.

Native loader/elevation/resume and positive release admission remain pending.
No signer selector: pin comes ONLY from reviewed internal/setuppublisher source.
Outputs are private source-validation artifacts, NOT an unsigned setup release.
"""
from __future__ import annotations
import argparse, hashlib, json, os, re, shutil, struct, subprocess
from pathlib import Path
from build_installer_wpf_preview import load_dependencies
ROOT=Path(__file__).resolve().parents[1]
SOURCES=[ROOT/p for p in (
 'installer/ui/JourneyScreen.cs','installer/ui/JourneyView.cs',
 'installer/application/JourneyController.cs','installer/application/JourneyWindow.cs',
 'installer/application/JourneyWorkerBackend.cs','installer/application/JourneyNativeWorker.cs',
 'installer/application/JourneyWorkerCodec.cs','installer/application/JourneyPublisher.cs',
 'installer/application/JourneyPackagePlan.cs','installer/application/JourneyStageFiles.cs',
 'installer/application/JourneyStageEvidence.cs',
 'installer/application/JourneyPackageAuthority.cs','installer/application/JourneyEntry.cs',
 'installer/bootstrap/SetupChildProcess.cs','installer/bootstrap/SetupSecret.cs')]
def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()
def validate_version(version):
 if not re.fullmatch(r'(?:0|[1-9][0-9]{0,4})\.(?:0|[1-9][0-9]{0,4})\.(?:0|[1-9][0-9]{0,4})',version) or any(int(p)>65535 for p in version.split('.')):raise ValueError('Invalid version')
def machine(path):
 with path.open('rb') as f:
  if f.read(2)!=b'MZ':raise ValueError('PE expected')
  f.seek(0x3c);offset=struct.unpack('<I',f.read(4))[0]
  if offset>1024*1024:raise ValueError('Unbounded PE')
  f.seek(offset)
  if f.read(4)!=b'PE\0\0':raise ValueError('PE expected')
  return struct.unpack('<H',f.read(2))[0]
def build(packages,output,binaries,msi,version,origin,arch):
 if os.name!='nt':raise ValueError('Existing Windows compiler/runtime required')
 validate_version(version)
 # Syntax is checked again by the public composer. No URL from installer UI.
 from urllib.parse import urlsplit
 u=urlsplit(origin)
 if u.scheme!='https' or not u.hostname or u.username or u.password or u.path or u.query or u.fragment or origin.endswith('/'):raise ValueError('Fixed HTTPS authority expected')
 for name in ('agent.exe','updater.exe'):
  if machine(binaries/name)!={'amd64':0x8664,'386':0x14c}[arch]:raise ValueError('Binary architecture mismatch')
 for file in (binaries/'agent.exe',binaries/'updater.exe',msi):
  if not 0<file.stat().st_size<=64*1024*1024:raise ValueError('Bounded payload expected')
 pin_source=ROOT/'internal/setuppublisher/admit.go'
 matches=re.findall(r'^const publisherCertificateSHA256 = "([0-9a-f]*)"$',pin_source.read_text(),re.M)
 if len(matches)!=1 or matches[0] and (len(matches[0])!=64 or not matches[0].strip('0')):raise ValueError('Reviewed source pin unavailable')
 assets,lock=load_dependencies(packages);output.mkdir(parents=True,exist_ok=False)
 runtime=output/'runtime';runtime.mkdir()
 for name,data in assets.items():
  if name.endswith('.dll'):(runtime/name).write_bytes(data)
 exe=runtime/'CRMF-Setup-WPF-worker.exe';configuration=Path(str(exe)+'.config')
 shutil.copyfile(ROOT/'installer/preview-wpf/preview.config',configuration)
 names=[configuration.name]+sorted(n for n in assets if n.endswith('.dll'))
 q=lambda s:json.dumps(s,ensure_ascii=True)
 generated='using System; namespace CRMF.Installer { internal static class JourneyPackageData {\n'
 for key,value in {'PublisherPin':matches[0],'Origin':origin,'Version':version,'UpdaterHash':sha(binaries/'updater.exe'),'AgentHash':sha(binaries/'agent.exe'),'MSIHash':sha(msi)}.items():generated+='internal static readonly string '+key+'='+q(value)+';\n'
 for key,values in [('RuntimeNames',names),('RuntimeHashes',[sha(runtime/n) for n in names])]:generated+='internal static readonly string[] '+key+'=new string[]{'+','.join(q(v) for v in values)+'};\n'
 generated+='}}\n';metadata=output/'JourneyPackageData.generated.cs';metadata.write_text(generated,encoding='utf-8')
 framework=Path(os.environ.get('WINDIR',r'C:\Windows'))/'Microsoft.NET/Framework64/v4.0.30319'
 refs=['System.Core.dll','System.Xaml.dll','System.Web.Extensions.dll']+[str(framework/'WPF'/n) for n in ('PresentationFramework.dll','PresentationCore.dll','WindowsBase.dll')]+[str(runtime/n) for n in names if n.endswith('.dll')]
 common=[str(framework/'csc.exe'),'/nologo','/warnaserror+','/optimize+','/platform:'+{'amd64':'x64','386':'x86'}[arch],'/utf8output','/win32manifest:'+str(ROOT/'installer/preview-wpf/preview.manifest')]+['/reference:'+r for r in refs]
 subprocess.run(common+['/target:winexe','/main:CRMF.Installer.JourneyEntry','/out:'+str(exe),'/resource:'+str(binaries/'updater.exe')+',CRMF.updater.exe','/resource:'+str(msi)+',CRMF.files.msi']+[str(p) for p in SOURCES]+[str(metadata)],check=True,cwd=ROOT,timeout=120)
 # Only static public metadata. NEVER default entry, staging or worker execution.
 result=subprocess.run([str(exe),'--inspect-source'],cwd=runtime,capture_output=True,timeout=30);(output/'inspect-source.log').write_bytes(result.stdout+result.stderr);result.check_returncode()
 receipt={'scope':'INTERNAL managed-host candidate only; not public setup','architecture':arch,'package_version':version,'concrete_authority_and_WPF_host_linked':True,'native_loader_linked':False,'default_entry_executed':False,'MSI_installed':False,'SCM_ERP_central_accessed':False,'signed':False,'release_admission_accepted':False,'source_pin_configured':bool(matches[0]),'dependencies':lock,'sources':{p.relative_to(ROOT).as_posix():sha(p) for p in SOURCES+[pin_source]},'payloads':{'updater':sha(binaries/'updater.exe'),'agent':sha(binaries/'agent.exe'),'msi':sha(msi)},'files':{p.relative_to(output).as_posix():sha(p) for p in output.rglob('*') if p.is_file()}}
 (output/'receipt.json').write_text(json.dumps(receipt,indent=2)+'\n',encoding='utf-8');return receipt
if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__)
 for flag in ('package-directory','output-directory','binary-directory','msi'):p.add_argument('--'+flag,required=True,type=Path)
 p.add_argument('--version',required=True);p.add_argument('--origin',required=True);p.add_argument('--architecture',choices=('amd64','386'),required=True);p.add_argument('--source-candidate',action='store_true',required=True)
 a=p.parse_args();r=build(a.package_directory.resolve(),a.output_directory.resolve(),a.binary_directory.resolve(),a.msi.resolve(),a.version,a.origin,a.architecture);print(json.dumps({'managed_host_linked':r['concrete_authority_and_WPF_host_linked'],'release_admission_accepted':False}))
