"""Mutual TLS and request timeouts are enforced by the serving process."""
import json
import os
from pathlib import Path
from tempfile import gettempdir

from detector import Detector, MAX_BYTES


def create_app():
    detector = Detector(os.environ["GUARD_MODEL_DIR"])
    detector.check_recall(Path(__file__).with_name("recall.json"))
    configured = json.loads(os.environ["GUARD_DESTINATIONS"])
    if not isinstance(configured, list) or not configured or not all(isinstance(d, str) and d for d in configured):
        raise ValueError("configure allowed destinations")
    destinations = frozenset(configured)

    def app(env, respond):
        def finish(status, allowed=False):
            headers = [("Content-Length", "0"), ("Cache-Control", "no-store")]
            if allowed:
                headers.append(("Humagen-Guard-Decision", "allow-v1"))
            respond(status, headers)
            return []

        if env["REQUEST_METHOD"] != "POST" or env["PATH_INFO"] != "/v1/check" or env["QUERY_STRING"]:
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
            req = json.loads(raw)
            if not isinstance(req, dict) or set(req) != {"destination", "texts"}:
                return finish("400 Bad Request")
            dest = req["destination"]
            if not isinstance(dest, str) or dest not in destinations:
                return finish("403 Forbidden")
            counts = detector.check(req["texts"])
            print(json.dumps({"destination": dest, "counts": dict(counts)}), flush=True)
            if counts:
                return finish("403 Forbidden")
            return finish("204 No Content", allowed=True)
        except (ValueError, TypeError, UnicodeError, RecursionError):
            return finish("400 Bad Request")
        except Exception:
            # Dependencies can include request text in their exception messages.
            return finish("503 Service Unavailable")
    (Path(gettempdir()) / "guard-ready.pid").write_text(str(os.getpid()))
    return app
