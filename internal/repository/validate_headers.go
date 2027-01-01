package repository

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// The custom upstream headers (R-REPO-036) and the client certificate (R-REPO-034) of the remote section.

// The bounds of remote.headers.
const (
	// MaxHeaders is the most custom headers of one remote repository.
	MaxHeaders = 32
	// maxHeaderName is the longest header name.
	maxHeaderName = 256
	// maxHeaderValue is the longest header value, the bound of every secret value of a request.
	maxHeaderValue = 8 << 10
)

// headerToken is an RFC 9110 field name: a token of tchar.
var headerToken = regexp.MustCompile("^[!#$%&'*+\\-.^_`|~0-9A-Za-z]+$")

// refusedHeader reports a name a remote never sends of its own (R-REPO-036): the framing and the connection of HTTP, which the client
// owns, the proxy's credential and the cookie. lower is the name in lower case.
func refusedHeader(lower string) bool {
	switch lower {
	case "host", "content-length", "transfer-encoding", "connection", "upgrade", "te", "trailer", "keep-alive",
		"proxy-authorization", "proxy-connection", "cookie":
		return true
	}
	return false
}

// clientCertificate resolves remote.clientCertificate: the name of a stored certificate, which the write's transaction checks
// (checkClientCertificate).
func (r *remoteResolver) clientCertificate(s *RemoteSettings, in remoteInput) {
	if in.ClientCertificate == nil {
		return
	}
	name := *in.ClientCertificate
	if !proxyName.MatchString(name) {
		r.v.add("/remote/clientCertificate", errs.ReasonUnknown, "no client certificate is named "+quoteName(name))
		return
	}
	s.ClientCertificate = &name
}

// headers resolves remote.headers (R-REPO-036): RFC 9110 names, none of the refused ones and none twice, values without CR, LF or
// NUL of at most 8 KiB; Authorization only with authMode none and then sensitive. A sensitive value is a secret field (R-REPO-033)
// whose row follows the header's name ([Header.Field]).
func (r *remoteResolver) headers(s *RemoteSettings, in remoteInput) {
	s.Headers = []Header{}
	if len(in.Headers) > MaxHeaders {
		r.v.put(errs.AtMost(fieldRemoteHeaders, MaxHeaders, errs.UnitEntries))
		return
	}
	seen := map[string]bool{}
	for i, h := range in.Headers {
		at := fieldRemoteHeaders + "/" + strconv.Itoa(i)
		name := ""
		if h.Name != nil {
			name = *h.Name
		}
		sensitive := h.Sensitive != nil && *h.Sensitive
		lower := strings.ToLower(name)
		if !r.headerName(at+"/name", name, sensitive, s.AuthMode, seen[lower]) {
			continue
		}
		seen[lower] = true
		out := Header{Name: name, Sensitive: sensitive}
		if sensitive {
			if !r.headerSecret(s, &out, h.Value, at+"/value") {
				continue
			}
		} else if !r.headerValue(&out, h.Value, at+"/value") {
			continue
		}
		s.Headers = append(s.Headers, out)
	}
}

// headerName checks a header's name and reports whether it stands.
func (r *remoteResolver) headerName(at, name string, sensitive bool, authMode string, twice bool) bool {
	lower := strings.ToLower(name)
	var why string
	reason := errs.ReasonNeedsOther
	switch {
	case name == "" || len(name) > maxHeaderName || !headerToken.MatchString(name):
		why, reason = "is an RFC 9110 field name: 1 to "+strconv.Itoa(maxHeaderName)+" letters, digits and !#$%&'*+-.^_`|~", errs.ReasonHeaderName
	case refusedHeader(lower):
		why, reason = "the header "+name+" belongs to the connection or the proxy and is never sent from a repository's settings", errs.ReasonReserved
	case twice:
		r.v.put(errs.Duplicate(at, "names the header "+name+" a second time; give its values in one entry"))
		return false
	case lower == "authorization" && authMode != AuthNone:
		why = "Authorization is sent by authMode " + authMode + "; a custom Authorization header takes authMode none"
	case lower == "authorization" && !sensitive:
		why = "an Authorization header carries a credential and is always sensitive"
	}
	if why != "" {
		r.v.add(at, reason, why)
		return false
	}
	return true
}

// headerValue reads the value of a header that is not sensitive: a string.
func (r *remoteResolver) headerValue(out *Header, raw json.RawMessage, at string) bool {
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		r.v.add(at, errs.ReasonHeaderValue, `the value of a header that is not sensitive is a string; a sensitive one is {"value": …} or {"secretRef": …}`)
		return false
	}
	if why := headerValueRule(v); why != "" {
		r.v.add(at, errs.ReasonHeaderValue, why)
		return false
	}
	out.Value = v
	return true
}

// headerSecret reads the value of a sensitive header: a secret field, sealed at once, a reference bound like the password's, or
// {"set": true}, which keeps the stored value of a header of the same name.
func (r *remoteResolver) headerSecret(s *RemoteSettings, out *Header, raw json.RawMessage, at string) bool {
	var f SecretField
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil {
		r.v.add(at, errs.ReasonSecret, `the value of a sensitive header is {"value": …}, {"secretRef": …} or {"set": true}`)
		return false
	}
	field := out.Field()
	switch {
	case f.badSet:
		r.v.add(at, errs.ReasonSecret, `"set" is the marker of a stored value and is only ever true`)
	case f.Value != nil && f.Ref != nil:
		r.v.add(at, errs.ReasonSecret, "give either value or secretRef, not both")
	case !r.secretVersion(&f, at):
	case f.Value != nil:
		if why := headerValueRule(f.Value.Reveal()); why != "" || f.Value.Reveal() == "" {
			if why == "" {
				why = "must not be empty"
			}
			r.v.add(at+"/value", errs.ReasonHeaderValue, why)
			return false
		}
		out.Secret = &SecretField{Set: true, Version: f.Version}
		r.pending = append(r.pending, pendingSecret{field: field, pointer: at, op: secretSeal, value: *f.Value})
		return true
	case f.Ref != nil:
		if why := f.Ref.Valid(); why != "" {
			r.v.add(at+"/secretRef", errs.ReasonSecret, why)
			return false
		}
		ref := *f.Ref
		r.bound(s, ref, at+"/secretRef")
		out.Secret = &SecretField{Ref: &ref}
		r.pending = append(r.pending, pendingSecret{field: field, pointer: at, op: secretReference, ref: ref})
		return true
	case f.Set:
		out.Secret = r.kept(field)
		r.pending = append(r.pending, pendingSecret{field: field, pointer: at, op: secretKeep})
		return true
	default:
		r.v.add(at, errs.ReasonSecret, `must hold "value" or "secretRef"`)
	}
	return false
}

// headerValueRule is why a value cannot travel in a header; "" when it can.
func headerValueRule(v string) string {
	switch {
	case len(v) > maxHeaderValue:
		return "at most 8 KiB"
	case strings.ContainsAny(v, "\r\n\x00"):
		return "must not contain CR, LF or NUL"
	}
	return ""
}

// HeaderValues are the sensitive values of an unsaved section's headers, by [Header.Field]: what the unsaved upstream test sends and
// drops with its client.
type HeaderValues map[string]observability.Secret
