#!/usr/bin/env python3
"""Build a DISTINCT, unsigned LAB installer. NEVER installs or runs default entry.

An auditable, private source projection keeps production admission/source byte-
for-byte unchanged. No runtime skip/trust/edition switch, certificate or key.
LAB file retention is NOT publisher authentication. This is NOT a release input.
"""
from __future__ import annotations
import argparse, hashlib, json, os, re, shutil, subprocess, sys, uuid
from pathlib import Path
from build_setup_loader import NAMES, MAX_FILE, MAX_TOTAL, bounded, generated_source, add_manifest, native_layout
from build_installer_journey_package import validate_version
ROOT=Path(__file__).resolve().parents[1]
EDITION='LAB-UNSIGNED-v1'
SCOPE='LAB UNSIGNED managed-host; NOT a production builder input'
UPGRADE=str(uuid.uuid5(uuid.NAMESPACE_URL,'https://crmfarma.app.br/installer/LAB/files-only/v1')).upper()
OLD_SID='S-1-5-80-1248703148-1780780960-3361543044-3671829062-2267624773'
def service_sid(name):
 import struct
 return 'S-1-5-80-'+'-'.join(str(n) for n in struct.unpack('<5I',hashlib.sha1(name.upper().encode('utf-16-le')).digest()))
LAB_SID=service_sid('CRMFLabAgent')
def digest(path):return hashlib.sha256(path.read_bytes()).hexdigest()
def once(text,old,new):
 if text.count(old)!=1:raise ValueError('Source contract changed: '+old[:90])
 return text.replace(old,new)
def namespace(text):
 # Closed lexical projection, applied only to Go/C#/WiX build sources, NOT data,
 # protocols, evidence, existing files, environment, central identities or keys.
 for a,b in [('CRMF-Loader-','CRMF-LAB-Loader-'),('CRMF-Installer-Journey','CRMF-LAB-Installer-Journey'),('CRMF-Updater','CRMF-LAB-Updater'),('CRMFAgent','CRMFLabAgent'),('CRMFUpdater','CRMFLabUpdater'),('"CRMF"','"CRMF-LAB"'),(OLD_SID,LAB_SID),('setuppublisher','setuplabfiles')]:text=text.replace(a,b)
 if 'agent-readiness-observation/v1' in text:
  text=text.replace('agent-readiness-observation/v1','lab-agent-readiness-observation/v1').replace('PublisherVerified','LabFileCustodyVerified').replace('publisher_verified','lab_file_custody_verified').replace('selected signed code','selected LAB file custody (NOT publisher authentication)')
 return text

def machine_binding():
 script='$ErrorActionPreference="Stop";$r=[Microsoft.Win32.RegistryKey]::OpenBaseKey([Microsoft.Win32.RegistryHive]::LocalMachine,[Microsoft.Win32.RegistryView]::Registry64);try{$k=$r.OpenSubKey("SOFTWARE\\Microsoft\\Cryptography",$false);try{if($k.GetValueKind("MachineGuid") -ne [Microsoft.Win32.RegistryValueKind]::String){throw "Machine identity unconfirmed"};$v=[string]$k.GetValue("MachineGuid");if($v.Length -lt 32 -or $v.Length -gt 64){throw "Machine identity unconfirmed"};$sha=[Security.Cryptography.SHA256]::Create();try{[BitConverter]::ToString($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($v.Trim().ToLowerInvariant()))).Replace("-","").ToLowerInvariant()}finally{$sha.Dispose()}}finally{$k.Dispose()}}finally{$r.Dispose()}'
 p=subprocess.run(['powershell.exe','-NoProfile','-NonInteractive','-Command',script],capture_output=True,check=True,timeout=20)
 value=p.stdout.decode().strip()
 if not re.fullmatch('[0-9a-f]{64}',value) or not value.strip('0'):raise ValueError('Local machine binding unconfirmed')
 return value

