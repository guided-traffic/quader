package cran

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_CRAN_007_Sentences: every refusal of an upload answers its status with one line "<code>: <sentence>" of text that names the
// package, the version or the path and what to do (R-CRAN-007, Q-CRAN-12): a path that is not the file's (R-CRAN-010, R-CRAN-011,
// Q-CRAN-14), a file that is no package (R-CRAN-004), a version stored with other bytes or as a version R holds equal (R-CRAN-012), a
// name stored in another spelling (R-CRAN-003); and a success says where the version is. Unit over the twin; packages of a few hundred
// bytes, about 50 ms.
func TestR_CRAN_007_Sentences(t *testing.T) {
	type step struct {
		path   string
		spec   crantest.Spec
		body   []byte // the spec's file when nil
		status int
		line   string
	}
	src := crantest.Source("acmehello", "1.0.0")
	linuxTgz := crantest.Linux("acmehello", "1.0.0", "4.6.2")
	linuxTgz.Archive = pkgfile.TarGz
	macZip := crantest.MacOS("acmehello", "1.0.0", "4.6.2")
	macZip.Archive = pkgfile.Zip
	other := src
	other.Note = "other bytes"
	cases := []struct {
		name  string
		steps []step
	}{
		{"a source package", []step{{
			"src/contrib/acmehello_1.0.0.tar.gz", src, nil, http.StatusCreated,
			"acmehello 1.0.0 is in main at src/contrib/acmehello_1.0.0.tar.gz.",
		}}},
		{"the same bytes again", []step{
			{"src/contrib/acmehello_1.0.0.tar.gz", src, nil, http.StatusCreated, ""},
			{"src/contrib/acmehello_1.0.0.tar.gz", src, nil, http.StatusCreated, "acmehello 1.0.0 is in main at src/contrib/acmehello_1.0.0.tar.gz."},
		}},
		{"other bytes", []step{
			{"src/contrib/acmehello_1.0.0.tar.gz", src, nil, http.StatusCreated, ""},
			{
				"src/contrib/acmehello_1.0.0.tar.gz", other, nil, http.StatusConflict,
				"cran_version_exists: acmehello 1.0.0 is already in main with other content; upload a new version.",
			},
		}},
		{"a version R holds equal", []step{
			{"src/contrib/acmehello_1.0.2.tar.gz", crantest.Source("acmehello", "1.0.2"), nil, http.StatusCreated, ""},
			{
				"src/contrib/acmehello_1.0-2.tar.gz", crantest.Source("acmehello", "1.0-2"), nil, http.StatusConflict,
				"cran_version_exists: acmehello 1.0-2 is already in main as 1.0.2, which R holds equal, with other content; upload a new version.",
			},
		}},
		{"a name in another spelling", []step{
			{"src/contrib/AcmeHello_1.0.0.tar.gz", crantest.Source("AcmeHello", "1.0.0"), nil, http.StatusCreated, ""},
			{
				"src/contrib/acmehello_1.1.0.tar.gz", crantest.Source("acmehello", "1.1.0"), nil, http.StatusConflict,
				"cran_name_taken: acmehello is in main as AcmeHello; upload it under that name.",
			},
		}},
		{"the same version for two R versions", []step{
			{"bin/windows/contrib/4.5/acmehello_1.0.0.zip", crantest.Windows("acmehello", "1.0.0", "4.5.3"), nil, http.StatusCreated, ""},
			{"bin/windows/contrib/4.6/acmehello_1.0.0.zip", crantest.Windows("acmehello", "1.0.0", "4.6.2"), nil, http.StatusCreated, ""},
		}},
		{"a wrong version in the path", []step{{
			"src/contrib/acmehello_1.0.1.tar.gz", src, nil, http.StatusUnprocessableEntity,
			"cran_wrong_path: The file is acmehello 1.0.0; upload it to src/contrib/acmehello_1.0.0.tar.gz.",
		}}},
		{"Archive/", []step{{
			"src/contrib/Archive/acmehello/acmehello_1.0.0.tar.gz", src, nil, http.StatusUnprocessableEntity,
			"cran_wrong_path: acmehello 1.0.0 belongs at src/contrib/acmehello_1.0.0.tar.gz; upload it there.",
		}}},
		{"a source package below bin/", []step{{
			"bin/linux/noble-x86_64/contrib/4.6/acmehello_1.0.0.tar.gz", src, nil, http.StatusUnprocessableEntity,
			"cran_wrong_path: acmehello 1.0.0 is a source package; upload it to src/contrib/acmehello_1.0.0.tar.gz.",
		}}},
		{"a binary below src/contrib/", []step{{
			"src/contrib/acmehello_1.0.0.tar.gz", linuxTgz, nil, http.StatusUnprocessableEntity,
			"cran_wrong_path: acmehello 1.0.0 is a binary built for R 4.6; upload it below the contrib/4.6/ directory of its platform below bin/.",
		}}},
		{"a binary for another R", []step{{
			"bin/windows/contrib/4.6/acmehello_1.0.0.zip", crantest.Windows("acmehello", "1.0.0", "4.5.3"), nil,
			http.StatusUnprocessableEntity, "cran_wrong_path: acmehello 1.0.0 was built for R 4.5; upload it below bin/windows/contrib/4.5/.",
		}}},
		{"a binary of another OS type", []step{{
			"bin/windows/contrib/4.6/acmehello_1.0.0.zip", macZip, nil, http.StatusUnprocessableEntity,
			"cran_wrong_path: acmehello 1.0.0 was built for unix; upload it below the bin/macosx/ directory of its build for R 4.6.",
		}}},
		{"a binary of another platform", []step{{
			"bin/macosx/big-sur-x86_64/contrib/4.6/acmehello_1.0.0.tgz", crantest.MacOS("acmehello", "1.0.0", "4.6.2"), nil,
			http.StatusUnprocessableEntity, "cran_wrong_path: acmehello 1.0.0 was built for aarch64-apple-darwin20, which " +
				"bin/macosx/big-sur-x86_64/contrib/4.6/ does not hold; upload it below the directory of that platform.",
		}}},
		{"an archive of another tree", []step{{
			"bin/windows/contrib/4.6/acmehello_1.0.0.tgz", crantest.MacOS("acmehello", "1.0.0", "4.6.2"), nil,
			http.StatusUnprocessableEntity, "cran_wrong_path: acmehello 1.0.0 is a .tgz file, which R does not read below bin/windows/contrib/4.6/; " +
				"upload it below the bin/macosx/ directory of its build for R 4.6.",
		}}},
		{"no package file name", []step{{
			"src/contrib/notes.txt", src, nil, http.StatusUnprocessableEntity,
			"cran_wrong_path: notes.txt is no file name of an R package: R reads <package>_<version>.tar.gz below src/contrib/, .zip below " +
				"bin/windows/, .tgz below bin/macosx/ and .tar.xz below R 4.6's other binary directories.",
		}}},
		{"no package", []step{{
			"src/contrib/acmehello_1.0.0.tar.gz", src, []byte("not a package"), http.StatusUnprocessableEntity,
			"cran_invalid_package: acmehello_1.0.0.tar.gz is no R package Quader reads (the content is not a valid gzip-compressed tar archive).",
		}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := formattest.NewHost(New(), hostOptions())
			for _, s := range c.steps {
				body := s.body
				if body == nil {
					body = crantest.Build(s.spec)
				}
				r, err := put(h, s.path, body)
				if err != nil {
					t.Fatal(err)
				}
				if r.Code != s.status {
					t.Fatalf("PUT %s: %d %s, want %d", s.path, r.Code, r.Body.String(), s.status)
				}
				if got := r.Header().Get("Content-Type"); got != mediaText {
					t.Errorf("PUT %s: Content-Type %q", s.path, got)
				}
				if s.line != "" && r.Body.String() != s.line && r.Body.String() != s.line+"\n" {
					t.Errorf("PUT %s:\n got %q\nwant %q", s.path, r.Body.String(), s.line)
				}
			}
		})
	}
}

