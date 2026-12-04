from collections import Counter
import copy
import json
from pathlib import Path
import tempfile
import unittest

from policy import Policy, PolicyFile


class PolicyTests(unittest.TestCase):
    def setUp(self):
        self.destinations = {"local:hashing", "standard", "restricted"}
        self.row = {"public": ["standard", "restricted"], "restricted": ["restricted"], "terms": ["cirrus layer"]}
        self.tenant = {"names": {"moonbeam": ["moonbeam bridge"]}, "workspace": ["local:hashing"], "projects": {"research": self.row}}
        self.document = {"version": 1, "tenants": {"a": self.tenant, "b": {**self.tenant, "names": {}}}}
        self.policy = Policy(self.document, self.destinations)

    def allowed(self, tenant, project, dest, texts, counts=None):
        rules = self.policy.rules({"tenant": tenant, "project": project})
        return rules is not None and self.policy.decide(rules, dest, texts, Counter(counts or {}))

    def test_dictionary_is_tenant_scoped_and_occurrence_specific(self):
        self.assertFalse(self.allowed("a", "research", "standard", ["MOON", "ＢＥＡＭ"]))
        self.assertTrue(self.allowed("b", "research", "standard", ["moonbeam"]))
        self.assertTrue(self.allowed("a", "research", "standard", ["Moonbeam Bridge"]))
        self.assertFalse(self.allowed("a", "research", "standard", ["Moonbeam Bridge and Moonbeam"]))
        self.assertFalse(self.allowed("a", "research", "standard", ["Moonbeam Bridges"]))
        self.assertFalse(self.allowed("a", "research", "standard", ["Moonbeam Bridge"], {"private_person": 1}))

    def test_highest_sensitivity_controls_the_destination(self):
        self.assertTrue(self.allowed("a", "research", "standard", ["weather"]))
        self.assertFalse(self.allowed("a", "research", "standard", ["cirrus", "layer"]))
        self.assertTrue(self.allowed("a", "research", "restricted", ["cirrus layer"]))
        self.assertFalse(self.allowed("a", "research", "restricted", ["cirrus layer and moonbeam"]))
        self.assertFalse(self.allowed("a", "research", "restricted", ["cirrus layer"], {"secret": 1}))
        self.assertTrue(self.allowed("a", "", "local:hashing", ["weather"]))
        self.assertFalse(self.allowed("a", "", "standard", ["weather"]))
        self.assertFalse(self.allowed("a", "absent", "standard", ["weather"]))
        self.assertFalse(self.allowed("absent", "research", "standard", ["weather"]))

    def test_policy_reload_fails_closed(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "policy.json"
            path.write_text(json.dumps(self.document))
            source = PolicyFile(path, self.destinations)
            self.assertIsNotNone(source.get().rules({"tenant": "a", "project": "research"}))
            replacement = copy.deepcopy(self.document)
            del replacement["tenants"]["a"]
            path.write_text(json.dumps(replacement))
            self.assertIsNone(source.get().rules({"tenant": "a", "project": "research"}))
            path.write_text('{"version":1,"tenants":{},"tenants":{}}')
            with self.assertRaises(ValueError):
                source.get()
            path.unlink()
            with self.assertRaises(FileNotFoundError):
                source.get()

    def test_rules_cannot_widen_destination_authority(self):
        for field, value in [("workspace", ["standard"]), ("names", {"moonbeam": ["moonbeam"]})]:
            with self.subTest(field=field), self.assertRaises(ValueError):
                Policy({"version": 1, "tenants": {"a": {**self.tenant, field: value}}}, self.destinations)
        self.row["restricted"] = ["undeclared"]
        with self.assertRaises(ValueError):
            Policy(self.document, self.destinations)


if __name__ == "__main__":
    unittest.main()
