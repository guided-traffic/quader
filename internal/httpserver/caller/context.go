package caller

import "context"

// PrincipalFrom returns the caller; anonymous outside the chain.
func PrincipalFrom(ctx context.Context) Principal {
	if p, ok := ctx.Value(keyPrincipal).(Principal); ok {
		return p
	}
	return AnonymousPrincipal()
}

// WithPrincipal stores the caller; the authentication stage and tests use it.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, keyPrincipal, p)
}

// WithBastion returns ctx carrying the principal ID of the Bastion registration whose distribution bounds every decision of the
// request (authorization.md R-AUTHZ-043): the recognition stage stores it for a forward, the Bastion's check for its caller, and the
// renderer of a Bastion's catalogue for its whole render. edge.SubjectOf reads it into the subject; nothing else does.
func WithBastion(ctx context.Context, bastionID string) context.Context {
	return context.WithValue(ctx, keyBastion, bastionID)
}

// BastionFrom returns the Bastion registration WithBastion stored, "" when none: the request is the main installation's own.
func BastionFrom(ctx context.Context) string {
	id, _ := ctx.Value(keyBastion).(string)
	return id
}

// WithPrincipalNote returns ctx carrying f, which the authentication stage calls with the caller it accepted
// (the anonymous principal included). A stage that runs before authentication and answers or marks the
// response after it uses this to learn who the caller turned out to be (R-BAS-013); the request that did not
// pass authentication is never reported.
func WithPrincipalNote(ctx context.Context, f func(Principal)) context.Context {
	return context.WithValue(ctx, keyPrincipalNote, f)
}
