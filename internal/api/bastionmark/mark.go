// Package bastionmark is the Mark stage of the Bastion chain on the main installation (R-BAS-013, R-BAS-014,
// R-BAS-052, R-BAS-059, Q-BAS-52, Q-BAS-70): for a request that carries a bastionmain.Recognition it installs the
// bastionmain.RouteObserver, refuses the writes a Bastion token must never make, and adds the marking headers
// at the status line; for every other request it strips every iface.HeaderPrefix header from the response, so
// that an ordinary caller never learns its own shape. No format code is involved: the stage knows the route
// from the observer calls of the dispatcher, of the raw file handler and of the registry's token service and
// catalog, the shape from the bastionmain.ShapeResolver, and what the lookups and the download recording found
// from the bastionmain.Absence record.
//
// It is an edge package because it reads the caller the authentication stage found (caller.Principal).
package bastionmark

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/registry/route"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/hopmark"
)

// Watch is what the marking tells of a forward ([bastionmain.Watch]).
type Watch interface {
	// BytesOf is where the body bytes of the registration's forwards are added, nil for nowhere.
	BytesOf(rec bastionmain.Recognition) *atomic.Int64
	// NotDistributed takes the name of a repository the Bastion does not distribute, CredentialRefused a credential that was refused.
	NotDistributed(rec bastionmain.Recognition, name qname.Repo)
	CredentialRefused(rec bastionmain.Recognition)
}

// Options configure [New].
type Options struct {
	// Shapes computes the caller's read shape on the addressed repository (R-BAS-012). Required for a shape in
	// the marking; without it no response is `shared` or `private`.
	Shapes bastionmain.ShapeResolver
	// Metrics counts the forwarded requests by registration and class; nil counts nothing.
	Metrics *bastionmain.Metrics
	// Watch adds up over the replicas the body bytes of the forwards, the names they ask for that the Bastion does not distribute and the
	// credentials they are refused for (R-BAS-9350); nil adds up nothing.
	Watch Watch
	// Distributes reports whether the Bastion of a registration distributes the repository, false for one that does not exist (R-AUTHZ-043,
	// authz.Index.Distributes); true while nothing can tell. Nil counts no name.
	Distributes func(bastionID string, key qname.Repo) bool
	// Log receives what the stage cannot say on the wire; nil discards it.
	Log *slog.Logger
	// Limits names what the Bastion charges a signed-in caller against at its place (R-BAS-096, Q-BAS-328): the subject's key and
	// the rule the main installation resolved, which the marking states in Quader-Bastion-Limits beside the token subject; nil
	// states none.
	Limits func(ctx context.Context, p caller.Principal, bastionID string) *iface.SubjectLimits
	// HopMark is the installation's own loop mark (R-REPO-025). A document answered to a request that carries it is the answer to a
	// loop, in which no remote is asked anything: its class is pass, so that no Bastion keeps it for the callers without the mark.
	// Nil recognises none.
	HopMark *hopmark.Self
}

// Marker is the Mark stage.
type Marker struct{ o Options }

// New returns the stage over its options.
func New(o Options) *Marker {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Marker{o: o}
}

// Stage returns the middleware for bastionmain.Stages.Mark.
func (m *Marker) Stage() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec, ok := bastionmain.RecognitionFrom(r.Context())
			if !ok {
				next.ServeHTTP(&stripWriter{ResponseWriter: w}, r)
				return
			}
			st := &state{
				m: m, rec: rec, subject: iface.Subject{Kind: iface.SubjectInvalid}, ctx: r.Context(), presents: bastionmain.PresentsCredential(r),
			}
			ctx, absence := bastionmain.WithAbsence(r.Context())
			st.absence = absence
			ctx = caller.WithPrincipalNote(ctx, st.noteCaller)
			ctx = bastionmain.WithObserver(ctx, &observer{st: st})
			next.ServeHTTP(&markWriter{ResponseWriter: w, st: st}, r.WithContext(ctx))
		})
	}
}

