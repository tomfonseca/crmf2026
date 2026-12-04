import copy
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("device_routes", Path(__file__).resolve().parents[1] / "scripts/device_routes.py")
routes = importlib.util.module_from_spec(spec)
spec.loader.exec_module(routes)

class DeviceRoutesTests(unittest.TestCase):
    def inventory(self):
        return {"apps": {"http": {"servers": {"public": {"routes": [
            {"match": [{"host": ["api.crmfarma.app.br"]}], "handle": [{"handler": "subroute", "routes": [
                {"match": [{"method": [method], "path": [path]}],
                 "handle": [{"handler": "reverse_proxy", "upstreams": [{"dial": "devices:8080"}]}]}
                for method, path in routes.operations()
            ]}]}
        ]}}}}}

    def test_contract_and_pipeline_overlay(self):
        operations = list(routes.operations())
        self.assertGreater(len(operations), 20)
        self.assertIn(("POST", "/v1/batches/cold"), operations)
        routes.validate(self.inventory())
        routes.validate_pipeline()

    def test_missing_each_operation_caught_even_with_human_fallback(self):
        for index, operation in enumerate(routes.operations()):
            with self.subTest(operation=operation):
                inventory = self.inventory()
                nested = inventory["apps"]["http"]["servers"]["public"]["routes"][0]["handle"][0]["routes"]
                del nested[index]
                nested.append({"match": [{"path": ["/v1/*"]}], "handle": [
                    {"handler": "reverse_proxy", "upstreams": [{"dial": "human:8080"}]}]})
                with self.assertRaisesRegex(ValueError, "missing"):
                    routes.validate(inventory)

    def test_explicit_deny_before_proxy_not_coverage(self):
        inventory = self.inventory()
        nested = inventory["apps"]["http"]["servers"]["public"]["routes"][0]["handle"][0]["routes"]
        deny = copy.deepcopy(nested[0])
        deny["handle"] = [{"handler": "static_response", "status_code": 404}]
        nested.insert(0, deny)
        with self.assertRaises(ValueError):
            routes.validate(inventory)
