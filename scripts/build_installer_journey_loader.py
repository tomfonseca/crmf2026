#!/usr/bin/env python3
"""Build INTERNAL native journey entry candidate from matching managed candidate.

Only read-only --inspect-bundle runs. No UAC, staging, WPF/MSI, SCM or signing.
The historical LAB inspector and its builder remain separate and unchanged.
"""
from __future__ import annotations
import argparse, hashlib, json, os, struct, subprocess, tempfile
from pathlib import Path
from build_setup_loader import (ROOT,NAMES,MAX_FILE,MAX_TOTAL,bounded,unique_object,generated_source,add_manifest,native_layout)
from build_installer_journey_package import machine

def sha(data):return hashlib.sha256(data).hexdigest()
def load_package(receipt):
 metadata=json.loads(bounded(receipt,128*1024),object_pairs_hook=unique_object)
 if metadata.get('scope')!='INTERNAL managed-host candidate only; not public setup' or any(metadata.get(k) is not False for k in ('native_loader_linked','default_entry_executed','MSI_installed','SCM_ERP_central_accessed','signed','release_admission_accepted')):raise ValueError('Blocked internal package receipt required; no release approval')
 arch=metadata.get('architecture')
 if arch not in ('amd64','386'):raise ValueError('Closed architecture expected')
 payload={};pins=[]
 for name in NAMES:
  data=bounded(receipt.parent/'runtime'/name,MAX_FILE)
  if sha(data)!=metadata['files'].get('runtime/'+name):raise ValueError('Original candidate bytes changed')
  if name.endswith('.config') and sha(data)!='f0daf6867870d0be9a2dc775b85d0d73834746a2af5a2e8367e1a9b7da9c6651':raise ValueError('Canonical CLR configuration required')
  payload[name]=data;pins.append({'name':name,'size':len(data),'sha256':sha(data)})
 if machine(receipt.parent/'runtime'/NAMES[0])!={'amd64':0x8664,'386':0x14c}[arch] or sum(p['size'] for p in pins)>MAX_TOTAL:raise ValueError('Matching bounded bundle required')
 if {p.name for p in (receipt.parent/'runtime').iterdir()}!=set(NAMES):raise ValueError('Closed original runtime required')
 return arch,payload,pins

def build(receipt,output):
 if os.name!='nt':raise ValueError('Windows builder required')
 arch,payload,pins=load_package(receipt);output.mkdir(parents=True,exist_ok=False)
 env=dict(os.environ,GOTOOLCHAIN='local',GOPROXY='off',GOSUMDB='off',CGO_ENABLED='0',GOOS='windows',GOARCH=arch)
 with tempfile.TemporaryDirectory(prefix='journey-native-entry-',dir=ROOT/'.tools',ignore_cleanup_errors=True) as temporary:
  source=Path(temporary)
  for name in ('main.go','notice_windows.go','notice_other.go'):(source/name).write_bytes((ROOT/'cmd/setup-journey'/name).read_bytes())
  (source/'payload_generated.go').write_text(generated_source(pins),encoding='utf-8');(source/'payload').mkdir()
  for name,data in payload.items():(source/'payload'/name).write_bytes(data)
  exe=output/('CRMF-Journey-Entry-'+arch+'-source.exe')
  subprocess.run([str(ROOT/'.tools/go/bin/go.exe'),'build','-mod=readonly','-trimpath','-buildvcs=false','-ldflags=-s -w -H=windowsgui','-o',str(exe),str(source)],cwd=ROOT,env=env,check=True,timeout=180)
  add_manifest(exe);image=bounded(exe,MAX_TOTAL);layout=native_layout(image,arch)
  pe=struct.unpack_from('<I',image,0x3c)[0]
  if struct.unpack_from('<H',image,pe+24+68)[0]!=2:raise ValueError('Native graphical subsystem required')
  layout['subsystem']='windows_gui'
  inspection=subprocess.run([str(exe),'--inspect-bundle'],capture_output=True,timeout=30);(output/'inspect.log').write_bytes(inspection.stdout+inspection.stderr);inspection.check_returncode()
  fingerprint=b'CRMF-WPF-EMBEDDED-BUNDLE/v1\0'+b''.join(f'{p["name"]}\0{p["size"]}\0{p["sha256"]}\n'.encode() for p in pins)
  expected={'files':8,'bytes':sum(p['size'] for p in pins),'bundle_sha256':sha(fingerprint),'native_stage_path_linked':True,'elevation_implemented':True,'operational_approved':False}
  if json.loads(inspection.stdout)!=expected or inspection.stderr:raise ValueError('Inspection unconfirmed')
 paths=list((ROOT/'internal/setupstage').glob('*.go'))+list((ROOT/'internal/setuppublisher').glob('*.go'))+list((ROOT/'cmd/setup-journey').glob('*.go'))+list((ROOT/'internal/setupelevation').glob('*.go'))+[Path(__file__)]
 result={'scope':'INTERNAL native source candidate, not operational release','architecture':arch,'already_elevated_stage_path_linked':True,'recover_never_dispatched_prepared_original_only':True,'UAC_or_default_entry_or_protected_staging_or_managed_execution_tested':False,'elevation_implemented':True,'signed':False,'positive_publisher_admission':False,'production_approved':False,'input_receipt_sha256':sha(receipt.read_bytes()),'sha256':sha(exe.read_bytes()),'pe':layout,'inspection':expected,'pins':pins,'sources':{p.relative_to(ROOT).as_posix():sha(p.read_bytes()) for p in paths}}
 (output/'receipt.json').write_text(json.dumps(result,indent=2)+'\n',encoding='utf-8');print(json.dumps({'architecture':arch,'native_candidate_built':True,'operational_approved':False}));return result
if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--package-receipt',required=True,type=Path);p.add_argument('--output-directory',required=True,type=Path);p.add_argument('--source-candidate',action='store_true',required=True);a=p.parse_args();build(a.package_receipt.resolve(),a.output_directory.resolve())
