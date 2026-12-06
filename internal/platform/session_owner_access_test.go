package platform_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/spec"
	"github.com/urmzd/humagen/pkg/threads"
)

func TestWorkspaceSessionAccessRequiresCreatorOrNamedGovernor(t *testing.T) {
	p := startWith(t, platform.Config{
		SessionAccess: map[string]*spec.SessionAccess{
			tenant: {Admins: []string{"approved", "member"}},
		},
	})
	field(t, p)
	ctx := t.Context()
	owner := auth.Principal{Tenant: tenant, Kind: auth.User, Subject: "creator", Roles: []auth.Role{auth.Operator}}
	root, err := p.StartSession(ctx, owner, platform.SessionInput{
		Project: "Field", Agent: "lead", Text: "Prepare the offline release notes",
	})
	if err != nil {
		t.Fatal(err)
	}
	var runID string
	for _, m := range root.Messages {
		if m.Run != nil {
			runID = m.Run.ID
			break
		}
	}
	if runID == "" {
		t.Fatal("no run started")
	}
	run := await(t, p, runID, runs.Completed)

	// Sharing and a visible project do not grant a session read.
	preview, err := p.PreviewPlacement(ctx, owner, root.ID, "Field", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.ShareThread(ctx, owner, root.ID, platform.ThreadShare{PlacementToken: preview.Token}); err != nil {
		t.Fatal(err)
	}
	approved := auth.Principal{Tenant: tenant, Kind: auth.User, Subject: "approved", Roles: []auth.Role{auth.Admin}}
	audits := 0
	approved.AuditRead = func(subject, _ string, thread string) bool {
		if subject == approved.Subject && thread == root.ID {
			audits++
		}
		return true
	}
	otherGovernor := approved
	otherGovernor.Subject = "unnamed"
	refused := approved
	refused.AuditRead = func(_, _, _ string) bool { return false }
	member := auth.Principal{Tenant: tenant, Kind: auth.User, Subject: "member", Roles: []auth.Role{auth.Operator}}
	machine := auth.Principal{Tenant: tenant, Kind: auth.Machine, Subject: approved.Subject, Scopes: []auth.Permission{auth.ProjectsGovern}}

	for _, tc := range []struct {
		name string
		who  auth.Principal
		sees bool
	}{
		{"creator", owner, true},
		{"approved governor", approved, true},
		{"governor without approval", otherGovernor, false},
		{"approved subject without governance", member, false},
		{"machine with matching subject", machine, false},
		{"approved governor whose audit failed", refused, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.ReadSession(ctx, tc.who, root.ID, "", "", false)
			if tc.sees && err != nil || !tc.sees && !errors.Is(err, threads.ErrNotFound) {
				t.Fatalf("read = %v, visible = %t", err, tc.sees)
			}
			if got := p.Seer(tc.who).Run(run); got != tc.sees {
				t.Fatalf("run visibility = %t, want %t", got, tc.sees)
			}
			if tc.name == "approved governor whose audit failed" {
				return // Audit failure can refuse the entire list.
			}
			rows, err := p.ListSessions(ctx, tc.who, "", "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			got := slices.ContainsFunc(rows, func(row platform.SessionSummary) bool { return row.ID == root.ID })
			if got != tc.sees {
				t.Fatalf("listed = %t, want %t", got, tc.sees)
			}
		})
	}
	if audits == 0 {
		t.Fatal("approved reads were not audited")
	}
	if p.Seer(approved).Ordinary().Session(root.ID) {
		t.Fatal("an agent inherited its user's exceptional access")
	}
}
