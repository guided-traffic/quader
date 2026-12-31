package v1

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
)

// The rate-limit class of an endpoint (R-EP-015): a cluster-scoped limiter of
// R-ARCH-034 per class of server.endpoint_rate_limits, which runs at the chain's
// stage 7 for every request on the endpoint, package protocols included, before
// the classes of R-API-016 and R-AUTH-038, which still apply. The bucket key
// holds the endpoint name, so two endpoints that share a class have separate
// budgets. A request the stage after it refuses (a class of R-API-016, the
// request windows or the block of the download limits) is given back to the
// class (Q-LIM-110). The registry's token service authenticates its caller itself,
// after this stage: it moves the request from the address's bucket to that
// caller's (httplimit.MoveEndpointClass).

// EndpointLimiterName is the limiter of a class: endpoint_<class>, with the
// hyphens of a class name as underscores, because a limiter name is lower-case
// words joined by "_" (R-ARCH-034). Class names hold no "_", so no two classes
// share a limiter.
func EndpointLimiterName(class string) string {
	return "endpoint_" + strings.ReplaceAll(class, "-", "_")
}

// EndpointRateLimitOptions configure [NewEndpointRateLimit].
type EndpointRateLimitOptions struct {
	// Endpoint is the endpoint's name, part of every bucket key.
	Endpoint string
	// Class names the class; Limit is its entry of server.endpoint_rate_limits.
	Class string
	Limit config.EndpointRateLimit
	// Limiter is the class's limiter (EndpointLimiterName).
	Limiter *kv.Limiter
}

// NewEndpointRateLimit builds the stage of one endpoint's class. The class name
// of the RateLimit-Policy and RateLimit fields is endpoint:<class>; a refusal is
// 429 rate_limited with Retry-After. The bucket is the token ID, the principal,
// or the client address of an anonymous request (key principal), or always the
// client address (key address); an address is the prefix of usage-and-limits.md R-LIM-002.
func NewEndpointRateLimit(o EndpointRateLimitOptions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			t := &endpointTake{o: o, told: toldWait(r)}
			if err := t.take(ctx, rw.Header(), endpointBucket(ctx, httpcaller.PrincipalFrom(ctx), o.Limit.Key)); err != nil {
				httpserver.Problem(rw, r, err)
				return
			}
			next.ServeHTTP(rw, r.WithContext(httplimit.WithEndpointClass(ctx, t)))
		})
	}
}

// endpointTake is what the endpoint's class took for one request ([httplimit.EndpointClass]): stage 7 gives it back, and the
// registry's token service moves it to the caller it authenticated.
type endpointTake struct {
	o      EndpointRateLimitOptions
	told   httplimit.ToldWait // the wait the clients of the request's path are told
	bucket string
	v      kv.Verdict
}

// take takes one from bucket for the request of ctx and writes the class's RateLimit fields; the error is the class's refusal.
func (t *endpointTake) take(ctx context.Context, h http.Header, bucket string) error {
	v := t.o.Limiter.TakeAt(ctx, t.o.Endpoint+"\x00"+bucket, httpserver.InfoFrom(ctx).Received)
	t.bucket, t.v = bucket, v
	class := `"endpoint:` + t.o.Class + `"`
	setMember(h, "RateLimit-Policy", class, ";q="+strconv.Itoa(v.Limit)+";w="+strconv.FormatInt(int64(v.Window/1e9), 10))
	setMember(h, "RateLimit", class, ";r="+strconv.Itoa(v.Remaining)+";t="+t.told.Seconds(v.Reset, int64(v.Remaining)))
	if v.Allowed {
		return nil
	}
	return errs.E(errs.RateLimited, errs.CodeRateLimited,
		"Too many requests on this endpoint; retry after the period in the Retry-After header.", errs.WithRetryAfter(v.RetryAfter))
}

// Move implements [httplimit.EndpointClass]: the caller's bucket takes the request before the bucket it was in gives it back.
func (t *endpointTake) Move(ctx context.Context, h http.Header, p httpcaller.Principal) error {
	bucket := endpointBucket(ctx, p, t.o.Limit.Key)
	if bucket == t.bucket {
		return nil
	}
	before := t.v
	err := t.take(ctx, h, bucket)
	t.o.Limiter.GiveBack(ctx, before)
	return err
}

// GiveBack implements [httplimit.EndpointClass].
func (t *endpointTake) GiveBack(ctx context.Context) {
	t.o.Limiter.GiveBack(ctx, t.v)
	t.v = kv.Verdict{}
}

// setMember sets the member of a structured list that begins with name, beside the members of the other limits: in its place when
// the response has one, else added.
func setMember(h http.Header, field, name, params string) {
	for i, v := range h.Values(field) {
		if strings.HasPrefix(v, name+";") {
			h.Values(field)[i] = name + params
			return
		}
	}
	h.Add(field, name+params)
}

// endpointBucket is the bucket of a caller's request under the class's key.
func endpointBucket(ctx context.Context, p httpcaller.Principal, key string) string {
	if key == "address" || p.Anonymous || p.Kind == httpcaller.KindLink {
		// A link names a file, not a person: its downloads count at the client address, as an anonymous caller's (R-STOR-113). The
		// address is the anonymous subject's of R-LIM-002, an IPv6 client's /64.
		return "addr:" + limits.AddressPrefix(httpserver.InfoFrom(ctx).Client)
	}
	switch {
	case p.Kind == httpcaller.KindCertificate:
		// The certificate subject is keyed on its certificate's subject (R-EP-015, formats/clamav.md R-CLAMAV-010).
		return "certificate:" + p.Name
	case p.Credential.TokenID != "":
		return "token:" + p.Credential.TokenID
	case p.ID != "":
		return "principal:" + p.ID
	}
	return "name:" + p.Name
}
