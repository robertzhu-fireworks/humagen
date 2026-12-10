package platform

import (
	"fmt"
	"slices"
	"strings"

	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/projects"
)

// A project's member entry names who holds a role in it: everyone (*), the
// holders of a policy role (role:<name>), or one person by their subject,
// the key every entry is kept by. A person may be added as people know them
// as well: by handle (@ana, or ana), by email address, or by the name the
// directory has for them. ResolveMembers writes each such entry as the
// person's subject, so nobody has to know what an identity provider calls
// them. An entry that names nobody known is kept as it is written, as a
// subject of someone not yet seen.

// ResolveMembers is in with each new entry's person named by subject. An
// entry the project holds already (have) is kept as it is, so a list read
// and sent back changes nothing. A name two people go by is refused, naming
// how to tell them apart.
func (p *Platform) ResolveMembers(tenant string, have, in []projects.Entry) ([]projects.Entry, error) {
	if in == nil {
		return nil, nil
	}
	out := make([]projects.Entry, len(in))
	for i, e := range in {
		if !slices.ContainsFunc(have, func(h projects.Entry) bool { return h.Who == e.Who }) {
			who, err := p.memberSubject(tenant, e.Who)
			if err != nil {
				return nil, err
			}
			e.Who = who
		}
		out[i] = e
	}
	return out, nil
}

// memberSubject is the subject a new member entry names: everyone, a role
// and a known subject as they are; then a person by @handle, by email
// address, by name, or by a handle written without its @, in that order;
// else what was written, trimmed. A name comes before a bare handle, so a
// name two people go by is never taken for the one whose handle it is.
func (p *Platform) memberSubject(tenant, who string) (string, error) {
	who = strings.TrimSpace(who)
	if who == "" || who == projects.Everyone || strings.HasPrefix(who, projects.RolePrefix) || p.People == nil {
		return who, nil
	}
	if _, err := p.People.Get(tenant, who); err == nil {
		return who, nil
	}
	if handle, ok := strings.CutPrefix(who, "@"); ok {
		person, err := p.People.ByHandle(tenant, handle)
		if err != nil {
			return "", fmt.Errorf("%w: nobody in this workspace goes by @%s", projects.ErrInvalid, handle)
		}
		return person.Subject, nil
	}
	if strings.Contains(who, "@") {
		return p.subjectByEmail(tenant, who)
	}
	subject, named, err := p.subjectByName(tenant, who)
	if err != nil || named {
		return subject, err
	}
	if person, err := p.People.ByHandle(tenant, who); err == nil {
		return person.Subject, nil
	}
	return who, nil
}

// subjectByEmail is the person an email address names: the one whose subject
// it is, as a provider that signs people in by address keeps them, else the
// one the operator's email recipients give it to. An address nobody holds is
// kept as written, a subject of someone not yet seen.
func (p *Platform) subjectByEmail(tenant, address string) (string, error) {
	if person, err := p.People.Get(tenant, strings.ToLower(address)); err == nil {
		return person.Subject, nil
	}
	if p.cfg.Email == nil {
		return address, nil
	}
	var holders []string
	for subject, mailbox := range p.cfg.Email.Recipients[tenant] {
		if strings.EqualFold(strings.TrimSpace(mailbox), address) {
			holders = append(holders, subject)
		}
	}
	switch len(holders) {
	case 0:
		return address, nil
	case 1:
		return holders[0], nil
	}
	return "", fmt.Errorf("%w: %d people receive mail at that address: name one by their handle", projects.ErrInvalid, len(holders))
}

// subjectByName is the one person in the directory whose name is name,
// ignoring case: the name they chose for themselves or the one they signed
// in with, and whether anyone goes by it. It reads one page of the
// directory's search for it.
func (p *Platform) subjectByName(tenant, name string) (string, bool, error) {
	if len(name) > people.MaxQuery {
		return "", false, nil
	}
	found, _, err := p.People.List(tenant, people.Query{Q: name, Limit: people.MaxPage})
	if err != nil {
		return "", false, err
	}
	names := p.Names(tenant)
	var holders []people.Person
	for _, person := range found {
		if strings.EqualFold(person.Name, name) || strings.EqualFold(names.Of(person.Subject), name) {
			holders = append(holders, person)
		}
	}
	switch len(holders) {
	case 0:
		return "", false, nil
	case 1:
		return holders[0].Subject, true, nil
	}
	handles := make([]string, len(holders))
	for i, h := range holders {
		handles[i] = "@" + h.Handle
	}
	slices.Sort(handles)
	return "", true, fmt.Errorf("%w: %d people go by %q: name one by their handle, %s", projects.ErrInvalid, len(holders), name, strings.Join(handles, " or "))
}
