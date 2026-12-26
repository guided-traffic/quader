package testformat

import (
	"context"
	"io"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// NamesCaller gives the format a route that answers a signed-in caller with its own name and refuses the anonymous one.
const NamesCaller Option = "names-caller"

// The defects of that route, each of which fails check 38 (R-BAS-013).
const (
	// WhoamiComputed gives it the kind Computed: a Bastion would serve one caller's name to the next.
	WhoamiComputed Defect = "whoami-computed"
	// WhoamiPublic lets an HTTP cache on the way store it.
	WhoamiPublic Defect = "whoami-public"
)

// whoamiRoute is the route of NamesCaller.
func (f Format) whoamiRoute() formats.Route {
	kind := formats.Volatile
	if f.has(string(WhoamiComputed)) {
		kind = formats.Computed
	}
	return formats.Route{
		Name: "tf.whoami", Method: http.MethodGet, Template: "/-/whoami", Examples: []string{"-/whoami"},
		Action: formats.ActionRead, Kind: kind, Match: exact("-", "whoami"), Handler: f.whoami,
	}
}

func (f Format) whoami(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Subject.Anonymous {
		return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "Sign in.")
	}
	cache := "no-store"
	if f.has(string(WhoamiPublic)) {
		cache = "public, max-age=60"
	}
	w.Header().Set("Cache-Control", cache)
	_, err := io.WriteString(w, rq.Subject.Name)
	return err
}
