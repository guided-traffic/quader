package cargo

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_CARGO_025_ARangeIsARequirementOfAtMost256Bytes: an exposure rule's range is a version requirement of Cargo's grammar, read by its
// bounds, of at most 256 bytes.
func TestR_CARGO_025_ARangeIsARequirementOfAtMost256Bytes(t *testing.T) {
	x := exposure{}
	long := ">=1.2, <2" + strings.Repeat(" ", 256-len(">=1.2, <2"))
	if len(long) != 256 || x.ValidateRange(long) != nil {
		t.Fatalf("a range of %d bytes was refused: %v", len(long), x.ValidateRange(long))
	}
	if err := x.ValidateRange(long + " "); err == nil {
		t.Error("a range of 257 bytes was accepted")
	}
	for _, c := range []struct {
		rng, v string
		want   bool
	}{
		{">=1.2, <2", "1.2.0", true},
		{">=1.2, <2", "1.99.0", true},
		{">=1.2, <2", "2.0.0", false},
		{">=1.2, <2", "1.1.9", false},
		{"^0.2", "0.2.0", true},
		{"^0.2", "0.2.9", true},
		{"^0.2", "0.3.0", false},
		{"^0.2", "0.1.9", false},
		{long, "1.5.0", true},
	} {
		if got := x.InRange(c.v, c.rng); got != c.want {
			t.Errorf("InRange(%s, %q) = %v, want %v", c.v, c.rng, got, c.want)
		}
	}
}

// TestR_CARGO_025_ARemotesSearchOnAnEndpointWithRulesAnswersFromItsRows: on an endpoint with exposure rules a remote does not pass the
// search to its upstream, whose max_version no rule judged; its rows answer, filtered as every list (rowsSearch, readable).
func TestR_CARGO_025_ARemotesSearchOnAnEndpointWithRulesAnswersFromItsRows(t *testing.T) {
	rq := &formats.Request{Endpoint: formats.EndpointFacts{Rules: true}}
	if out, err := remoteSearch(context.Background(), rq, true, "acme", 10); out != nil || err != nil {
		t.Fatalf("remoteSearch on an endpoint with rules = %+v, %v; want the rows to answer", out, err)
	}
}

// TestR_CARGO_025_ALiteralNamesAVersionWithItsBuildMetadata: a rule lists a version with build metadata as it was published and decides that
// version alone, in the index file and for its .crate; the version without the build metadata names another one. Unit, in-memory host, two
// crates of a few hundred bytes.
func TestR_CARGO_025_ALiteralNamesAVersionWithItsBuildMetadata(t *testing.T) {
	const plain, built = "1.0.0", "1.0.1+build.5"
	h := formattest.NewHost(New(), hostOptions())
	for _, v := range []string{plain, built} {
		if err := published(cargotest.Spec{Name: "acme", Version: v})(h); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name     string
		versions authz.VersionLists
		want     []string
	}{
		{"included", authz.VersionLists{Include: []string{built}}, []string{built}},
		{"excluded", authz.VersionLists{Exclude: []string{built}}, []string{plain}},
		{"without its build metadata", authz.VersionLists{Exclude: []string{"1.0.1"}}, []string{plain, built}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{Enabled: true, Versions: c.versions})
			index, err := send(h, http.MethodGet, "ac/me/acme", nil)
			if err != nil || index.Code != http.StatusOK {
				t.Fatalf("the index file: %v, %+v", err, index)
			}
			for _, v := range []string{plain, built} {
				exposed := strings.Contains(strings.Join(c.want, " "), v)
				if got := strings.Contains(index.Body.String(), `"vers":"`+v+`"`); got != exposed {
					t.Errorf("the index file lists %s: %v, want %v", v, got, exposed)
				}
				file, err := send(h, http.MethodGet, "crates/acme/acme-"+v+".crate", nil)
				if err != nil {
					t.Fatal(err)
				}
				if got := file.Code == http.StatusOK; got != exposed || !exposed && file.Code != http.StatusNotFound {
					t.Errorf("the .crate of %s: %d, exposed %v", v, file.Code, exposed)
				}
			}
		})
	}
}
