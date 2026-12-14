package v1

import (
	"context"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/clientcerts"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
)

// The named client certificates (repositories-and-proxy.md R-REPO-034): the list, a create and a delete under
// /api/v1/system/client-certificates, for settings:read and settings:write. The private key is uploaded in the PEM bundle, sealed at
// once, and never returned; the hosts it may be presented to are given with it (Q-REPO-593).

// clientCertificates returns the store, or the 503 of a replica without it.
func (s *Server) clientCertificates() (*clientcerts.Store, error) {
	if s.o.ClientCertificates == nil {
		return nil, unavailable("The client certificates")
	}
	return s.o.ClientCertificates, nil
}

func clientCertificateRep(in clientcerts.Certificate) gen.ClientCertificate {
	return gen.ClientCertificate{
		Name: in.Name, Subject: in.Subject, Issuer: in.Issuer, NotBefore: in.NotBefore, NotAfter: in.NotAfter,
		Fingerprint: in.Fingerprint, Hosts: in.Hosts, Repositories: in.Repositories, CreatedAt: in.CreatedAt,
	}
}

// ListClientCertificates implements GET /api/v1/system/client-certificates.
func (s *Server) ListClientCertificates(w http.ResponseWriter, r *http.Request) {
	st, err := s.clientCertificates()
	var list []clientcerts.Certificate
	if err == nil {
		list, err = st.List(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.ClientCertificateList{Items: make([]gen.ClientCertificate, len(list))}
	for i, c := range list {
		out.Items[i] = clientCertificateRep(c)
	}
	writeJSON(w, r, http.StatusOK, out)
}

// CreateClientCertificate implements POST /api/v1/system/client-certificates.
func (s *Server) CreateClientCertificate(w http.ResponseWriter, r *http.Request, _ gen.CreateClientCertificateParams) {
	st, err := s.clientCertificates()
	var body []byte
	if err == nil {
		body, err = ReadBody(w, r, MediaJSON, s.bodyLimit())
	}
	var in gen.ClientCertificateInput
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	if err == nil && in.Pem.Value == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The client certificate breaks one or more rules.",
			errs.WithFields(errs.FieldError{Pointer: "/pem/value", Code: "invalid_certificate", Detail: "is required: the PEM bundle of the chain and its key"}))
	}
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	if err == nil {
		// Idempotent with Idempotency-Key (R-API-014).
		input := clientcerts.Input{Name: in.Name, PEM: observability.Secret(*in.Pem.Value), Hosts: in.Hosts}
		actor := edge.ActorFrom(httpcaller.PrincipalFrom(r.Context()))
		base := httpserver.InfoFrom(r.Context()).BaseURL
		err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			created, err := st.CreateTx(ctx, tx, actor, input)
			if err != nil {
				return Outcome{}, err
			}
			return Outcome{
				Status: http.StatusCreated, Body: clientCertificateRep(created),
				Header: map[string]string{"Location": base + "/api/v1/system/client-certificates/" + url.PathEscape(created.Name)},
			}, nil
		}})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// DeleteClientCertificate implements DELETE /api/v1/system/client-certificates/{name}.
func (s *Server) DeleteClientCertificate(w http.ResponseWriter, r *http.Request, name string) {
	st, err := s.clientCertificates()
	if err == nil {
		err = st.Delete(r.Context(), edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), name)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