def projection(destination,machine_hash):
 if not re.fullmatch('[0-9a-f]{64}',machine_hash) or not machine_hash.strip('0'):raise ValueError('Compiled local machine binding required')
 if destination.exists():raise ValueError('New immutable LAB projection required')
 paths=[ROOT/'go.mod',ROOT/'go.sum',ROOT/'tests/fixtures/installer-package-plan/main.go',ROOT/'tests/fixtures/installer-known-folders/Fixture.cs']
 paths+=sorted(p for p in (ROOT/'internal').rglob('*.go') if 'setuppublisher' not in p.parts)
 for cmd in ['agent','updater','setup-journey']:paths+=sorted((ROOT/'cmd'/cmd).glob('*.go'))
 for folder in ['application','ui','bootstrap','preview-wpf']:
  paths += sorted(p for p in (ROOT/'installer'/folder).rglob('*') if p.is_file() and p.suffix in ('.cs','.config','.manifest'))
 paths+=[ROOT/'installer/journey-files.wxs',ROOT/'installer/preview-wpf/wpfui.lock.json',ROOT/'installer/preview-wpf/Microsoft-LICENSE.txt']+sorted((ROOT/'scripts').glob('*.py'))
 manifest={}
 destination.mkdir(parents=True,exist_ok=False)
 for path in paths:
  rel=path.relative_to(ROOT);target=destination/str(rel).replace('setuppublisher','setuplabfiles');text=path.read_text(encoding='utf-8-sig')
  if path.suffix in ('.go','.cs','.wxs'):text=namespace(text)
  if rel.as_posix()=='installer/application/JourneyPublisher.cs':text=once((ROOT/'installer/lab/JourneyLabFiles.cs').read_text(),'__LAB_MACHINE_SHA256__',machine_hash)
  elif path.suffix=='.cs':text=text.replace('JourneyPublisher.Acquire','JourneyLabFiles.Acquire')
  if rel.as_posix() in ['installer/ui/JourneyView.cs','installer/application/JourneyWindow.cs']:
   text=text.replace('Instalação do agente CRM Farma','CRMF — LAB NÃO ASSINADO').replace('"CRM Farma"','"CRMF · LAB"')
  if rel.as_posix()=='installer/application/JourneyEntry.cs':text=once(text,'installer-managed-host/v1; operational_admission=false; native_loader_integration=false','installer-managed-host-LAB/v1; publisher_authenticated=false; production_approved=false')
  if rel.as_posix()=='installer/journey-files.wxs':
   text=once(text,'D73487E5-8973-4E50-9D17-F74CE3FB51FA',UPGRADE)
   text=once(text,'Name="CRMF Installer Payload"','Name="CRMF LAB NAO ASSINADO Payload"')
  if rel.as_posix()=='scripts/build_installer_journey_package.py':
   text=text.replace('internal/setuppublisher/admit.go','internal/setuplabfiles/admit.go')
   text=once(text,"'INTERNAL managed-host candidate only; not public setup'",repr(SCOPE))
  if rel.as_posix()=='cmd/setup-journey/main.go':
   text=once(text,'OperationalApproved   bool `json:"operational_approved"`','OperationalApproved   bool `json:"operational_approved"`\n Edition string `json:"edition"`\n PublisherAuthenticated bool `json:"publisher_authenticated"`')
   text=once(text,'}{Report: report, NativeStagePathLinked: true, ElevationImplemented: true}','}{Report: report, NativeStagePathLinked: true, ElevationImplemented: true, Edition:"'+EDITION+'"}')
   text=once(text,'gate, err := setupelevation.Enter(context.Background(), args)','if len(args)==0&&!confirmLab(){return outcome{}}\n gate, err := setupelevation.Enter(context.Background(), args)')
  target.parent.mkdir(parents=True,exist_ok=True);target.write_text(text,encoding='utf8',newline='\n')
  manifest[rel.as_posix()]={'original_sha256':digest(path),'projected_path':target.relative_to(destination).as_posix(),'projected_sha256':digest(target)}
 lab=destination/'internal/setuplabfiles/admit.go';lab.parent.mkdir(parents=True,exist_ok=True);lab.write_text(once((ROOT/'installer/lab/file_guard.go.txt').read_text(),'__LAB_MACHINE_SHA256__',machine_hash),encoding='utf8')
 notice=destination/'cmd/setup-journey/lab_notice_windows.go';notice.write_text('''//go:build windows
package main
import("golang.org/x/sys/windows";"runtime";"unsafe")
func confirmLab()bool{
 text,_:=windows.UTF16PtrFromString("LAB NÃO ASSINADO — somente homologação neste PC. Não distribuir às lojas. Este pacote não autentica editor. Continuar com a jornada de teste?")
 title,_:=windows.UTF16PtrFromString("CRMF — LAB NÃO ASSINADO")
 result,_,_:=windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0,uintptr(unsafe.Pointer(text)),uintptr(unsafe.Pointer(title)),0x124)
 runtime.KeepAlive(text);runtime.KeepAlive(title);return result==6
}
''',encoding='utf8')
 # No signing key/authority is created. Never reinterpret a configured real pin.
 pin=(ROOT/'internal/setuppublisher/admit.go').read_text()
 if not re.search(r'^const publisherCertificateSHA256 = ""$',pin,re.M):raise ValueError('LAB projection requires deferred/unconfigured production pin; review changed policy')
 return manifest

