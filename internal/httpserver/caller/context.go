package caller

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/httpserver"
)

type ctxKey int

const (
	keyPrincipal ctxKey = iota
	keyPrincipalNote
	keyBastion
	keyKeptAnswer
)

// Stage is stage 6 of httpserver.Chain (R-ARCH-005), its Authenticate: it runs authenticate on every request and stores
// the caller it returns for PrincipalFrom. An error is answered with httpserver.RefuseCredential (a credential that is
// present but invalid gives 401); an accepted caller with a credential gets the replica header through
// httpserver.MarkAuthenticated. Without authenticate every caller is anonymous.
func Stage(authenticate func(*http.Request) (Principal, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := AnonymousPrincipal()
			if authenticate != nil {
				var err error
				if p, err = authenticate(r); err != nil {
					httpserver.RefuseCredential(w, r, err)
					return
				}
			}
			if !p.Anonymous {
				httpserver.MarkAuthenticated(w, r)
			}
			if note, ok := r.Context().Value(keyPrincipalNote).(func(Principal)); ok {
				note(p) // a stage before this one asked to learn who the caller is (WithPrincipalNote)
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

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

// WithKeptAnswer returns ctx marked as the context of a request whose answer the reader keeps until the next change, as the renderer of a
// Bastion's catalogue does (bastion.md R-BAS-104): a handler computes its answer now and takes none from a cache that keeps answers for a
// time, whose age would stay in the kept one (vulnerability-scanning.md Q-VULN-302).
func WithKeptAnswer(ctx context.Context) context.Context {
	return context.WithValue(ctx, keyKeptAnswer, true)
}

// KeptAnswer reports whether ctx carries the mark of WithKeptAnswer.
func KeptAnswer(ctx context.Context) bool {
	kept, _ := ctx.Value(keyKeptAnswer).(bool)
	return kept
}

// WithPrincipalNote returns ctx carrying f, which the authentication stage calls with the caller it accepted
// (the anonymous principal included). A stage that runs before authentication and answers or marks the
// response after it uses this to learn who the caller turned out to be (R-BAS-013); the request that did not
// pass authentication is never reported.
func WithPrincipalNote(ctx context.Context, f func(Principal)) context.Context {
	return context.WithValue(ctx, keyPrincipalNote, f)
}
