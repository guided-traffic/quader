package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outboundproxies"
	"github.com/guided-traffic/quader/internal/repository"
)

// The named outbound proxies (repositories-and-proxy.md R-REPO-037): the list, a create, a read, a merge patch and a delete under
// /api/v1/system/outbound-proxies, for settings:read and settings:write. A password is written as a value, sealed at once, or a
// reference, and read as {"set": true} or the reference; no answer carries its value.

// outboundProxies returns the store, or the 503 of a replica without it.
func (s *Server) outboundProxies() (*outboundproxies.Store, error) {
	if s.o.OutboundProxies == nil {
		return nil, unavailable("The outbound proxies")
	}
	return s.o.OutboundProxies, nil
}

func outboundProxyRep(in outboundproxies.Proxy) gen.OutboundProxy {
	out := gen.OutboundProxy{
		Name: in.Name, ProxyUrl: in.URL, Username: in.Username, BypassHosts: in.Bypass, Repositories: in.Repositories,
		Revision: in.Revision, CreatedAt: in.CreatedAt, UpdatedAt: in.UpdatedAt,
		DefaultScopes: make([]gen.OutboundProxyDefaultScopes, len(in.Defaults)),
	}
	for i, sc := range in.Defaults {
		out.DefaultScopes[i] = gen.OutboundProxyDefaultScopes(sc)
	}
	switch {
	case in.Password.Ref != nil:
		out.Password = &gen.SecretField{SecretRef: &gen.SecretReference{File: in.Password.Ref.File}}
	case in.Password.Set:
		set := gen.SecretFieldSet(true)
		out.Password = &gen.SecretField{Set: &set}
	}
	return out
}

// secretInputOf reads a password of a request: a value or a reference. keep is a {"set": true} alone, which keeps the stored value.
func secretInputOf(f gen.SecretField) (in *outboundproxies.SecretInput, keep bool, err error) {
	switch {
	case f.Set != nil && (f.Value != nil || f.SecretRef != nil):
		return nil, false, invalidSecret("/password", `give "set", "value" or "secretRef" alone`)
	case f.Set != nil && !bool(*f.Set):
		return nil, false, invalidSecret("/password", `"set" is the marker of a stored value and is only ever true`)
	case f.Set != nil:
		return nil, true, nil
	case f.Value == nil && f.SecretRef == nil:
		return nil, false, invalidSecret("/password", `must hold "value" or "secretRef"`)
	}
	in = &outboundproxies.SecretInput{}
	if f.Value != nil {
		v := observability.Secret(*f.Value)
		in.Value = &v
	}
	if f.SecretRef != nil {
		in.Ref = &repository.SecretRef{File: f.SecretRef.File}
	}
	return in, false, nil
}

func invalidSecret(pointer, detail string) error {
	return errs.E(errs.Invalid, errs.CodeValidation, "The outbound proxy breaks one or more rules.",
		errs.WithFields(errs.FieldError{Pointer: pointer, Code: "invalid_secret", Detail: detail}))
}

func scopesOf[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = string(s)
	}
	return out
}

