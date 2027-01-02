package oidc

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/outbound"
)

// The endpoints of an identity provider a callback asks or hears from, as auth.login.failed names them.
const (
	endpointAuthorization = "authorization"
	endpointToken         = "token"
	endpointUserinfo      = "userinfo"
)

// What was wrong with an answer that is no refusal, beside the reasons of a request that got none ([outbound.FailureReason]).
const (
	failureNoIDToken       = "no_id_token"
	failureNotJSON         = "not_json"
	failureUnreadable      = "answer_unreadable"
	failureSecretUnusable  = "client_secret_unreadable"
	failureEndpointInvalid = "endpoint_invalid"
)

// maxErrorCode bounds the error code of a provider that is recorded (Q-AUTH-88200).
const maxErrorCode = 64

// idpAnswer is what a failed login tells an administrator of the request to the provider (R-AUTH-006): the endpoint asked and either
// its HTTP status with the error code of the answer or, in failure, why there was no answer to use. It holds nothing else of the answer
// and nothing of the request.
type idpAnswer struct {
	endpoint string
	status   int
	code     string
	failure  string
}

// noAnswer is the answer of an endpoint that sent none, or not all of it.
func noAnswer(endpoint string, err error) idpAnswer {
	return idpAnswer{endpoint: endpoint, failure: outbound.FailureReason(err)}
}

// answered is the answer of an endpoint with its status and the error code of its body or, where the body has none, of its Bearer
// challenge (RFC 6750 section 3, what a userinfo endpoint sends).
func answered(endpoint string, resp *http.Response, body []byte) idpAnswer {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	a := idpAnswer{endpoint: endpoint, status: resp.StatusCode, code: errorCode(e.Error)}
	if a.code == "" {
		a.code = errorCode(challengeError(resp.Header.Get("WWW-Authenticate")))
	}
	return a
}

// refused reports whether the endpoint answered that it does not accept the request.
func (a idpAnswer) refused() bool { return a.status >= 400 && a.status < 500 }

// details adds the answer to the details of auth.login.failed.
func (a idpAnswer) details(d map[string]any) {
	for k, v := range map[string]string{"idp_endpoint": a.endpoint, "idp_error_code": a.code, "idp_failure": a.failure} {
		if v != "" {
			d[k] = v
		}
	}
	if a.status != 0 {
		d["idp_status"] = a.status
	}
}

// errorCode is s where it is an error code by RFC 6749 section 5.2 (printable ASCII without the quote and the backslash) of at most
// maxErrorCode characters, else "": a longer one is not cut, since no code is that long.
func errorCode(s string) string {
	if len(s) > maxErrorCode || strings.TrimSpace(s) == "" {
		return ""
	}
	for i := range len(s) {
		if c := s[i]; c < 0x20 || c > 0x7e || c == '"' || c == '\\' {
			return ""
		}
	}
	return s
}

// challengeError is the error parameter of a Bearer challenge, "" without one.
func challengeError(challenge string) string {
	scheme, params, _ := strings.Cut(challenge, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	for p := range strings.SplitSeq(params, ",") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(p), `error="`); ok {
			return strings.TrimSuffix(v, `"`)
		}
	}
	return ""
}
