"""Opt-in, credential-free real HTTPS checks for the pilot-control release."""
import os
import unittest
import urllib.error
import urllib.request

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

@unittest.skipUnless(os.environ.get('CRMF_PILOT_CONTROL_HTTPS_ACCEPTANCE') == '1',
                     'pilot-control public checks not requested')
class PilotControlPublic(unittest.TestCase):
    def get(self, path, origin=None):
        headers = {'User-Agent': 'CRMF-pilot-control-acceptance/1'}
        if origin:
            headers['Origin'] = origin
        request = urllib.request.Request('https://api.crmfarma.app.br' + path, headers=headers)
        try:
            response = urllib.request.build_opener(NoRedirect()).open(request, timeout=10)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            response.read(4096)
            return response.status, response.headers

    def test_identity_and_catalog_require_real_session(self):
        for path in ['/v1/hq/me', '/v1/hq/plans']:
            status, headers = self.get(path, 'https://qg.crmfarma.app.br')
            self.assertEqual(status, 401)
            self.assertEqual(headers.get('Cache-Control'), 'no-store')
            self.assertEqual(headers.get('Access-Control-Allow-Origin'), 'https://qg.crmfarma.app.br')

    def test_private_readiness_is_not_published(self):
        for path in ['/readyz', '/healthz']:
            self.assertEqual(self.get(path)[0], 404)

    def test_foreign_origin_is_rejected(self):
        status, headers = self.get('/v1/hq/me', 'https://untrusted.example.invalid')
        self.assertEqual(status, 403)
        self.assertIsNone(headers.get('Access-Control-Allow-Origin'))