// state is what one recognized request tells the marking: the caller, the route, the shape and the lookups.
type state struct {
	m       *Marker
	rec     bastionmain.Recognition
	absence *bastionmain.Absence
	// ctx is the request's context, for the subject's limits (Options.Limits).
	ctx context.Context
	// presents says that the forward carries a credential which a 401 can be about.
	presents bool

	mu sync.Mutex
	// subject is the caller the main installation accepted: invalid until the authentication stage accepts one, so also on the
	// stage's 429 and 503, which are no verdict on the credential (R-BAS-013). A token it accepted stands whatever the handler
	// answers (Q-BAS-604).
	subject iface.Subject
	// grant is the grant of a registry token (R-OCI-005), nil for every other credential: a ceiling the decision point does
	// not see, so the read shape is capped at partial (R-BAS-052, Q-BAS-167) and a package shape is full only on an image
	// the grant holds pull on (R-BAS-082).
	grant *caller.RegistryGrant
	match *bastionmain.RouteMatch
	kind  string
	read  iface.Read
	// whole is the shape on the repository before the registry cap, "" when none was computed.
	whole iface.Read
	// decided holds what Decided was told: the request's context, the subject and the index the request decides on, so that
	// the package shape is computed at the status line on the same index (R-BAS-082).
	decided *decision
	// accepted says that a stage accepted a caller, link that it is a link, whether that opens its file or not, allowed that the decision
	// allowed the request and its repository resolved; asked holds the repositories the registry root was asked about besides a route's
	// ([NoteRepositories]).
	accepted, link, allowed bool
	asked                   []qname.Repo
}

// decision is the subject and the index of a request's decision, with the request's context.
type decision struct {
	ctx context.Context
	sub authz.Subject
	idx *authz.Index
}

// noteCaller is called by the authentication stage with the caller it accepted. The subject of the marking is
// the token with its principal and expiry, the anonymous caller, or invalid for a credential the Bastion cannot
// use as one (a session cookie). A registry token is the token it was issued for, with the registry token's own
// expiry (auth.Credential.ExpiresAt is that, R-BAS-052), and its grant is remembered for the cap of its shapes.
func (s *state) noteCaller(p caller.Principal) {
	sub := iface.Subject{Kind: iface.SubjectInvalid}
	switch {
	case p.Kind == caller.KindLink:
		// A link that opens its file is the link subject, named by the link's ID, which a token entry of the feed names when the
		// link is revoked or its file deleted, and by its creator, whom a principal entry names when the creator's access narrows
		// (R-BAS-139); a link that opens nothing stays invalid. A throttled address and an outage are no statement about the link,
		// which the Bastion reads from the status (429, 503) and keeps nothing of.
		if l := p.Credential.Link; l.Opens() && l.Creator != nil && l.Creator.ID != "" {
			sub = iface.Subject{Kind: iface.SubjectLink, TokenID: p.Credential.TokenID, PrincipalID: l.Creator.ID}
		}
	case p.Anonymous:
		sub = iface.Subject{Kind: iface.SubjectAnonymous}
	case p.Credential.TokenID != "" && p.ID != "":
		sub = iface.Subject{Kind: iface.SubjectToken, TokenID: p.Credential.TokenID, PrincipalID: p.ID, ExpiresAt: p.Credential.ExpiresAt}
		if s.m.o.Limits != nil {
			sub.Limits = s.m.o.Limits(s.ctx, p, s.rec.BastionID)
		}
	}
	s.mu.Lock()
	s.subject, s.grant, s.accepted, s.link = sub, p.Credential.Registry, true, p.Kind == caller.KindLink
	s.mu.Unlock()
}

// NoteCaller tells the marking of a recognized Bastion request who the caller of a route turned out to be when the route
// authenticates the credential of its request itself and not the chain's authentication stage: the registry's token
// service, which presents the Basic credential or the form's password of a token request to the stage on its own
// (R-OCI-004, R-BAS-051). The marking then states that caller (Q-BAS-187), as it states the caller the chain's stage
// accepted on every other route; a token the service refuses is never noted, so its 401 is invalid. Before its verdict, on its
// 429, 503 and 405, the caller the chain's stage noted stands: the anonymous one. It is a no-op on a request that is no recognized
// Bastion request.
func NoteCaller(ctx context.Context, p caller.Principal) {
	if o, ok := bastionmain.ObserverFrom(ctx).(*observer); ok {
		o.st.noteCaller(p)
	}
}

