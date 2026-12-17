package auth

import (
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/scanreport"
)

// scanRoute is the kind of route a request of the scan listener addresses, read from its escaped and its unescaped path alike, so that
// an escape never makes a route of another kind: a path whose two readings differ is no route.
type scanRoute int

const (
	scanRouteNone scanRoute = iota
	// scanRouteRegistry is below /v2/, the token service excepted: a scan token of an image (R-OCI-037).
	scanRouteRegistry
	// scanRouteBlob is the blob route of the malware scanning: a blob token (R-MAL-006).
	scanRouteBlob
	// scanRouteDatabase is the database routes of the malware scanning: the malware scanner's certificate (Q-MAL-27).
	scanRouteDatabase
	// scanRouteTrivyDatabase is the database routes of the image scanning: the image scanner's certificate (R-VULN-049, Q-VULN-206).
	scanRouteTrivyDatabase
	// scanRouteReplica is the route of the scanner replicas: the certificate of a kind of scanner (R-OPS-048).
	scanRouteReplica
)

func scanRouteOf(p, raw string) scanRoute {
	switch {
	case isRegistryPath(p) && isRegistryPath(raw) && raw != registrytoken.TokenPath:
		return scanRouteRegistry
	case p != raw:
		return scanRouteNone
	case registrytoken.IsDatabasePath(raw):
		return scanRouteDatabase
	case registrytoken.IsTrivyDatabasePath(raw):
		return scanRouteTrivyDatabase
	case strings.HasPrefix(raw, scanreport.PathPrefix):
		return scanRouteReplica
	}
	if _, ok := registrytoken.BlobOfPath(raw); ok {
		return scanRouteBlob
	}
	return scanRouteNone
}

