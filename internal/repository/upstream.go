package repository

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
)

// The upstream test of a remote repository (R-REPO-024): one request to the
// format's probe resource through the client, the egress rules, the proxy and the
// credentials that real fetches use. The probing itself is in
// internal/proxy/upstream, which imports this package; the service reaches it
// through [UpstreamProber], bound by the composition root.

// UpstreamTestResult is the answer of both upstream-test operations. A probe that
// fails is a 200 with Reachable false and the reason in Error: the question the
// operation answers is whether the upstream works, and "no" is an answer.
type UpstreamTestResult struct {
	// Verdict is what the test concluded from all it saw, one of the verdicts of
	// internal/proxy/upstream (accepted, answered, login_asked, credential_withheld,
	// refused, login_required, token_service_denied, token_service_failed,
	// upstream_error, unreachable, not_sent; Q-REPO-488). Every reader says it as it
	// is and derives no verdict from the status.
	Verdict string `json:"verdict"`
	// ProbeURL is the address the probe asked: scheme, host, port and path, without
	// the query and the user information, which may carry a credential (R-UI-216,
	// Q-REPO-489); nil when no probe was built (offline, a credential that cannot be
	// read).
	ProbeURL *string `json:"probeUrl"`
	// Credential is how the probe carried the repository's credential: none, basic or
	// bearer. It never holds the credential.
	Credential string `json:"credential"`
	// Reachable is true when the upstream answered with an HTTP response, whatever
	// its status.
	Reachable  bool `json:"reachable"`
	HTTPStatus *int `json:"httpStatus"`
	// Authenticated is false for 401 and 403, the upstream's refusal of the
	// credentials sent (or of none), and true for any other response; nil
	// for the 401 of a registry that asks for a token (Q-REPO-280).
	Authenticated *bool `json:"authenticated"`
	DurationMs    int64 `json:"durationMs"`
	// TLS describes the certificate the upstream presented; nil over plain http.
	TLS *UpstreamTLS `json:"tls"`
	// ClientCertificate is the client certificate the probe presented (R-REPO-034); nil for none, also when the upstream asked for
	// none.
	ClientCertificate *UpstreamClientCertificate `json:"clientCertificate"`
	// OutboundProxy names the named outbound proxy the request went through (R-REPO-037); nil for none and for the proxy of
	// proxy_from_environment, which has no name.
	OutboundProxy *string `json:"outboundProxy"`
	// SourceAddress is the local address the probing replica bound (R-REPO-024,
	// sourceNetwork); nil when the kernel chose.
	SourceAddress *string `json:"sourceAddress"`
	// TokenService is the token service a Bearer challenge of the upstream named
	// (R-REPO-064); nil without one.
	TokenService *UpstreamTokenService `json:"tokenService"`
	// Body is the upstream's answer to the probe when it answered with an error
	// status of its own and named no token service (Q-REPO-489); nil otherwise.
	Body *UpstreamAnswerBody `json:"body"`
	// Hint is what the format reads in the answer about the address (ADR-329): an address that answered, but not with what the
	// format's clients read there (a Galaxy's site instead of its API root). nil when the format says nothing. It never changes the
	// verdict.
	Hint  *UpstreamTestHint  `json:"hint"`
	Error *UpstreamTestError `json:"error"`
}

// UpstreamTestHint is a format's sentence on the probe's answer: a stable code a screen says in its language, and the English
// sentence, which names the address asked and never repeats the answer's body.
type UpstreamTestHint struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// UpstreamAnswerBody is the excerpt of an upstream's error answer: its media type,
// the bytes the probe read (at most 64 KiB), and its text when it is text, at most
// 4,000 bytes, with every value of the repository's credential replaced.
type UpstreamAnswerBody struct {
	ContentType string `json:"contentType"`
	Bytes       int    `json:"bytes"`
	Text        string `json:"text"`
	// Cut is true when Text holds less than the probe read.
	Cut bool `json:"cut"`
}

