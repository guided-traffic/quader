package vsx

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// Trusted publishing (R-VSX-027, Q-VSX-105). ovsx 1.5.0 run with --trusted-publishing, or in a GitHub Actions job that may request an ID
// token, or with OVSX_ID_TOKEN set, and without OVSX_PAT, takes the audience from OVSX_OIDC_AUDIENCE, else from trustedPublishingAudience
// of api/version, which Quader's constant answer does not name (Q-VSX-111), else the registry URL; takes an ID token for it from its CI
// system and posts {"namespace", "extension", "token", "registrationCode"} as JSON, without a credential, to api/-/trusted-publishing/token
// below the registry URL [V-doc] trusted-publishing.ts, registry.ts. It reads
// value and expiresTimestamp of the answer, prints the error of a refusal, retries a 502, 503 or 504 twice, and publishes with value as
// its Bearer token; a 401 of the publish exchanges once more [V-doc] publish.ts.
//
// The route is the composition root's, as npm's exchange below a registry URL is (formats/npm.md Q-NPM-108): the family ci_exchange,
// answered by the role packages, outside the dispatcher, whose coarse check would refuse the caller without a credential. It looks up no
// repository: the exchange binds the token to the extension in the repository the path names, and refuses a repository it does not
// know as one the mappings do not grant, so the answer below any key tells a caller nothing about which repositories exist (Q-CI-149).

// ExchangePattern is the pattern of the route.
const ExchangePattern = "POST /api/vsx/{projectKey}/{repoKey}/" + pathTrustedToken

// pathTrustedToken is the path of the exchange below the registry URL.
const pathTrustedToken = "api/-/trusted-publishing/token"

// maxExchangeBody bounds the exchange's body: an ID token is a few kilobytes, GitHub's and GitLab's alike.
const maxExchangeBody = 64 << 10

// exchangeRequest is the body ovsx posts [V-doc] registry.ts requestTrustedPublishingToken. registrationCode completes a pending
// registration on open-vsx.org; Quader registers none and does not read it.
type exchangeRequest struct {
	Namespace string `json:"namespace"`
	Extension string `json:"extension"`
	Token     string `json:"token"`
}

// exchangeAnswer is the members of Open VSX's AccessTokenJson ovsx reads: value, the token, and expiresTimestamp, which it prints.
type exchangeAnswer struct {
	Value            string `json:"value"`
	ExpiresTimestamp string `json:"expiresTimestamp"`
}

// ExchangeHandler is the handler of [ExchangePattern]: 201 {"value": "qdr_cit_…", "expiresTimestamp": …}; 400 for a body that is no
// such JSON or names an extension outside Open VSX's rule (R-VSX-003), 401 without an ID token or for one the exchange refuses, 403 when
// no mapping grants the publish of the extension to the repository the path names (or the path names no repository that takes one),
// 413 past 64 KiB, and the exchange's 429 and 503 with their Retry-After, each as {"error", "code"}, which ovsx prints. The CI exchange's
// limiter per client address runs before the body is read. Every answer is Cache-Control no-store: the 201 holds a credential.
func (f *Format) ExchangeHandler(tp formats.TrustedPublishing) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if err := exchange(w, r, tp); err != nil {
			f.WriteError(w, r, err)
		}
	})
}

// exchange runs the steps of [Format.ExchangeHandler]: the address limiter, the repository's name, the body, the extension, the ID
// token, the exchange.
func exchange(w http.ResponseWriter, r *http.Request, tp formats.TrustedPublishing) error {
	if err := tp.Admit(r.Context(), r); err != nil {
		return err
	}
	repo := qname.Repo{Project: r.PathValue("projectKey"), Key: r.PathValue("repoKey")}
	if !qname.ValidProjectKey(repo.Project) || !qname.ValidKey(repo.Key) {
		return errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path.")
	}
	in, err := readExchange(r.Body)
	if err != nil {
		return err
	}
	e, ok := extensionOf(in.Namespace, in.Extension)
	if !ok {
		return refusal(formats.Params{paramRefused: refusedName, paramNS: in.Namespace, paramExt: in.Extension})
	}
	if in.Token == "" {
		return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "The exchange takes the CI job's ID token as token of the JSON body.")
	}
	tok, err := tp.Exchange(r.Context(), r, formats.TrustedExchange{Format: ID, Package: e.id(), Repository: repo, IDToken: in.Token})
	if err != nil {
		return err
	}
	return writeResult(w, http.StatusCreated, exchangeAnswer{
		Value: tok.Token, ExpiresTimestamp: time.Now().Add(tok.ExpiresIn).UTC().Format(time.RFC3339),
	})
}

// readExchange reads the body of the exchange within maxExchangeBody.
func readExchange(body io.Reader) (exchangeRequest, error) {
	var in exchangeRequest
	if body == nil {
		body = http.NoBody
	}
	b, err := io.ReadAll(io.LimitReader(body, maxExchangeBody+1))
	if err != nil {
		return in, errs.E(errs.Invalid, errs.CodeInvalid, "The body could not be read.", errs.WithCause(err))
	}
	if len(b) > maxExchangeBody {
		return in, errs.E(errs.TooLarge, errs.CodeTooLarge, "The body is larger than 64 KiB.")
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return in, errs.E(errs.Invalid, errs.CodeInvalid,
			`The body names the extension and the ID token: {"namespace": "<namespace>", "extension": "<name>", "token": "<ID token>"}.`, errs.WithCause(err))
	}
	return in, nil
}
