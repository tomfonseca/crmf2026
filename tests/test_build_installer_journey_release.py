"""Release source gates ONLY. Never enumerate keys, sign, install or run setup."""
import os
from pathlib import Path
import sys,tempfile,unittest
from unittest.mock import patch
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'scripts'))
import build_installer_journey_release as release
class ReleaseGate(unittest.TestCase):
 def test_empty_reviewed_pin_blocks_before_output_process_or_key_access(self):
  with tempfile.TemporaryDirectory(prefix='crmf-release-public-contract-') as temp:
   target=Path(temp)/'never-created'
   with patch.object(release.subprocess,'run',side_effect=AssertionError('unexpected process/key access')):
    with self.assertRaises(ValueError):release.build(Path(temp),target,Path(temp)/'none.dll','0.1.7','amd64')
   self.assertFalse(target.exists())
 def test_environment_cannot_supply_the_authorized_publisher(self):
  with patch.dict(os.environ,{'CRMF_PUBLISHER_CERTIFICATE_SHA256':'a'*64,'SIGN_CERT':'a'*64,'PUBLISHER_PIN':'a'*64}):
   with self.assertRaises(ValueError):release.source_pin()
 def test_signing_script_has_no_key_pin_or_password_parameter(self):
  script=(release.ROOT/'scripts/sign_installer_file.ps1').read_text()
  self.assertEqual(script.splitlines()[0],'param([Parameter(Mandatory=$true)][string]$Path)')
  self.assertIn('Cert:\\CurrentUser\\My',script)
  self.assertNotIn('Export-PfxCertificate',script)
  self.assertNotIn('Import-PfxCertificate',script)
  self.assertNotIn('New-SelfSignedCertificate',script)
if __name__=='__main__':unittest.main()
