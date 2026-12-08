from collections import Counter
import json
import re
import unittest

from detector import Detector, Match
from policy import Policy
from redaction import review_chat


DEST = "https://example.invalid/v1/responses"
MAIL = "mira@example.invalid"


class FixtureDetector:
    validate = staticmethod(Detector.validate)

    def inspect(self, texts, **_):
        return {text: [Match(match.start(), match.end(), "private_email") for match in re.finditer(re.escape(MAIL), text)]
                for text in texts}


class RedactionTests(unittest.TestCase):
    def setUp(self):
        self.policy = Policy({"version": 2, "tenants": {"a": {
            "names": {}, "workspace": [], "projects": {"p": {"public": [DEST], "categories": {
                "embargo": {"terms": ["cirrus layer"], "destinations": []},
            }}},
        }}}, {DEST})
        self.rules = self.policy.rules({"tenant": "a", "project": "p"})

    def review(self, root, detector=None):
        return review_chat(detector or FixtureDetector(), self.policy, self.rules, DEST, json.dumps(root))

    def test_redacts_split_text_and_preserves_tool_protocol(self):
        doc = {"store": False, "input": [
            {"role": "user", "content": [{"type": "input_text", "text": "Reply to mira@"},
                                          {"type": "input_text", "text": "example.invalid please."}]},
            {"type": "function_call", "call_id": "call-1", "name": "forecast",
             "arguments": json.dumps({"email": MAIL, "days": 1.25})},
            {"type": "function_call_output", "call_id": "call-1", "output": "Forecast: clear."},
        ]}
        allowed, replacement, counts = self.review(doc)
        self.assertTrue(allowed)
        self.assertGreater(counts["private_email"], 0)
        result = json.loads(replacement)["input"]
        self.assertEqual([p["text"] for p in result[0]["content"]], ["Reply to …", "… please."])
        self.assertEqual(result[1]["call_id"], "call-1")
        self.assertEqual(result[1]["name"], "forecast")
        self.assertEqual(json.loads(result[1]["arguments"]), {"email": "…", "days": 1.25})
        self.assertEqual(result[2], doc["input"][2])
        self.assertEqual(self.review(json.loads(replacement)), (True, None, Counter()))

    def test_blocked_project_terms_and_structural_values_never_leave(self):
        for original in (
            {"store": False, "input": "Mention cirrus layer to " + MAIL},
            {"store": False, "input": "Read the forecast.", "tools": [
                {"type": "function", "name": MAIL, "parameters": {"type": "object"}},
            ]},
        ):
            with self.subTest(original=original):
                allowed, replacement, counts = self.review(original)
                self.assertFalse(allowed)
                self.assertIsNone(replacement)
                self.assertGreater(counts["private_email"], 0)

    def test_new_finding_in_the_replacement_still_blocks_delivery(self):
        class ResidualDetector(FixtureDetector):
            def inspect(self, texts, **kwargs):
                result = super().inspect(texts, **kwargs)
                for text, matches in result.items():
                    if "…" in text:
                        matches.append(Match(text.index("…"), text.index("…") + 1, "secret"))
                return result

        allowed, replacement, counts = self.review({"store": False, "input": "Reply to " + MAIL}, ResidualDetector())
        self.assertFalse(allowed)
        self.assertIsNone(replacement)
        self.assertGreater(counts["secret"], 0)
