#!/usr/bin/env python3
"""Offline Windows SIGNED qualification candidate, never install or run default UI.

No signer selector/key/password option. Reviewed source DER pin + authorized
CurrentUser Windows provider only. Native verified-primary WinTrust after EVERY
signature; no signature/receipt flag can replace it. Signing is NOT operational
acceptance. Final customer artifact is CRMF-Setup-<version>-<arch>.exe only.
"""
from __future__ import annotations
import argparse,hashlib,json,os,re,subprocess,tempfile,shutil,sys
from pathlib import Path
from build_setup_loader import ROOT,NAMES,MAX_FILE,MAX_TOTAL,bounded,generated_source,add_manifest,native_layout
from build_installer_journey_package import build as managed,validate_version

def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()
def source_pin():
 matches=re.findall(r'^const publisherCertificateSHA256 = "([0-9a-f]*)"$',(ROOT/'internal/setuppublisher/admit.go').read_text(),re.M)
 if len(matches)!=1 or not re.fullmatch('[0-9a-f]{64}',matches[0]) or not matches[0].strip('0'):raise ValueError('Approved source publisher unavailable; no key access/build/output or fallback permitted')
 return matches[0]
def build(packages,output,wix,version,arch):
 pin=source_pin() # fail BEFORE directories, build, certificate enumeration or CSP
 if os.name!='nt':raise ValueError('Windows release environment required')
 validate_version(version)
 if arch not in ('amd64','386'):raise ValueError('Closed architecture required')
 output.mkdir(parents=True,exist_ok=False)
 env=dict(os.environ,GOTOOLCHAIN='local',GOPROXY='off',GOSUMDB='off',CGO_ENABLED='0',GOOS='windows',GOARCH=arch)
 go=ROOT/'.tools/go/bin/go.exe';steps=[]
 def run(name,args):
  with (output/(name+'.log')).open('wb') as log:result=subprocess.run([str(v) for v in args],cwd=ROOT,env=env,stdout=log,stderr=subprocess.STDOUT,timeout=300)
  steps.append({'step':name,'exit_code':result.returncode});(output/'progress.json').write_text(json.dumps(steps,indent=2)+'\n');result.check_returncode()
 qualifier=output/'publisher-qualification.exe'
 run('compile-qualifier',[go,'build','-mod=readonly','-trimpath','-buildvcs=false','-o',qualifier,'./cmd/setup-qualify']);add_manifest(qualifier)
 def sign(name,path):
  run('sign-'+name,['powershell.exe','-NoProfile','-File',ROOT/'scripts/sign_installer_file.ps1','-Path',path])
  run('qualify-'+name,[qualifier,'--file',path]) # actual primary verified leaf
 bins=output/'payload';bins.mkdir()
 for name in ('agent','updater'):
  path=bins/(name+'.exe');run('compile-'+name,[go,'build','-mod=readonly','-trimpath','-buildvcs=false','-ldflags','-X main.version='+version,'-o',path,'./cmd/'+name]);sign(name,path)
 msi=output/'files.msi'
 # Call the files-only MSI builder as a closed subprocess seam; no install API.
 run('compile-msi',[sys.executable,ROOT/'scripts/build_installer_journey_msi.py','--architecture',arch,'--version',version,'--wix-dll',wix,'--output',msi,'--binary-directory',bins,'--source-candidate']);sign('msi',msi)
 run('readonly-msi',['powershell.exe','-NoProfile','-NonInteractive','-File',ROOT/'tests/check_installer_journey_msi.ps1','-Path',msi])
 host=output/'managed'
 managed(packages,host,bins,msi,version,'https://api.crmfarma.app.br',arch)
 worker=host/'runtime'/NAMES[0];sign('managed-host',worker)
 # The intermediate managed receipt describes BEFORE-signing bytes and is NOT
 # promoted/edited. Re-pin actual qualified runtime bytes independently here.
 pins=[]
 if {p.name for p in (host/'runtime').iterdir()}!=set(NAMES):raise ValueError('Closed signed runtime required')
 for name in NAMES:
  path=host/'runtime'/name;data=bounded(path,MAX_FILE);pins.append({'name':name,'size':len(data),'sha256':hashlib.sha256(data).hexdigest()})
 if sum(p['size'] for p in pins)>MAX_TOTAL:raise ValueError('Bounded signed bundle required')
 exe=output/('CRMF-Setup-'+version+'-'+arch+'.exe')
 # Preserve generated build inputs on failure; never mutate, retry sign or
 # replace a previous qualified candidate in-place.
 scratch=Path(tempfile.mkdtemp(prefix='journey-signed-build-',dir=ROOT/'.tools'));(scratch/'payload').mkdir()
 for name in ('main.go','notice_windows.go','notice_other.go'):(scratch/name).write_bytes((ROOT/'cmd/setup-journey'/name).read_bytes())
 (scratch/'payload_generated.go').write_text(generated_source(pins),encoding='utf-8')
 for name in NAMES:shutil.copyfile(host/'runtime'/name,scratch/'payload'/name)
 run('compile-native',[go,'build','-mod=readonly','-trimpath','-buildvcs=false','-ldflags=-s -w -H=windowsgui','-o',exe,scratch]);add_manifest(exe);sign('native',exe)
 pe=native_layout(bounded(exe,MAX_TOTAL),arch)
 run('inspect-native',[exe,'--inspect-bundle']) # STATIC ONLY, no default entry
 inspection=json.loads((output/'inspect-native.log').read_bytes())
 fingerprint=b'CRMF-WPF-EMBEDDED-BUNDLE/v1\0'+b''.join(f'{p["name"]}\0{p["size"]}\0{p["sha256"]}\n'.encode() for p in pins)
 if inspection!={'files':8,'bytes':sum(p['size'] for p in pins),'bundle_sha256':hashlib.sha256(fingerprint).hexdigest(),'native_stage_path_linked':True,'elevation_implemented':True,'operational_approved':False}:raise ValueError('Signed source inspection mismatch')
 paths=list((ROOT/'internal/setupelevation').glob('*.go'))+list((ROOT/'internal/setupstage').glob('*.go'))+list((ROOT/'cmd/setup-journey').glob('*.go'))+[ROOT/'internal/setuppublisher/admit.go',Path(__file__),ROOT/'scripts/sign_installer_file.ps1']
 receipt={'scope':'SIGNED qualification candidate ONLY; not operational acceptance','architecture':arch,'version':version,'reviewed_public_DER_SHA256':pin,'all_five_primary_signatures_independently_qualified':True,'default_native_entry_UAC_WPF_MSI_SCM_ERP_central_or_archive_operation':False,'operational_acceptance':False,'customer_artifact':exe.name,'preserved_native_build_inputs':str(scratch.relative_to(ROOT)),'sha256':sha(exe),'pins':pins,'pe':pe,'steps':steps,'signed_inputs':{str(p.relative_to(output)):sha(p) for p in [bins/'agent.exe',bins/'updater.exe',msi,worker]},'sources':{str(p.relative_to(ROOT)):sha(p) for p in paths}}
 (output/'qualified-receipt.json').write_text(json.dumps(receipt,indent=2)+'\n',encoding='utf-8');return receipt
if __name__=='__main__':
 parser=argparse.ArgumentParser(description=__doc__)
 for flag in ('package-directory','output-directory','wix-dll'):parser.add_argument('--'+flag,required=True,type=Path)
 parser.add_argument('--version',required=True);parser.add_argument('--architecture',choices=('amd64','386'),required=True)
 args=parser.parse_args();result=build(args.package_directory.resolve(),args.output_directory.resolve(),args.wix_dll.resolve(),args.version,args.architecture);print(json.dumps({'signed_qualification_candidate':result['customer_artifact'],'operational_acceptance':False}))
