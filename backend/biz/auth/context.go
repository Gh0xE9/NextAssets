package auth

import "context"

type userCtxKey struct{}

// WithUser attaches a platform user to a context for in-process API and MCP
// calls. It is never populated from an HTTP header.
func WithUser(ctx context.Context, u *User) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, userCtxKey{}, u)
}

// UserFromContext returns a user previously attached with WithUser.
func UserFromContext(ctx context.Context) *User {
	if ctx == nil {
		return nil
	}
	u, _ := ctx.Value(userCtxKey{}).(*User)
	return u
}
