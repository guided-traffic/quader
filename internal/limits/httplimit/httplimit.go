// Package httplimit is the HTTP side of the download limits (usage-and-limits.md): the caller of a request as the limits
// read it, the protocol paths, the counting and pacing writer around a response, and the fields of the request log. It is an
// edge package: it reads the principal of internal/httpserver, which the domain package internal/limits cannot import.
package httplimit

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// ProtocolPath reports whether a path is a protocol path (R-LIM-005): every path below /api/ that is not /api/v1/, /files/
// and everything below /v2/ (the version check /v2/ and /v2 themselves included), everything below /.well-known/, where the
// formats' bound paths are (endpoints.md R-EP-006, Q-EP-102), and the malware scanner's blob route of the scan listener, whose
// reads the usage store records under the subject system (Q-LIM-80).
func ProtocolPath(p string) bool {
	switch {
	case p == "/v2" || strings.HasPrefix(p, "/v2/"), strings.HasPrefix(p, "/files/"), strings.HasPrefix(p, registrytoken.BlobPathPrefix),
		strings.HasPrefix(p, httpserver.ReservedWellKnownPrefix+"/"):
		return true
	case p == "/api/v1" || strings.HasPrefix(p, "/api/v1/"):
		return false
	}
	return strings.HasPrefix(p, "/api/")
}

// ProtocolRequest reports whether the download limits charge a request (R-LIM-005): every request on a protocol path, and a GET
// or HEAD of the UI's content route, which is the /files/ download of the same repository through the management API (R-API-025,
// Q-UI-106). It is the one question every place that charges asks; [ProtocolPath] is the path part of it.
func ProtocolRequest(r *http.Request) bool {
	if ProtocolPath(r.URL.Path) {
		return true
	}
	return contentDownload(r)
}

// contentDownload reports whether a request is a GET or HEAD of the content route.
func contentDownload(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	_, ok := qname.ParseContentAddress(r.URL.EscapedPath())
	return ok
}

// TokenPath is the registry's token service, which authenticates its own credential (R-LIM-003).
const TokenPath = "/v2/_token" //nolint:gosec // G101: a path, not a credential

// UploadStep reports whether a path is a step of a blob's upload on a registry path (R-LIM-005): below /v2/, the start
// …/blobs/uploads/ or a session …/blobs/uploads/<session>. A blob is published by the manifest that names it, so its steps are no
// publish; the manifest's PUT is. p is the escaped path, as the registry's routes read it: an escape in the last segments makes it
// no step.
func UploadStep(p string) bool {
	if !strings.HasPrefix(p, "/v2/") {
		return false
	}
	i := strings.LastIndexByte(p, '/')
	return strings.HasSuffix(p[:i+1], "/blobs/uploads/")
}

// EndpointClass is what the class of an endpoint (endpoints.md R-EP-015) took for a request it admitted. The stage of the class
// keeps it in the request's context for what comes after it: stage 7 gives the take back when it refuses the request, and the
// registry's token service, which authenticates its caller itself, moves it to that caller.
type EndpointClass interface {
	// Move charges the request to the caller p: one from the bucket of p, and what the request took so far given back, whether p's
	// bucket has room or not. The class's RateLimit fields in h then name p's bucket. The error is the class's 429. Nothing moves
	// for a caller the class counts where the request is counted already.
	Move(ctx context.Context, h http.Header, p caller.Principal) error
	// GiveBack returns the take; a second call returns nothing.
	GiveBack(ctx context.Context)
}

type endpointClassKey struct{}

// WithEndpointClass stores what the endpoint's class took for the request.
func WithEndpointClass(ctx context.Context, c EndpointClass) context.Context {
	return context.WithValue(ctx, endpointClassKey{}, c)
}

// MoveEndpointClass is [EndpointClass.Move] for the request of ctx; nil on an endpoint without a class.
func MoveEndpointClass(ctx context.Context, h http.Header, p caller.Principal) error {
	if c, ok := ctx.Value(endpointClassKey{}).(EndpointClass); ok {
		return c.Move(ctx, h, p)
	}
	return nil
}

// GiveBackEndpointClass gives a request the endpoint's class admitted back to it, when a limit after the class refuses the request
// (Q-LIM-110): the class counts the requests stage 7 lets on, as the request windows do, and a client that retries after a 429 of
// stage 7 does not fill the endpoint's budget. Without a class nothing happens.
func GiveBackEndpointClass(ctx context.Context) {
	if c, ok := ctx.Value(endpointClassKey{}).(EndpointClass); ok {
		c.GiveBack(ctx)
	}
}

