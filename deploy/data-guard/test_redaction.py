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
        review = self.review(doc)
        self.assertTrue(review.allowed)
        self.assertGreater(review.counts["private_email"], 0)
        result = json.loads(review.replacement)["input"]
        self.assertEqual([p["text"] for p in result[0]["content"]], ["Reply to …", "… please."])
        self.assertEqual(result[1]["call_id"], "call_1")
        self.assertEqual(result[1]["name"], "forecast")
        self.assertEqual(json.loads(result[1]["arguments"]), {"email": "…", "days": 1.25})
        self.assertEqual(result[2], dict(doc["input"][2], call_id="call_1"))
        self.assertEqual(self.review(json.loads(review.replacement)).counts, Counter())

    def test_blocked_project_terms_and_structural_values_never_leave(self):
        for original in (
            {"store": False, "input": "Mention cirrus layer to " + MAIL},
            {"store": False, "input": "Read the forecast.", "model": MAIL},
        ):
            with self.subTest(original=original):
                review = self.review(original)
                self.assertFalse(review.allowed)
                self.assertIsNone(review.replacement)
                self.assertGreater(review.counts["private_email"], 0)

    def test_remaps_each_call_and_result_without_reusing_an_existing_id(self):
        doc = {"store": False, "input": [
            {"type": "function_call", "call_id": MAIL, "name": "forecast",
             "arguments": json.dumps({"call_id": "a normal argument", "contact": MAIL})},
            {"type": "function_call", "call_id": "call_1", "name": "forecast", "arguments": "{}"},
            {"type": "function_call_output", "call_id": "call_1", "output": "Cloudy."},
            {"type": "function_call_output", "call_id": MAIL, "output": "Clear."},
        ]}
        review = self.review(doc)
        self.assertEqual(review.outcome, "redacted")
        self.assertEqual(review.passes, 2)
        result = json.loads(review.replacement)["input"]
        self.assertEqual([row["call_id"] for row in result], ["call_1", "call_2", "call_2", "call_1"])
        self.assertEqual(json.loads(result[0]["arguments"]), {"call_id": "a normal argument", "contact": "…"})

    def test_project_policy_checks_original_call_references(self):
        doc = {"store": False, "input": [
            {"type": "function_call", "call_id": "cirrus layer " + MAIL,
             "name": "forecast", "arguments": "{}"},
        ]}
        self.assertEqual(self.review(doc).outcome, "project_policy")

    def test_normalizes_provider_references_without_a_classifier_finding(self):
        doc = {"store": False, "input": [
            {"type": "function_call", "call_id": "original-1", "name": "forecast", "arguments": "{}"},
        ]}
        review = self.review(doc)
        self.assertEqual(review.passes, 2)
        self.assertEqual(review.counts, Counter())
        self.assertEqual(json.loads(review.replacement)["input"][0]["call_id"], "call_1")

    def test_removes_only_the_tool_with_a_sensitive_protocol_field(self):
        query = "What PRs have I recently merged?"
        safe_tool = {"type": "function", "name": "github_search", "parameters": {"type": "object"}}
        private_tool = {"type": "function", "name": "user_tool", "parameters": {
            "type": "object", "properties": {MAIL: {"type": "string"}},
        }}
        body = {"store": False, "input": query, "tools": [safe_tool, private_tool]}
        review = self.review(body)
        self.assertTrue(review.allowed)
        self.assertEqual(review.omitted_tools, 1)
        self.assertEqual(review.outcome, "redacted")
        self.assertEqual(json.loads(review.replacement), dict(body, tools=[safe_tool]))

    def test_removes_a_line_that_still_has_a_finding_after_span_redaction(self):
        class LineDetector(FixtureDetector):
            def inspect(self, texts, **kwargs):
                result = super().inspect(texts, **kwargs)
                for text, matches in result.items():
                    second = re.search(r"(?<=… )secondary account", text)
                    if second:
                        matches.append(Match(second.start(), second.end(), "private_person"))
                return result

        query = "What PRs have I recently merged?"
        instructions = f"Read GitHub with the active account.\n{MAIL} secondary account.\nUse the newest records first."
        review = self.review({"store": False, "input": query, "instructions": instructions}, LineDetector())
        self.assertTrue(review.allowed)
        self.assertEqual(review.passes, 3)
        candidate = json.loads(review.replacement)
        self.assertEqual(candidate["input"], query)
        self.assertEqual(candidate["instructions"], "Read GitHub with the active account.\n…\nUse the newest records first.")

    def test_new_finding_in_the_replacement_still_blocks_delivery(self):
        class ResidualDetector(FixtureDetector):
            def inspect(self, texts, **kwargs):
                result = super().inspect(texts, **kwargs)
                for text, matches in result.items():
                    if "…" in text:
                        matches.append(Match(text.index("…"), text.index("…") + 1, "secret"))
                return result

        review = self.review({"store": False, "input": "Reply to " + MAIL}, ResidualDetector())
        self.assertFalse(review.allowed)
        self.assertIsNone(review.replacement)
        self.assertGreater(review.counts["secret"], 0)
