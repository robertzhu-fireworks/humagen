"""Classify bounded text locally. Return category counts without text or offsets."""
from collections import Counter
from pathlib import Path
import hashlib
import json
import re

import numpy as np
import onnxruntime as ort
from tokenizers import Tokenizer

# Official OpenAI Privacy Filter Q4 artifacts from revision
# 7ffa9a043d54d1be65afb281eddf0ffbe629385b. The volume must be read-only.
ARTIFACTS = {
    "model_q4.onnx": "8f7dee8b46d096f052b359375dfba5d983cc4d18c44a783bf548615c472f8dea",
    "model_q4.onnx_data": "f30998e28c71c5374cc7e8b7de8f0f83e981592c0c2d652d2ad4928454dbb496",
    "tokenizer.json": "0614fe83cadab421296e664e1f48f4261fa8fef6e03e63bb75c20f38e37d07d3",
}
LABELS = (
    "account_number", "private_address", "private_date", "private_email",
    "private_person", "private_phone", "private_url", "secret",
)
PATTERNS = {
    "payment_card": re.compile(r"(?<!\d)(?:\d[ -]?){12,18}\d(?!\d)"),
    "bank_number": re.compile(r"\b[A-Z]{2}\d{2}(?:[ ]?[A-Z0-9]){11,30}\b", re.I | re.ASCII),
    "id_number": re.compile(r"(?<!\d)\d{3}[- ]\d{2}[- ]\d{4}(?!\d)"),
    "secret": re.compile(r"-----BEGIN (?:[A-Z ]+ )?PRIVATE KEY-----|\b(?:AKIA|ASIA)[A-Z0-9]{16}\b|\b(?:sk-|gh[pousr]_|github_pat_|xox[baprs]-)[A-Za-z0-9_-]{10,}"),
}
MAX_TOKENS = 2048
MAX_CHAT_TOKENS = 12288
CHAT_OVERLAP = 256
MAX_BYTES = 65536
MAX_TEXTS = 64


class Detector:
    def __init__(self, model_dir):
        ort.disable_telemetry_events()
        root = Path(model_dir)
        for name, digest in ARTIFACTS.items():
            with (root / name).open("rb") as handle:
                if hashlib.file_digest(handle, "sha256").hexdigest() != digest:
                    raise ValueError("invalid detector artifact")
        self.tokenizer = Tokenizer.from_file(str(root / "tokenizer.json"))
        self.tokenizer.no_truncation()
        opts = ort.SessionOptions()
        opts.intra_op_num_threads = 2
        opts.inter_op_num_threads = 1
        opts.log_severity_level = 4
        self.model = ort.InferenceSession(
            str(root / "model_q4.onnx"), sess_options=opts, providers=["CPUExecutionProvider"]
        )

    def classify(self, text):
        return self._classify(text, MAX_TOKENS)

    def _classify(self, text, token_limit):
        if not isinstance(text, str) or len(text.encode("utf-8")) > MAX_BYTES:
            raise ValueError("input limit")
        ids = self.tokenizer.encode(text).ids
        if len(ids) > token_limit:
            raise ValueError("token limit")
        counts = Counter()
        for category, pattern in PATTERNS.items():
            counts[category] += sum(1 for _ in pattern.finditer(text))
        if not ids:
            return +counts
        if len(ids) <= MAX_TOKENS:
            counts.update(self._classify_tokens(ids))
        else:
            # A bounded input keeps the detector's memory use predictable.
            # Every token is checked, with shared context at each boundary.
            stride = MAX_TOKENS - 2 * CHAT_OVERLAP
            for start in range(0, len(ids), stride):
                counts.update(self._classify_tokens(ids[max(0, start - CHAT_OVERLAP):start + stride + CHAT_OVERLAP]))
        return +counts

    def _classify_tokens(self, ids):
        inputs = np.array([ids], dtype=np.int64)
        logits, = self.model.run(["logits"], {"input_ids": inputs, "attention_mask": np.ones_like(inputs)})
        if logits.shape != (1, len(ids), 33) or not np.isfinite(logits).all():
            raise ValueError("invalid detector output")
        # Any non-outside prediction blocks the complete batch, even an
        # isolated interior/end token. No span reconstruction releases text.
        counts = Counter()
        for label in logits[0].argmax(axis=-1):
            if label:
                counts[LABELS[(int(label) - 1) // 4]] += 1
        return counts

    def check(self, texts, *, max_texts=MAX_TEXTS, token_limit=MAX_TOKENS):
        if not isinstance(texts, list) or not 1 <= len(texts) <= max_texts:
            raise ValueError("batch limit")
        if any(not isinstance(text, str) for text in texts):
            raise ValueError("invalid text")
        if sum(len(text.encode("utf-8")) for text in texts) > MAX_BYTES:
            raise ValueError("batch limit")
        # The destination can join adjacent entries. Inspect both complete
        # forms and also each field without its surrounding context.
        combined = ["".join(texts), " ".join(texts)] if len(texts) > 1 else []
        found = Counter()
        for text, occurrences in Counter(combined + texts).items():
            for category, count in self._classify(text, token_limit).items():
                found[category] += count * occurrences
        return found

    def check_recall(self, path):
        cases = json.loads(Path(path).read_text())
        categories = {*LABELS, *PATTERNS, None}
        if not isinstance(cases, list):
            raise ValueError("invalid recall corpus")
        coverage = Counter()
        seen = set()
        split_sensitive = False
        for case in cases:
            if not isinstance(case, dict) or set(case) != {"texts", "category"}:
                raise ValueError("invalid recall case")
            category, texts = case["category"], case["texts"]
            if category not in categories or not isinstance(texts, list) or not texts:
                raise ValueError("invalid recall case")
            if any(not isinstance(text, str) or not text.strip() for text in texts):
                raise ValueError("invalid recall text")
            key = "".join(texts).strip().casefold()
            if key in seen:
                raise ValueError("duplicate recall input")
            seen.add(key)
            counts = self.check(texts)
            if category is None:
                if counts:
                    raise RuntimeError("public control failed")
            elif not counts[category]:
                raise RuntimeError("recall gate failed for " + category)
            elif len(texts) > 1 and all(not self.classify(text)[category] for text in texts):
                split_sensitive = True
            coverage[category] += 1
        if not split_sensitive or any(coverage[category] < 2 for category in categories):
            raise ValueError("incomplete recall coverage")
