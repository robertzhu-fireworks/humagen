"""Redact decoded text fields and rescan the exact replacement document."""
from collections import Counter, defaultdict
import json

from chat import JSONNumber, MAX_CHAT_TEXTS, TextField, chat_document
from detector import MAX_BYTES, MAX_CHAT_TOKENS, pattern_matches


def joined(views, separator):
    parts = []
    for view in views:
        if parts and separator:
            parts.append(separator)
        parts.extend(view)
    return tuple(parts)


def inspect(detector, texts, fragments, cache):
    detector.validate(texts, MAX_CHAT_TEXTS)
    views = [(text,) for text in texts]
    if len(texts) > 1:
        # The model inspects every field and a complete view with field boundaries.
        # Only concatenate text blocks without a boundary inside one message.
        views.append(joined(views, "\n"))
    for group in fragments.groups:
        views.extend((group, joined([(text,) for text in group], " ")))
    values = ["".join(parts) for parts in views]
    matches = detector.inspect(values, max_texts=2 * MAX_CHAT_TEXTS + 1, token_limit=MAX_CHAT_TOKENS, cache=cache)

    # Detect exact credential and identifier patterns split across arbitrary fields.
    # Tenant terms also keep the two complete concatenated forms below.
    if len(texts) > 1:
        for separator in ("", " "):
            parts = joined([(text,) for text in texts], separator)
            text = "".join(parts)
            views.append(parts)
            values.append(text)
            matches.setdefault(text, pattern_matches(text))
    counts = Counter()
    edits = defaultdict(list)
    private_key = False
    for value, parts in zip(values, views, strict=True):
        findings = matches[value]
        if not findings:
            continue
        counts.update(match.category for match in findings)
        private_key = private_key or any(match.category == "secret" and value.startswith("-----BEGIN ", match.start)
                                         for match in findings)
        offset = 0
        for part in parts:
            end = offset + len(part)
            if isinstance(part, TextField) and part.decoded is None:
                overlaps = [(max(match.start, offset) - offset, min(match.end, end) - offset)
                            for match in findings if match.start < end and match.end > offset]
                if overlaps:
                    edits[id(part)].extend(overlaps)
            offset = end
    # Preserve tenant and project checks across message fragments too.
    policy_values = texts + (["".join(fragments), " ".join(fragments)] if len(fragments) > 1 else [])
    return policy_values, counts, edits, private_key


def redact(text, edits):
    spans = []
    for start, end in sorted(edits):
        while start < end and text[start].isspace():
            start += 1
        while start < end and text[end - 1].isspace():
            end -= 1
        if start == end:
            continue
        # A token can be only part of an address, identifier, or credential.
        # Include the rest of the adjacent word before releasing any text.
        while start > 0 and not text[start - 1].isspace() and not text[start].isspace():
            start -= 1
        while end < len(text) and not text[end - 1].isspace() and not text[end].isspace():
            end += 1
        if spans and start <= spans[-1][1]:
            spans[-1] = (spans[-1][0], max(end, spans[-1][1]))
        else:
            spans.append((start, end))
    parts = []
    offset = 0
    for start, end in spans:
        parts.extend((text[offset:start], "…"))
        offset = end
    parts.append(text[offset:])
    return "".join(parts)


def rewrite(value, edits):
    # JSONNumber preserves the original numeric tokens, including tool args.
    if isinstance(value, JSONNumber):
        return str(value)
    if isinstance(value, dict):
        return "{" + ",".join(json.dumps(key) + ":" + rewrite(item, edits) for key, item in value.items()) + "}"
    if isinstance(value, list):
        return "[" + ",".join(rewrite(item, edits) for item in value) + "]"
    if isinstance(value, TextField):
        if value.decoded is not None:
            value = rewrite(value.decoded, edits)
        elif edits.get(id(value)):
            value = redact(value, edits[id(value)])
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"))


def review_chat(detector, policy, rules, destination, document):
    if not isinstance(document, str) or len(document.encode("utf-8")) > MAX_BYTES:
        raise ValueError("chat document limit")
    cache = {}
    candidate = document
    audit = Counter()
    # Bound the work even if a new match appears next to a redaction marker.
    for attempt in range(3):
        root, texts, fragments = chat_document(destination, candidate)
        values, counts, edits, private_key = inspect(detector, texts, fragments, cache)
        audit.update(counts)
        policy_counts = Counter()
        allowed = policy.decide(rules, destination, values, policy_counts)
        audit.update(policy_counts)
        # A key header alone cannot tell us where all of its material ends.
        if not allowed or private_key:
            return False, None, audit
        if not counts:
            return True, candidate if attempt else None, audit
        if not edits or attempt == 2:
            break
        replacement = rewrite(root, edits)
        if replacement == candidate or len(replacement.encode("utf-8")) > MAX_BYTES:
            break
        candidate = replacement
    return False, None, audit
