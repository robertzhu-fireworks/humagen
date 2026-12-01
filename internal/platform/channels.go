package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/clients"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/threads"
)

// A project's channels and its experts. The project store keeps them and
// their history; the platform checks what the store cannot: that a default
// can answer where it is written.

// ChannelInput is a new channel.
type ChannelInput struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Purpose string `json:"purpose,omitempty"`
	// Default answers untagged messages in the channel: an agent available
	// in the project, or auto. "" inherits from the project.
	Default string `json:"default,omitempty"`
	// Slack binds the channel to a Slack channel of a Slack client in the
	// workspace, whose bot is already in it.
	Slack *projects.SlackBinding `json:"slack,omitempty"`
	// Members restricts the channel to those it names (projects.Channel):
	// absent or null inherits the project's audience, [] closes it.
	Members *[]string `json:"members,omitempty"`
}

// ChannelUpdate changes a channel's title, purpose and default, as a whole:
// a field left empty is cleared. Version is the one read; general reads 0
// until it is first written.
type ChannelUpdate struct {
	Version int                    `json:"version"`
	Title   string                 `json:"title"`
	Purpose string                 `json:"purpose"`
	Default string                 `json:"default"`
	Slack   *projects.SlackBinding `json:"slack"`
	// Members, unlike the rest, is kept when it is left out: null restores
	// the project's audience, [] closes the channel, and a list restricts
	// it to those it names.
	Members MembersChange `json:"members"`
}

// MembersChange is what an update says of a channel's members: nothing
// (Set false), or the members it is to have, nil to inherit.
type MembersChange struct {
	Set   bool
	Value *[]string
}

// UnmarshalJSON reads null as inheriting and a list as the members.
func (m *MembersChange) UnmarshalJSON(raw []byte) error {
	m.Set = true
	if string(raw) == "null" {
		m.Value = nil
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return fmt.Errorf("%w: members is a list of people and roles, or null", projects.ErrInvalid)
	}
	if list == nil {
		list = []string{}
	}
	m.Value = &list
	return nil
}

// Experts is the experts a project lists, at a version.
type Experts struct {
	Version int               `json:"version"`
	Experts []projects.Expert `json:"experts"`
}

// Channels returns a project's channels, general first. "~" is the root.
func (p *Platform) Channels(tenant, project string) ([]projects.Channel, error) {
	return p.Projects.Channels(tenant, projects.NameOf(project))
}

// CreateChannel adds a channel to a project.
func (p *Platform) CreateChannel(ctx context.Context, tenant, project string, w projects.Writer, in ChannelInput) (projects.Channel, error) {
	return p.createChannel(ctx, tenant, project, w, in, nil, nil)
}

// CreateChannelAs is CreateChannel as who writes it: a default naming an agent
// they may not read is refused as one that does not exist.
func (p *Platform) CreateChannelAs(ctx context.Context, who auth.Principal, project string, w projects.Writer, in ChannelInput) (projects.Channel, error) {
	return p.createChannel(ctx, who.Tenant, project, w, in, p.Seer(who).Agent, p.writerAdmitted(who))
}

// writerAdmitted reports whether a channel as written admits its writer:
// one who restricts a channel lists themselves, by subject or a role they
// hold, unless they hold projects:govern, the way back into a closed one.
func (p *Platform) writerAdmitted(who auth.Principal) func(projects.Channel) error {
	r := ReaderOf(who)
	return func(c projects.Channel) error {
		if r.Govern && r.Subject != "" || c.Admits(r) {
			return nil
		}
		return fmt.Errorf("%w: you would not read #%s: list yourself, or a role you hold, among its members", projects.ErrInvalid, c.Name)
	}
}

