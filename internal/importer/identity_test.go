package importer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/outbound"
)

// TestR_IMP_004_AnArchiveOfAnotherIdentityIsNotSent: a NuGet package and a collection archive are published only when they are what the
// source listed. A version of the source that would break the header of the part (SR-291) names no archive, so it ends the same way. Unit,
// milliseconds, archives of a few hundred bytes.
func TestR_IMP_004_AnArchiveOfAnotherIdentityIsNotSent(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			writeJSON(w, map[string]any{"version": "3.0.0", "resources": []any{map[string]any{"@id": "http://" + r.Host + "/package", "@type": "PackagePublish/2.0.0"}}})
			return
		}
		requests++
		if r.Method == http.MethodGet {
			writeJSON(w, map[string]any{"state": "completed", "finished_at": "2026-01-01T00:00:00Z"})
			return
		}
		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]any{"task": "http://" + r.Host + "/task/"})
	}))
	defer srv.Close()
	nuget, err := FormatByID("nuget")
	if err != nil {
		t.Fatal(err)
	}
	ansible := &Ansible{}
	for name, c := range map[string]struct {
		format          Format
		listed, version string
		body            []byte
		detail          []string // empty: it is sent
	}{
		"nuget, the same":                   {nuget, "acme.lib", "1.0.0", nupkgFile("Acme.Lib", "1.0"), nil},
		"nuget, build metadata":             {nuget, "Acme.Lib", "1.0.0", nupkgFile("Acme.Lib", "1.0.0+build.7"), nil},
		"nuget, another ID":                 {nuget, "acme.lib", "1.0.0", nupkgFile("Acme.Core", "1.0.0"), []string{"Acme.Core", "acme.lib"}},
		"nuget, another version":            {nuget, "acme.lib", "1.0.0", nupkgFile("Acme.Lib", "1.0.1"), []string{"1.0.1", "1.0.0"}},
		"nuget, a version that is none":     {nuget, "acme.lib", "one", nupkgFile("Acme.Lib", "1.0.0"), []string{"1.0.0", "one"}},
		"nuget, no archive":                 {nuget, "acme.lib", "1.0.0", []byte("not an archive"), []string{"ZIP"}},
		"ansible, the same":                 {ansible, "acme.tools", "1.0.0", archive("acme.tools", "1.0.0", ""), nil},
		"ansible, another namespace":        {ansible, "acme.tools", "1.0.0", archive("corp.tools", "1.0.0", ""), []string{"corp.tools", "acme.tools"}},
		"ansible, another name":             {ansible, "acme.tools", "1.0.0", archive("acme.other", "1.0.0", ""), []string{"acme.other", "acme.tools"}},
		"ansible, another version":          {ansible, "acme.tools", "1.0.0", archive("acme.tools", "2.0.0", ""), []string{"2.0.0", "1.0.0"}},
		"ansible, a version with a newline": {ansible, "acme.tools", "1.0.0\"\r\nX: y", archive("acme.tools", "1.0.0", ""), []string{"1.0.0"}},
		"ansible, no archive":               {ansible, "acme.tools", "1.0.0", []byte("not an archive"), []string{"gzip"}},
	} {
		requests = 0
		dst := &TargetClient{HTTP: factory().Client(outbound.PurposeRemote), Base: mustURL(t, srv.URL+"/index.json"), Retry: Retry{Attempts: 1, Sleep: noSleep(nil)}}
		file := spool(t, c.body)
		err := c.format.Publish(context.Background(), dst, &Plan{Name: c.listed}, Version{Version: c.version}, file, "")
		file.Remove()
		if c.detail == nil {
			if err != nil || requests == 0 {
				t.Errorf("%s: %v after %d requests", name, err, requests)
			}
			continue
		}
		var ie *ItemError
		if !errors.As(err, &ie) || ie.Code != CodeIdentityMismatch || requests != 0 {
			t.Errorf("%s: %v after %d requests, want identity_mismatch and none", name, err, requests)
			continue
		}
		for _, d := range c.detail {
			if !strings.Contains(ie.Detail, d) {
				t.Errorf("%s: %q does not say %q", name, ie.Detail, d)
			}
		}
	}
}
