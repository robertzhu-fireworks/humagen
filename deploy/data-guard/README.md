# Embedding data guard

The API and workers send each embedding batch to an isolated CPU detector over mutual TLS. The guard checks the deployment's destination allow-list and blocks the full batch when it detects private text. A missing decision stops the provider call. Knowledge and catalog search can still use their lexical indexes.

The guard uses OpenAI Privacy Filter Q4 and pattern checks. It verifies the model files and runs the synthetic recall cases before accepting traffic. The model runs entirely inside the pod. Each audit record contains the configured destination and category counts. Counts include token labels and pattern matches. They do not measure unique people or entities.

## Prepare the deployment

1. Build the image with `docker build -t <registry>/humagen-data-guard:<tag> deploy/data-guard`.
2. Populate a read-only model volume with the three files below. Store each file at the root of the volume using its basename. The detector checks SHA-256 against the constants in `detector.py`.
3. Issue the server certificate for the guard Service DNS name. Create separate server and client TLS Secrets. Each Secret contains `tls.crt`, `tls.key`, and `ca.crt`. The server trusts only the workload client CA. The workloads trust only the guard server CA. Restart pods after rotating identities.
4. Configure the chart values below. Set the image to the published digest. Use exact provider destinations. The OpenAI-compatible embedder uses its full embeddings URL. Vertex uses its configured API base URL. The local hashing embedder uses `local:hashing`.
5. Enforce Kubernetes NetworkPolicy in the cluster. The chart permits ingress from this release's API and workers. The guard has no outbound network access or mounted service account token.

| Model artifact | Pinned source |
| --- | --- |
| Tokenizer | [tokenizer.json](https://huggingface.co/openai/privacy-filter/resolve/7ffa9a043d54d1be65afb281eddf0ffbe629385b/tokenizer.json) |
| CPU graph | [model_q4.onnx](https://huggingface.co/openai/privacy-filter/resolve/7ffa9a043d54d1be65afb281eddf0ffbe629385b/onnx/model_q4.onnx) |
| Weights | [model_q4.onnx_data](https://huggingface.co/openai/privacy-filter/resolve/7ffa9a043d54d1be65afb281eddf0ffbe629385b/onnx/model_q4.onnx_data) |

```yaml
dataGuard:
  enabled: true
  image: "<registry>/humagen-data-guard@sha256:<digest>"
  modelClaim: privacy-filter
  serverTLSSecret: guard-server
  clientTLSSecret: guard-client
  destinations:
    - https://api.openai.com/v1/embeddings
```

The chart passes `-require-embedding-guard` to the API and workers. Older binaries refuse that flag at startup.

The client requires a guard for every configured embedder under IAP, OIDC, or Okta. Other sign-in modes can enable it with the same two variables the chart sets, `HUMAGEN_DATA_GUARD_URL` and `HUMAGEN_DATA_GUARD_TLS`. A separate embedding model identifier forces guarded indexes to be rebuilt.

## Verify with the actual detector

```sh
python3.12 -m venv /tmp/humagen-guard
/tmp/humagen-guard/bin/pip install --only-binary=:all: --require-hashes -r deploy/data-guard/requirements.txt
HUMAGEN_TEST_GUARD_PYTHON=/tmp/humagen-guard/bin/python \
HUMAGEN_TEST_GUARD_MODEL=/path/to/model \
go test -race -count=1 ./internal/dataguard
```

The test exercises the provider call, the pinned model, mutual TLS, audit output, and a guard outage. The synthetic recall set covers selected examples. Production claims about missed PII require a representative labeled evaluation. Chat, speech, project policies, and creator-only cryptography still need integration. The application and detector currently see raw embedding inputs in memory.
