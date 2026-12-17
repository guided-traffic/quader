package ci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
)

// Test checks an issuer that is not saved yet (R-CI-002, `POST /api/v1/ci/issuers:test`) in the stages of a connection test
// (api-and-ui.md R-UI-288, Q-CI-145): the rules of a create first, whose failure fails the stage Address before anything is sent; then
// the connection's stages, measured on a fresh pool of the oidc_discovery client of the issuer's own trust and proxy settings; then
// Discovery, the document fetched and read as a create with validate reads it (its issuer equal to the one entered, an algorithm the
// issuer allows, an https jwks_uri), and Keys, the key set fetched through the jwks client and read under the key rules (at least one
// usable key). It stores and records nothing (the handler counts it against the budget of upstream tests, Q-CI-146), and hands each
// stage to progress as it is decided.
func (s *Service) Test(ctx context.Context, in IssuerInput, progress outbound.Progress) outbound.TestResult {
	is, fields := buildIssuer(in, s.limits())
	return s.fetcher.test(ctx, is, fields, progress)
}

// The issuer test's own stages, after the connection's.
const (
	StageDiscovery = "discovery"
	StageKeys      = "keys"
)

// The reasons of the issuer test's own stages, beside outbound's (Q-CI-146). A rule of a create that fails names the problem's code
// (validation_failed, or the management code of R-CI-002 the rule has).
const (
	ReasonHTTPStatus           = "http_status"
	ReasonResponseTooLarge     = "response_too_large"
	ReasonTooManyRedirects     = "too_many_redirects"
	ReasonInsecureRedirect     = "insecure_redirect"
	ReasonNotADiscovery        = "not_a_discovery_document"
	ReasonIssuerMismatch       = string(reason.IssuerMismatch)
	ReasonAlgorithmsNotOffered = string(reason.AlgorithmsNotOffered)
	ReasonNoJWKSURI            = "no_jwks_uri"
	ReasonNotAKeySet           = "not_a_key_set"
	ReasonNoUsableKeys         = string(reason.NoUsableKeys)
)

// test runs the stages of an issuer built from an input, with the field errors the rules of a create found in it.
func (f *fetcher) test(ctx context.Context, is Issuer, fields []errs.FieldError, progress outbound.Progress) outbound.TestResult {
	// Nothing is sent before the rules of a create pass and the client stands: the stage Address fails first.
	var client *http.Client
	var cerr error
	names := &bundleNamed{next: progress}
	if len(fields) == 0 {
		if c, err := f.client(outbound.PurposeOIDCDiscovery, is); err == nil {
			client, names = c, f.bundleNames(is, progress)
		} else {
			cerr = err
		}
	}
	t := outbound.NewConnectionTest(client, []string{StageDiscovery, StageKeys}, outbound.WithProgress(names))
	defer t.Close()
	switch {
	case len(fields) > 0:
		refuseFields(t, fields)
		return names.result(t.Result())
	case cerr != nil:
		detail := "the outbound client cannot be built on this replica"
		if ref := derefStr(is.CABundleRef); ref != "" {
			t.AddressFacts(outbound.Fact{Name: "caBundle", Value: ref})
			detail = "the issuer's CA bundle " + ref + " cannot be read on this replica"
		}
		t.RefuseAddress(outbound.ReasonClientUnavailable, detail)
		return names.result(t.Result())
	}
	c := &issuerCheck{f: f, t: t, is: is, discovery: discoveryURL(is)}
	bound := f.cfg.FetchTimeout
	if bound <= 0 {
		bound = 30 * time.Second
	}
	t.Run(ctx, StageDiscovery, bound, c.discover)
	t.Run(ctx, StageKeys, bound, c.keys)
	return names.result(t.Result())
}

// refuseFields fails the stage Address with the rules of a create the input breaks: the problem's code, the fields it names, and
// every field's sentence.
func refuseFields(t *outbound.ConnectionTest, fields []errs.FieldError) {
	code := errs.CodeValidation
	pointers := make([]string, 0, len(fields))
	details := make([]string, 0, len(fields))
	for _, fe := range fields {
		if code == errs.CodeValidation && slices.Contains(managementCodes(), fe.Code) {
			code = fe.Code
		}
		pointers = append(pointers, fe.Pointer)
		details = append(details, fe.Pointer+": "+fe.Detail)
	}
	t.AddressFacts(outbound.Fact{Name: "fields", Value: strings.Join(pointers, ", ")})
	t.RefuseAddress(code, strings.Join(details, " "))
}

