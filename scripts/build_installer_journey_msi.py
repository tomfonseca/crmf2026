#!/usr/bin/env python3
"""Build FILES-ONLY internal MSI candidate. Never install, sign or control SCM."""
from __future__ import annotations
import argparse, hashlib, json, subprocess, xml.etree.ElementTree as ET
from pathlib import Path
from build_installer_journey_package import ROOT, machine, validate_version

def build(arch,version,wix,output,binaries):
 validate_version(version)
 if output.exists() or output.with_suffix('.receipt.json').exists():raise ValueError('New output required; preserve existing candidate')
 source=ROOT/'installer/journey-files.wxs';tree=ET.parse(source);elements=list(tree.iter());tags=[e.tag.rsplit('}',1)[-1] for e in elements]
 if set(tags)&{'ServiceInstall','ServiceControl','CustomAction'} or tags.count('File')!=2:raise ValueError('Closed files-only WiX source required')
 for name in ('agent.exe','updater.exe'):
  if machine(binaries/name)!={'amd64':0x8664,'386':0x14c}[arch]:raise ValueError('Binary architecture mismatch')
 output.parent.mkdir(parents=True,exist_ok=True)
 command=['dotnet',str(wix),'build',str(source),'-arch','x64' if arch=='amd64' else 'x86','-d','Version='+version,'-d','BinaryDir='+str(binaries),'-o',str(output)]
 subprocess.run(command,cwd=ROOT,check=True,timeout=180)
 sha=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
 receipt={'scope':'INTERNAL FILES-ONLY candidate; not operational release','architecture':arch,'version':version,'installed':False,'signed':False,'service_actions':False,'custom_actions':False,'release_admission_accepted':False,'msi_sha256':sha(output),'source_sha256':sha(source),'payloads':{n:sha(binaries/n) for n in ('agent.exe','updater.exe')}}
 output.with_suffix('.receipt.json').write_text(json.dumps(receipt,indent=2)+'\n',encoding='utf-8');return receipt
if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--architecture',required=True,choices=('amd64','386'));p.add_argument('--version',required=True);p.add_argument('--wix-dll',required=True,type=Path);p.add_argument('--output',required=True,type=Path);p.add_argument('--binary-directory',required=True,type=Path);p.add_argument('--source-candidate',required=True,action='store_true');a=p.parse_args();print(json.dumps(build(a.architecture,a.version,a.wix_dll.resolve(),a.output.resolve(),a.binary_directory.resolve())))
