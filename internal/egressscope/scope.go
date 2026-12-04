// Package egressscope carries the placement of the work that owns model input.
package egressscope

import "context"

type Scope struct {
	Tenant  string `json:"tenant"`
	Project string `json:"project"`
}

type key struct{}

type binding struct {
	scope   Scope
	current func(context.Context) Scope
}

// TrackRun pins the original placement and rechecks its owner before model egress.
func TrackRun(ctx context.Context, resolve func(context.Context) Scope) context.Context {
	return context.WithValue(ctx, key{}, binding{scope: resolve(ctx), current: resolve})
}

type indexOwnerKey struct{}

// WithIndexOwnerCheck installs the deployment's durable person lookup for index workers.
func WithIndexOwnerCheck(ctx context.Context, check func(context.Context, string, string) error) context.Context {
	return context.WithValue(ctx, indexOwnerKey{}, check)
}

// IndexBatch pins the batch to its stored placement. Both guard checks must still
// see the same source, and protected deployments require each recorded owner.
func IndexBatch(ctx context.Context, tenant, project string, current func() bool, owners ...string) (context.Context, bool) {
	scope := Scope{Tenant: tenant, Project: project}
	check, protected := ctx.Value(indexOwnerKey{}).(func(context.Context, string, string) error)
	resolve := func(ctx context.Context) Scope {
		if ctx.Err() != nil || !current() {
			return Scope{}
		}
		if protected {
			if check == nil || len(owners) == 0 {
				return Scope{}
			}
			for i, owner := range owners {
				if i > 0 && owner == owners[i-1] {
					continue
				}
				if owner == "" || check(ctx, tenant, owner) != nil {
					return Scope{}
				}
			}
		}
		return scope
	}
	return context.WithValue(ctx, key{}, binding{scope: scope, current: resolve}), tenant != "" && resolve(ctx) == scope
}

// Stored binds an embedding batch to its source namespace. An empty project
// denotes workspace data, which the guard can admit only to local hashing.
func Stored(ctx context.Context, tenant, project string) context.Context {
	return context.WithValue(ctx, key{}, binding{scope: Scope{Tenant: tenant, Project: project}})
}

func For(ctx context.Context) Scope {
	b, _ := ctx.Value(key{}).(binding)
	if b.current != nil && b.current(ctx) != b.scope {
		return Scope{}
	}
	return b.scope
}

// Query preserves the originating run's project only within its own tenant.
// A search without a project falls under the tenant's local-only rule.
func Query(ctx context.Context, tenant string) context.Context {
	b, bound := ctx.Value(key{}).(binding)
	if !bound {
		return Stored(ctx, tenant, "")
	}
	if b.scope.Tenant != tenant {
		return Stored(ctx, "", "")
	}
	return ctx
}
