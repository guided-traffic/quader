package v1

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/qname"
)

// Stage 7 of the chain (R-ARCH-005): the general rate-limit classes of the management API (R-API-016) and, on the protocol
// paths, the download limits of usage-and-limits.md. Each class is a cluster-scoped limiter of R-ARCH-034, so a bucket admits
// the same budget whichever replica a request reaches.
//
//	read       safe methods on /api/v1/, no image  bucket: the principal (token ID, or session user)
//	write      unsafe methods on /api/v1/          bucket: the principal
//	anonymous  the same without credentials        bucket: the client address prefix of R-LIM-002
//	image      the three reads of a picture        bucket: the principal, or the client address prefix without credentials
//
// The protocol paths (/api/<format>/…, /files/… and everything below /v2/, R-LIM-005) are counted by the figures of the
// download limits, per subject and place (limits.Engine.Check, one round trip). In audit nothing on them is refused or slowed,
// by a figure or by a class (Q-LIM-4, the owner's decision of 2026-11-19): every figure records would_limit. In enforce the
// figures refuse, and beside them the class package_write of R-API-016 keeps a bucket of its own per subject for the unsafe
// methods (R-LIM-001) until the upload figures exist (Q-LIM-27); its counter travels in the same round trip as the request
// windows. The figures leave out a request on a known repository whose artifacts are not public, which the decision point
// answers with the challenge (RateLimitOptions.Challenged, Q-API-290, R-LIM-005).
//
// The stage runs after authentication, so the principal is known. The class an endpoint applies on top of these is R-EP-015.

// Names of the limiters and values of the class label.
const (
	LimiterRead      = "api_read"
	LimiterWrite     = "api_write"
	LimiterAnonymous = "api_anonymous"
	LimiterImage     = "api_image"

	LimiterPackageWrite = "api_package_write"
)

func classOf(name string) string { return strings.TrimPrefix(name, "api_") }

// RateLimitOptions configure [NewRateLimit].
type RateLimitOptions struct {
	Config   config.APIRateLimits
	Limiters *kv.LimiterSet
	// IsAdmin reports whether the caller holds the admin capability; with
	// api.rate_limits.exempt_admins it bypasses the limits. Nil means nobody is
	// exempt.
	IsAdmin func(r *http.Request) bool
	// Registry receives quader_api_rate_limited_total{class}; nil registers nothing.
	Registry prometheus.Registerer
	// Challenged reports a package request without a credential that the decision point answers with the challenge whatever
	// its route, at no more cost than a decision in memory: [ChallengedByLevels]. The download limits do not charge such a
	// request (Q-API-290). Nil charges every package request without a credential.
	Challenged func(r *http.Request) bool
	// UploadStep reports whether the request reaches a route that is a step of an upload ([dispatch.Dispatcher.UploadStepRoute]):
	// package_write does not count it (R-LIM-005). Nil counts every unsafe request but the registry's token request.
	UploadStep func(r *http.Request) bool
	// Limits is the engine of the download limits, which every role wires; nil (a test of the management API's classes alone)
	// limits nothing on the protocol paths.
	Limits *limits.Engine
	// IsAdministrator reports whether the caller's principal holds the role admin now, whatever the token's scope: the
	// administrator of R-LIM-012 (Q-LIM-18). Nil means nobody is.
	IsAdministrator func(r *http.Request) bool
	// Repo is the repository a protocol request names for the download limits (R-LIM-005), which knows a host bound to a
	// repository (R-EP-007); nil reads the address alone (httplimit.Repo).
	Repo func(r *http.Request) qname.Repo
}

// LevelReader is the part of the grant index [ChallengedByLevels] reads; *authz.Index implements it.
type LevelReader interface {
	Levels(key qname.Repo) (artifacts, wiki authz.Level, ok bool)
}

