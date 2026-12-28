package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
)

// The member managedBy of what a provisioning pipeline marks (terraform-provider.md R-TFP-013): a project, a member, a repository, a
// project policy, a CI mapping and the installation's theme. Who marks is decided in markingWriter (authorize.go); what is marked is
// written by the services in the transaction of the write (internal/managed). These helpers read the marker for the answers: the read
// of one object asks the reader after the fact, the answer of an idempotent create asks in the create's transaction, which has not
// committed yet, and the answer of an update after its commit, where a failed read cannot undo the write and answers without it.

// managedOut renders a marker; nil for none.
func managedOut(m *managed.Marker) *gen.ManagedBy {
	if m == nil {
		return nil
	}
	return &gen.ManagedBy{Principal: m.Principal, LastWrite: m.LastWrite}
}

// markerOf reads the marker of the object for the read of it; a replica without the reader answers without the member.
func (s *Server) markerOf(ctx context.Context, o managed.Object) (*gen.ManagedBy, error) {
	if s.o.Managed == nil {
		return nil, nil
	}
	m, err := s.o.Managed.One(ctx, o)
	return managedOut(m), err
}

// markerAfterWrite reads the marker of the object for the answer of a committed update: a failed read is logged and answered
// without the member, and the next read shows it.
func (s *Server) markerAfterWrite(r *http.Request, o managed.Object) *gen.ManagedBy {
	m, err := s.markerOf(r.Context(), o)
	if err != nil {
		httpserver.Logger(r.Context()).Warn("managedBy: the marker of the written object could not be read; the answer goes without it",
			"kind", string(o.Kind), "error", err)
		return nil
	}
	return m
}

// policyMarkerAfterWrite is markerAfterWrite for a policy, whose representation is authz.Policy.
func (s *Server) policyMarkerAfterWrite(r *http.Request, id string) *managed.Marker {
	m := s.markerAfterWrite(r, managed.Policy(id))
	if m == nil {
		return nil
	}
	return &managed.Marker{Principal: m.Principal, LastWrite: m.LastWrite}
}

// markerInTx reads the marker of the object in the transaction of its create, for the create's answer.
func markerInTx(ctx context.Context, tx meta.Tx, o managed.Object) (*gen.ManagedBy, error) {
	m, err := managed.OneTx(ctx, tx, o)
	return managedOut(m), err
}
