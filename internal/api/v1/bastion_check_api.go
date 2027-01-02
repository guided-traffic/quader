package v1

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The check operation of the Bastion interface (R-BAS-008, R-BAS-011, R-BAS-012). The Bastion token was checked
// by the recognition stage before the handler runs; the shared authorization step admits the route on that
// proof (the declaration {bastion: true}). The caller's credential is a different matter: it is validated by
// the authentication stage of the default endpoint, exactly as a direct request is, and the read shapes are
// the decision point's.

// bastionCheckPath is the path of the request the check hands to the authentication stage: a package-protocol path
// with a safe method, so that the stage applies the rules of a package read (an anonymous caller needs the
// switch of R-AUTH-037, the session cookie and the API-key header play no part) and no rule of the
// management API's bridge.
const bastionCheckPath = "/api/bastion-check"

// bastionRegistryCheckPath is the path a registry token is handed to the stage on: one below the registry root, where the
// stage verifies a registry token (its MAC, expiry, endpoint and the token behind it, R-OCI-005) and nowhere else. No route
// serves it (R-BAS-052).
const bastionRegistryCheckPath = "/v2/bastion-check"

// maxCredentialLen bounds the credential a check may carry; every token is far shorter.
const maxCredentialLen = 8192

// BastionCheck implements POST /api/v1/bastion/check (R-BAS-011).
func (s *Server) BastionCheck(w http.ResponseWriter, r *http.Request, _ gen.BastionCheckParams) {
	ctx := r.Context()
	b := s.o.Bastion
	begin, _ := s.o.Access.(Beginner)
	if b.Authenticate == nil || b.Shapes == nil || begin == nil {
		httpserver.Problem(w, r, unavailable("The Bastion check"))
		return
	}
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	var req iface.CheckRequest
	if err := StrictUnmarshal(body, &req); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	addr, name, err := checkedBody(req)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// The caller's address a Bastion names counts only from one of its registration's networks (R-BAS-017, Q-BAS-432): from any
	// other address the check is decided, throttled and logged as a request from the address the Bastion came from.
	rec, _ := bastionmain.RecognitionFrom(ctx)
	addr = rec.Caller(addr)
	if req.Credential != nil && b.CheckCredential != nil && !bastionChecks(*req.Credential) {
		b.CheckCredential(rec)
	}
	if req.Credential == nil && b.AnonymousCheck != nil {
		b.AnonymousCheck(rec)
	}
	unknown := false
	answer := func(a iface.CheckAnswer) {
		// A caller that is held back says nothing of its credential, so it does not count beside the ones that are not known.
		if b.Checked != nil && a.Subject.Kind != iface.SubjectThrottled {
			b.Checked(rec, unknown)
		}
		writeInterface(w, r, http.StatusOK, a)
	}

	subject, p, refused, err := s.checkSubject(r, req, addr)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if subject.Kind != iface.SubjectToken && subject.Kind != iface.SubjectAnonymous {
		// A subject that cannot be used carries no shape; the Bastion answers its caller from the kind. Why the stage refused it is
		// counted and not said (R-BAS-9350).
		unknown = errors.Is(refused, bastionmain.ErrCredentialUnknown)
		answer(iface.CheckAnswer{Subject: subject})
		return
	}
	// The caller of a check is decided as a caller of a forward is: as the same caller at the main installation's own door
	// (R-BAS-011, R-AUTHZ-030), within what the Bastion distributes (R-AUTHZ-043).
	cctx := httpcaller.WithBastion(httpcaller.WithPrincipal(ctx, p), rec.BastionID)
	if held, ok := s.checkHeld(cctx, subject, p, name); ok {
		answer(iface.CheckAnswer{Subject: held})
		return
	}
	acc, err := begin.Begin(cctx, "", name)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	shapes, err := b.Shapes.Shapes(cctx, acc.Index(), acc.Subject, []qname.Repo{name})
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	sh := shapes[name]
	// A registry token's grant is a ceiling the decision point does not see: its shape is at most partial (R-BAS-052).
	sh.Read = bastionmain.CapRegistryShape(sh.Read, p.Credential.Registry != nil)
	read := repositoryRead(sh, subject.Kind == iface.SubjectAnonymous)
	answer(iface.CheckAnswer{Subject: subject, Repository: &read})
}

// bastionChecks reports whether a Bastion asks about a credential (R-BAS-019): it answers its caller itself for a value that is no Quader
// token by its form, for a Bastion token and for a link, and sends a registry token only in its form.
func bastionChecks(raw string) bool {
	typ, err := token.Check(raw)
	return err == nil && typ != token.TypeBST && typ != token.TypeLNK || iface.RegistryTokenWellFormed(raw)
}

// checkHeld answers a signed-in caller whose next request stage 7 would refuse now, by its block (R-LIM-025) or a request figure
// at the repository, as throttled with the wait (Q-BAS-554): the Bastion renews none of its answers, so a hit ends with
// them and the next read is the conditional request, which stage 7 refuses. The look counts nothing (R-LIM-001). An anonymous
// caller is not held here: its answers are every anonymous caller's (R-BAS-019), and its hits meet the Bastion's own budgets by
// address (R-BAS-096).
func (s *Server) checkHeld(ctx context.Context, subject iface.Subject, p httpcaller.Principal, name qname.Repo) (iface.Subject, bool) {
	if subject.Kind != iface.SubjectToken || s.o.Bastion.Holds == nil {
		return iface.Subject{}, false
	}
	wait, held := s.o.Bastion.Holds(ctx, p, []qname.Repo{name})
	if !held {
		return iface.Subject{}, false
	}
	secs := max(1, int((wait+time.Second-1)/time.Second))
	return iface.Subject{Kind: iface.SubjectThrottled, RetryAfterSeconds: &secs}, true
}

