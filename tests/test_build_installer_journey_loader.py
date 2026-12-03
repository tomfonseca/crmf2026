"""Pure candidate-input validation; synthetic nonexecutable PE headers only."""
import hashlib
import json
from pathlib import Path
import struct
import sys
import tempfile
import unittest
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'scripts'))
from build_installer_journey_loader import load_package
from build_setup_loader import NAMES,ROOT

class CandidateInputs(unittest.TestCase):
 def setUp(self):
  self.tmp=tempfile.TemporaryDirectory(prefix='crmf-public-native-input-fixture-');self.addCleanup(self.tmp.cleanup);self.root=Path(self.tmp.name);runtime=self.root/'runtime';runtime.mkdir()
  self.metadata={'scope':'INTERNAL managed-host candidate only; not public setup','architecture':'amd64','files':{}}
  for key in ('native_loader_linked','default_entry_executed','MSI_installed','SCM_ERP_central_accessed','signed','release_admission_accepted'):self.metadata[key]=False
  for name in NAMES:
   if name.endswith('.exe'):
    body=bytearray(256);body[:2]=b'MZ';struct.pack_into('<I',body,0x3c,0x80);body[0x80:0x84]=b'PE\0\0';struct.pack_into('<H',body,0x84,0x8664);body=bytes(body)
   elif name.endswith('.config'):body=(ROOT/'installer/preview-wpf/preview.config').read_bytes()
   else:body=b'public synthetic nonassembly data'
   (runtime/name).write_bytes(body);self.metadata['files']['runtime/'+name]=hashlib.sha256(body).hexdigest()
  self.receipt=self.root/'receipt.json';self.save()
 def save(self):self.receipt.write_text(json.dumps(self.metadata),encoding='utf-8')
 def test_exact_candidate(self):
  arch,payload,pins=load_package(self.receipt);self.assertEqual(arch,'amd64');self.assertEqual(set(payload),set(NAMES));self.assertEqual(len(pins),8)
 def test_approval_flags_are_not_authority(self):
  for key in ('native_loader_linked','default_entry_executed','MSI_installed','SCM_ERP_central_accessed','signed','release_admission_accepted'):
   for value in (True,0,None):
    with self.subTest(key=key,value=value):
     self.metadata[key]=value;self.save()
     with self.assertRaises(ValueError):load_package(self.receipt)
   self.metadata[key]=False
 def test_duplicate_receipt_key(self):
  self.receipt.write_text('{"scope":"a","scope":"b"}',encoding='utf-8')
  with self.assertRaises(ValueError):load_package(self.receipt)
 def test_changed_payload(self):
  (self.root/'runtime'/NAMES[2]).write_bytes(b'changed')
  with self.assertRaises(ValueError):load_package(self.receipt)
 def test_config_hash_not_selected_by_receipt(self):
  body=b'<configuration/>';name=NAMES[1];(self.root/'runtime'/name).write_bytes(body);self.metadata['files']['runtime/'+name]=hashlib.sha256(body).hexdigest();self.save()
  with self.assertRaises(ValueError):load_package(self.receipt)
 def test_runtime_closed(self):
  (self.root/'runtime'/'unreviewed.dll').write_bytes(b'public')
  with self.assertRaises(ValueError):load_package(self.receipt)
 def test_matching_architecture(self):
  self.metadata['architecture']='386';self.save()
  with self.assertRaises(ValueError):load_package(self.receipt)

if __name__=='__main__':unittest.main()