// NoteRepositories tells the marking of a recognized Bastion request which repositories a request below the registry root asks about where
// no route names them: the scopes of a token request, and the address of a request that the grant of its registry token refuses before the
// dispatcher (R-OCI-005). They count for the rule names_walked (R-BAS-9350) and change nothing of the marking. It is a no-op on a request
// that is no recognized Bastion request.
func NoteRepositories(ctx context.Context, keys ...qname.Repo) {
	if o, ok := bastionmain.ObserverFrom(ctx).(*observer); ok {
		o.st.mu.Lock()
		o.st.asked = append(o.st.asked, keys...)
		o.st.mu.Unlock()
	}
}

// watch counts what the answer to a forward says of somebody who searches for repositories or tries credentials through the Bastion
// (R-BAS-9350). A name counts when its route was matched, the request was not allowed and the Bastion does not distribute the repository,
// whether it exists or not: an anonymous caller hears 401 for either (Q-ARCH-1602), so the status alone tells nothing. A 401 counts when
// the forward carried a credential and no stage accepted a caller for it; the token service's stage accepts the anonymous one before the
// service reads the credential. A link names no repository and is no credential anybody tries here.
func (s *state) watch(status int) {
	watch, distributes := s.m.o.Watch, s.m.o.Distributes
	if watch == nil {
		return
	}
	s.mu.Lock()
	subject, match, asked, accepted, searches := s.subject.Kind, s.match, s.asked, s.accepted, !s.allowed && !s.link
	s.mu.Unlock()
	token := match != nil && match.Name == route.NameToken
	if status == http.StatusUnauthorized && s.presents && (!accepted || token && subject == iface.SubjectAnonymous) {
		watch.CredentialRefused(s.rec)
	}
	if distributes == nil {
		return
	}
	if match != nil && searches && (status == http.StatusNotFound || status == http.StatusUnauthorized) {
		asked = append(slices.Clone(asked), match.Repo)
	}
	for _, key := range asked {
		if !key.IsZero() && !distributes(s.rec.BastionID, key) {
			watch.NotDistributed(s.rec, key)
		}
	}
}

func (s *state) setRoute(mt bastionmain.RouteMatch) {
	s.mu.Lock()
	s.match, s.kind = &mt, mt.Kind
	s.mu.Unlock()
	s.absence.NoteRoute(mt.Kind) // whether a GET's statement of a HEAD holds (bastionmain.ForHead, Q-BAS-482)
}

// observer is the bastionmain.RouteObserver of one recognized request.
type observer struct{ st *state }

// Matched is the backstop of R-BAS-095 behind the recognition, which refuses a forward's path and method as the Bastion does
// (R-BAS-014): it judges the route the request matched, and makes a write read_only before any decision, handler or body read.
// The one forward of a method other than GET and HEAD that passes is a read route that takes a body, which the Bastion sends with
// its body as the format table's readWithBody lists it. A GET or HEAD of a route that writes (the kinds upload, delete and admin)
// is refused too (Q-BAS-571): it begins a write the Bastion would refuse at its next request, as a Hugging Face client's request
// for a Xet write token does, so the client learns at its first request that this address takes no upload.
func (o *observer) Matched(_ http.ResponseWriter, _ *http.Request, mt bastionmain.RouteMatch) (bool, error) {
	st := o.st
	st.setRoute(mt)
	if mt.Method == http.MethodGet || mt.Method == http.MethodHead {
		if writingKind(mt.Kind) {
			return false, st.m.readOnly(mt)
		}
		return false, nil
	}
	if !readRoute(mt) {
		return false, st.m.readOnly(mt)
	}
	return false, nil
}

// readRoute reports whether the route reads: a kind that serves content or documents and the coarse action
// read. A kind this build does not know is no read route.
func readRoute(mt bastionmain.RouteMatch) bool {
	switch mt.Kind {
	case bastionmain.KindDownload, bastionmain.KindMetadata, bastionmain.KindComputed, bastionmain.KindVolatile:
		return mt.Action == authz.Read
	}
	return false
}

// writingKind reports whether a route's kind writes: upload, delete or admin.
func writingKind(kind string) bool {
	return kind == bastionmain.KindUpload || kind == bastionmain.KindDelete || kind == bastionmain.KindAdmin
}

