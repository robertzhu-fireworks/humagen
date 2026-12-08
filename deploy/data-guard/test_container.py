"""Run the shipped guard behind mTLS with the chart's container restrictions."""
import http.client
import json
from pathlib import Path
import shutil
import ssl
import subprocess
import sys
import tempfile
import time

DESTINATION = "https://provider.example.invalid/v1/chat/completions"
ANTHROPIC_DESTINATION = "https://api.anthropic.com/v1/messages"
PUBLIC = "Clouds form when water vapor cools."
PRIVATE = "Send the draft to mira.chen@example.invalid."
SCOPE = {"tenant": "example", "project": "weather"}


def request(context, path, payload):
    conn = http.client.HTTPSConnection("127.0.0.1", 8443, context=context, timeout=30)
    try:
        conn.request("POST", path, json.dumps(payload), {"Content-Type": "application/json"})
        response = conn.getresponse()
        body = response.read()
        decision = response.getheader("Humagen-Guard-Decision")
        if decision == "chat-redacted-v3":
            assert response.getheader("Content-Type") == "application/json"
            return response.status, decision, json.loads(body)
        assert not body, "an unapproved response contained a body"
        return response.status, decision
    finally:
        conn.close()


def probe(outage):
    unsigned = ssl.create_default_context(cafile="/client/ca.crt")
    signed = ssl.create_default_context(cafile="/client/ca.crt")
    signed.load_cert_chain("/client/tls.crt", "/client/tls.key")
    payload = {"scope": SCOPE, "destination": DESTINATION, "texts": [PUBLIC]}
    if outage:
        assert request(signed, "/v2/check", payload) == (503, None)
        return
    assert request(signed, "/v2/check", payload) == (204, "allow-v2")
    try:
        request(unsigned, "/v2/check", payload)
    except (ssl.SSLError, ConnectionResetError, http.client.RemoteDisconnected):
        pass
    else:
        raise AssertionError("the TLS server accepted a caller without a certificate")
    for text, expected in [(PUBLIC, (204, "chat-allow-v2")), (PRIVATE, (403, None))]:
        doc = {"model": "example", "messages": [{"role": "user", "content": text}]}
        chat = {"destination": DESTINATION, "scope": SCOPE, "document": json.dumps(doc)}
        assert request(signed, "/v2/chat", chat) == expected
        doc["model"] = "claude-sonnet-5-5"
        chat.update(destination=ANTHROPIC_DESTINATION, document=json.dumps(doc))
        assert request(signed, "/v2/chat", chat) == expected
        if text == PRIVATE:
            status, decision, replacement = request(signed, "/v3/chat", chat)
            assert (status, decision) == (200, "chat-redacted-v3")
            assert replacement["model"] == doc["model"]
            message, = replacement["messages"]
            assert message["role"] == "user" and message["content"].startswith("Send the draft to ")
            assert "…" in message["content"] and "example.invalid" not in message["content"]
        else:
            assert request(signed, "/v3/chat", chat) == (204, "chat-allow-v3")
    assert request(signed, "/v2/check", dict(payload, texts=[PRIVATE])) == (403, None)


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True).strip()


def mount(src, target):
    return f"type=bind,src={src},dst={target},readonly"


def run(image, model):
    from test_server import make_certs

    # Under the checkout so Docker Desktop and Colima can share the test files.
    with tempfile.TemporaryDirectory(dir=Path.cwd()) as temp:
        root = Path(temp)
        make_certs(root)
        for name, stem in [("server", "server"), ("client", "tls")]:
            folder = root / name
            folder.mkdir(mode=0o755)
            for src, target in [("ca.crt", "ca.crt"), (stem + ".crt", "tls.crt"), (stem + ".key", "tls.key")]:
                shutil.copyfile(root / src, folder / target)
                (folder / target).chmod(0o444)
        (root / "policy").mkdir(mode=0o755)
        policy = root / "policy" / "policy.json"
        rule = {"public": [DESTINATION, ANTHROPIC_DESTINATION], "categories": {}}
        policy.write_text(json.dumps({"version": 2, "tenants": {"example": {
            "names": {}, "workspace": [], "projects": {"weather": rule}}}}))
        policy.chmod(0o444)
        model_mount = ["--mount", mount(model, "/model")] if model is not None else []
        guard = docker("run", "-d", "--network", "none", "--read-only", "--cap-drop", "ALL",
                       "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "4g",
                       "--tmpfs", "/tmp:rw,nosuid,nodev,noexec,size=32m,mode=1777",
                       *model_mount, "--mount", mount(root / "server", "/tls"),
                       "--mount", mount(policy.parent, "/policy"),
                       "-e", "GUARD_POLICY_FILE=/policy/policy.json", "-e", "GUARD_MODEL_DIR=/model",
                       "-e", "GUARD_DESTINATIONS=" + json.dumps([DESTINATION, ANTHROPIC_DESTINATION]), image)
        try:
            deadline = time.monotonic() + 120
            while subprocess.run(["docker", "exec", guard, "python", "-c",
                                  "import os; os.kill(int(open('/tmp/guard-ready.pid').read()), 0)"],
                                 capture_output=True).returncode:
                if docker("inspect", "-f", "{{.State.Running}}", guard) != "true" or time.monotonic() >= deadline:
                    state = docker("inspect", "-f", "{{.State.Status}} exit={{.State.ExitCode}} oom={{.State.OOMKilled}}", guard)
                    raise RuntimeError(f"guard readiness failed ({state}): {docker('logs', guard)}")
                time.sleep(1)
            client = ["run", "--rm", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
                   "--network", "container:" + guard, "--mount", mount(root / "client", "/client"),
                   "--mount", mount(Path(__file__).resolve(), "/probe.py"),
                   "--entrypoint", "python", image, "/probe.py"]
            docker(*client, "--client")
            policy.unlink()
            docker(*client, "--outage")
            stream = subprocess.run(["docker", "logs", guard], capture_output=True, text=True, check=True)
            logs = stream.stdout
            rows = [json.loads(line) for line in logs.splitlines()]
            expected_destinations = [
                DESTINATION, DESTINATION, ANTHROPIC_DESTINATION, ANTHROPIC_DESTINATION,
                DESTINATION, ANTHROPIC_DESTINATION, ANTHROPIC_DESTINATION, DESTINATION,
            ]
            assert [row["destination"] for row in rows] == expected_destinations
            assert all(set(row) == ({"counts", "destination", "review"} if i in (3, 6) else {"counts", "destination"})
                       for i, row in enumerate(rows))
            assert rows[3]["review"] == {"outcome": "allowed", "passes": 1, "omitted_tools": 0}
            assert rows[6]["review"]["outcome"] == "redacted"
            assert [bool(row["counts"].get("private_email")) for row in rows] == [False] * 4 + [True] * 4
            assert all("mira.chen" not in log and PUBLIC not in log for log in (logs, stream.stderr))
        finally:
            docker("rm", "-f", guard)


if __name__ == "__main__":
    if sys.argv[1:] in (["--client"], ["--outage"]):
        probe(sys.argv[1] == "--outage")
    else:
        run(sys.argv[1], Path(sys.argv[2]).resolve() if len(sys.argv) == 3 else None)