// byScanToken is the stage of the scan listener of packages (R-ARCH-037, R-EP-010). It accepts one credential per kind of route and
// refuses every other one - a session cookie, a quader token of any type, a client's registry token, the token service's credential, a
// token of the other kind of scan - and a request without one, with 401 and no challenge: the scanners are its only clients and ask for
// no token. Below /v2/ the credential is a scan token of an image (R-OCI-037); on the blob route a blob token for the digest of the path
// (R-MAL-006); on the database routes no token at all, but the client certificate of the malware scanner (Q-MAL-27). A token is
// verified by its MAC with no query, so a refusal costs one HMAC; none counts towards the failed-credential throttle (R-AUTH-038), and
// a refused one still counts in quader_auth_attempts_total.
func (s *Stage) byScanToken(r *http.Request, ep EndpointRules) (Result, error) {
	route := scanRouteOf(r.URL.Path, r.URL.EscapedPath())
	secret, method, _, present := credentialHeader(r, &schemeAnswer{})
	if route == scanRouteDatabase {
		return s.byMalwareScannerCertificate(r, ep, method, present)
	}
	if route == scanRouteTrivyDatabase {
		return s.byImageScannerCertificate(r, ep, method, present)
	}
	if route == scanRouteReplica {
		return s.byScannerCertificate(r, ep, method, present)
	}
	if !present {
		ep.refused(r, Refusal{Reason: RefusedAnonymous})
		return s.fail(MethodNone, "no_credential", errs.E(errs.Unauthenticated, errs.CodeCredentialsRequired, "The scan listener accepts a scan token only."))
	}
	reject := func(reason string) (Result, error) {
		return s.fail(method, reason, errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The token is not valid."))
	}
	if method != MethodBearer || !registrytoken.Is(secret) || route == scanRouteNone {
		// A quader token is refused by its type before any lookup, as on every endpoint that does not accept it.
		typ, _ := token.Check(secret)
		ep.refused(r, Refusal{Reason: RefusedTokenType, TokenType: typ})
		return reject("type_not_accepted")
	}
	if s.o.Registry == nil {
		return reject("malformed")
	}
	c, err := s.o.Registry.Verify(secret, ep.Name, s.o.Now())
	if err != nil {
		return reject(registryRejection(err))
	}
	expires := c.ExpiresAt
	switch route {
	case scanRouteRegistry:
		if !registrytoken.IsScanSubject(c.System) {
			// A client's registry token is issued on a client endpoint, so its endpoint claim refuses it above; a blob token reaches
			// no route of the registry.
			return reject("type_not_accepted")
		}
		grant := c.Grant
		grant.Digest = c.Digest
		s.o.Metrics.Attempt(string(MethodBearer), "success", "")
		return Result{
			Principal:  principal.Principal{Kind: principal.KindSystem, Name: c.System, Status: principal.StatusActive},
			Credential: Credential{Method: MethodBearer, ExpiresAt: &expires, Registry: &grant, ScanID: c.ScanID},
		}, nil
	default: // scanRouteBlob
		if !c.IsBlob() {
			return reject("type_not_accepted") // an image's scan token reads no blob by its digest alone
		}
		if d, _ := registrytoken.BlobOfPath(r.URL.EscapedPath()); d != c.Digest {
			return reject("other_digest")
		}
		if ep.MalwareScanner != nil && !ep.MalwareScanner(r) {
			return reject("certificate_not_admitted")
		}
		s.o.Metrics.Attempt(string(MethodBearer), "success", "")
		return Result{
			Principal: principal.Principal{Kind: principal.KindSystem, Name: registrytoken.BlobSubject, Status: principal.StatusActive},
			Credential: Credential{
				Method: MethodBearer, ExpiresAt: &expires, ScanID: c.ScanID,
				Blob: &registrytoken.BlobRef{Repo: c.Repo, Digest: c.Digest},
			},
		}, nil
	}
}

// byMalwareScannerCertificate is the credential of the database routes (Q-MAL-27, R-MAL-032): the client certificate the listener's
// handshake verified, whose name must be the malware scanner's or the updater's, and no token. The database is the public signature
// set; a scanner needs it before its first call, when it holds no token yet, and the updater for its seed. The principal is the system
// subject of the unit the certificate names. A request that presents any credential is refused: no token has a meaning here. Without
// TLS there is no certificate, and the NetworkPolicy is what remains (H-1108).
func (s *Stage) byMalwareScannerCertificate(r *http.Request, ep EndpointRules, method Method, present bool) (Result, error) {
	if present {
		ep.refused(r, Refusal{Reason: RefusedTokenType})
		return s.fail(method, "type_not_accepted", errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The signature database is read with the malware scanner's or the updater's certificate and no token."))
	}
	subject := registrytoken.BlobSubject
	if ep.MalwareDatabase != nil {
		subject = ep.MalwareDatabase(r)
	}
	if subject == "" {
		ep.refused(r, Refusal{Reason: RefusedAnonymous})
		return s.fail(MethodClientCertificate, "certificate_not_admitted",
			errs.E(errs.Unauthenticated, errs.CodeCredentialsRequired, "The signature database is read by the malware scanner and the updater only."))
	}
	s.o.Metrics.Attempt(string(MethodClientCertificate), "success", "")
	return Result{
		Principal:  principal.Principal{Kind: principal.KindSystem, Name: subject, Status: principal.StatusActive},
		Credential: Credential{Method: MethodClientCertificate},
	}, nil
}

// byImageScannerCertificate is the credential of the image scanning's database routes (R-VULN-049, Q-VULN-206): the client certificate
// the listener's handshake verified, whose name must be the image scanner's (vulnerabilities.images.registry.client_name), and no
// token. The loader of a scanner pod reads the database before any call reaches its pod, so it holds no token; the database is public
// data. The principal is the system subject of the route's tool, vuln-scanner-trivy or vuln-scanner-grype (R-VULN-057), with the
// certificate as its credential, never a registry grant. A
// request that presents any credential is refused; a plain request reaches the routes only on a listener without TLS (Q-VULN-210).
func (s *Stage) byImageScannerCertificate(r *http.Request, ep EndpointRules, method Method, present bool) (Result, error) {
	if present {
		ep.refused(r, Refusal{Reason: RefusedTokenType})
		return s.fail(method, "type_not_accepted", errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The vulnerability database is read with the image scanner's certificate and no token."))
	}
	if ep.TrivyDatabase != nil && !ep.TrivyDatabase(r) {
		ep.refused(r, Refusal{Reason: RefusedAnonymous})
		return s.fail(MethodClientCertificate, "certificate_not_admitted",
			errs.E(errs.Unauthenticated, errs.CodeCredentialsRequired, "The vulnerability database is read by the image scanner only."))
	}
	s.o.Metrics.Attempt(string(MethodClientCertificate), "success", "")
	subject := registrytoken.ScanSubject
	if p := r.URL.EscapedPath(); p == registrytoken.GrypeDatabasePath || strings.HasPrefix(p, registrytoken.GrypeDatabasePath+"/") {
		subject = registrytoken.ScanSubjectGrype
	}
	return Result{
		Principal:  principal.Principal{Kind: principal.KindSystem, Name: subject, Status: principal.StatusActive},
		Credential: Credential{Method: MethodClientCertificate},
	}, nil
}

// ScannerReportSubject is the system subject of a scanner's report of itself on the scan listener (R-OPS-048): the principal the route
// of the scanner replicas runs as, whichever kind the certificate names.
const ScannerReportSubject = "scanner-report"

// byScannerCertificate is the credential of the route of the scanner replicas (R-OPS-048, Q-OPS-223): the client certificate the
// listener's handshake verified, whose name must be the one of a kind of scanner, and no token. The handler asks the certificate for
// the kind again; nothing of it is read from the request. Without TLS there is no certificate, and the route admits nothing.
func (s *Stage) byScannerCertificate(r *http.Request, ep EndpointRules, method Method, present bool) (Result, error) {
	if present {
		ep.refused(r, Refusal{Reason: RefusedTokenType})
		return s.fail(method, "type_not_accepted", errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "A scanner reports itself with the certificate of its kind and no token."))
	}
	if ep.ScannerKind == nil || ep.ScannerKind(r) == "" {
		ep.refused(r, Refusal{Reason: RefusedAnonymous})
		return s.fail(MethodClientCertificate, "certificate_not_admitted",
			errs.E(errs.Unauthenticated, errs.CodeCredentialsRequired, "Only a scanner reports itself here, with the certificate of its kind."))
	}
	s.o.Metrics.Attempt(string(MethodClientCertificate), "success", "")
	return Result{
		Principal:  principal.Principal{Kind: principal.KindSystem, Name: ScannerReportSubject, Status: principal.StatusActive},
		Credential: Credential{Method: MethodClientCertificate},
	}, nil
}
