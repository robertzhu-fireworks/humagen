package platform

import (
	"context"
	"errors"

	"github.com/urmzd/humagen/internal/legacy"
	"github.com/urmzd/humagen/internal/wire"
)

// Platform roles (RFC 0019). The approval agent, the skill runner and the
// housekeeper are agents the platform runs for jobs of its own: deciding
// held tool calls in Auto sessions, running a skill another agent loads, and
// housekeeping. None of them takes work: a schedule, a handoff, a client's
// default and a GitHub rule refuse one, and the console's pickers leave them
// out by the job GET /api/agents marks on each agent.
//
// A role is known by its name. A workspace whose own agent held the
// housekeeper's name before the platform shipped one keeps that agent
// (EnsureBuiltins), and it is held to the role's rules all the same.

// An agent's job, as the agents list marks it.
const (
	// JobCoordinator is the entry agent, the one coordinator.
	JobCoordinator = "coordinator"
	// JobApproval is the approval agent.
	JobApproval = "approval"
	// JobHousekeeper is the housekeeper.
	JobHousekeeper = "housekeeper"
	// JobSkillRunner is the skill runner.
	JobSkillRunner = "skill_runner"
	// JobSpecialist is an agent of one of the store's packages.
	JobSpecialist = "specialist"
	// JobCustom is an agent the workspace made.
	JobCustom = "custom"
)

// ErrPlatformRole reports a platform role named where an agent is given
// work. Its message says which role and why, in plain words.
var ErrPlatformRole = errors.New("platform: a platform role takes no work")

// platformRoleError is a refusal of one platform role, worded for a person.
type platformRoleError struct{ agent, does string }

func (e platformRoleError) Error() string {
	return "@" + e.agent + " " + e.does + " and takes no other work. Choose another agent."
}

func (e platformRoleError) Is(target error) bool { return target == ErrPlatformRole }

// platformRoles are the platform roles by name: their job, and what each
// does in a person's words.
var platformRoles = map[string]struct{ job, does string }{
	BuiltinApprover:    {JobApproval, "decides tool calls in sessions set to Auto"},
	BuiltinSkillRunner: {JobSkillRunner, "runs only the skills other agents load"},
	BuiltinHousekeeper: {JobHousekeeper, "does the workspace's housekeeping"},
}

// PlatformRole reports whether agent is a platform role, and its job.
func PlatformRole(agent string) (job string, ok bool) {
	r, ok := platformRoles[legacy.BuiltinAgent(wire.NormalizeName(agent))]
	return r.job, ok
}

// RefusePlatformRole is ErrPlatformRole for an agent that is a platform
// role, and nil for any other.
func RefusePlatformRole(agent string) error {
	name := legacy.BuiltinAgent(wire.NormalizeName(agent))
	if r, ok := platformRoles[name]; ok {
		return platformRoleError{agent: name, does: r.does}
	}
	return nil
}

// AgentJobs is each listed agent's job: the platform's own entry agent
// coordinates, a platform role's name is its role, an agent of a store
// package the platform wrote first is a specialist, and every other is the
// workspace's own. Telling a store agent a person changed from one of the
// workspace's own reads its first revision, so a list reads at most one
// more record for each customized store agent.
func (p *Platform) AgentJobs(ctx context.Context, tenant string, revs []wire.Revision) map[string]string {
	out := make(map[string]string, len(revs))
	for _, r := range revs {
		name := r.Spec.Name
		switch job, role := PlatformRole(name); {
		case name == p.cfg.EntryAgent && p.isEntry(r):
			out[name] = JobCoordinator
		case role:
			out[name] = job
		case p.isStoreAgent(name) && p.checkBuiltinOwner(ctx, tenant, r) == nil:
			out[name] = JobSpecialist
		default:
			out[name] = JobCustom
		}
	}
	return out
}

// isStoreAgent reports whether name is one of the store's agents.
func (p *Platform) isStoreAgent(name string) bool {
	_, ok := p.storeMember(legacy.BuiltinAgent(name))
	return ok
}