// readOnly is the refusal of a write in the shape of the format: 403 read_only. Its detail names no address
// to publish to: a caller of a Bastion learns nothing of the installation behind it (R-BAS-099 row 1, Q-BAS-338).
func (m *Marker) readOnly(bastionmain.RouteMatch) error {
	return errs.E(errs.Forbidden, errs.CodeReadOnly, errs.ReadOnlyDetail)
}

// Decided computes the caller's read shape on the addressed repository (R-BAS-012). The subject and the
// index are the ones the decision just used, so the shape agrees with the decision of this request; both are
// kept for the shape on the response's package, which is known only at the status line (R-BAS-082).
func (o *observer) Decided(r *http.Request, d bastionmain.RouteDecision) {
	st := o.st
	st.setRoute(d.Match)
	st.mu.Lock()
	st.allowed = true
	st.mu.Unlock()
	if st.m.o.Shapes == nil || d.Index == nil {
		return
	}
	st.mu.Lock()
	st.decided = &decision{ctx: r.Context(), sub: d.Subject, idx: d.Index}
	st.mu.Unlock()
	key := d.Match.Repo
	shapes, err := st.m.o.Shapes.Shapes(r.Context(), d.Index, d.Subject, []qname.Repo{key})
	if err != nil {
		// The marking stays without a shape: the response is `pass`, never shared, and a package of it is partial.
		st.m.o.Log.Warn("bastion: the read shape could not be computed", "repository", key.String(), "error", err)
		return
	}
	st.mu.Lock()
	st.whole = shapes[key].Read
	st.read = bastionmain.CapRegistryShape(st.whole, st.grant != nil)
	st.mu.Unlock()
}

// packageRead is the caller's shape on the response's package pkg of the repository key (R-BAS-080, R-BAS-082): full on every
// package for a full shape on the repository, partial on every package for none or no shape, and the decision point's package
// shape, computed on the index the request decided on, for a partial one; a registry token's grant limits it to the images it
// holds pull on. It runs at the status line, once per response that names a package, outside the state's lock.
func (m *Marker) packageRead(whole iface.Read, d *decision, grant *caller.RegistryGrant, key qname.Repo, pkg string) iface.Read {
	read := iface.ReadPartial
	switch {
	case whole == iface.ReadFull:
		read = iface.ReadFull
	case whole == iface.ReadPartial && d != nil:
		got, err := m.o.Shapes.PackageShapes(d.ctx, d.idx, d.sub, key, []string{pkg})
		if err != nil {
			m.o.Log.Warn("bastion: the read shape of a package could not be computed", "repository", key.String(), "error", err)
			break
		}
		read = got[pkg]
	}
	return bastionmain.CapRegistryPackage(read, grant != nil, grant.PullsImage(key, pkg))
}