def build(output,packages,wix,version,arch):
 if os.name!='nt':raise ValueError('Windows builder required')
 validate_version(version)
 if arch not in ('amd64','386'):raise ValueError('Closed architecture')
 guards={p:digest(ROOT/p) for p in ['internal/setuppublisher/admit.go','internal/setuppublisher/native_windows.go','installer/application/JourneyPublisher.cs','scripts/build_installer_journey_release.py']}
 output.mkdir(parents=True,exist_ok=False);shadow=output/'source';sources=projection(shadow,machine_binding())
 shutil.copyfile(ROOT/'installer/lab/file_guard_windows_test.go.txt',shadow/'internal/setuplabfiles/lab_files_windows_test.go')
 env=dict(os.environ,GOTOOLCHAIN='local',GOPROXY='off',GOSUMDB='off',CGO_ENABLED='0',GOOS='windows',GOARCH=arch,GOFLAGS='',GOWORK='off',GOENV='off',GOROOT=str(ROOT/'.tools/go'))
 go=ROOT/'.tools/go/bin/go.exe';steps=[]
 def run(name,args,cwd=shadow):
  with (output/(name+'.log')).open('wb') as log:p=subprocess.run([str(a) for a in args],cwd=cwd,env=env,stdout=log,stderr=subprocess.STDOUT,timeout=300)
  steps.append({'step':name,'exit_code':p.returncode});(output/'progress.json').write_text(json.dumps(steps,indent=2)+'\n');p.check_returncode()
 bins=output/'payload';bins.mkdir()
 for name in ('agent','updater'):run('build-'+name,[go,'build','-mod=readonly','-trimpath','-buildvcs=false','-ldflags','-X main.version='+version,'-o',bins/(name+'.exe'),'./cmd/'+name])
 msi=output/'files.msi'
 run('build-msi',[sys.executable,shadow/'scripts/build_installer_journey_msi.py','--architecture',arch,'--version',version,'--wix-dll',wix,'--output',msi,'--binary-directory',bins,'--source-candidate'])
 # Read-only Windows Installer table inspection, never install/configure/doAction.
 run('readonly-msi',['powershell.exe','-NoProfile','-NonInteractive','-File',ROOT/'tests/check_installer_journey_msi.ps1','-Path',msi])
 run('readonly-lab-msi',['powershell.exe','-NoProfile','-NonInteractive','-File',ROOT/'tests/check_installer_journey_lab_msi.ps1','-Path',msi,'-UpgradeCode',UPGRADE])
 managed=output/'managed'
 run('build-managed',[sys.executable,shadow/'scripts/build_installer_journey_package.py','--architecture',arch,'--version',version,'--origin','https://api.crmfarma.app.br','--package-directory',packages,'--output-directory',managed,'--binary-directory',bins,'--msi',msi,'--source-candidate'])
 mr=json.loads((managed/'receipt.json').read_text())
 if mr['scope']!=SCOPE or mr['source_pin_configured']:raise ValueError('LAB managed edition unconfirmed')
 runtime=managed/'runtime';pins=[]
 if {p.name for p in runtime.iterdir()}!=set(NAMES):raise ValueError('Closed runtime required')
 for name in NAMES:
  data=bounded(runtime/name,MAX_FILE);pins.append({'name':name,'size':len(data),'sha256':hashlib.sha256(data).hexdigest()})
 if sum(p['size'] for p in pins)>MAX_TOTAL:raise ValueError('Bounded bundle required')
 native=shadow/'cmd/setup-journey';(native/'payload').mkdir()
 for name in NAMES:shutil.copyfile(runtime/name,native/'payload'/name)
 (native/'payload_generated.go').write_text(generated_source(pins),encoding='utf8')
 exe=output/f'CRMF-Setup-LAB-{version}-{arch}.exe'
 run('build-native',[go,'build','-mod=readonly','-trimpath','-buildvcs=false','-ldflags=-s -w -H=windowsgui','-o',exe,'./cmd/setup-journey']);add_manifest(exe)
 pe=native_layout(bounded(exe,MAX_TOTAL),arch)
 run('inspect-native',[exe,'--inspect-bundle'])
 report=json.loads((output/'inspect-native.log').read_text())
 if report.get('edition')!=EDITION or report.get('publisher_authenticated') is not False or report.get('operational_approved') is not False or report.get('files')!=8:raise ValueError('LAB native edition unconfirmed')
 # Snapshotted tests of actual catalog/SID/plans, never service writes/default UI.
 run('vet-native',[go,'vet','./cmd/setup-journey','./internal/setuplabfiles','./internal/setupelevation','./internal/setupstage'])
 for package,label,selector,expected_cases in [('internal/setuplabfiles','lab-files','.',2),('internal/agent/privatefs','lab-sid','StableAgentSIDMatchesNativeWindowsDerivation|AgentDescriptorIncludesStableSIDBeforeServiceRegistration',2),('internal/updater/bootstrap','lab-readiness','ReadinessDigestRefusesPartialOrPassiveAssertions',1)]:
  test=output/(label+'.test.exe');run('compile-'+label,[go,'test','-c','-o',test,'./'+package]);add_manifest(test);native_layout(test.read_bytes(),arch);run('execute-'+label,[test,'-test.v','-test.run='+selector,'-test.timeout=90s'])
  log=(output/('execute-'+label+'.log')).read_text()
  if log.count('--- PASS: ')!=expected_cases or 'SKIP' in log:raise ValueError('Missing native LAB fixture cases')
 run('check-compiled-dependencies',[go,'list','-deps','./cmd/agent','./cmd/updater','./cmd/setup-journey'])
 deps=(output/'check-compiled-dependencies.log').read_text().splitlines()
 if 'github.com/crmf/crmf/internal/setuplabfiles' not in deps or 'github.com/crmf/crmf/internal/setuppublisher' in deps:raise ValueError('Edition dependency boundary violated')
 from build_installer_wpf_preview import load_dependencies
 assets,_=load_dependencies(packages);(output/'licenses').mkdir()
 for name,data in assets.items():
  if not name.endswith('.dll'):(output/'licenses'/name).write_bytes(data)
 (output/'LEIA-ME.txt').write_text('CRMF LAB NAO ASSINADO — somente homologação no PC do build.\\n'.replace('\\n','\n')+'Candidato montado; instalação e jornada real ainda NÃO executadas. Não distribuir às lojas.\\n'.replace('\\n','\n')+'A execução normal usa aviso LAB e UAC; não desative proteções Windows. Não execute MSI/binários avulsos.\\n'.replace('\\n','\n')+'Produção continua bloqueada sem editor aprovado. Guarde licenses/ com o pacote.\\n'.replace('\\n','\n'),encoding='utf8')
 if any(digest(ROOT/p)!=h for p,h in guards.items()):raise ValueError('Production gate source changed')
 for path,record in sources.items():
  if digest(ROOT/path)!=record['original_sha256'] or digest(shadow/record['projected_path'])!=record['projected_sha256']:raise ValueError('Source changed during LAB build; preserve and review')
 receipt={'edition':EDITION,'scope':'UNSIGNED LAB qualification candidate ONLY; not production or installed acceptance','version':version,'architecture':arch,'customer_artifact':exe.name,'sha256':digest(exe),'publisher_authenticated':False,'agent_readiness_protocol':'lab-agent-readiness-observation/v1','certificate_key_trust_or_security_policy_change':False,'production_source_unchanged':True,'production_guard_sha256':guards,'default_entry_UAC_WPF_MSI_SCM_DB_ERP_central_archive_operation':False,'operational_acceptance':False,'roots':['ProgramFiles/CRMF-LAB','ProgramData/CRMF-LAB','ProgramData/CRMF-LAB-Updater','ProgramData/CRMF-LAB-Installer-Journey','ProgramData/CRMF-LAB-Loader-*'],'services':['CRMFLabAgent','CRMFLabUpdater'],'agent_service_sid':LAB_SID,'MSI_upgrade_code':UPGRADE,'pins':pins,'pe':pe,'inspection':report,'steps':steps,'source_projection':sources,'lab_sources':{p.relative_to(ROOT).as_posix():digest(p) for p in [Path(__file__),ROOT/'installer/lab/JourneyLabFiles.cs',ROOT/'installer/lab/file_guard.go.txt',ROOT/'installer/lab/file_guard_windows_test.go.txt',ROOT/'tests/check_installer_journey_lab_msi.ps1']},'payloads':{p.name:digest(p) for p in [bins/'agent.exe',bins/'updater.exe',msi]}}
 (output/'lab-receipt.json').write_text(json.dumps(receipt,indent=2)+'\n',encoding='utf8');return receipt
if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__)
 for flag in ['output-directory','package-directory','wix-dll']:p.add_argument('--'+flag,required=True,type=Path)
 p.add_argument('--version',required=True);p.add_argument('--architecture',choices=('amd64','386'),required=True)
 a=p.parse_args();r=build(a.output_directory.resolve(),a.package_directory.resolve(),a.wix_dll.resolve(),a.version,a.architecture);print(json.dumps({'LAB_candidate':r['customer_artifact'],'installed':False,'production_approved':False}))
