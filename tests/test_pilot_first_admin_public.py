"""Opt-in public HTTPS guards. Never issues an admission or uses real identity."""
import json
import os
import unittest
from urllib.error import HTTPError
from urllib.request import Request, urlopen


@unittest.skipUnless(
    os.environ.get("CRMF_PILOT_FIRST_ADMIN_HTTPS_ACCEPTANCE") == "1",
    "requires explicit public first-admin HTTPS guard opt-in",
)
class PilotFirstAdminPublic(unittest.TestCase):
    def rejected(self, path, origin, status, body=None):
        headers = {"Origin": origin}
        data = None
        if body is not None:
            headers.update({"Content-Type": "application/json", "X-CRMF-Request": "1"})
            data = json.dumps(body).encode("utf-8")
        request = Request("https://api.crmfarma.app.br" + path, headers=headers, data=data)
        with self.assertRaises(HTTPError) as result:
            urlopen(request, timeout=8)
        with result.exception as response:
            self.assertEqual(response.code, status)
            self.assertIn("no-store", response.headers.get("Cache-Control", ""))
            self.assertIsNone(response.headers.get("Set-Cookie"))
            self.assertLessEqual(len(response.read(8193)), 8192)
            if status != 403:
                self.assertEqual(response.headers.get("Access-Control-Allow-Origin"), origin)

    def test_qg_requires_real_platform_session(self):
        self.rejected(
            "/v1/hq/tenants/00000000-0000-7000-8000-000000000001/first-admin",
            "https://qg.crmfarma.app.br", 401,
        )

    def test_qg_rejects_dash_origin(self):
        self.rejected(
            "/v1/hq/tenants/00000000-0000-7000-8000-000000000001/first-admin",
            "https://dash.crmfarma.app.br", 403,
        )

    def test_unknown_assisted_proof_never_activates_or_creates_session(self):
        self.rejected(
            "/v1/auth/first-admin/accept", "https://dash.crmfarma.app.br", 400,
            {"token": "A" * 43, "new_password": ""},
        )
