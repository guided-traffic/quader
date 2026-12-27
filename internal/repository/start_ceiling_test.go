package repository

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_LIM_015_TheCeilingARemoteStartsWith: a remote on the host of a preset that names an anonymous ceiling starts with it while it
// sends no credential. A document that holds no remote section has no upstream and so no ceiling; a section that does not parse is an
// error.
func TestR_LIM_015_TheCeilingARemoteStartsWith(t *testing.T) {
	cat := testCatalog()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "ceiledfmt", Classes: []Class{Remote}, Layout: "ceiledfmt", ProtocolBasePath: "/api/ceiledfmt/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true, UpstreamPresets: []catalog.UpstreamPreset{
			{ID: "shared", DisplayName: "Shared", URL: "https://shared.example/", Default: true, AnonymousRequestsPerHour: 380},
		},
	}, Names: lower{}})
	s := &Service{cat: cat}
	remote := func(section string) *Document {
		d := &Document{Class: Remote, Format: "ceiledfmt"}
		if section != "" {
			d.Remote = json.RawMessage(section)
		}
		return d
	}
	for name, c := range map[string]struct {
		doc      *Document
		declared bool
		want     int64
		fails    bool
	}{
		"no document before a create":       {},
		"the preset's host, no account":     {doc: remote(`{"url":"https://shared.example/","authMode":"none"}`), want: 380},
		"the preset's host, an account":     {doc: remote(`{"url":"https://shared.example/","authMode":"basic"}`)},
		"an account the configuration has":  {doc: remote(`{"url":"https://shared.example/","authMode":"none"}`), declared: true},
		"a host of no preset":               {doc: remote(`{"url":"https://hub.example/","authMode":"none"}`)},
		"no remote section":                 {doc: remote("")},
		"a remote section that is cut":      {doc: remote(`{"url":`), fails: true},
		"a remote section of another shape": {doc: remote(`[]`), fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := s.startingCeiling(c.doc, c.declared)
			if got != c.want || (err != nil) != c.fails {
				t.Fatalf("startingCeiling = %d, %v, want %d and an error: %v", got, err, c.want, c.fails)
			}
		})
	}
}
