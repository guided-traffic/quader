package observability

import (
	"cmp"
	"context"
	"net/http"
	"sync"
)

// RequestInfo collects the facts about one request that only the handlers
// know: the handler name, the principal, the repository. The request log
// middleware creates it, handlers fill it through the setters, and the
// middleware reads it after the response (R-OPS-010). All setters are safe for
// concurrent use and ignore a nil receiver, so code that runs without the
// middleware needs no checks.
type RequestInfo struct {
	mu sync.Mutex
	v  requestFacts
}

type requestFacts struct {
	handler       string
	principal     string
	principalType string
	principalID   string
	tokenID       string
	authMethod    string
	repo          string
	format        string
	cache         string
	denyReason    string
	// refused401 and refused403 are the reasons of the last 401 and 403 rendered for the request (SetRefusal).
	refused401, refused403 string
	limiter                string
	limitMode              string
	remoteAddr             string
	host                   string
	// certSerial and certIssuer are the serial and the issuer of a certificate subject's client certificate (R-OPS-010,
	// formats/clamav.md R-CLAMAV-010); empty for every other request.
	certSerial, certIssuer string
	// limits are the download limits' fields of a request on a protocol path (SetLimits); nil off them.
	limits *LimitsFields
	// delivery is how a download left Quader other than as its bytes: link for a signed link of the object store (storage.md
	// R-STOR-073); empty for every other request.
	delivery string
	// extra are the fields a protocol layer adds to the record (SetField), in the
	// order they were set.
	extra []extraField
}

type extraField struct{ name, value string }

// MaxExtraFields bounds the fields one request adds with SetField.
const MaxExtraFields = 8

type infoKey struct{}

// WithRequestInfo returns ctx carrying a fresh RequestInfo, or ctx itself and
// its RequestInfo when it already has one.
func WithRequestInfo(ctx context.Context) (context.Context, *RequestInfo) {
	if ri := RequestInfoFrom(ctx); ri != nil {
		return ctx, ri
	}
	ri := &RequestInfo{}
	return context.WithValue(ctx, infoKey{}, ri), ri
}

// RequestInfoFrom returns the RequestInfo of ctx, or nil.
func RequestInfoFrom(ctx context.Context) *RequestInfo {
	ri, _ := ctx.Value(infoKey{}).(*RequestInfo)
	return ri
}

func (ri *RequestInfo) set(f func(*requestFacts)) {
	if ri == nil {
		return
	}
	ri.mu.Lock()
	f(&ri.v)
	ri.mu.Unlock()
}

func (ri *RequestInfo) get() requestFacts {
	if ri == nil {
		return requestFacts{}
	}
	ri.mu.Lock()
	defer ri.mu.Unlock()
	return ri.v
}

// SetHandler names the registered handler that serves the request. It is the
// metrics label and the handler field and also the http.route of the span.
func (ri *RequestInfo) SetHandler(name string) { ri.set(func(v *requestFacts) { v.handler = name }) }

// SetPrincipal records the authenticated principal: its display name, its type
// (user, service_account, ci, breakglass, anonymous) and its opaque ID.
func (ri *RequestInfo) SetPrincipal(name, typ, id string) {
	ri.set(func(v *requestFacts) { v.principal, v.principalType, v.principalID = name, typ, id })
}

// SetToken records the ID of the token used (never the token) and the method.
func (ri *RequestInfo) SetToken(tokenID, authMethod string) {
	ri.set(func(v *requestFacts) { v.tokenID, v.authMethod = tokenID, authMethod })
}

// SetClientCert records the serial and the issuer of the client certificate of a certificate subject (R-OPS-010, Q-CLAMAV-12): the
// fields client_cert_serial and client_cert_issuer, which every other request leaves null.
func (ri *RequestInfo) SetClientCert(serial, issuer string) {
	ri.set(func(v *requestFacts) { v.certSerial, v.certIssuer = serial, issuer })
}

// SetAuthMethod records how the request authenticated.
func (ri *RequestInfo) SetAuthMethod(m string) { ri.set(func(v *requestFacts) { v.authMethod = m }) }

// SetRepo records the repository key and format the request addressed.
func (ri *RequestInfo) SetRepo(repo, format string) {
	ri.set(func(v *requestFacts) { v.repo, v.format = repo, format })
}