// UpstreamTokenService is the realm of a registry's Bearer challenge as the
// upstream test judged it (R-REPO-064): its host, whether the repository may
// reach it (the upstream's origin or an extraHosts entry) and whether the
// repository's credential is sent to it (the origin, or an entry with
// sendCredentials).
type UpstreamTokenService struct {
	Host               string `json:"host"`
	Allowed            bool   `json:"allowed"`
	ReceivesCredential bool   `json:"receivesCredential"`
	// Realm is the challenge's realm: scheme, host, port and path, without the query
	// (Q-REPO-489).
	Realm string `json:"realm"`
	// Service is the challenge's service; nil without one.
	Service *string `json:"service"`
	// ExtraHost is the extraHosts pattern that let the test reach the token service;
	// nil for the upstream's own host and for a host that is not allowed.
	ExtraHost *string `json:"extraHost"`
	// HTTPStatus is the status of the token service's answer to the login; nil when it
	// was not asked. Its body is never kept.
	HTTPStatus *int `json:"httpStatus"`
}

// UpstreamClientCertificate names the client certificate a probe presented and its leaf's subject.
type UpstreamClientCertificate struct {
	Name    string `json:"name"`
	Subject string `json:"subject"`
}

// UpstreamTLS is the leaf certificate of the upstream.
type UpstreamTLS struct {
	PeerSubject string    `json:"peerSubject"`
	NotAfter    time.Time `json:"notAfter"`
}

// UpstreamTestError is why no response came, or why the probe was not sent. Code
// is one of the stable codes of internal/proxy/upstream (dns_error,
// connection_refused, connect_timeout, timeout, tls_untrusted, egress_denied,
// source_network_unavailable, upstream_secret_unavailable, upstream_tls_failed, offline,
// too_many_redirects, insecure_redirect, request_failed, foreign_host_denied).
type UpstreamTestError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// UnsavedProbe is a `remote` section that has not been saved, validated and
// resolved against the format's defaults. Password is the inline secret of the
// request, used once and never stored; a reference in Settings is resolved on
// this replica like a saved one. Path is the file the probe asks in place of the
// format's probe resource ([ProbePath]), "" for none.
type UnsavedProbe struct {
	Format   string
	Settings RemoteSettings
	Password *observability.Secret
	// Headers are the values of the sensitive headers given inline, by Header.Field; a reference in the settings is resolved like a
	// saved one.
	Headers HeaderValues
	Path    string
}

// MaxProbePathBytes bounds the file an upstream test of a format without package names asks (Q-REPO-546).
const MaxProbePathBytes = 1024

// UpstreamProber sends the probe request. The implementation reports every failure
// in the result.
type UpstreamProber interface {
	// TestSaved probes the saved configuration of r; the secrets are those of its
	// repository_secrets rows. path is the file the probe asks in place of the
	// format's probe resource ([ProbePath]), "" for none.
	TestSaved(ctx context.Context, r Repository, s RemoteSettings, path string) UpstreamTestResult
	// TestUnsaved probes a section that is not saved.
	TestUnsaved(ctx context.Context, p UnsavedProbe) UpstreamTestResult
}

func (s *Service) prober() (UpstreamProber, error) {
	p := s.remoteDeps().Prober
	if p == nil {
		return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "The upstream test is not available on this replica.", errs.WithRetryAfter(time.Second))
	}
	return p, nil
}

// ProbePath checks the file an upstream test asks in place of the format's probe resource (R-REPO-024,
// Q-REPO-546): only a format without package names takes one, since its URL is a folder that many file
// servers refuse to list (422 not_applicable at /path otherwise), and it is a canonical path of a file
// below the URL, at most MaxProbePathBytes (422 invalid_path). "" is no path.
func ProbePath(cat *catalog.Registry, format, path string) (string, *errs.FieldError) {
	if path == "" {
		return "", nil
	}
	if e, ok := catalog.Or(cat).Lookup(format); !ok || e.PackageNames {
		return "", &errs.FieldError{
			Pointer: "/path", Code: errs.CodeNotApplicable,
			Detail: "only the upstream test of a format without package names asks a file below the URL; this format asks its probe resource",
		}
	}
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	c, err := CleanPath(strings.Join(segs, "/"))
	if err != nil || c.Folder || c.Path != path || len(path) > MaxProbePathBytes {
		return "", &errs.FieldError{
			Pointer: "/path", Code: errs.CodeInvalidPath,
			Detail: "path is the canonical path of a file below the URL: segments separated by single slashes, no leading or trailing slash, at most 1024 bytes",
		}
	}
	return path, nil
}

