package edge

import (
	"example.test/fix/internal/authz"
	"example.test/fix/internal/config"
)

// OnEndpoint hands out a subject of an endpoint the request did not come on.
func OnEndpoint(s authz.Subject, e config.ResolvedEndpoint) authz.Subject {
	s.Endpoint = e.Name
	return s
}

// Access holds the subject of a request.
type Access struct{ sub authz.Subject }

// On is the same by a method and a pointer.
func (a *Access) On(e *config.ResolvedEndpoint) (authz.Subject, error) {
	return OnEndpoint(a.sub, *e), nil
}

// ReadableThrough answers the question itself, and inside builds the subject for it: neither hands one out.
func (a *Access) ReadableThrough(e config.ResolvedEndpoint) bool {
	return authz.Decider{}.Decide(inside(a.sub, e))
}

func inside(s authz.Subject, e config.ResolvedEndpoint) authz.Subject {
	s.Endpoint = e.Name
	return s
}