// ListOutboundProxies implements GET /api/v1/system/outbound-proxies.
func (s *Server) ListOutboundProxies(w http.ResponseWriter, r *http.Request) {
	st, err := s.outboundProxies()
	var list []outboundproxies.Proxy
	if err == nil {
		list, err = st.List(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.OutboundProxyList{Items: make([]gen.OutboundProxy, len(list))}
	for i, p := range list {
		out.Items[i] = outboundProxyRep(p)
	}
	writeJSON(w, r, http.StatusOK, out)
}

// CreateOutboundProxy implements POST /api/v1/system/outbound-proxies.
func (s *Server) CreateOutboundProxy(w http.ResponseWriter, r *http.Request, _ gen.CreateOutboundProxyParams) {
	st, err := s.outboundProxies()
	var body []byte
	if err == nil {
		body, err = ReadBody(w, r, MediaJSON, s.bodyLimit())
	}
	var in gen.OutboundProxyInput
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	p := outboundproxies.Input{Name: in.Name, URL: in.ProxyUrl}
	if err == nil {
		if in.Username != nil {
			p.Username = *in.Username
		}
		if in.BypassHosts != nil {
			p.Bypass = *in.BypassHosts
		}
		if in.DefaultScopes != nil {
			p.Defaults = scopesOf(*in.DefaultScopes)
		}
		if in.Password != nil {
			var keep bool
			p.Password, keep, err = secretInputOf(*in.Password)
			if err == nil && keep {
				err = invalidSecret("/password", "a new proxy has no stored password to keep: give a value or a secretRef")
			}
		}
	}
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	if err == nil {
		// Idempotent with Idempotency-Key (R-API-014).
		actor := edge.ActorFrom(httpcaller.PrincipalFrom(r.Context()))
		base := httpserver.InfoFrom(r.Context()).BaseURL
		err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			created, err := st.CreateTx(ctx, tx, actor, p)
			if err != nil {
				return Outcome{}, err
			}
			return Outcome{
				Status: http.StatusCreated, Body: outboundProxyRep(created),
				Header: map[string]string{
					"ETag": ETag(created.Revision, ""), "Location": base + "/api/v1/system/outbound-proxies/" + url.PathEscape(created.Name),
				},
			}, nil
		}})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// GetOutboundProxy implements GET /api/v1/system/outbound-proxies/{name}.
func (s *Server) GetOutboundProxy(w http.ResponseWriter, r *http.Request, name string) {
	st, err := s.outboundProxies()
	var p outboundproxies.Proxy
	if err == nil {
		p, err = st.Get(r.Context(), name)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, p.Revision, "")
	writeJSON(w, r, http.StatusOK, outboundProxyRep(p))
}

// outboundProxyPatchBody is the body of a merge patch: raw members, so that an absent member, a null and a value differ.
type outboundProxyPatchBody struct {
	Name          json.RawMessage `json:"name"`
	ProxyURL      json.RawMessage `json:"proxyUrl"`
	Username      json.RawMessage `json:"username"`
	Password      json.RawMessage `json:"password"`
	BypassHosts   json.RawMessage `json:"bypassHosts"`
	DefaultScopes json.RawMessage `json:"defaultScopes"`
}

// outboundProxyPatch reads a merge patch: proxyUrl cannot be removed, a null username is none, null lists are empty, a null password
// removes it and {"set": true} keeps it.
func outboundProxyPatch(in outboundProxyPatchBody) (outboundproxies.Patch, error) {
	var p outboundproxies.Patch
	err := errorsFirst(
		func() (e error) { p.URL, e = patchRequiredString(in.ProxyURL, "/proxyUrl"); return },
		func() (e error) { p.Username, e = patchString(in.Username, "/username"); return },
		func() (e error) { p.Bypass, e = patchList(in.BypassHosts, "/bypassHosts"); return },
		func() (e error) { p.Defaults, e = patchList(in.DefaultScopes, "/defaultScopes"); return },
		func() error {
			switch {
			case in.Password == nil:
				return nil
			case string(in.Password) == "null":
				p.ClearPassword = true
				return nil
			}
			var f gen.SecretField
			if err := StrictUnmarshal(in.Password, &f); err != nil {
				return malformed("/password", "type", `the value must be null or an object of "value", "secretRef" or "set"`, err)
			}
			pw, keep, err := secretInputOf(f)
			if err == nil && !keep {
				p.Password = pw
			}
			return err
		},
	)
	return p, err
}

// patchList reads a list of strings of a merge patch: absent is unchanged, null is the empty list.
func patchList(raw json.RawMessage, pointer string) (*[]string, error) {
	if raw == nil {
		return nil, nil
	}
	if string(raw) == "null" {
		return &[]string{}, nil
	}
	return patchStrings(raw, pointer)
}

// UpdateOutboundProxy implements PATCH /api/v1/system/outbound-proxies/{name}.
func (s *Server) UpdateOutboundProxy(w http.ResponseWriter, r *http.Request, name string, _ gen.UpdateOutboundProxyParams) {
	st, err := s.outboundProxies()
	var rev int64
	if err == nil {
		rev, err = s.outboundProxyRevision(r, st, name, true)
	}
	var raw []byte
	if err == nil {
		raw, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var body outboundProxyPatchBody
	if err == nil {
		err = StrictUnmarshal(raw, &body)
	}
	var patch outboundproxies.Patch
	if err == nil {
		patch, err = outboundProxyPatch(body)
	}
	var p outboundproxies.Proxy
	if err == nil {
		p, err = st.Update(r.Context(), edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), name, rev, patch)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, p.Revision, "")
	writeJSON(w, r, http.StatusOK, outboundProxyRep(p))
}

// DeleteOutboundProxy implements DELETE /api/v1/system/outbound-proxies/{name}.
func (s *Server) DeleteOutboundProxy(w http.ResponseWriter, r *http.Request, name string, _ gen.DeleteOutboundProxyParams) {
	st, err := s.outboundProxies()
	var rev int64
	if err == nil {
		rev, err = s.outboundProxyRevision(r, st, name, false)
	}
	if err == nil {
		err = st.Delete(r.Context(), edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), name, rev)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// outboundProxyRevision is the revision a write names: its If-Match, `*` and an absent header on a delete standing for the current
// one; a tag that names no revision of it is the 412 of a stale one.
func (s *Server) outboundProxyRevision(r *http.Request, st *outboundproxies.Store, name string, required bool) (int64, error) {
	pre, err := ParseIfMatch(r)
	if err != nil {
		return 0, err
	}
	if required {
		if err := pre.Require(); err != nil {
			return 0, err
		}
	}
	cur, err := st.Get(r.Context(), name)
	if err != nil {
		return 0, err
	}
	if !pre.Present {
		return cur.Revision, nil
	}
	if !pre.Matches(cur.Revision, "") {
		return 0, Failed(cur.Revision)
	}
	if rev, ok := pre.Revision(""); ok {
		return rev, nil
	}
	return cur.Revision, nil // If-Match: *
}