// marking derives the headers of the response from the state and the response headers h at the status line.
func (s *state) marking(status int, h http.Header) iface.Marking {
	s.mu.Lock()
	mk := iface.Marking{Class: iface.ClassPass, Interface: iface.InterfaceVersion, Subject: s.subject}
	match, kind, read, whole, decided, grant := s.match, s.kind, s.read, s.whole, s.decided, s.grant
	s.mu.Unlock()
	if status == http.StatusUnauthorized && mk.Subject.Kind != iface.SubjectToken && !insufficientScope(h) {
		// A caller the main installation asks to sign in: whatever it presented is of no use to the Bastion (R-BAS-013). A token
		// that was accepted stands on a handler's 401 as on every other status: that 401 is about the request, a login route that
		// wants another form of the token or a grant that lacks the route's action, and a Bastion would keep invalid as the token's
		// rejection on every route (Q-BAS-604). The challenge is read for the anonymous registry token, which names no token: its
		// client fetches one for the scope the challenge names (R-BAS-052).
		mk.Subject = iface.Subject{Kind: iface.SubjectInvalid}
	}
	if match == nil {
		return mk
	}
	mk.Repository, mk.Read = match.Repo.String(), read
	source := s.source(kind, h)
	content := kind == bastionmain.KindDownload || kind == bastionmain.KindMetadata || kind == bastionmain.KindComputed || source
	switch {
	case content && (status == http.StatusOK || status == http.StatusNotModified):
		// Serving a 200 counted a download when the core's download recording noted it (R-BAS-059); a 304 never does, and neither
		// does a source, whose download the route that named it counted (Q-BAS-570).
		mk.Counted = status == http.StatusOK && s.absence.Counted() && !source
		// The response's package, when every rights decision of the request named the one package (R-BAS-081), and the
		// caller's shape on it (R-BAS-082).
		if pkg := s.absence.Package(); iface.ValidPackage(pkg) {
			mk.Package, mk.PackageRead = pkg, s.m.packageRead(whole, decided, grant, match.Repo, pkg)
		}
		mk.Class = classOf(kind, mk)
		if source {
			mk.Class = iface.ClassArtifact
		}
		if status == http.StatusOK && s.handover() != "" {
			// The serve point answered the forward with the file's 200 without its bytes and noted the handover's value
			// (storage.md R-STOR-095 step 11): only the class handover explains the empty body (R-BAS-073).
			mk.Class = iface.ClassHandover
		}
		// A stored file that a document's route answers is the transfer it is (R-LIM-007), a 304 included: an artifact and a handover say
		// so by their class. It stays on an answer the loop mark makes pass, whose bytes the Bastion passes on (Q-BAS-106140).
		mk.Transfer = s.absence.Downloads() && mk.Class != iface.ClassArtifact && mk.Class != iface.ClassHandover
	case content && status == http.StatusNotFound && mk.Read == iface.ReadFull && s.absence.Absent():
		// absent stays tied to a full shape on the repository (Q-BAS-243).
		mk.Class = iface.ClassAbsent
	}
	if s.looped(mk.Class) {
		mk.Class = iface.ClassPass
	}
	return mk
}

// looped reports whether an answer of the class is told apart by the installation's own loop mark on the request: a document and
// the absence of an item, which a remote that asks its upstream answers otherwise. An artifact is its bytes whoever asks.
func (s *state) looped(c iface.Class) bool {
	switch c {
	case iface.ClassShared, iface.ClassPrivate, iface.ClassAbsent:
		return s.m.o.HopMark.Refuse(s.ctx) != nil
	}
	return false
}

// source reports whether the answer is the stored file a Bastion asked for as the source of a volatile route's answer (R-BAS-021,
// Q-BAS-570): a forward that carried the ask, a volatile route, and an answer with a validator, which the serve of a stored item
// writes and a route's own volatile answer (a Xet xorb, a token) does not. It is marked artifact, so the Bastion keeps it and serves
// the route's answers from it.
func (s *state) source(kind string, h http.Header) bool {
	return s.rec.Sourced && !s.rec.Route && kind == bastionmain.KindVolatile && h.Get("Etag") != ""
}

// handover is the encoded value of the handover the serve point noted for a forward that offered one (R-BAS-073), "" for none:
// the class handover and the header Quader-Bastion-Handover go to a recognized forward that carried the offer and to nothing
// else.
func (s *state) handover() string {
	if !s.rec.Offered || s.rec.Route {
		return ""
	}
	return s.absence.Handover()
}

// classOf is the class of a 200 or 304 of a content route: an artifact for a download; for a document, shared when the caller
// reads the whole repository or the whole package the document belongs to (Q-BAS-244), private for any other shape, and pass
// without one.
func classOf(kind string, mk iface.Marking) iface.Class {
	if kind == bastionmain.KindDownload {
		return iface.ClassArtifact
	}
	switch {
	case mk.Read == iface.ReadFull || (mk.Package != "" && mk.PackageRead == iface.ReadFull):
		return iface.ClassShared
	case mk.Read == iface.ReadPartial || mk.Read == iface.ReadNone:
		return iface.ClassPrivate
	}
	return iface.ClassPass
}

// insufficientScope reports whether a 401's challenge says error="insufficient_scope" (RFC 6750 section 3.1): the
// enforcement point's refusal of a registry token whose grant lacks the route's action (R-OCI-004).
func insufficientScope(h http.Header) bool {
	for _, v := range h.Values("WWW-Authenticate") {
		if strings.Contains(strings.ToLower(v), `error="`+registrytoken.ErrorInsufficientScope+`"`) {
			return true
		}
	}
	return false
}

