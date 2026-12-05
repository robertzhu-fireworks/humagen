"""Prove a policy change observed during classification withholds the decision."""
from collections import Counter
from contextlib import redirect_stdout
import io
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

from service import create_app


class DecisionTests(unittest.TestCase):
    def test_policy_must_remain_current_through_inspection(self):
        with TemporaryDirectory() as directory:
            path = Path(directory) / "policy.json"
            open_policy = {"version": 2, "tenants": {"a": {
                "workspace": [], "names": {}, "projects": {"p": {"public": ["dest"], "categories": {}}}
            }}}
            env = {"GUARD_MODEL_DIR": directory, "GUARD_DESTINATIONS": '["dest"]', "GUARD_POLICY_FILE": str(path)}
            raw = json.dumps({"scope": {"tenant": "a", "project": "p"}, "destination": "dest", "texts": ["public"]}).encode()
            for change, expected in [("unchanged", "204"), ("replaced", "403"), ("removed", "503")]:
                with self.subTest(change=change), patch.dict("os.environ", env), patch("service.Detector") as detector, patch("service.gettempdir", return_value=directory):
                    path.write_text(json.dumps(open_policy))
                    app = create_app()

                    def inspect(texts):
                        if change == "replaced":
                            path.write_text('{"version":2,"tenants":{}}')
                        elif change == "removed":
                            path.unlink()
                        return Counter()

                    detector.return_value.check.side_effect = inspect
                    record = []
                    with redirect_stdout(io.StringIO()):
                        app({"REQUEST_METHOD": "POST", "PATH_INFO": "/v2/check", "QUERY_STRING": "",
                             "CONTENT_TYPE": "application/json", "CONTENT_LENGTH": str(len(raw)), "wsgi.input": io.BytesIO(raw)},
                            lambda status, headers: record.append((status[:3], dict(headers))))
                    status, headers = record[0]
                    self.assertEqual(status, expected)
                    self.assertEqual(headers.get("Humagen-Guard-Decision"), "allow-v2" if change == "unchanged" else None)


if __name__ == "__main__":
    unittest.main()