// UpstreamTest implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream-test: it
// probes the saved configuration of a remote repository. The state is read from PostgreSQL, so a
// configuration saved through another replica is tested at once. path is the file to ask in place of the
// format's probe resource ([ProbePath]), "" for none.
func (s *Service) UpstreamTest(ctx context.Context, name qname.Repo, path string) (UpstreamTestResult, error) {
	p, err := s.prober()
	if err != nil {
		return UpstreamTestResult{}, err
	}
	st, err := s.Get(ctx, name)
	if err != nil {
		return UpstreamTestResult{}, err
	}
	switch {
	case st.Repository.Lifecycle == Deleting:
		return UpstreamTestResult{}, errs.E(errs.Conflict, errs.CodeConflict, "the repository is being deleted")
	case st.Repository.Class != Remote:
		return UpstreamTestResult{}, errs.E(errs.Invalid, errs.CodeNotApplicable, "The upstream test applies to remote repositories; this one is "+string(st.Repository.Class)+".")
	}
	rs, ok := st.Repository.Remote()
	if !ok {
		return UpstreamTestResult{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithOp("repository.UpstreamTest"))
	}
	path, bad := ProbePath(s.cat, st.Repository.Format, path)
	if bad != nil {
		return UpstreamTestResult{}, errs.E(errs.Unprocessable, bad.Code, bad.Detail+".", errs.WithFields(*bad))
	}
	return p.TestSaved(ctx, st.Repository, rs, path), nil
}

// UnsavedTestRequest is the body of POST /api/v1/upstream-tests.
type UnsavedTestRequest struct {
	Format string          `json:"format"`
	Remote json.RawMessage `json:"remote"`
	// Path is the file the probe asks in place of the format's probe resource (ProbePath).
	Path string `json:"path,omitempty"`
}

// UpstreamTestUnsaved implements POST /api/v1/upstream-tests: the section is
// validated like the one of a create, with the same defaults of the format, and
// then probed. A secret value in it is used for the probe and not stored; the
// marker {"set": true} of a stored value has nothing to refer to here. A restricted caller
// (Caller.Restricted) is held to the rules of a create.
func (s *Service) UpstreamTestUnsaved(ctx context.Context, c Caller, body []byte) (UpstreamTestResult, error) {
	p, err := s.prober()
	if err != nil {
		return UpstreamTestResult{}, err
	}
	var req UnsavedTestRequest
	if err := decodeStrict(body, &req); err != nil {
		return UpstreamTestResult{}, err
	}
	d := Document{Key: "upstream-test", Class: Remote, Format: req.Format, Settings: Settings{Remote: emptyToNil(req.Remote)}}
	d.normalize()
	if err := checkRemoteShape(d.Remote); err != nil {
		return UpstreamTestResult{}, err
	}
	_, v := validate(s.cat, &d, false)
	remoteWriteRules(v, c, nil, &d)
	probe := UnsavedProbe{Format: d.Format}
	if path, bad := ProbePath(s.cat, d.Format, req.Path); bad != nil {
		v.add(bad.Pointer, bad.Code, bad.Detail)
	} else {
		probe.Path = path
	}
	// The certificate the section names exists and is presented to the upstream's host (R-REPO-034, Q-REPO-593), as at a save.
	if rs, err := parseStoredRemote(d.Remote); err == nil && rs.ClientCertificate != nil {
		if err := s.run.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			return checkClientCertificate(ctx, qs, v, &d)
		}); err != nil {
			return UpstreamTestResult{}, err
		}
	}
	for _, ps := range d.pending {
		switch {
		case ps.op == secretSeal && ps.field == fieldRemotePassword:
			val := ps.value
			probe.Password = &val
		case ps.op == secretSeal && IsSourceSecret(ps.field):
			// The access to a module's sources is no request of the upstream's: the test sends none of it.
		case ps.op == secretSeal:
			if probe.Headers == nil {
				probe.Headers = HeaderValues{}
			}
			probe.Headers[ps.field] = ps.value
		case ps.op == secretKeep:
			v.add(ps.at(), codeInvalidSecret, `{"set": true} refers to a stored value, and an unsaved section has none`)
		}
	}
	if err := v.err(); err != nil {
		return UpstreamTestResult{}, err
	}
	rs, err := parseStoredRemote(d.Remote)
	if err != nil {
		return UpstreamTestResult{}, err
	}
	probe.Settings = *rs
	return p.TestUnsaved(ctx, probe), nil
}
