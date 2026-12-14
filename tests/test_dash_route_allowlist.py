"""Source contract only; not a running proxy or production acceptance."""
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]

class DashRouteAllowlist(unittest.TestCase):
    def test_pilot_allows_only_explicit_authenticated_workspace_permalinks(self):
        config = (ROOT / "deploy/vps/Caddyfile.pilot").read_text(encoding="utf-8")
        marker = "@dashboard path "
        self.assertEqual(config.count(marker), 1)
        routes = set(config.split(marker, 1)[1].splitlines()[0].split())
        self.assertEqual(routes, {"/meu-desempenho", "/minhas-metas", "/usuarios", "/visao-geral", "/hoje"})
        self.assertIn('respond "Indicadores reais ainda indisponiveis neste ambiente." 503', config)
        self.assertIn('@private path /.git* /.env* /__* /src/* /node_modules/* /@* /vite*', config)

    def test_prior_control_only_profile_is_not_implicitly_activated(self):
        config = (ROOT / "deploy/vps/Caddyfile.control").read_text(encoding="utf-8")
        self.assertNotIn("@dashboard", config)
        self.assertNotIn("/usuarios", config)
