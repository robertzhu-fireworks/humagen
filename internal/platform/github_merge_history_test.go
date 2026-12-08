package platform

import (
	"errors"
	"testing"

	"github.com/urmzd/humagen-sdk/orchestration/runtime"
	"github.com/urmzd/humagen/pkg/accounts"
	"github.com/urmzd/humagen/pkg/clients"
	"github.com/urmzd/humagen/pkg/threads"
)

func TestGitHubMergeHistoryUsesOnlyTheRequestersLinkInAPrivateConversation(t *testing.T) {
	const tenant = "acme"
	p := registryPlatform(t)
	t.Cleanup(func() { _ = p.Close() })
	if _, err := p.Clients.Create(tenant, clients.Client{
		ID: "app", Name: "Slack", Surface: clients.Slack, Identity: clients.Identity{Team: "T01"}, Enabled: true,
	}, clients.DefaultCaps(), p.now()); err != nil {
		t.Fatal(err)
	}
	for _, link := range []accounts.Account{
		{Surface: accounts.GitHub, ID: "41", Subject: "ana"},
		{Surface: accounts.GitHub, ID: "42", Subject: "ben"},
	} {
		if _, err := p.Accounts.Link(tenant, link); err != nil {
			t.Fatal(err)
		}
	}
	console := runtime.Request{Tenant: tenant, RunID: ownPrivateRun(t, p, tenant, "ana")}
	for _, tc := range []struct {
		channel string
		allowed bool
	}{
		{"D01", true},
		{"C01", false},
	} {
		thread := threads.Thread{Visibility: threads.Private, Participants: participantsNamed("ana"),
			Surface: &threads.Surface{Client: "app", Channel: tc.channel, TS: "1700000000.000100"}}
		req := runtime.Request{Tenant: tenant, RunID: recordRunIn(t, p, tenant, "lead", "ana", thread)}
		account, err := p.githubHistoryAccount(req)
		if tc.allowed && (err != nil || account.ID != "41") || !tc.allowed && !errors.Is(err, errNotAlone) {
			t.Fatalf("channel %s got %+v, %v", tc.channel, account, err)
		}
	}
	if account, err := p.githubHistoryAccount(console); err != nil || account.ID != "41" {
		t.Fatalf("private console got %+v, %v", account, err)
	}
	unlinked := runtime.Request{Tenant: tenant, RunID: ownPrivateRun(t, p, tenant, "cam")}
	if _, err := p.githubHistoryAccount(unlinked); !errors.Is(err, accounts.ErrNotFound) {
		t.Fatalf("unlinked user got %v", err)
	}
}