// Repo is the repository a protocol request names (R-LIM-005), a download of the content route included; zero for a path that
// names none (/v2/, /v2/_catalog, /v2/_token, a key that does not parse). Matrix parameters after the repository key are read as
// the dispatcher and the raw handler read them (storage.md R-STOR-009): cut on /files/, and on the address of a format that takes
// them, as matrix reports (catalog.Facts.MatrixParameters), so a deploy with properties counts against its repository's limits.
func Repo(r *http.Request, matrix func(format string) bool) qname.Repo {
	p, _ := qname.CutAddressMatrix(r.URL.EscapedPath(), matrix)
	if strings.HasPrefix(p, "/"+string(qname.FamilyFiles)+"/") {
		p, _, _ = qname.CutPathMatrix(p, qname.FilesKeySegment)
	}
	if a, ok := qname.ParseProtocolAddress(p); ok {
		return a.Repo
	}
	if contentDownload(r) {
		a, _ := qname.ParseContentAddress(r.URL.EscapedPath())
		return a.Repo
	}
	return qname.Repo{}
}

// CallerOf converts the principal of a request to the caller the limits derive the subject from (R-LIM-001). admin is
// whether the principal holds the role admin now, whatever the token's scope (Q-LIM-18).
func CallerOf(r *http.Request, p caller.Principal, admin bool) limits.Caller {
	return CallerOfPrincipal(r.Context(), p, admin)
}

// CallerOfPrincipal is [CallerOf] for code that holds the request's context and a principal the stage accepted, not the request:
// the check of a Bastion's caller (R-BAS-096) and its marking.
func CallerOfPrincipal(ctx context.Context, p caller.Principal, admin bool) limits.Caller {
	c := limits.Caller{
		Kind: limits.CallerKind(p.Kind), Anonymous: p.Anonymous, PrincipalID: p.ID, SessionID: p.Credential.SessionID,
		TokenID: p.Credential.TokenID, TechnicalTokenID: p.Credential.TechnicalTokenID, Admin: admin,
		Client: httpserver.InfoFrom(ctx).Client,
	}
	if c.Kind == "" && !p.Anonymous {
		c.Kind = limits.CallerUser
	}
	if p.Anonymous {
		c.Kind = limits.CallerAnonymous
	}
	if cc := p.Credential.ClientCert; c.Kind == limits.CallerCertificate && cc != nil {
		c.CertSubject, c.CertSerial = cc.Subject, cc.Serial // the certificate subject's budget and credential (Q-CLAMAV-12)
	}
	if c.Kind == limits.CallerSystem {
		c.System = p.Name // vuln-scanner-trivy or malware-scanner-clamav: the credential its reads are recorded with (Q-LIM-80)
	}
	if p.CI != nil {
		c.CIIssuerID, c.CIProjectID = p.CI.IssuerID, p.CI.RepositoryID
	}
	if len(p.Groups) > 0 {
		c.Groups = make([]string, len(p.Groups))
		for i, g := range p.Groups {
			c.Groups[i] = g.ID
		}
	}
	return c
}

// CallerOfJob is the caller of a job that continues a request (authz.JobSubject), on the standing read for the job: the budget it
// spends is the one its request would (R-LIM-001). admin is as in [CallerOf]. The job carries no client address, so a CI token that names
// no CI project, which a request charges to its address, is charged to limits.UnknownAddress.
func CallerOfJob(sub authz.Subject, now authz.Standing, admin bool) limits.Caller {
	c := limits.Caller{
		Kind: limits.CallerKind(sub.Kind), Anonymous: sub.Anonymous, PrincipalID: sub.ID, SessionID: sub.SessionID, TokenID: sub.TokenID,
		TechnicalTokenID: now.TechnicalTokenID, Admin: admin,
	}
	if sub.CI != nil {
		c.CIIssuerID, c.CIProjectID = sub.CI.IssuerID, sub.CI.RepositoryID
	}
	for _, g := range sub.Groups {
		c.Groups = append(c.Groups, g.ID)
	}
	return c
}

// BeginRead charges the reads Quader makes for caller at the repository repo (its ID repoID) where no request of a protocol path carries
// a charge, a copy's fetches through a remote (storage.md Q-STOR-808, Q-STOR-15190): one charge of the caller's budget key, in whose
// context the remote engine's step 9a decides each upstream request and counts its uncached bytes. The function it returns ends it.
func BeginRead(ctx context.Context, e *limits.Engine, caller limits.Caller, repo qname.Repo, repoID int64) (context.Context, func()) {
	charge := e.Begin(caller, repo)
	charge.Served(repoID)
	return limits.WithCharge(ctx, charge), func() { e.Finish(charge) }
}

// Writer counts the bytes of a response body as cached bytes of the request's charge (R-LIM-006) and paces the body of an
// admitted download at the budget key's cachedBytesPerSecond (R-LIM-023). The writes of the leader's stream of a remote fill
// are counted where they were read and pass uncounted and unpaced. HEAD and 304 write no body and count nothing.
type Writer struct {
	http.ResponseWriter
	ctx    context.Context
	e      *limits.Engine
	c      *limits.Charge
	told   ToldWait
	pace   *limits.Pace
	paced  bool
	status int
}

