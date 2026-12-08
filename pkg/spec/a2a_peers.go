package spec

import (
	"fmt"
	"net/netip"
	"net/url"
	"strings"

	"github.com/urmzd/humagen-sdk/netguard"
	"github.com/urmzd/humagen/pkg/credref"
	"github.com/urmzd/humagen/pkg/projects"
)

// A2APeer binds an outbound credential and address to one tenant, project
// and local agent. Only deployment configuration can define the binding.
type A2APeer struct {
	Tenant     string `json:"tenant"`
	Project    string `json:"project"`
	Agent      string `json:"agent"`
	Endpoint   string `json:"endpoint"`
	Credential Ref    `json:"credential"`
}

// CheckA2APeers validates outbound peers without resolving any credentials
// or sending any requests. A nil or empty map enables no peers.
func CheckA2APeers(peers map[string]A2APeer) error {
	if len(peers) > 32 {
		return fmt.Errorf("a2a_peers allows at most 32 peers")
	}
	for alias, peer := range peers {
		if len(alias) > 64 || !identifier.MatchString(alias) {
			return fmt.Errorf("a2a_peers requires a canonical alias up to 64 bytes")
		}
		if peer.Tenant == "" || len(peer.Tenant) > 256 || strings.TrimSpace(peer.Tenant) != peer.Tenant ||
			strings.ContainsAny(peer.Tenant, "\r\n\t\x00") || !projects.ValidName(peer.Project) ||
			strings.TrimSpace(peer.Project) != peer.Project || !identifier.MatchString(peer.Agent) {
			return fmt.Errorf("a2a_peers.%s requires a tenant, named project and canonical agent", alias)
		}
		if !validA2APeerEndpoint(peer.Endpoint) {
			return fmt.Errorf("a2a_peers.%s.endpoint requires a public HTTPS URL without credentials, query or fragment", alias)
		}
		if _, err := credref.Parse(peer.Credential.Ref); err != nil {
			return fmt.Errorf("a2a_peers.%s.credential requires a credential reference", alias)
		}
	}
	return nil
}

func validA2APeerEndpoint(endpoint string) bool {
	if len(endpoint) > 512 || strings.ContainsAny(endpoint, "#\\") {
		return false
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" ||
		u.ForceQuery || u.RawPath != "" || u.Opaque != "" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil {
		return netguard.PublicOnly(ip) == nil
	}
	hostname := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	return strings.Contains(hostname, ".") && !strings.HasSuffix(hostname, ".localhost") && !strings.HasSuffix(hostname, ".local")
}