func (p *Platform) createChannel(ctx context.Context, tenant, project string, w projects.Writer, in ChannelInput, sees func(string) bool, admitted func(projects.Channel) error) (projects.Channel, error) {
	project = projects.NameOf(project)
	if !p.HasProject(tenant, project) {
		return projects.Channel{}, projects.ErrNotFound
	}
	if in.Members != nil && admitted != nil {
		if err := admitted(projects.Channel{Name: in.Name, Members: in.Members}); err != nil {
			return projects.Channel{}, err
		}
	}
	if err := p.checkDefault(ctx, tenant, project, in.Default, sees); err != nil {
		return projects.Channel{}, err
	}
	if err := p.checkBinding(tenant, in.Slack); err != nil {
		return projects.Channel{}, err
	}
	return p.Projects.CreateChannel(tenant, projects.Channel{
		Project: project, Name: in.Name, Title: strings.TrimSpace(in.Title), Purpose: strings.TrimSpace(in.Purpose), Default: in.Default, Slack: in.Slack, Members: in.Members,
	}, w, p.now())
}

// UpdateChannel changes a channel's title, purpose and default.
func (p *Platform) UpdateChannel(ctx context.Context, tenant, project, name string, w projects.Writer, in ChannelUpdate) (projects.Channel, error) {
	return p.updateChannel(ctx, tenant, project, name, w, in, nil, nil, nil)
}

// UpdateChannelAs is UpdateChannel as who writes it: a default naming an
// agent they may not read is refused as one that does not exist, and one
// they were not shown (Seer.Channel) is kept when they name none.
func (p *Platform) UpdateChannelAs(ctx context.Context, who auth.Principal, project, name string, w projects.Writer, in ChannelUpdate) (projects.Channel, error) {
	seer := p.Seer(who)
	// Whether who hosts its client is read now, not under the store's lock.
	if cur, err := p.Projects.Channel(who.Tenant, projects.NameOf(project), name); err == nil {
		// A channel its writer may not see is one that does not exist.
		if !seer.ChannelVisible(cur) {
			return projects.Channel{}, projects.ChannelNotFound(projects.NameOf(project), name)
		}
		seer.Channel(cur)
	}
	if in.Slack != nil {
		seer.hosting(in.Slack.Client)
	}
	return p.updateChannel(ctx, who.Tenant, project, name, w, in, seer.Agent, func(c projects.Channel) bool {
		return seer.Channel(c).Default != c.Default
	}, p.writerAdmitted(who))
}

