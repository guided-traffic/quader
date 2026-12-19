package ci

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// stagesOf is a result's stages as "name:state" in order.
func stagesOf(r outbound.TestResult) string {
	parts := make([]string, 0, len(r.Stages))
	for _, s := range r.Stages {
		parts = append(parts, s.Name+":"+string(s.State))
	}
	return strings.Join(parts, " ")
}

func stageOf(t *testing.T, r outbound.TestResult, name string) outbound.Stage {
	t.Helper()
	for _, s := range r.Stages {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no stage %s: %s", name, stagesOf(r))
	return outbound.Stage{}
}

func factOf(s outbound.Stage, name string) string {
	for _, f := range s.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// streamed records what a test hands its progress.
type streamed struct {
	planned []string
	stages  []outbound.Stage
}

func (p *streamed) Planned(names []string) { p.planned = names }
func (p *streamed) Stage(s outbound.Stage) { p.stages = append(p.stages, s) }

// TestR_CI_002_R_UI_288_TheIssuerTestShowsItsStages: the connection test of an unsaved issuer against the issuer double on a loopback
// port, through the fetcher's clients with the egress policy: the rules of a create, the connection's stages, then Discovery and Keys.
// Unit tier; the double's discovery document and key set are about 2 KiB each; milliseconds per case.
func TestR_CI_002_R_UI_288_TheIssuerTestShowsItsStages(t *testing.T) {
	d := startDouble(t)
	f := testFetcher(t, nil)
	ref := d.bundle(t)
	run := func(t *testing.T, mut func(*IssuerInput)) (outbound.TestResult, *streamed) {
		t.Helper()
		in := IssuerInput{Name: "stub", Kind: KindGitLab, Issuer: d.stub.Issuer(), CABundleRef: &ref}
		if mut != nil {
			mut(&in)
		}
		is, fields := buildIssuer(in, limits())
		p := &streamed{}
		return f.test(context.Background(), is, fields, p), p
	}
	fault := func(t *testing.T, fl oidcstub.Fault) {
		t.Helper()
		if err := d.stub.SetFault(fl); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.stub.SetFault(oidcstub.Fault{}) })
	}
	const connected = "address:passed dns:skipped tcp:passed tls:passed "

	t.Run("a good issuer passes every stage; TLS names the issuer's own CA bundle, Keys the keys and their algorithms", func(t *testing.T) {
		before := d.stub.Counts()
		r, p := run(t, nil)
		if got := stagesOf(r); got != connected+"discovery:passed keys:passed" || !r.Passed {
			t.Fatalf("%s", got)
		}
		if strings.Join(p.planned, " ") != "address dns tcp tls discovery keys" || len(p.stages) != 6 {
			t.Fatalf("streamed %v and %d stages", p.planned, len(p.stages))
		}
		tls := stageOf(t, r, outbound.StageTLS)
		if factOf(tls, "verifiedBy") != ref || factOf(p.stages[3], "verifiedBy") != ref {
			t.Fatalf("tls: %+v", tls)
		}
		if a := stageOf(t, r, outbound.StageAddress); factOf(a, "url") != d.stub.DiscoveryURL() || factOf(a, "allowed") != "127.0.0.1" {
			t.Fatalf("address: %+v", a)
		}
		disc := stageOf(t, r, StageDiscovery)
		if factOf(disc, "issuerStated") != d.stub.Issuer() || factOf(disc, "jwksUri") != d.stub.JWKSURL() || factOf(disc, "algorithms") != "RS256" {
			t.Fatalf("discovery: %+v", disc)
		}
		if k := stageOf(t, r, StageKeys); factOf(k, "keys") != "2" || factOf(k, "usableKeys") != "2" || factOf(k, "keyAlgorithms") != "RS256" ||
			factOf(k, "request") != "GET "+d.stub.JWKSURL() {
			t.Fatalf("keys: %+v", k)
		}
		if c := d.stub.Counts(); c.Discovery != before.Discovery+1 || c.JWKS != before.JWKS+1 {
			t.Fatalf("counts %+v after %+v", c, before)
		}
	})

	t.Run("a bundle held in a variable is named by its reference, not by the private file it is written to", func(t *testing.T) {
		t.Setenv("QUADER_CIC_CONNTEST_CA", string(d.ca.CAPEM))
		env := "env:QUADER_CIC_CONNTEST_CA"
		r, _ := run(t, func(in *IssuerInput) { in.CABundleRef = &env })
		if tls := stageOf(t, r, outbound.StageTLS); factOf(tls, "verifiedBy") != env || !r.Passed {
			t.Fatalf("tls: %+v (%s)", tls, stagesOf(r))
		}
	})

	t.Run("a document that names another issuer fails Discovery with both values, and Keys is not reached", func(t *testing.T) {
		fault(t, oidcstub.Fault{IssuerMismatch: "https://elsewhere.example.com"})
		r, _ := run(t, nil)
		if got := stagesOf(r); got != connected+"discovery:failed keys:not_reached" || r.Passed {
			t.Fatalf("%s", got)
		}
		disc := stageOf(t, r, StageDiscovery)
		if disc.Reason != ReasonIssuerMismatch || factOf(disc, "issuerStated") != "https://elsewhere.example.com" ||
			factOf(disc, "issuerEntered") != d.stub.Issuer() {
			t.Fatalf("discovery: %+v", disc)
		}
		if disc.Exchange == nil || disc.Exchange.Status != 200 || !strings.Contains(disc.Exchange.Body, "elsewhere.example.com") {
			t.Fatalf("the exchange %+v", disc.Exchange)
		}
	})

	t.Run("a jwks_uri that is not https fails Discovery", func(t *testing.T) {
		fault(t, oidcstub.Fault{JWKSURI: "http://127.0.0.1/keys"})
		r, _ := run(t, nil)
		if disc := stageOf(t, r, StageDiscovery); disc.Reason != ReasonNoJWKSURI || factOf(disc, "jwksUri") != "http://127.0.0.1/keys" {
			t.Fatalf("discovery: %+v", disc)
		}
	})

	t.Run("a document without a jwks_uri fails Discovery, and Keys is not reached", func(t *testing.T) {
		fault(t, oidcstub.Fault{NoJWKSURI: true})
		r, _ := run(t, nil)
		if got := stagesOf(r); got != connected+"discovery:failed keys:not_reached" || r.Passed {
			t.Fatalf("%s", got)
		}
		if disc := stageOf(t, r, StageDiscovery); disc.Reason != ReasonNoJWKSURI || factOf(disc, "jwksUri") != "none" {
			t.Fatalf("discovery: %+v", disc)
		}
	})

	t.Run("a jwks_uri that answers 404 fails Keys with its status and the answer", func(t *testing.T) {
		fault(t, oidcstub.Fault{JWKSURI: d.stub.Issuer() + "/no-keys-here"})
		r, _ := run(t, nil)
		if got := stagesOf(r); got != connected+"discovery:passed keys:failed" {
			t.Fatalf("%s", got)
		}
		k := stageOf(t, r, StageKeys)
		if k.Reason != ReasonHTTPStatus || !strings.HasPrefix(factOf(k, "status"), "404") || k.Exchange == nil || k.Exchange.Status != 404 {
			t.Fatalf("keys: %+v", k)
		}
	})

	t.Run("an empty key set fails Keys: none usable", func(t *testing.T) {
		for _, k := range d.stub.Keys() {
			d.stub.RemoveKey(k.KID)
		}
		t.Cleanup(func() { _ = d.stub.ResetAll() })
		r, _ := run(t, nil)
		if k := stageOf(t, r, StageKeys); k.State != outbound.StageFailed || k.Reason != ReasonNoUsableKeys || factOf(k, "keys") != "0" {
			t.Fatalf("keys: %+v (%s)", k, stagesOf(r))
		}
	})

	t.Run("a rule of a create fails Address before anything is sent", func(t *testing.T) {
		before := d.stub.Counts()
		r, p := run(t, func(in *IssuerInput) { in.Issuer = "http://gitlab.example.com" })
		a := stageOf(t, r, outbound.StageAddress)
		if got := stagesOf(r); got != "address:failed dns:not_reached tcp:not_reached tls:not_reached discovery:not_reached keys:not_reached" ||
			a.Reason != "validation_failed" || factOf(a, "fields") != "/issuer" || !strings.Contains(a.Detail, "https") || len(p.stages) != 1 {
			t.Fatalf("%s: %+v", got, a)
		}
		if d.stub.Counts() != before {
			t.Fatal("the test sent a request")
		}
	})

	t.Run("an issuer CA bundle that is not there fails Address: the client cannot be built", func(t *testing.T) {
		missing := "file:" + filepath.Join(t.TempDir(), "missing.crt")
		r, _ := run(t, func(in *IssuerInput) { in.CABundleRef = &missing })
		if a := stageOf(t, r, outbound.StageAddress); a.Reason != outbound.ReasonClientUnavailable || factOf(a, "caBundle") != missing {
			t.Fatalf("address: %+v", a)
		}
	})

	t.Run("without the issuer's bundle TLS fails on the unknown CA and names the store it tried", func(t *testing.T) {
		// A CA file of no chain beside the system roots, so that crypto/x509's own verifier decides on every platform: macOS's
		// verifier, which the system roots are there (Q-REPO-680), refuses an unknown CA with an error of no type.
		other := tlstest.NewCA(t, "no chain's CA").WriteCA(t, t.TempDir(), "other.crt")
		in := IssuerInput{Name: "stub", Kind: KindGitLab, Issuer: d.stub.Issuer()}
		is, fields := buildIssuer(in, limits())
		r := testFetcherTrusting(t, other).test(context.Background(), is, fields, &streamed{})
		tls := stageOf(t, r, outbound.StageTLS)
		if tls.Reason != outbound.ReasonUnknownAuthority || factOf(tls, "trustStore") != "system, "+other || stagesOf(r) != "address:passed dns:skipped tcp:passed tls:failed discovery:not_reached keys:not_reached" {
			t.Fatalf("tls: %+v", tls)
		}
	})
}