// checkedBody validates the semantics of a check body (R-BAS-011) and returns the client address and the
// one repository it names.
func checkedBody(req iface.CheckRequest) (netip.Addr, qname.Repo, error) {
	invalid := func(f errs.FieldError) error {
		return errs.E(errs.Invalid, errs.CodeValidation, "The check request is not valid.", errs.WithFields(f))
	}
	addr, err := netip.ParseAddr(req.ClientAddress)
	if err != nil {
		return netip.Addr{}, qname.Repo{}, invalid(errs.InvalidValue("/clientAddress", errs.ReasonNetwork, "must be an IPv4 or IPv6 address"))
	}
	addr = addr.Unmap().WithZone("")
	name, err := qname.ParseRepo(req.Repository)
	if err != nil || len(req.Repository) > 255 {
		return netip.Addr{}, qname.Repo{}, invalid(errs.InvalidValue("/repository", errs.ReasonPattern,
			"must be a repository name <project>/<key> of at most 255 characters"))
	}
	if req.Credential != nil && len(*req.Credential) > maxCredentialLen {
		return netip.Addr{}, qname.Repo{}, invalid(errs.AtMost("/credential", maxCredentialLen, errs.UnitBytes).Saying("is longer than any credential"))
	}
	return addr, name, nil
}

// checkSubject runs the caller's credential through the authentication stage as a direct request from the
// caller's address would be run, and turns the verdict into the subject of the answer. The failed-credential
// throttle and the token.rejected event apply to that address (R-AUTH-038). Only a failure of the stage's own
// stores is an error of the operation. A registry token is presented on a path below the registry root, the one
// place the stage accepts it; its subject is the token it was issued for, with the registry token's own expiry
// (R-BAS-052). refused is the stage's error behind a subject that cannot be used; no answer says more of it than the kind.
func (s *Server) checkSubject(r *http.Request, req iface.CheckRequest, addr netip.Addr) (sub iface.Subject, p httpcaller.Principal, refused, err error) {
	cr := r.Clone(httpserver.WithClient(r.Context(), addr))
	cr.Method, cr.URL.Path, cr.URL.RawPath, cr.URL.RawQuery = http.MethodGet, bastionCheckPath, "", ""
	cr.Header, cr.Body = http.Header{}, http.NoBody
	if req.Credential != nil {
		cr.Header.Set("Authorization", "Bearer "+*req.Credential)
		if strings.HasPrefix(*req.Credential, iface.RegistryTokenPrefix) {
			cr.URL.Path = bastionRegistryCheckPath
		}
	}
	p, err = s.o.Bastion.Authenticate(cr)
	if err == nil {
		if p.Anonymous {
			return iface.Subject{Kind: iface.SubjectAnonymous}, p, nil, nil
		}
		sub = iface.Subject{Kind: iface.SubjectToken, TokenID: p.Credential.TokenID, PrincipalID: p.ID}
		if e := p.Credential.ExpiresAt; e != nil {
			t := e.UTC()
			sub.ExpiresAt = &t
		}
		// What the Bastion charges the caller against at its place (R-BAS-096, Q-BAS-328): the subject's key and its rule there.
		if rec, ok := bastionmain.RecognitionFrom(r.Context()); ok && s.o.Bastion.SubjectLimits != nil {
			sub.Limits = s.o.Bastion.SubjectLimits(cr.Context(), p, rec.BastionID)
		}
		return sub, p, nil, nil
	}
	e, ok := errs.As(err)
	if !ok {
		return iface.Subject{}, p, nil, err
	}
	switch e.Code {
	case errs.CodeInvalidToken, errs.CodePrincipalDisabled:
		return iface.Subject{Kind: iface.SubjectInvalid}, p, err, nil
	case errs.CodeCredentialsRequired:
		return iface.Subject{Kind: iface.SubjectAnonymousRefused}, p, err, nil
	case errs.CodeRateLimited:
		secs := int((e.RetryAfter + time.Second - 1) / time.Second)
		return iface.Subject{Kind: iface.SubjectThrottled, RetryAfterSeconds: &secs}, p, err, nil
	}
	return iface.Subject{}, p, nil, err
}

// repositoryRead converts a resolved shape to the wire form: a none always names the status the caller
// would receive, 401 for an anonymous caller and 404 otherwise when the resolver named none.
func repositoryRead(sh bastionmain.Shape, anonymous bool) iface.RepositoryRead {
	if sh.Read == "" || !sh.Read.Valid() {
		sh = bastionmain.Shape{Read: iface.ReadNone}
	}
	if sh.Read != iface.ReadNone {
		return iface.RepositoryRead{Read: sh.Read}
	}
	status := sh.Status
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
	default:
		status = http.StatusNotFound
		if anonymous {
			status = http.StatusUnauthorized
		}
	}
	return iface.RepositoryRead{Read: iface.ReadNone, Status: status}
}
