package dispatch

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// queried is disco with the query parameter its clients have carried a credential in (formats.Descriptor.QueryCredential,
// formats/vsx.md Q-VSX-112).
type queried struct{ disco }

func (queried) Descriptor() formats.Descriptor {
	d := disco{}.Descriptor()
	d.QueryCredential = "token"
	return d
}

// TestR_AUTH_001_AQueryCredentialIsNamedBelowThePrefixOfTheFormatThatDeclaresIt: the dispatcher tells the authentication stage of a
// request whose query names the parameter its format declares, on every path below the format's prefix whatever route or repository
// it names, and of no other request: another parameter, another format, a path outside /api/<id>/. Unit: in-memory requests, no body.
func TestR_AUTH_001_AQueryCredentialIsNamedBelowThePrefixOfTheFormatThatDeclaresIt(t *testing.T) {
	f := queried{}
	if err := formats.Validate(f); err != nil {
		t.Fatalf("the test format is no valid format: %v", err)
	}
	d, err := New(Options{
		Host: fakeHost{}, Decider: &fakeDecider{}, Repos: &fakeRepos{},
		Formats: func() []formats.Format { return []formats.Format{f} },
	})
	if err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]bool{
		"/api/disco/it/private/left-pad?token=qdr_pat_x":       true,
		"/api/disco/it/missing/no/such/route?a=1&token=":       true,
		"/api/disco/it/private/-/publish?token":                true,
		"/api/disco/it/private/left-pad":                       false,
		"/api/disco/it/private/left-pad?Token=x&tokens=y":      false,
		"/api/disco/it/private/left-pad?access_token=x":        false,
		"/api/v1/projects/it/repositories/private?token=x":     false,
		"/files/it/private/left-pad?token=x":                   false,
		"/api/discotheque/it/private/left-pad?token=qdr_pat_x": false,
	} {
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			if got := d.QueryCredentialRefused(httptest.NewRequest(m, target, nil)); got != want {
				t.Errorf("%s %s: %t, want %t", m, target, got, want)
			}
		}
	}
	bare := disco{}
	d, err = New(Options{
		Host: fakeHost{}, Decider: &fakeDecider{}, Repos: &fakeRepos{},
		Formats: func() []formats.Format { return []formats.Format{bare} },
	})
	if err != nil || d.QueryCredentialRefused(httptest.NewRequest(http.MethodGet, "/api/disco/it/x/y?token=z", nil)) {
		t.Errorf("a format without the declaration: %v", err)
	}
}

// TestR_ARCH_008_RegisterRefusesAQueryCredentialOutsideTheFormatsPrefix: the authentication stage refuses the parameter below
// /api/<id>/ alone, so Register refuses the declaration of a format served elsewhere. Unit: milliseconds.
func TestR_ARCH_008_RegisterRefusesAQueryCredentialOutsideTheFormatsPrefix(t *testing.T) {
	f := atFiles{}
	if err := formats.Validate(f); err == nil || !strings.Contains(err.Error(), "query credential") {
		t.Errorf("a format served at /files/ with a query credential: %v", err)
	}
}

// atFiles is a format served at /files/ that declares a query credential.
type atFiles struct{ disco }

func (atFiles) Routes() []formats.Route { return nil }

func (atFiles) Descriptor() formats.Descriptor {
	d := disco{}.Descriptor()
	d.ProtocolBasePath, d.BoundPaths, d.QueryCredential = "/files/{project}/{key}/", nil, "token"
	return d
}
