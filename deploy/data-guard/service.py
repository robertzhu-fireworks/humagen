"""Mutual TLS and request timeouts are enforced by the serving process."""
import json
import os
from pathlib import Path
from tempfile import gettempdir

from chat import MAX_CHAT_TEXTS, chat_texts, unique
from policy import PolicyFile
from detector import Detector, MAX_BYTES, MAX_CHAT_TOKENS


def create_app():
    detector = Detector(os.environ["GUARD_MODEL_DIR"])
    detector.check_recall(Path(__file__).with_name("recall.json"))
    configured = json.loads(os.environ["GUARD_DESTINATIONS"])
    if not isinstance(configured, list) or not configured or not all(isinstance(d, str) and d for d in configured):
        raise ValueError("configure allowed destinations")
    destinations = frozenset(configured)
    policies = PolicyFile(os.environ["GUARD_POLICY_FILE"], destinations)

    def app(env, respond):
        def finish(status, decision=None):
            headers = [("Content-Length", "0"), ("Cache-Control", "no-store")]
            if decision:
                headers.append(("Humagen-Guard-Decision", decision))
            respond(status, headers)
            return []

        if env["REQUEST_METHOD"] != "POST" or env["PATH_INFO"] not in ("/v2/chat", "/v2/check") or env["QUERY_STRING"]:
            return finish("404 Not Found")
        if env.get("CONTENT_TYPE") != "application/json" or env.get("HTTP_TRANSFER_ENCODING"):
            return finish("400 Bad Request")
        try:
            length = int(env.get("CONTENT_LENGTH", ""))
            if not 0 < length <= 6 * MAX_BYTES + 4096:
                return finish("413 Payload Too Large")
            raw = env["wsgi.input"].read(length)
            if len(raw) != length:
                return finish("400 Bad Request")
            chat = env["PATH_INFO"] == "/v2/chat"
            req = json.loads(raw, object_pairs_hook=unique)
            if not isinstance(req, dict) or set(req) != {"destination", "scope", "document" if chat else "texts"}:
                return finish("400 Bad Request")
            dest = req["destination"]
            if not isinstance(dest, str) or dest not in destinations:
                return finish("403 Forbidden")
            policy = policies.get()
            rules = policy.rules(req["scope"])
            if rules is None or dest not in rules.public:
                return finish("403 Forbidden")
            texts = chat_texts(dest, req["document"]) if chat else req["texts"]
            counts = detector.check(texts, max_texts=MAX_CHAT_TEXTS, token_limit=MAX_CHAT_TOKENS) if chat else detector.check(texts)
            allowed = policy.decide(rules, dest, texts, counts)
            print(json.dumps({"destination": dest, "counts": dict(counts)}), flush=True)
            # A projected policy may change or disappear during detector inference.
            if not allowed or policies.get() is not policy:
                return finish("403 Forbidden")
            return finish("204 No Content", decision="chat-allow-v2" if chat else "allow-v2")
        except (ValueError, TypeError, UnicodeError, RecursionError):
            return finish("400 Bad Request")
        except Exception:
            # Dependencies can include request text in their exception messages.
            return finish("503 Service Unavailable")
    (Path(gettempdir()) / "guard-ready.pid").write_text(str(os.getpid()))
    return app