// discoveryURL is the document an issuer is discovered from: its discovery_url, else the well-known path below the issuer.
func discoveryURL(is Issuer) string {
	if u := derefStr(is.DiscoveryURL); u != "" {
		return u
	}
	return strings.TrimSuffix(is.Issuer, "/") + "/.well-known/openid-configuration"
}

// issuerCheck carries what Discovery learns to Keys.
type issuerCheck struct {
	f         *fetcher
	t         *outbound.ConnectionTest
	is        Issuer
	discovery string
	jwks      string
}

// discover fetches the discovery document and reads it as a create does: its issuer, an algorithm the issuer allows, the key set's
// URL.
func (c *issuerCheck) discover(ctx context.Context, s *outbound.Step) error {
	body, err := c.get(ctx, c.t.Client(), c.discovery, s)
	if err != nil {
		return err
	}
	var doc struct {
		Issuer  string   `json:"issuer"`
		JWKSURI string   `json:"jwks_uri"`
		Algs    []string `json:"id_token_signing_alg_values_supported"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return outbound.Failed(ReasonNotADiscovery, "the answer of "+c.discovery+" is not a JSON document")
	}
	s.Fact("issuerStated", noneIfEmpty(doc.Issuer))
	if doc.Issuer != c.is.Issuer {
		s.Fact("issuerEntered", c.is.Issuer)
		return outbound.Failed(ReasonIssuerMismatch, fmt.Sprintf("the document names the issuer %q, and %q is entered: the iss of the "+
			"issuer's tokens is compared exactly", doc.Issuer, c.is.Issuer))
	}
	s.Fact("algorithms", noneIfEmpty(strings.Join(doc.Algs, ", ")))
	if !intersects(doc.Algs, c.is.AllowedAlgorithms) {
		s.Fact("allowedAlgorithms", strings.Join(c.is.AllowedAlgorithms, ", "))
		return outbound.Failed(ReasonAlgorithmsNotOffered, "the document offers none of the algorithms the issuer allows")
	}
	s.Fact("jwksUri", noneIfEmpty(doc.JWKSURI))
	c.jwks = doc.JWKSURI
	if set := derefStr(c.is.JWKSURI); set != "" {
		s.Fact("jwksUriSet", set)
		c.jwks = set
	}
	if !isHTTPS(c.jwks) {
		return outbound.Failed(ReasonNoJWKSURI, "the document names no https URL of the key set (jwks_uri)")
	}
	return nil
}

// keys fetches the key set through the jwks client and reads it under the key rules: how many keys, how many of them usable and their
// algorithms. A set without a usable key fails.
func (c *issuerCheck) keys(ctx context.Context, s *outbound.Step) error {
	client, err := c.f.client(outbound.PurposeJWKS, c.is)
	if err != nil {
		return outbound.Failed(outbound.ReasonClientUnavailable, "the jwks client cannot be built on this replica")
	}
	body, err := c.get(ctx, client, c.jwks, s)
	if err != nil {
		return err
	}
	stored, err := reduceJWKS(body)
	if err != nil {
		return outbound.Failed(ReasonNotAKeySet, "the answer of "+c.jwks+" is not a JWK Set")
	}
	set, err := parseStored(stored)
	if err != nil {
		return outbound.Failed(ReasonNotAKeySet, "the answer of "+c.jwks+" is not a JWK Set")
	}
	keyFacts(s, set)
	if len(set.Usable) == 0 {
		return outbound.Failed(ReasonNoUsableKeys, fmt.Sprintf("the key set holds %d keys, and none that the key rules accept", len(set.Infos)))
	}
	return nil
}

// keyFacts are the count of a set's keys, of its usable ones and their algorithms, and why the others are ignored.
func keyFacts(s *outbound.Step, set keySet) {
	s.Fact("keys", strconv.Itoa(len(set.Infos)))
	s.Fact("usableKeys", strconv.Itoa(len(set.Usable)))
	var algs, ignored []string
	for _, k := range set.Usable {
		a := k.Alg
		if a == "" {
			a = k.KTY
		}
		if !slices.Contains(algs, a) {
			algs = append(algs, a)
		}
	}
	for _, k := range set.Infos {
		if k.Ignored && !slices.Contains(ignored, k.IgnoredReason) {
			ignored = append(ignored, k.IgnoredReason)
		}
	}
	if len(algs) > 0 {
		s.Fact("keyAlgorithms", strings.Join(algs, ", "))
	}
	if len(ignored) > 0 {
		s.Fact("ignoredBecause", strings.Join(ignored, ", "))
	}
}

// get is one GET of the test with the limits of a fetch: its request and status as facts, an answer other than 200 or one beyond
// ci.signing_keys.max_response_bytes failed. The body is read before an answer fails, so that the stage carries its first KiB.
func (c *issuerCheck) get(ctx context.Context, client *http.Client, rawURL string, s *outbound.Step) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req) //nolint:gosec // G704: the issuer an administrator tests; the client checks every address against the egress policy (R-ARCH-022)
	switch {
	case errors.Is(err, outbound.ErrTooManyRedirects):
		return nil, outbound.Failed(ReasonTooManyRedirects, fmt.Sprintf("GET %s was redirected more than %d times", rawURL, maxRedirects))
	case errors.Is(err, outbound.ErrInsecureRedirect):
		return nil, outbound.Failed(ReasonInsecureRedirect, "GET "+rawURL+" was redirected to a URL that is not https")
	case err != nil:
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	limit := int64(c.f.cfg.MaxResponseBytes)
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	s.Fact("request", "GET "+rawURL)
	s.Fact("status", resp.Status)
	switch {
	case err != nil:
		return nil, err
	case resp.StatusCode != http.StatusOK:
		return nil, outbound.Failed(ReasonHTTPStatus, "GET "+rawURL+" answered "+resp.Status)
	case int64(len(body)) > limit:
		return nil, outbound.Failed(ReasonResponseTooLarge, fmt.Sprintf("the answer of %s is larger than ci.signing_keys.max_response_bytes (%d bytes)", rawURL, limit))
	}
	return body, nil
}

func noneIfEmpty(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

// bundleNamed shows the issuer's own CA bundle by its ca_bundle_ref where a stage of the test names the file the trust store reads
// (TLS: the trust store and the file whose root verified the certificate): an env: reference is held in a private file of the process,
// whose path says nothing to the reader.
type bundleNamed struct {
	next      outbound.Progress
	path, ref string
}

// bundleNames is the naming of an issuer's bundle; an issuer without one, or one whose file is not there, names nothing.
func (f *fetcher) bundleNames(is Issuer, next outbound.Progress) *bundleNamed {
	b := &bundleNamed{next: next}
	if ref := derefStr(is.CABundleRef); ref != "" && validBundleRef(ref) == nil {
		if path, err := f.bundleFile(ref); err == nil {
			b.path, b.ref = path, ref
		}
	}
	return b
}

func (b *bundleNamed) Planned(names []string) {
	if b.next != nil {
		b.next.Planned(names)
	}
}

func (b *bundleNamed) Stage(s outbound.Stage) {
	if b.next != nil {
		b.next.Stage(b.named(s))
	}
}

func (b *bundleNamed) named(s outbound.Stage) outbound.Stage {
	if b.path == "" || s.Name != outbound.StageTLS {
		return s
	}
	facts := make([]outbound.Fact, len(s.Facts))
	for i, fa := range s.Facts {
		if fa.Name == "trustStore" || fa.Name == "verifiedBy" {
			parts := strings.Split(fa.Value, ", ")
			for j, p := range parts {
				if p == b.path {
					parts[j] = b.ref
				}
			}
			fa.Value = strings.Join(parts, ", ")
		}
		facts[i] = fa
	}
	s.Facts = facts
	return s
}

func (b *bundleNamed) result(r outbound.TestResult) outbound.TestResult {
	stages := make([]outbound.Stage, len(r.Stages))
	for i, s := range r.Stages {
		stages[i] = b.named(s)
	}
	r.Stages = stages
	return r
}