// ChallengedByLevels is [RateLimitOptions.Challenged] on the grant index that index returns. The anonymous subject holds no
// grant, so only a public level admits it (R-AUTHZ-033), and the format dispatcher decides the route's action on the
// repository before a handler, a body or a repository lookup runs (R-ARCH-011): a request whose address names a repository
// the index holds with artifacts that are not public is answered with the challenge, and costs no more than a decision in
// memory. A NuGet client sends each request without its configured credentials first and repeats it with them after that 401
// (R-NUGET-012); the class of a request without a credential is meant for callers who read without one, not for that first
// attempt. A repository the index does not hold is charged: the request asks PostgreSQL whether it was just created before it
// is decided (R-ARCH-011 step 2). So are a path that names no repository, a raw-file path and a replica without an index.
//
// The registry is the same case with every client (R-OCI-004): a registry client sends its first request without a credential
// to learn the token endpoint from the 401, the version check GET /v2/ before any other. The version check names no repository
// and is answered with the challenge from memory whoever asks; a path below /v2/<project>/<key>/ is judged as an
// /api/<format>/ one. Charged to the address, a build farm behind one address would get 429 where its clients expect the
// challenge, and no client signs in after a 429. The token endpoint and the catalog are not part of this: they have limits
// of their own or list what the caller may see.
//
// A push is the same case at a repository of public artifacts too (Q-OCI-225): a registry client sends its writes there
// without a credential first, a HEAD of each blob and then the upload's POST, and no route of the registry admits a write
// without one. The HEADs are reads and are charged; a write is answered with the challenge whatever the level. A POST of
// another format can be a read (npm's audit), so this holds for the registry's paths alone.
//
// matrix reports whether a format reads matrix parameters after the repository key of its address (catalog.Facts.MatrixParameters,
// formats/maven.md Q-MVN-51): the path is read without them, as the dispatcher serves it, so the document a Maven client reads without
// a credential from a deploy URL with properties is answered with the challenge as it is without them.
func ChallengedByLevels(index func() LevelReader, matrix func(format string) bool) func(r *http.Request) bool {
	return func(r *http.Request) bool {
		path, _ := qname.CutAddressMatrix(r.URL.EscapedPath(), matrix)
		if path == "/v2/" || path == "/v2" {
			return true
		}
		registry := false
		a, ok := qname.ParseAddress(path)
		if ok && a.Family != qname.FamilyAPI {
			return false
		}
		if !ok {
			if a, ok = qname.ParseRegistryAddress(path); !ok {
				return false
			}
			registry = true
		}
		idx := index()
		if idx == nil {
			return false
		}
		artifacts, _, known := idx.Levels(a.Repo)
		if !known {
			return false
		}
		if registry && r.Method != http.MethodGet && r.Method != http.MethodHead {
			return true
		}
		return artifacts != authz.LevelPublic
	}
}

// MatrixFormat reports whether a format reads matrix parameters after the repository key of its address, from the process's catalog
// (catalog.Facts.MatrixParameters, formats/maven.md Q-MVN-51): the question the readers of an address outside the dispatcher ask
// before they cut them (qname.CutAddressMatrix).
func MatrixFormat(format string) bool {
	e, ok := catalog.Default().Lookup(format)
	return ok && e.MatrixParameters
}

// toldWait is the wait a client of the request's path is told (catalog.BastionFacts.CapRetryAfter): the format of /api/<format>/, whose
// error shape renders the path's refusals, says the longest one; nil, the true wait, for every other path.
func toldWait(r *http.Request) httplimit.ToldWait {
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/")
	if !ok {
		return nil
	}
	format, _, _ := strings.Cut(rest, "/")
	e, ok := catalog.Default().Lookup(format)
	if !ok {
		return nil
	}
	return e.Bastion.CapRetryAfter
}

type classLimiter struct {
	l       *kv.Limiter
	policy  string // the RateLimit-Policy member after the class name, "q=200;w=4"
	limited prometheus.Counter
}