// ToldWait is the wait a client of the path's format is told for a wait (catalog.BastionFacts.CapRetryAfter); nil tells the true wait.
type ToldWait func(time.Duration) time.Duration

// seconds is the t of a RateLimit member: d in whole seconds, rounded up. A member with nothing left tells the wait of the answer's
// Retry-After, so it keeps the format's longest wait as that header does; one with something left names the end of its window.
func (told ToldWait) seconds(d time.Duration, remaining int64) string {
	if told != nil && remaining <= 0 {
		d = told(d)
	}
	return strconv.FormatInt(int64((d+time.Second-1)/time.Second), 10)
}

// Wrap puts the writer around w; told is the wait the clients of the request's path are told.
func Wrap(ctx context.Context, w http.ResponseWriter, e *limits.Engine, c *limits.Charge, told ToldWait) *Writer {
	return &Writer{ResponseWriter: w, ctx: ctx, e: e, c: c, told: told}
}

// WriteHeader records the status for the request log; a 429 of the download limits gets the policy of the figure that refused
// it (R-LIM-020).
func (w *Writer) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
		if code == http.StatusTooManyRequests {
			SetRefusalPolicy(w.Header(), w.c, w.told)
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

// SetRefusalPolicy adds the RateLimit fields of the figure that refused a request beside the request figures' (R-LIM-020,
// Q-LIM-23): "cached-hour", "uncached-hour", "upstream-hour", "day", "parallel" or "refused-hour", with qu for a figure that
// counts bytes or downloads in progress. A request no such figure refused gets nothing. told caps the wait of t.
func SetRefusalPolicy(h http.Header, c *limits.Charge, told ToldWait) {
	p, ok := c.RefusalPolicy()
	if !ok {
		return
	}
	policy := `"` + p.Name + `";q=` + strconv.FormatInt(p.Quota, 10) + ";w=" + strconv.FormatInt(int64(p.Window/time.Second), 10)
	if p.Unit != "" {
		policy += `;qu="` + p.Unit + `"`
	}
	h.Add("RateLimit-Policy", policy)
	h.Add("RateLimit", `"`+p.Name+`";r=0;t=`+told.seconds(p.Reset, 0))
}

// Write counts and paces.
func (w *Writer) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.c.Streaming() {
		return w.ResponseWriter.Write(p)
	}
	if w.c.Download() && !w.paced {
		w.paced = true
		w.pace = w.e.Pacer(w.c, false)
	}
	if w.pace == nil {
		n, err := w.ResponseWriter.Write(p)
		w.c.AddCached(n)
		return n, err
	}
	written := 0
	for len(p) > 0 {
		chunk := p
		if len(chunk) > limits.PaceChunk {
			chunk = chunk[:limits.PaceChunk]
		}
		if err := w.pace.Wait(w.ctx, len(chunk)); err != nil {
			return written, err
		}
		n, err := w.ResponseWriter.Write(chunk)
		w.c.AddCached(n)
		written += n
		if err != nil {
			return written, err
		}
		p = p[len(chunk):]
	}
	return written, nil
}

// Flush passes a flush on.
func (w *Writer) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap gives http.ResponseController the writer below.
func (w *Writer) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Close ends the pace of the body.
func (w *Writer) Close() {
	if w.pace != nil {
		w.pace.Close()
		w.pace = nil
	}
}

// Log writes the fields of R-LIM-030 into the request log: limits_subject, limits_place, limits_rule, limits_outcome,
// bytes_cached, bytes_uncached, and for a refusal of the limits the limiter and the mode.
func Log(ctx context.Context, c *limits.Charge) {
	ri := observability.RequestInfoFrom(ctx)
	if ri == nil || c == nil {
		return
	}
	cached, uncached := c.Totals()
	ri.SetLimits(observability.LimitsFields{
		Subject: c.Subject.String(), Place: c.Resolution.Place.LogName(), Rule: c.Resolution.Rule.LogID(), Outcome: c.Outcome(),
		BytesCached: cached, BytesUncached: uncached,
	})
	if c.Addressed.Project != "" {
		ri.AddressedRepo(c.Addressed.String())
	}
	if lim := c.Limiter(); lim != "" {
		ri.SetLimit(lim, c.CounterMode())
	}
}

// SetPolicies sets the RateLimit fields of the request figures (R-LIM-020): added, not set, beside the endpoint's class and
// the class of R-API-016. told caps the wait of a figure with no request left.
func SetPolicies(h http.Header, ps []limits.Policy, told ToldWait) {
	for _, p := range ps {
		w := int64(p.Window / time.Second)
		h.Add("RateLimit-Policy", `"`+p.Name+`";q=`+strconv.FormatInt(p.Quota, 10)+";w="+strconv.FormatInt(w, 10))
		h.Add("RateLimit", `"`+p.Name+`";r=`+strconv.FormatInt(p.Remaining, 10)+";t="+told.seconds(p.Reset, p.Remaining))
	}
}