// markWriter adds the marking at the status line and counts the body bytes of a recognized forward (R-BAS-090).
type markWriter struct {
	http.ResponseWriter
	st    *state
	wrote bool
	// bytes is the series of quader_bastion_forwarded_bytes_total of this request, nil for an interface route or without metrics.
	bytes prometheus.Counter
	// taken is where the watch adds up the same bytes, nil for an interface route or without a watch.
	taken *atomic.Int64
}

func (w *markWriter) mark(code int) {
	if w.wrote {
		return
	}
	// 1xx informational responses do not start the response.
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		return
	}
	w.wrote = true
	h := w.Header()
	// Nothing below this stage states a marking.
	iface.StripMarking(h)
	if w.st.rec.Route {
		// An interface route has no addressed repository and no caller but the Bastion.
		h.Set(iface.HeaderClass, string(iface.ClassPass))
		h.Set(iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
		return
	}
	mk := w.st.marking(code, h)
	mk.Set(h)
	if mk.Class == iface.ClassHandover {
		// The value is a bearer link for its life (H-12): it goes into this one header, which the Bastion's client strips before
		// its engine sees the answer, and no request log keeps a header (R-OPS-010, R-OPS-013).
		h.Set(iface.HeaderHandover, w.st.handover())
	}
	w.st.watch(code)
	if watch := w.st.m.o.Watch; watch != nil {
		w.taken = watch.BytesOf(w.st.rec)
	}
	if mt := w.st.m.o.Metrics; mt != nil && mt.Forwarded != nil {
		egress := bastionmain.EgressUnlisted
		if w.st.rec.FromEgress {
			egress = bastionmain.EgressListed
		}
		mt.Forwarded.WithLabelValues(w.st.rec.Bastion, string(mk.Class), egress).Inc()
		if mt.ForwardedBytes != nil {
			w.bytes = mt.ForwardedBytes.WithLabelValues(w.st.rec.Bastion, w.st.callerClass())
		}
	}
}

// callerClass is the class of quader_bastion_forwarded_bytes_total: anonymous for the anonymous caller, authenticated for a request
// that carried a credential, whether the authentication stage accepted it or not (R-BAS-090, Q-BAS-306).
func (s *state) callerClass() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subject.Kind == iface.SubjectAnonymous {
		return bastionmain.CallerAnonymous
	}
	return bastionmain.CallerAuthenticated
}

// WriteHeader implements http.ResponseWriter.
func (w *markWriter) WriteHeader(code int) {
	w.mark(code)
	w.ResponseWriter.WriteHeader(code)
}

// Write implements http.ResponseWriter.
func (w *markWriter) Write(p []byte) (int, error) {
	w.mark(http.StatusOK)
	n, err := w.ResponseWriter.Write(p)
	if w.bytes != nil && n > 0 {
		w.bytes.Add(float64(n))
	}
	if w.taken != nil && n > 0 {
		w.taken.Add(int64(n))
	}
	return n, err
}

// Flush implements http.Flusher.
func (w *markWriter) Flush() {
	w.mark(http.StatusOK)
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap returns the wrapped writer for http.ResponseController.
func (w *markWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// stripWriter removes every iface.HeaderPrefix header from the response of a request that is no recognized
// Bastion request (R-BAS-013).
type stripWriter struct {
	http.ResponseWriter
	wrote bool
}

func (w *stripWriter) strip(code int) {
	if w.wrote || (code >= 100 && code < 200 && code != http.StatusSwitchingProtocols) {
		return
	}
	w.wrote = true
	iface.StripMarking(w.Header())
}

// WriteHeader implements http.ResponseWriter.
func (w *stripWriter) WriteHeader(code int) {
	w.strip(code)
	w.ResponseWriter.WriteHeader(code)
}

// Write implements http.ResponseWriter.
func (w *stripWriter) Write(p []byte) (int, error) {
	w.strip(http.StatusOK)
	return w.ResponseWriter.Write(p)
}

// Flush implements http.Flusher.
func (w *stripWriter) Flush() {
	w.strip(http.StatusOK)
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap returns the wrapped writer for http.ResponseController.
func (w *stripWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
