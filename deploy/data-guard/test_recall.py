"""Exercise the recall gate independently of the pinned detector's accuracy."""
from collections import Counter
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import Mock

from detector import Detector


class RecallGateTests(unittest.TestCase):
    def setUp(self):
        self.cases = json.loads(Path(__file__).with_name("recall.json").read_text())
        self.expected = {tuple(c["texts"]): c["category"] for c in self.cases}
        self.detector = Mock(spec=Detector)
        self.detector.check.side_effect = self.classifications
        self.detector.classify.return_value = Counter()

    def classifications(self, texts):
        category = self.expected.get(tuple(texts))
        return Counter([category]) if category is not None else Counter()

    def verify(self, cases):
        with TemporaryDirectory() as directory:
            path = Path(directory) / "recall.json"
            path.write_text(json.dumps(cases))
            Detector.check_recall(self.detector, path)

    def test_complete_corpus(self):
        self.verify(self.cases)

    def test_refuses_weakened_corpora(self):
        for name, cases in {
            "empty": [],
            "missing category": [c for c in self.cases if c["category"] != "private_date"],
            "one public control": [c for c in self.cases if c["category"] is not None] +
                                  [next(c for c in self.cases if c["category"] is None)],
            "repeated example": self.cases + self.cases[:1],
            "missing fragmented value": [c for c in self.cases if len(c["texts"]) == 1],
        }.items():
            with self.subTest(name=name), self.assertRaises(ValueError):
                self.verify(cases)

    def test_refuses_fragment_fixture_recognized_without_joining(self):
        self.detector.classify.return_value = Counter(c["category"] for c in self.cases if c["category"])
        with self.assertRaisesRegex(ValueError, "incomplete recall"):
            self.verify(self.cases)

    def test_refuses_wrong_label_and_false_positive(self):
        self.detector.check.side_effect = lambda texts: Counter(private_person=1)
        with self.assertRaisesRegex(RuntimeError, "recall gate failed"):
            self.verify(self.cases)
        self.detector.check.side_effect = lambda texts: self.classifications(texts) or Counter(secret=1)
        with self.assertRaisesRegex(RuntimeError, "public control failed"):
            self.verify(self.cases)


if __name__ == "__main__":
    unittest.main()
