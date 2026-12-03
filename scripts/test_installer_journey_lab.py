#!/usr/bin/env python3
"""LAB build qualification ONLY: no default entry, UAC, install, SCM, DB or network."""
import argparse,hashlib,json,os,shutil,subprocess,sys
from pathlib import Path
from build_setup_loader import add_manifest,native_layout
from build_installer_journey_package import ROOT,SOURCES
from build_installer_journey_lab import SCOPE

def qualify(receipts,output):
 output.mkdir(parents=True,exist_ok=False);checks=[];go=ROOT/'.tools/go/bin/go.exe'
 def run(name,args,cwd,env,input=None,expected=0):
  p=subprocess.run([str(v) for v in args],cwd=cwd,env=env,input=input,capture_output=True,timeout=240)
  (output/(name+'.log')).write_bytes(p.stdout+p.stderr);checks.append({'name':name,'exit_code':p.returncode,'expected_exit_code':expected});(output/'progress.json').write_text(json.dumps(checks,indent=2)+'\n')
  if p.returncode!=expected:raise ValueError('Fixture failed: '+name)
  return p.stdout
 for receipt in receipts:
  meta=json.loads(receipt.read_text());base=receipt.parent;arch=meta['architecture'];source=base/'source';scratch=output/arch;scratch.mkdir()
  env=dict(os.environ,CGO_ENABLED='0',GOTOOLCHAIN='local',GOPROXY='off',GOSUMDB='off',GOFLAGS='',GOENV='off',GOWORK='off',GOROOT=str(ROOT/'.tools/go'),GOOS='windows',GOARCH=arch)
  assert meta['publisher_authenticated'] is False and meta['production_source_unchanged'] and not meta['operational_acceptance']
  exe=base/meta['customer_artifact'];assert hashlib.sha256(exe.read_bytes()).hexdigest()==meta['sha256']
  assert json.loads((base/'managed/receipt.json').read_text())['scope']==SCOPE
  for p,row in meta['source_projection'].items():
   assert hashlib.sha256((ROOT/p).read_bytes()).hexdigest()==row['original_sha256'],p
   assert hashlib.sha256((source/row['projected_path']).read_bytes()).hexdigest()==row['projected_sha256'],p
  runtime=base/'managed/runtime'
  for p in runtime.iterdir():shutil.copyfile(p,scratch/p.name)
  framework=Path(os.environ['WINDIR'])/'Microsoft.NET/Framework64/v4.0.30319'
  refs=['System.Core.dll','System.Xaml.dll','System.Web.Extensions.dll']+[str(framework/'WPF'/n) for n in ['PresentationFramework.dll','PresentationCore.dll','WindowsBase.dll']]+[str(p) for p in scratch.glob('*.dll')]
  cs=scratch/'public-plan.exe';common=[framework/'csc.exe','/nologo','/warnaserror+','/target:exe','/platform:'+{'amd64':'x64','386':'x86'}[arch],'/main:CRMF.Installer.LabPackageFixture','/win32manifest:'+str(ROOT/'installer/preview-wpf/preview.manifest')]+['/reference:'+p for p in refs]
  inputs=[source/p.relative_to(ROOT) for p in SOURCES]+[base/'managed/JourneyPackageData.generated.cs',ROOT/'installer/lab/LabPackageFixture.cs']
  run(arch+'-compile-CSharp-plan',common+['/out:'+str(cs)]+inputs,ROOT,env)
  shutil.copyfile(ROOT/'installer/preview-wpf/preview.config',str(cs)+'.config')
  public=run(arch+'-CSharp-plan-and-local-machine',[cs,base/'files.msi'],scratch,env);(scratch/'public-plan.json').write_bytes(public)
  plan=json.loads(public);assert plan['agent']['service']=='CRMFLabAgent' and plan['updater']['service']=='CRMFLabUpdater'
  assert Path(plan['actor_root']).name=='CRMF-LAB-Installer-Journey' and Path(plan['agent']['state_root']).name=='CRMF-LAB'
  native=scratch/'lab-plan-fixture.exe';run(arch+'-compile-Go-LAB-plan',[go,'build','-mod=readonly','-trimpath','-o',native,'./tests/fixtures/installer-package-plan'],source,env);add_manifest(native)
  run(arch+'-Go-accepts-canonical-LAB-plan',[native],scratch,env,public)
  prod=scratch/'production-plan-fixture.exe';run(arch+'-compile-Go-production-plan',[go,'build','-mod=readonly','-trimpath','-o',prod,'./tests/fixtures/installer-package-plan'],ROOT,env);add_manifest(prod)
  run(arch+'-production-rejects-LAB-plan',[prod],scratch,env,public,expected=2)
  changed=dict(plan);changed['agent']=dict(plan['agent'],service='CRMFAgent');body=json.dumps(changed,separators=(',',':')).encode()
  run(arch+'-LAB-rejects-production-service',[native],scratch,env,body,expected=2)
  # Wrong machine negative compiled as a SEPARATE fixture, never patch candidate.
  wrong=scratch/'wrong-machine';wrong.mkdir();shutil.copyfile(ROOT/'go.mod',wrong/'go.mod');shutil.copyfile(ROOT/'go.sum',wrong/'go.sum')
  (wrong/'guard.go').write_text((ROOT/'installer/lab/file_guard.go.txt').read_text().replace('__LAB_MACHINE_SHA256__','0'*64),encoding='utf8')
  (wrong/'wrong_windows_test.go').write_text('package setuplabfiles\nimport("context";"os";"testing")\nfunc TestOtherMachineRejected(t *testing.T){if labMachineMatches(){t.Fatal("wrong machine matched")};p,e:=os.Executable();if e!=nil{t.Fatal(e)};g,e:=AdmitWorker(context.Background(),p);if e==nil||g!=nil{t.Fatal("other machine admitted")}}\n')
  wrongexe=scratch/'wrong-machine.test.exe';run(arch+'-compile-wrong-machine',[go,'test','-c','-o',wrongexe,'.'],wrong,env);add_manifest(wrongexe);native_layout(wrongexe.read_bytes(),arch)
  log=run(arch+'-wrong-machine-refuses',[wrongexe,'-test.v'],scratch,env)
  assert b'--- PASS: TestOtherMachineRejected' in log
  # Production publisher tests still fail closed; native fixture compilation/run.
  prodtest=scratch/'production-publisher.test.exe';run(arch+'-compile-production-publisher',[go,'test','-c','-o',prodtest,'./internal/setuppublisher'],ROOT,env);add_manifest(prodtest)
  log=run(arch+'-production-publisher-regression',[prodtest,'-test.v','-test.timeout=90s'],scratch,env);assert b'--- PASS:' in log and b'--- SKIP:' not in log
 result={'scope':'LAB source/build/read-only fixtures only; no installer default entry','checks':checks,'all_expected_outcomes':True,'default_UI_UAC_install_SCM_DB_ERP_central_archive_operation':False,'sources':{p.relative_to(ROOT).as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in [Path(__file__),ROOT/'installer/lab/LabPackageFixture.cs']},'input_receipts':{str(p.relative_to(ROOT)):hashlib.sha256(p.read_bytes()).hexdigest() for p in receipts}}
 (output/'receipt.json').write_text(json.dumps(result,indent=2)+'\n');print(json.dumps({'checks':len(checks),'all_expected_outcomes':True,'installed':False}))
if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--lab-receipt',type=Path,action='append',required=True);p.add_argument('--output-directory',type=Path,required=True);a=p.parse_args();qualify([r.resolve() for r in a.lab_receipt],a.output_directory.resolve())