// NewRateLimit builds stage 7. With api.rate_limits.enabled false, or without limiters, the classes of R-API-016 are off; the
// download limits of the protocol paths are not R-API-016's and stay while there is an engine (o.Limits).
func NewRateLimit(o RateLimitOptions) (func(http.Handler) http.Handler, error) {
	if !o.Config.Enabled || o.Limiters == nil {
		if o.Limits == nil {
			return func(next http.Handler) http.Handler { return next }, nil
		}
		st := protocolStage{o: o, classesOff: true, gates: &slotGates{}}
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if httplimit.ProtocolRequest(r) && familyServed(r) {
					st.serve(w, r, next)
					return
				}
				next.ServeHTTP(w, r)
			})
		}, nil
	}
	rejected := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "quader_api_rate_limited_total",
		Help: "Requests refused with 429 by the general rate limits, by class.",
	}, []string{"class"})
	if o.Registry != nil {
		if err := o.Registry.Register(rejected); err != nil {
			return nil, err
		}
	}
	mk := func(name string, rate float64, burst int) classLimiter {
		l := o.Limiters.NewLimiter(name, kv.ScopeCluster, rate, burst)
		w := int64(l.Window() / 1e9)
		return classLimiter{
			l: l, limited: rejected.WithLabelValues(classOf(name)),
			policy: `"` + classOf(name) + `";q=` + strconv.Itoa(burst) + ";w=" + strconv.FormatInt(w, 10),
		}
	}
	classes := map[string]classLimiter{
		LimiterRead:      mk(LimiterRead, o.Config.Read.RequestsPerSecond, o.Config.Read.Burst),
		LimiterWrite:     mk(LimiterWrite, o.Config.Write.RequestsPerSecond, o.Config.Write.Burst),
		LimiterAnonymous: mk(LimiterAnonymous, o.Config.Anonymous.RequestsPerSecond, o.Config.Anonymous.Burst),
		LimiterImage:     mk(LimiterImage, o.Config.Image.RequestsPerSecond, o.Config.Image.Burst),

		LimiterPackageWrite: mk(LimiterPackageWrite, o.Config.PackageWrite.RequestsPerSecond, o.Config.PackageWrite.Burst),
	}
	st := protocolStage{o: o, classes: classes, gates: &slotGates{}}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !limitedPath(r.URL.Path) || !familyServed(r) {
				next.ServeHTTP(w, r)
				return
			}
			if httplimit.ProtocolRequest(r) {
				st.serve(w, r, next)
				return
			}
			if o.Config.ExemptAdmins && o.IsAdmin != nil && o.IsAdmin(r) {
				next.ServeHTTP(w, r)
				return
			}
			name, bucket := classify(r)
			c := classes[name]
			v := c.l.TakeAt(r.Context(), bucket, httpserver.InfoFrom(r.Context()).Received)
			setRateLimitFields(w, c, name, v, toldWait(r))
			if v.Allowed {
				next.ServeHTTP(w, r)
				return
			}
			httplimit.GiveBackEndpointClass(r.Context())
			c.limited.Inc()
			httpserver.Problem(w, r, classRefusal(v))
		})
	}, nil
}

func classRefusal(v kv.Verdict) error {
	return errs.E(errs.RateLimited, errs.CodeRateLimited,
		"Too many requests; retry after the period in the Retry-After header.", errs.WithRetryAfter(v.RetryAfter))
}

// protocolStage is stage 7 on a protocol path (R-LIM-005): the subject, the place, the request windows and the block of the
// download limits, and the package class of R-API-016 that is in force, in one round trip.
type protocolStage struct {
	o       RateLimitOptions
	classes map[string]classLimiter
	// classesOff: api.rate_limits.enabled is false, so no class of R-API-016 applies.
	classesOff bool
	gates      *slotGates
}

// slotGates are the gates of the endpoints of the replica, each with the shares of the endpoint's request slots that waiting
// downloads and one subject's transfers may hold (R-LIM-024, Q-LIM-60, Q-LIM-17250).
type slotGates struct{ m sync.Map }

// of is the gate of an endpoint; nil outside a chain bound to one.
func (g *slotGates) of(ep *httpserver.Endpoint) *limits.SlotGate {
	if g == nil || ep == nil || ep.MaxInFlight() <= 0 {
		return nil
	}
	if v, ok := g.m.Load(ep); ok {
		return v.(*limits.SlotGate)
	}
	v, _ := g.m.LoadOrStore(ep, limits.NewSlotGate(ep.MaxInFlight()))
	return v.(*limits.SlotGate)
}

