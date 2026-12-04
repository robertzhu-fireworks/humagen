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
