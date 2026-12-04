// Package egressscope carries the placement of the work that owns model input.
package egressscope

import "context"

type Scope struct {
	Tenant  string `json:"tenant"`
	Project string `json:"project"`
}

type key struct{}

// Stored binds an embedding batch to its source namespace. An empty project
// denotes workspace data, which the guard can admit only to local hashing.
func Stored(ctx context.Context, tenant, project string) context.Context {
	return context.WithValue(ctx, key{}, Scope{Tenant: tenant, Project: project})
}

func For(ctx context.Context) Scope {
	scope, _ := ctx.Value(key{}).(Scope)
	return scope
}

// Query preserves the originating run's project only within its own tenant.
// A search without a project falls under the tenant's local-only rule.
func Query(ctx context.Context, tenant string) context.Context {
	s, bound := ctx.Value(key{}).(Scope)
	if !bound {
		return Stored(ctx, tenant, "")
	}
	if s.Tenant != tenant {
		return Stored(ctx, "", "")
	}
	return ctx
}