// hidden, when set, reports whether a channel's default was not shown to its
// writer: an update that names none keeps it. It is asked of the channel as
// it is under the store's lock.
func (p *Platform) updateChannel(ctx context.Context, tenant, project, name string, w projects.Writer, in ChannelUpdate, sees func(string) bool, hidden func(projects.Channel) bool, admitted func(projects.Channel) error) (projects.Channel, error) {
	project = projects.NameOf(project)
	if !p.HasProject(tenant, project) {
		return projects.Channel{}, projects.ErrNotFound
	}
	if in.Members.Set && in.Members.Value != nil {
		if err := p.MayRestrict(tenant, project, name); err != nil {
			return projects.Channel{}, err
		}
	}
	if err := p.checkDefault(ctx, tenant, project, in.Default, sees); err != nil {
		return projects.Channel{}, err
	}
	if err := p.checkBinding(tenant, in.Slack); err != nil {
		return projects.Channel{}, err
	}
	return p.Projects.UpdateChannel(tenant, project, name, in.Version, w, p.now(), func(c *projects.Channel) error {
		keep := in.Default == "" && hidden != nil && hidden(*c)
		c.Title, c.Purpose, c.Slack = strings.TrimSpace(in.Title), strings.TrimSpace(in.Purpose), in.Slack
		if !keep {
			c.Default = in.Default
		}
		if in.Members.Set {
			c.Members = in.Members.Value
			// An owner does not write themselves out of a channel; a
			// governor may, and closes it ([]) the same way.
			if admitted != nil {
				if err := admitted(*c); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// MayRestrict refuses to restrict a channel whose content Slack's own
// members read, which Humagen cannot confine: one that is a Slack client's
// home, or that holds a thread a surface filed, kept even after it was
// unbound (ErrInUse). A binding is refused by the channel's own check.
func (p *Platform) MayRestrict(tenant, project, name string) error {
	if name == projects.General {
		return nil
	}
	cs, err := p.Clients.List(tenant)
	if err != nil {
		return err
	}
	for _, c := range cs {
		if c.Home != nil && projects.NameOf(c.Home.Project) == project && c.Home.Channel == name {
			return fmt.Errorf("%w: #%s is a client's home, where Slack's own members read what it files; move the home first", projects.ErrInUse, name)
		}
	}
	held, err := p.Threads.Records(tenant, func(th threads.Thread) bool {
		return th.Project == project && th.Channel == name && th.Surface != nil
	})
	if err != nil {
		return err
	}
	if len(held) > 0 {
		return fmt.Errorf("%w: #%s holds threads from Slack or GitHub, whose own members read them; restrict a new channel instead", projects.ErrInUse, name)
	}
	return nil
}

// MayBind holds a change to a channel's Slack binding to the client's side:
// which of a Slack client's channels a project answers in is decided by
// those who administer the client (clients:write), as binding one files
// every new thread there in the project. Keeping a channel's binding as it
// is, or removing it, takes nothing more than the route does. channel is ""
// for a new channel.
func (p *Platform) MayBind(who auth.Principal, project, channel string, b *projects.SlackBinding) error {
	if b == nil || who.Can(auth.ClientsWrite) {
		return nil
	}
	if channel != "" {
		if cur, err := p.Projects.Channel(who.Tenant, projects.NameOf(project), channel); err == nil && cur.Slack != nil && cur.Slack.Equal(*b) {
			return nil
		}
	}
	return fmt.Errorf("%w: binding a Slack channel takes clients:write, as every new thread there is filed in this project", ErrForbidden)
}

// checkBinding checks that a binding names a Slack client of the workspace.
// Whether its bot is in the Slack channel is Slack's to say: the platform
// never widens what the app may read.
func (p *Platform) checkBinding(tenant string, b *projects.SlackBinding) error {
	if b == nil {
		return nil
	}
	c, err := p.Clients.Get(tenant, b.Client)
	if err != nil {
		return fmt.Errorf("%w: no client %q in this workspace", projects.ErrInvalid, b.Client)
	}
	if c.Surface != clients.Slack {
		return fmt.Errorf("%w: %s is a %s client; a channel is bound only to Slack", projects.ErrInvalid, c.ID, c.Surface)
	}
	return nil
}

// Bindings returns the Slack channels a client is bound to. Another
// workspace's client has none here.
func (p *Platform) Bindings(tenant, client string) ([]projects.Binding, error) {
	if _, err := p.Clients.Get(tenant, client); err != nil {
		return nil, err
	}
	return p.Projects.Bindings(tenant, client)
}

// ArchiveChannel archives a channel: it and its threads stay, and it takes
// no new threads. General is never archived.
func (p *Platform) ArchiveChannel(tenant, project, name string, w projects.Writer) (projects.Channel, error) {
	return p.Projects.ArchiveChannel(tenant, projects.NameOf(project), name, w, p.now())
}

// ArchiveChannelAs is ArchiveChannel as who asks it: a restricted channel
// they are not in answers as one that does not exist.
func (p *Platform) ArchiveChannelAs(who auth.Principal, project, name string, w projects.Writer) (projects.Channel, error) {
	if cur, err := p.Projects.Channel(who.Tenant, projects.NameOf(project), name); err == nil && !p.Seer(who).ChannelVisible(cur) {
		return projects.Channel{}, projects.ChannelNotFound(projects.NameOf(project), name)
	}
	return p.ArchiveChannel(who.Tenant, project, name, w)
}

// ProjectExperts returns the experts a project lists.
func (p *Platform) ProjectExperts(tenant, project string) (Experts, error) {
	pr, err := p.Projects.Get(tenant, projects.NameOf(project))
	if err != nil {
		return Experts{}, err
	}
	if pr.Experts == nil {
		pr.Experts = []projects.Expert{}
	}
	return Experts{Version: pr.Version, Experts: pr.Experts}, nil
}

// SetProjectExperts replaces the experts a project lists.
func (p *Platform) SetProjectExperts(tenant, project string, w projects.Writer, in Experts) (Experts, error) {
	pr, err := p.Projects.SetExperts(tenant, projects.NameOf(project), in.Version, in.Experts, w, p.now())
	if err != nil {
		return Experts{}, err
	}
	return Experts{Version: pr.Version, Experts: pr.Experts}, nil
}
