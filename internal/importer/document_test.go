package importer

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/outbound"
)

// lowerDocumentLimits bounds a source's documents to values for the test, so that its documents stay small.
func lowerDocumentLimits(t *testing.T, values int) {
	t.Helper()
	was := documentLimits
	documentLimits = untrusted.Limits{JSONMembers: values}
	t.Cleanup(func() { documentLimits = was })
}

// answering is a source that answers each path with its document; {ORIGIN} in one is the source's address.
func answering(t *testing.T, docs map[string]string) *SourceClient {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		doc, ok := docs[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(doc, "{ORIGIN}", srv.URL)))
	}))
	t.Cleanup(srv.Close)
	return &SourceClient{HTTP: factory().Client(outbound.PurposeRemote), Origin: mustURL(t, srv.URL+"/"), Retry: Retry{Attempts: 1}}
}

// repeated is n values made by one, separated by commas.
func repeated(n int, one func(i int) string) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = one(i)
	}
	return strings.Join(parts, ",")
}

func nested(levels int) string { return strings.Repeat("[", levels) + strings.Repeat("]", levels) }

func TestR_IMP_008_ASourcesDocumentIsDecodedWithADepthAndAMemberBound(t *testing.T) {
	lowerDocumentLimits(t, 200)
	const index = `{"version":"3.0.0","resources":[{"@id":"{ORIGIN}/reg/","@type":"RegistrationsBaseUrl/3.6.0"}]}`
	npm := func(doc string) map[string]string { return map[string]string{"/pkg": doc} }
	nuget := func(reg string) map[string]string {
		return map[string]string{"/": index, "/reg/pkg/index.json": reg}
	}
	version := func(extra string) func(int) string {
		return func(i int) string { return fmt.Sprintf(`"1.0.%d":{"name":"pkg","version":"1.0.%d"%s}`, i, i, extra) }
	}
	leaf := func(extra string) func(int) string {
		return func(i int) string { return fmt.Sprintf(`{"catalogEntry":{"id":"pkg","version":"1.0.%d"%s}}`, i, extra) }
	}
	const deep, many = "nested deeper than 64 levels", "holds more than 200 values"
	for _, tc := range []struct {
		name string
		f    Format
		docs map[string]string
		want string // of the error, "" for a plan of n versions
		n    int
	}{
		{name: "npm, a value nested 100 deep in a member that nothing reads", f: NPM{}, docs: npm(`{"name":"pkg","x":` + nested(100) + `}`), want: deep},
		{name: "npm, nested 100 deep in a version", f: NPM{}, docs: npm(`{"name":"pkg","versions":{` + repeated(1, version(`,"x":`+nested(100))) + `}}`), want: deep},
		{name: "npm, more versions than values", f: NPM{}, docs: npm(`{"name":"pkg","versions":{` + repeated(201, version("")) + `}}`), want: many},
		{name: "npm, a version of more members than values", f: NPM{}, docs: npm(`{"name":"pkg","versions":{"1.0.0":{` +
			repeated(201, func(i int) string { return fmt.Sprintf(`"m%d":0`, i) }) + `}}}`), want: many},
		{
			name: "npm, what a version's members hold does not count", f: NPM{}, n: 20,
			docs: npm(`{"name":"pkg","versions":{` + repeated(20, version(`,"x":[`+repeated(50, func(int) string { return "0" })+`]`)) + `}}`),
		},
		{name: "NuGet, a registration nested 100 deep", f: &NuGet{}, docs: nuget(`{"items":[],"x":` + nested(100) + `}`), want: deep},
		{name: "NuGet, more versions than values", f: &NuGet{}, docs: nuget(`{"items":[{"items":[` + repeated(201, leaf("")) + `]}]}`), want: many},
		{
			name: "NuGet, what a version's entry holds does not count", f: &NuGet{}, n: 20,
			docs: nuget(`{"items":[{"items":[` + repeated(20, leaf(`,"x":[`+repeated(50, func(int) string { return "0" })+`]`)) + `]}]}`),
		},
		{name: "NuGet, a service index nested 100 deep", f: &NuGet{}, docs: map[string]string{"/": `{"resources":[{}],"x":` + nested(100) + `}`}, want: deep},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := tc.f.Plan(context.Background(), answering(t, tc.docs), "pkg")
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("err = %v, want one that says %q", err, tc.want)
				}
				return
			}
			if err != nil || len(p.Versions) != tc.n {
				t.Fatalf("plan %+v, err %v, want %d versions", p, err, tc.n)
			}
		})
	}
}