// readsNone is the resolver of a caller who reads no package of the repository, as the decision point answers an anonymous caller of a
// private repository.
type readsNone struct{ proceedResolver }

func (readsNone) ReadScope(context.Context, *formats.Request, []qname.Repo) (formats.ReadScope, error) {
	return noneScope{}, nil
}

type noneScope struct{ formats.NoCompiledRows }

func (noneScope) Shape(qname.Repo) formats.ReadShape      { return formats.ReadNone }
func (noneScope) MayRead(qname.Repo, string, string) bool { return false }

// TestR_CRAN_006_Challenge: a 401 offers Basic, which R, renv, remotes and pak send from a netrc file (R-CRAN-006, R-AUTH-002), on an
// index, on Meta/archive.rds and on a file alike. Unit, milliseconds.
func TestR_CRAN_006_Challenge(t *testing.T) {
	for _, p := range []string{"src/contrib/PACKAGES.rds", "src/contrib/Meta/archive.rds", "src/contrib/acmehello_1.0.0.tar.gz"} {
		o := hostOptions()
		o.Resolver = readsNone{}
		o.Allow = func(formats.Target) error {
			return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "Sign in to read this repository.")
		}
		h := formattest.NewHost(New(), o)
		r, err := get(h, p)
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != http.StatusUnauthorized || r.Header().Get("WWW-Authenticate") != challenge {
			t.Errorf("GET %s: %d, WWW-Authenticate %q", p, r.Code, r.Header().Get("WWW-Authenticate"))
		}
	}
}
