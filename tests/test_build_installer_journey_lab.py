import hashlib,json,sys,tempfile,unittest,xml.etree.ElementTree as ET
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'scripts'))
import build_installer_journey_lab as lab
from build_installer_journey_loader import load_package

class LabProjectionTests(unittest.TestCase):
 @classmethod
 def setUpClass(cls):
  cls.temp=tempfile.TemporaryDirectory(prefix='crmf-lab-contract-');cls.root=Path(cls.temp.name)/'source'
  cls.before=hashlib.sha256((lab.ROOT/'internal/setuppublisher/admit.go').read_bytes()).hexdigest()
  cls.manifest=lab.projection(cls.root,'1'*64)
 @classmethod
 def tearDownClass(cls):cls.temp.cleanup()
 def read(self,p):return (self.root/p).read_text(encoding='utf8')
 def test_production_bytes_untouched(self):
  self.assertEqual(self.before,hashlib.sha256((lab.ROOT/'internal/setuppublisher/admit.go').read_bytes()).hexdigest())
  for path,row in self.manifest.items():
   self.assertEqual(lab.digest(lab.ROOT/path),row['original_sha256'])
   self.assertEqual(lab.digest(self.root/row['projected_path']),row['projected_sha256'])
 def test_separate_nonpublisher_package_no_runtime_switch(self):
  self.assertFalse((self.root/'internal/setuppublisher').exists())
  source=self.read('internal/setuplabfiles/admit.go')
  self.assertIn('return retainLabFile(ctx,path)',source);self.assertIn('const publisherCertificateSHA256 = ""',source)
  self.assertNotIn('Getenv',source)
  source=self.read('internal/setupelevation/source.go');self.assertIn('internal/setuplabfiles',source);self.assertNotIn('internal/setuppublisher',source)
 def test_machine_bound_both_native_and_managed(self):
  for path in ['internal/setuplabfiles/admit.go','installer/application/JourneyPublisher.cs']:
   source=self.read(path);self.assertIn('1'*64,source);self.assertIn('MachineGuid',source);self.assertNotIn('__LAB_MACHINE_SHA256__',source)
 def test_isolated_layout_and_service_sid(self):
  plan=self.read('installer/application/JourneyPackagePlan.cs')
  for marker in ['"CRMF-LAB"','CRMF-LAB-Updater','CRMF-LAB-Installer-Journey','CRMFLabAgent','CRMFLabUpdater']:self.assertIn(marker,plan)
  native=self.read('internal/installer/journey/native_windows.go');self.assertIn('"CRMF-LAB"',native)
  self.assertIn(lab.LAB_SID,self.read('internal/agent/privatefs/service_sid_windows.go'));self.assertNotEqual(lab.LAB_SID,lab.OLD_SID)
 def test_msi_namespace_and_no_service_or_custom_actions(self):
  tree=ET.parse(self.root/'installer/journey-files.wxs');nodes=list(tree.iter());tags=[n.tag.rsplit('}',1)[-1] for n in nodes]
  self.assertFalse(set(tags)&{'ServiceInstall','ServiceControl','CustomAction'});self.assertEqual(tags.count('File'),2)
  package=next(n for n in nodes if n.tag.endswith('}Package'));self.assertEqual(package.attrib['UpgradeCode'],lab.UPGRADE);self.assertIn('LAB NAO ASSINADO',package.attrib['Name'])
  dirs=[n.attrib.get('Name') for n in nodes if n.tag.endswith('}Directory')];self.assertIn('CRMF-LAB',dirs);self.assertNotIn('CRMF',dirs)
  for node in nodes:
   if node.tag.endswith('}RegistrySearch'):self.assertIn('CRMFLab',node.attrib['Key'])
 def test_visible_label_and_explicit_default_no_consent(self):
  self.assertIn('LAB NÃO ASSINADO',self.read('installer/ui/JourneyView.cs'));self.assertIn('0x124',self.read('cmd/setup-journey/lab_notice_windows.go'))
  self.assertIn('!confirmLab()',self.read('cmd/setup-journey/main.go'));self.assertIn(lab.EDITION,self.read('cmd/setup-journey/main.go'))
 def test_original_lifetime_and_secret_protections_retained(self):
  for path in ['internal/setupstage/job_windows.go','internal/setupstage/continuation.go','installer/bootstrap/SetupSecret.cs','installer/bootstrap/SetupChildProcess.cs','installer/application/JourneyStageFiles.cs']:
   self.assertEqual(self.read(path),lab.namespace((lab.ROOT/path).read_text(encoding='utf-8-sig')))
 def test_known_folder_regression_inputs_projected(self):
  path='tests/fixtures/installer-known-folders/Fixture.cs'
  self.assertIn(path,self.manifest)
  self.assertEqual(self.read(path),lab.namespace((lab.ROOT/path).read_text(encoding='utf-8-sig')))
 def test_no_signing_issuer_claim_in_managed(self):
  source=self.read('installer/application/JourneyPublisher.cs');self.assertIn('class JourneyLabFiles',source);self.assertNotIn('WinVerifyTrust',source)
  authority=self.read('installer/application/JourneyPackageAuthority.cs');self.assertIn('JourneyLabFiles.Acquire',authority);self.assertNotIn('JourneyPublisher.Acquire',authority)
  readiness=self.read('internal/updater/bootstrap/readiness.go');self.assertIn('lab-agent-readiness-observation/v1',readiness);self.assertIn('lab_file_custody_verified',readiness);self.assertNotIn('PublisherVerified',readiness)
  self.assertIn('publisher_verified',self.read('internal/installer/serviceproof/model.go')) # passive query still explicitly FALSE
 def test_lab_receipt_rejected_by_production_builder(self):
  file=Path(self.temp.name)/'receipt.json';file.write_text(json.dumps({'scope':lab.SCOPE}))
  with self.assertRaises(ValueError):load_package(file)
 def test_projection_fail_closed(self):
  with self.assertRaises(ValueError):lab.projection(self.root,'1'*64)
  with self.assertRaises(ValueError):lab.projection(self.root.parent/'bad','0'*64)
  with self.assertRaises(ValueError):lab.once('duplicate duplicate','duplicate','changed')
if __name__=='__main__':unittest.main()
