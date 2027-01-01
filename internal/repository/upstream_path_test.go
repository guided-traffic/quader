package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/outbound"
)

// pathProber records the file each probe was asked to try and sends nothing.
type pathProber struct{ paths []string }

func (p *pathProber) TestSaved(_ context.Context, _ Repository, _ RemoteSettings, path string, _ outbound.Progress) outbound.TestResult {
	p.paths = append(p.paths, path)
	return outbound.TestResult{}
}

func (p *pathProber) TestUnsaved(_ context.Context, u UnsavedProbe, _ outbound.Progress) outbound.TestResult {
	p.paths = append(p.paths, u.Path)
	return outbound.TestResult{}
}

// TestR_REPO_024_TheUpstreamTestOfAFormatWithoutPackageNamesTriesAFile holds the test's file to try (R-REPO-024, R-GENERIC-026,
// Q-REPO-546): a format without package names takes a canonical path of a file below the URL and hands it to the probe; a format with
// package names answers 422 not_applicable at /path, and a path that is no canonical file path 422 invalid_path, before anything is sent.
// A format that asks a file at a place below the URL takes that file and nothing else, with a value its rule takes (Q-RPM-27630,
// Q-DEB-76160).
func TestR_REPO_024_TheUpstreamTestOfAFormatWithoutPackageNamesTriesAFile(t *testing.T) {
	cat := remoteCatalog()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "filelike", Classes: []Class{Local, Remote}, Layout: "filelike", ProtocolBasePath: catalog.FilesBasePath, PatternSubject: SubjectPath,
	}})
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "treelike", Classes: []Class{Local, Remote}, Layout: "treelike", ProtocolBasePath: "/api/treelike/", PatternSubject: SubjectPath,
		PackageNames: true, ProbePath: "meta/index.xml", ProbeBelow: "<folder>/meta/index.xml",
	}, Names: lower{}})
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "suitelike", Classes: []Class{Local, Remote}, Layout: "suitelike", ProtocolBasePath: "/api/suitelike/", PatternSubject: SubjectPath,
		PackageNames: true, ProbeBelow: "dists/<suite>/Release", ProbeBelowValue: "^[a-z-]+(/[a-z]+)*$",
	}, Names: lower{}})
	for _, c := range []struct{ format, path, code string }{
		{"treelike", "meta/index.xml", ""},
		{"treelike", "10/BaseOS/x86_64/os/meta/index.xml", ""},
		{"treelike", "10/BaseOS/x86_64/os", errs.ReasonPath.String()},
		{"treelike", "10/xmeta/index.xml", errs.ReasonPath.String()},
		{"treelike", "../meta/index.xml", errs.ReasonPath.String()},
		{"suitelike", "dists/stable/Release", ""},
		{"suitelike", "dists/stable/updates/Release", ""},
		{"suitelike", "dists/Stable 13/Release", errs.ReasonPath.String()},
		{"suitelike", "dists/Release", errs.ReasonPath.String()},
		{"suitelike", "stable/Release", errs.ReasonPath.String()},
		{"suitelike", "dists/stable/InRelease", errs.ReasonPath.String()},
		{"filelike", "", ""},
		{"filelike", "v1.2/tool.tar.gz", ""},
		{"filelike", "dir with space/ünïcode.bin", ""},
		{"npmlike", "v1.2/tool.tar.gz", errs.ReasonNotForKind.String()},
		{"filelike", "/v1.2/tool.tar.gz", errs.ReasonPath.String()},
		{"filelike", "v1.2/", errs.ReasonPath.String()},
		{"filelike", "v1.2//tool.tar.gz", errs.ReasonPath.String()},
		{"filelike", "v1.2/../tool.tar.gz", errs.ReasonPath.String()},
		{"filelike", "./tool.tar.gz", errs.ReasonPath.String()},
		{"filelike", "a\\b", errs.ReasonPath.String()},
		{"filelike", strings.Repeat("a/", 512) + "b", errs.ReasonPath.String()},
	} {
		got, bad := ProbePath(cat, c.format, c.path)
		switch {
		case c.code == "" && (bad != nil || got != c.path):
			t.Errorf("%s %q = %q, %+v, want it taken", c.format, c.path, got, bad)
		case c.code != "" && (bad == nil || bad.Rule() != c.code || bad.Pointer != "/path"):
			t.Errorf("%s %q = %+v, want %s at /path", c.format, c.path, bad, c.code)
		}
	}

	p := &pathProber{}
	s := &Service{cat: cat}
	s.remote.Store(&RemoteDeps{Prober: p})
	run, err := s.UpstreamTestUnsaved(t.Context(), Caller{},
		[]byte(`{"format":"filelike","remote":{"url":"https://files.example.com/releases/"},"path":"v1.2/tool.tar.gz"}`))
	if err != nil {
		t.Fatal(err)
	}
	run(t.Context(), nil)
	_, err = s.UpstreamTestUnsaved(t.Context(), Caller{}, []byte(`{"format":"npmlike","remote":{"url":"https://registry.example.com/"},"path":"x.tgz"}`))
	if got := fieldsOf(err)["/path"]; got != errs.ReasonNotForKind.String() {
		t.Errorf("an npm-like remote's test with path: /path = %q (%v)", got, err)
	}
	if len(p.paths) != 1 || p.paths[0] != "v1.2/tool.tar.gz" {
		t.Fatalf("the probes tried %q, want the one file of the format without package names", p.paths)
	}
}
