package dataguard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"sync"
	"time"

	anthropic "github.com/anthropics/anthropic-sdk-go/config"
	openai "github.com/openai/openai-go/v3/auth"
	"github.com/urmzd/humagen-sdk/agent/provider/workload"
)

// WorkloadExchange binds the SDK's token exchanges to a declared identity.
// Only an assertion obtained from that identity's source can be sent.
type WorkloadExchange struct {
	source     workload.Source
	endpoint   string
	tokenField string
	fields     map[string]string
	beta       string

	mu      sync.Mutex
	pending map[[sha256.Size]byte]exchangePermit
}

type exchangePermit struct {
	uses    int
	expires time.Time
}

// NewWorkloadExchange binds authentication to the provider's own token
// endpoint, independent of the model's configured base URL.
func NewWorkloadExchange(kind string, id *workload.Identity) *WorkloadExchange {
	x := &WorkloadExchange{source: id.Source, pending: make(map[[sha256.Size]byte]exchangePermit)}
	switch kind {
	case "anthropic":
		x.endpoint = "https://api.anthropic.com" + anthropic.TokenEndpoint
		x.tokenField = "assertion"
		x.beta = anthropic.OAuthAPIBetaHeader + "," + anthropic.FederationBetaHeader
		x.fields = map[string]string{
			"grant_type":         anthropic.GrantTypeJWTBearer,
			"federation_rule_id": id.FederationRule,
			"organization_id":    id.Organization,
		}
		if id.ServiceAccount != "" {
			x.fields["service_account_id"] = id.ServiceAccount
		}
		if id.Workspace != "" {
			x.fields["workspace_id"] = id.Workspace
		}
	case "openai":
		x.endpoint = openai.TokenExchangeURL
		x.tokenField = "subject_token"
		tokenType := openai.JWTTokenType
		if id.Source.Kind() == workload.IDToken {
			tokenType = openai.IDTokenType
		}
		x.fields = map[string]string{
			"grant_type":           openai.TokenExchangeGrantType,
			"subject_token_type":   tokenType,
			"identity_provider_id": id.IdentityProvider,
			"service_account_id":   id.ServiceAccount,
		}
	default:
		return nil
	}
	return x
}

func (x *WorkloadExchange) Kind() workload.Kind { return x.source.Kind() }

// Token records a short-lived, single-use permit for the returned assertion.
// SDK refreshes can run with independent contexts. Only the digest is kept.
func (x *WorkloadExchange) Token(ctx context.Context) (string, error) {
	token, err := x.source.Token(ctx)
	if err != nil {
		return "", err
	}
	if len(token) == 0 || len(token) > 16*1024 {
		return "", errDenied
	}
	digest := sha256.Sum256([]byte(token))
	now := time.Now()
	x.mu.Lock()
	defer x.mu.Unlock()
	for key, permit := range x.pending {
		if !now.Before(permit.expires) {
			delete(x.pending, key)
		}
	}
	permit := x.pending[digest]
	const maxInFlight = 64
	if (permit.uses == 0 && len(x.pending) >= maxInFlight) || permit.uses >= maxInFlight {
		return "", errUnavailable
	}
	x.pending[digest] = exchangePermit{permit.uses + 1, now.Add(30 * time.Second)}
	return token, nil
}

func (x *WorkloadExchange) spend(token string) bool {
	digest := sha256.Sum256([]byte(token))
	x.mu.Lock()
	defer x.mu.Unlock()
	permit, ok := x.pending[digest]
	if !ok || !time.Now().Before(permit.expires) {
		delete(x.pending, digest)
		return false
	}
	if permit.uses == 1 {
		delete(x.pending, digest)
	} else {
		permit.uses--
		x.pending[digest] = permit
	}
	return true
}

func tokenExchangePath(u *url.URL) bool {
	return u.Path == anthropic.TokenEndpoint || u.Path == "/oauth/token"
}

// exchange forwards only the fixed OAuth fields and the SDK's source token.
// Rebuilding the request keeps model data, cookies and other headers out.
func (x *WorkloadExchange) exchange(r *http.Request, body []byte, next http.RoundTripper) (*http.Response, error) {
	if x == nil || r.URL.String() != x.endpoint {
		return nil, errDenied
	}
	var got map[string]string
	if json.Unmarshal(body, &got) != nil {
		return nil, errDenied
	}
	token := got[x.tokenField]
	fields := maps.Clone(x.fields)
	fields[x.tokenField] = token
	if token == "" || !maps.Equal(got, fields) || !x.spend(token) {
		return nil, errDenied
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return nil, errUnavailable
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, x.endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, errUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	if x.beta != "" {
		req.Header.Set("anthropic-beta", x.beta)
	}
	return next.RoundTrip(req)
}