// AddressedRepo records the repository a request addressed when no handler recorded one with its format: the download limits'
// stage knows the address of every protocol path, the dispatcher the format of the ones it serves.
func (ri *RequestInfo) AddressedRepo(repo string) {
	ri.set(func(v *requestFacts) {
		if v.repo == "" {
			v.repo = repo
		}
	})
}

// SetCache records the cache outcome: hit, miss, stale or negative_hit.
func (ri *RequestInfo) SetCache(c string) { ri.set(func(v *requestFacts) { v.cache = c }) }

// SetDenyReason records why the request was refused, whatever its status: the Bastion's engine names its own refusals so. At the main
// installation no handler calls it (SetRefusal).
func (ri *RequestInfo) SetDenyReason(r string) { ri.set(func(v *requestFacts) { v.denyReason = r }) }

// SetRefusal records why a 401 or 403 that was rendered for the request was refused. It is the record's deny_reason only when the answer
// has that status (denyReasonOf): an entry of a batch is rendered too. The chain calls it (errs.WithRefusalObserver).
func (ri *RequestInfo) SetRefusal(status int, reason string) {
	ri.set(func(v *requestFacts) {
		switch status {
		case http.StatusUnauthorized:
			v.refused401 = reason
		case http.StatusForbidden:
			v.refused403 = reason
		}
	})
}

// denyReasonOf is the record's deny_reason of an answer with status (R-OPS-010): the reason that was set, else why the 401 or 403
// rendered with this status was refused, else one word for a 401 or 403 nobody gave a reason (one written by hand, a Bastion's passed-on
// refusal), else "". The words are the codes of a plain refusal, errs.CodeUnauthenticated and errs.CodeForbidden.
func (v requestFacts) denyReasonOf(status int) string {
	if v.denyReason != "" {
		return v.denyReason
	}
	switch status {
	case http.StatusUnauthorized:
		return cmp.Or(v.refused401, "unauthenticated")
	case http.StatusForbidden:
		return cmp.Or(v.refused403, "forbidden")
	}
	return ""
}

// SetLimit records the limiter and mode of a 429 response.
func (ri *RequestInfo) SetLimit(limiter, mode string) {
	ri.set(func(v *requestFacts) { v.limiter, v.limitMode = limiter, mode })
}

// SetDelivery records how a download was delivered when it was not streamed: link for a signed link of the object store
// (R-OPS-010, storage.md R-STOR-073). The record's field delivery is null for every other request.
func (ri *RequestInfo) SetDelivery(d string) { ri.set(func(v *requestFacts) { v.delivery = d }) }

// SetRemoteAddr records the client address after the trusted-proxy rule.
func (ri *RequestInfo) SetRemoteAddr(a string) { ri.set(func(v *requestFacts) { v.remoteAddr = a }) }

// SetHost records the effective host of the request (R-EP-003), after the
// endpoint's host rule; the record clips it to MaxHost bytes.
func (ri *RequestInfo) SetHost(h string) { ri.set(func(v *requestFacts) { v.host = h }) }

// LimitsFields are the fields of the download limits in the request record of a request on a protocol path (R-OPS-010,
// usage-and-limits.md R-LIM-030): the subject it was charged to, the place and the rule that applied, the outcome, and the
// bytes from the cache and from the upstream.
type LimitsFields struct {
	Subject, Place, Rule, Outcome string
	BytesCached, BytesUncached    int64
}

// SetLimits sets the download limits' fields of the record; a request off the protocol paths has none, and its record names
// them null.
func (ri *RequestInfo) SetLimits(f LimitsFields) {
	ri.set(func(v *requestFacts) { v.limits = &f })
}

// SetField adds a field of the protocol to the request record: the access-log
// fields a package format names (npm-command, npm-session, R-NPM-005). The value
// comes from the client and is clipped when the record is written; a name set
// twice keeps the first value, and more than MaxExtraFields names are ignored.
// It is never used for a decision.
func (ri *RequestInfo) SetField(name, value string) {
	ri.set(func(v *requestFacts) {
		for _, f := range v.extra {
			if f.name == name {
				return
			}
		}
		if len(v.extra) < MaxExtraFields {
			v.extra = append(v.extra, extraField{name: name, value: value})
		}
	})
}
