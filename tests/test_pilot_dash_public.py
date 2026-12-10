"""Opt-in unauthenticated pilot-dash HTTPS checks, not business acceptance."""
import os
import unittest
from urllib.error import HTTPError
from urllib.request import Request, urlopen


@unittest.skipUnless(
    os.environ.get("CRMF_PILOT_DASH_HTTPS_ACCEPTANCE") == "1",
    "requires explicit public pilot-dash HTTPS acceptance opt-in",
)
class PilotDashPublic(unittest.TestCase):
    def test_real_dashboard_permalinks_serve_only_the_authenticated_spa_shell(self):
        for path in ("/meu-desempenho", "/minhas-metas", "/usuarios", "/visao-geral", "/hoje"):
            with self.subTest(path=path):
                request = Request("https://dash.crmfarma.app.br" + path)
                with urlopen(request, timeout=8) as response:
                    self.assertEqual(response.status, 200)
                    self.assertIn("no-store", response.headers.get("Cache-Control", ""))
                    self.assertIn(b'id="root"', response.read(16384))

    def test_users_require_real_tenant_session_without_identity_leak(self):
        request = Request(
            "https://api.crmfarma.app.br/v1/users",
            headers={"Origin": "https://dash.crmfarma.app.br"},
        )
        with self.assertRaises(HTTPError) as result:
            urlopen(request, timeout=8)
        with result.exception as response:
            self.assertEqual(response.code, 401)
            self.assertIn("no-store", response.headers.get("Cache-Control", ""))
            self.assertEqual(response.headers.get("Access-Control-Allow-Origin"), "https://dash.crmfarma.app.br")
            self.assertIsNone(response.headers.get("Set-Cookie"))
            self.assertNotIn(b'"items"', response.read(8193))

    def test_report_requires_real_tenant_session(self):
        request = Request(
            "https://api.crmfarma.app.br/v1/dash/report?from=2026-01-01&to=2026-01-31",
            headers={"Origin": "https://dash.crmfarma.app.br"},
        )
        # Normal certificate verification; no cookies, tokens or credentials.
        with self.assertRaises(HTTPError) as result:
            urlopen(request, timeout=8)
        with result.exception as response:
            self.assertEqual(response.code, 401)
            self.assertIn("no-store", response.headers.get("Cache-Control", ""))
            self.assertEqual(
                response.headers.get("Access-Control-Allow-Origin"),
                "https://dash.crmfarma.app.br",
            )
            self.assertLessEqual(len(response.read(8193)), 8192)