func (s protocolStage) serve(w http.ResponseWriter, r *http.Request, next http.Handler) {
	ctx := r.Context()
	p := httpcaller.PrincipalFrom(ctx)
	// A preflight is not a request of the protocol, and a request without a credential that the decision point is certain to
	// answer with the challenge is no request of a subject (Q-API-290, R-LIM-005).
	if r.Method == http.MethodOptions || s.o.Limits == nil || (p.Anonymous && s.o.Challenged != nil && s.o.Challenged(r)) {
		next.ServeHTTP(w, r)
		return
	}
	admin := s.o.IsAdministrator != nil && s.o.IsAdministrator(r)
	caller := httplimit.CallerOf(r, p, admin)
	subject, _ := limits.SubjectOf(caller)
	name := packageClass(r, s.o.Limits.Mode(), s.o.UploadStep)
	if s.classesOff {
		name = ""
	}
	if name != "" && s.o.Config.ExemptAdmins && s.o.IsAdmin != nil && s.o.IsAdmin(r) {
		name = ""
	}
	received := httpserver.InfoFrom(ctx).Received
	repo := func(r *http.Request) qname.Repo { return httplimit.Repo(r, MatrixFormat) }
	if s.o.Repo != nil {
		repo = s.o.Repo
	}
	charge := s.o.Limits.Begin(caller, repo(r))
	charge.SetSlotGate(s.gates.of(httpserver.EndpointFrom(ctx)))
	if bastionmain.StatesForHead(ctx) {
		// The GET a Bastion sends for a caller's HEAD of a document is charged as that HEAD (R-BAS-059, Q-BAS-481); whether the route
		// is a document's is known only behind this stage (Q-BAS-482).
		charge.NoDownload(func() bool { return bastionmain.ForHead(ctx) })
	}
	if r.URL.Path == httplimit.TokenPath {
		charge.DeferRequestFigures() // the token service charges its subject after it authenticated (R-LIM-003)
	}
	told := toldWait(r)
	var check limits.ClassCheck
	if name != "" {
		c := s.classes[name]
		check = func(take *kv.LimitOp) func(kv.LimitResult, error) error {
			decide := c.l.BatchTake(take, subject.String(), received)
			return func(res kv.LimitResult, err error) error {
				v := decide(res, err)
				setRateLimitFields(w, c, name, v, told)
				if v.Allowed {
					if err != nil && !res.Admitted {
						c.l.GiveBack(ctx, v) // on the replica's share the request windows or the block refused it after the class
					}
					return nil
				}
				c.limited.Inc()
				return classRefusal(v)
			}
		}
	}
	st := s.o.Limits.Check(ctx, charge, received, check)
	httplimit.SetPolicies(w.Header(), st.Policies, told)
	if st.Err != nil {
		httplimit.GiveBackEndpointClass(ctx)
		httplimit.SetRefusalPolicy(w.Header(), charge, told)
		httplimit.Log(ctx, charge)
		s.o.Limits.Finish(charge)
		httpserver.Problem(w, r, st.Err)
		return
	}
	cw := httplimit.Wrap(ctx, w, s.o.Limits, charge, told)
	defer func() {
		cw.Close()
		httplimit.Log(ctx, charge)
		s.o.Limits.Finish(charge)
	}()
	next.ServeHTTP(cw, r.WithContext(limits.WithCharge(ctx, charge)))
}

// packageClass is the class of R-API-016 in force for a protocol request: package_write for an unsafe method in enforce until
// the upload figures exist (Q-LIM-27); none in audit, which refuses and slows nothing on a protocol path (Q-LIM-4), and none
// for a safe method, which the figures count. The class counts what publishes, so a request whose route is a step of an upload and
// the registry's token request are in none either (Q-LIM-34980): the figures count every one of them. step says which request is one;
// nil says none.
func packageClass(r *http.Request, mode limits.Mode, step func(*http.Request) bool) string {
	safe := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
	if mode != limits.ModeEnforce || safe || r.URL.Path == httplimit.TokenPath || (step != nil && step(r)) {
		return ""
	}
	return LimiterPackageWrite
}

// limitedPath reports whether a path lies in a family stage 7 limits: the management API and the protocol paths. The stage
// asks [familyServed] as well: a path of a family the endpoint does not serve is limited no more than an unknown path is.
func limitedPath(p string) bool {
	if p == ExchangePath {
		return false
	}
	return isAPIPath(p) || httplimit.ProtocolPath(p)
}

// ExchangePath is the CI token exchange (R-CI-007). The general API rate limit skips it: its own limiters,
// ci_exchange_address before the body is read and ci_exchange_subject after the subject token passed validation,
// bound it cluster-wide (R-CI-021), and a request of a runner fleet behind one NAT address must not spend the
// anonymous class of every other caller of that address.
const ExchangePath = "/api/v1/auth/oidc/token"

// classify picks the limiter and the bucket of a request of the management API.
func classify(r *http.Request) (limiter, bucket string) {
	p := httpcaller.PrincipalFrom(r.Context())
	if p.Anonymous {
		// The address of an anonymous subject of R-LIM-002: an IPv6 client holds its whole /64, so a bucket per address would be one
		// per request for it, and an IPv4-mapped address is its IPv4 address.
		limiter = LimiterAnonymous
		if imageRead(r) {
			limiter = LimiterImage
		}
		return limiter, limits.AddressPrefix(httpserver.InfoFrom(r.Context()).Client)
	}
	limiter = LimiterWrite
	// The interface of a Bastion has read semantics whatever the method: its check and its report of downloads
	// are POSTs that change no package content, and the write class is sized for a person's changes (R-BAS-008).
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || p.Kind == httpcaller.KindBastion {
		limiter = LimiterRead
	}
	if imageRead(r) {
		limiter = LimiterImage
	}
	switch {
	case p.Credential.TokenID != "":
		bucket = "token:" + p.Credential.TokenID
	case p.ID != "":
		bucket = "principal:" + p.ID
	default:
		bucket = "name:" + p.Name
	}
	return limiter, bucket
}

// imagePath is the path of one of the three image reads of R-API-055.
var imagePath = regexp.MustCompile(`^/api/v1/(?:avatars|projects/[^/]+/(?:repositories/[^/]+/)?avatar)/[0-9a-f]{64}$`)

// imageRead reports whether a request reads the image of a user, a project or a repository. A page of a list asks for one per row, all
// at once, so they have a class of their own and leave the class of the reads to the lists themselves (R-API-016, Q-API-621).
func imageRead(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) && imagePath.MatchString(r.URL.Path)
}

// setRateLimitFields sets RateLimit-Policy and RateLimit of
// draft-ietf-httpapi-ratelimit-headers (R-API-016). During the fallback q and
// r describe the replica's share. told caps the wait of a class with nothing left; the management API tells the true one.
func setRateLimitFields(w http.ResponseWriter, c classLimiter, name string, v kv.Verdict, told httplimit.ToldWait) {
	class := classOf(name)
	policy := c.policy
	if v.Mode != kv.ModeCluster {
		policy = `"` + class + `";q=` + strconv.Itoa(v.Limit) + ";w=" + strconv.FormatInt(int64(v.Window/1e9), 10)
	}
	// Added, not set: the endpoint's class (R-EP-015) runs before this stage and
	// its policy is a member of the same structured list.
	w.Header().Add("RateLimit-Policy", policy)
	w.Header().Add("RateLimit", `"`+class+`";r=`+strconv.Itoa(v.Remaining)+";t="+told.Seconds(v.Reset, int64(v.Remaining)))
}

// HeaderBuild names the build of the web interface the replica serves (R-API-017, R-UI-213): the window that runs another build
// loads its next navigation from the server.
const HeaderBuild = "Quader-Build"

// EdgeStage composes the stages of the management API that sit at the chain's
// stage 7: the response headers of R-API-017, CORS (R-API-018) and the rate
// limits (R-API-016), in this order, so a preflight is answered before it
// counts against a limit. build is the web interface's build ([HeaderBuild]),
// empty for a replica that serves none.
func EdgeStage(cors func(http.Handler) http.Handler, limit func(http.Handler) http.Handler, build string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		h := next
		if limit != nil {
			h = limit(h)
		}
		if cors != nil {
			h = cors(h)
		}
		return apiHeaders(h, build)
	}
}

// apiHeaders sets the response headers every /api/v1/ answer carries
// (R-API-017) where the endpoint serves the management API, and the build of
// the web interface where the replica serves one. X-Content-Type-Options
// and X-Request-Id come from the chain. A handler may replace Cache-Control (the
// problem catalog is cacheable).
func apiHeaders(next http.Handler, build string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if apiRequest(r) {
			setAPIHeaders(w.Header())
			if build != "" {
				w.Header().Set(HeaderBuild, build)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// familyServed reports whether the endpoint whose listener accepted the request serves the route family of its path, as
// the process's role narrowed it: [httpserver.Endpoint.ServesRequest], the question the authentication stage asks through
// auth.EndpointRules.Served. Outside a chain bound to an endpoint every family is served. Every path-based rule of this
// stage and of [Preflight] asks it before it applies (R-EP-005, Q-ARCH-306): a request of a family the endpoint does not
// serve gets no header of the management API, no CORS answer and no rate-limit class, so before and after authentication
// its answer is the one of an unknown path.
func familyServed(r *http.Request) bool {
	e := httpserver.EndpointFrom(r.Context())
	return e == nil || e.ServesRequest(r.URL.Path)
}

// apiRequest reports whether the request is one of the management API on an endpoint that serves it.
func apiRequest(r *http.Request) bool { return isAPIPath(r.URL.Path) && familyServed(r) }

func setAPIHeaders(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "no-referrer")
}
