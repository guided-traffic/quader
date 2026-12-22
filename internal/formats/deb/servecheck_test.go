package deb

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/servefacts"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// suiteStore answers whether the index files of a suite are withheld, as the replay leaves them (R-DEB-032).
type suiteStore struct {
	Store
	withheld string
	asked    int
}

func (m *suiteStore) IndexWithheld(_ context.Context, _ int64, suite string) (bool, error) {
	m.asked++
	return suite == m.withheld, nil
}

// TestR_DEB_032_AnIndexTheReplayLeftBehindIsNotServed: the index files of a suite a replay took a file out of answer 503 with a
// Retry-After, by the facts the item lookup read with the item and, when it read none, by the data port; package files and other suites
// are served (Q-ARCH-1526, Q-ARCH-381).
func TestR_DEB_032_AnIndexTheReplayLeftBehindIsNotServed(t *testing.T) {
	f := New()
	st := &suiteStore{withheld: "stable"}
	h := formattest.NewHost(f, formattest.HostOptions{Data: st})
	ctx := context.Background()
	const release, byHash, pool = "dists/stable/InRelease", "dists/stable/main/binary-amd64/by-hash/SHA256/" + zeros, "pool/h/hello/hello_2.10-3_amd64.deb"
	refused := func(err error) bool {
		var e *errs.Error
		return errors.As(err, &e) && e.Status() == 503 && e.Code == errs.CodeUnavailable && e.RetryAfter == indexRetryAfter
	}
	for _, class := range []formats.Class{formats.Local, formats.Virtual} {
		repo := h.Ref()
		repo.Class = class
		check := func(path string, facts servefacts.Facts) error {
			return f.ServeCheck(ctx, h, repo, formats.ItemRef{Repo: repo, Path: path, Facts: facts}, formats.ServeStored)
		}
		key := f.ServeFactsKey(nil, repo, formats.Path{Path: release})
		if key.Kind != servefacts.DebSuite || key.Package != "stable" {
			t.Fatalf("%s: key = %+v", class, key)
		}
		// Facts read with the item decide without a statement of the check's own.
		st.asked = 0
		for _, path := range []string{release, byHash} {
			if err := check(path, servefacts.Facts{Key: key, Tombstoned: true}); !refused(err) {
				t.Errorf("%s: %s withheld by the facts: %v", class, path, err)
			}
			if err := check(path, servefacts.Facts{Key: key}); err != nil {
				t.Errorf("%s: %s built again, by the facts: %v", class, path, err)
			}
		}
		if st.asked != 0 {
			t.Errorf("%s: the check asked the port %d times although the facts were read for its key", class, st.asked)
		}
		// Without facts of its own key the check asks the port.
		if err := check(release, servefacts.Facts{}); !refused(err) || st.asked != 1 {
			t.Errorf("%s: withheld by the port: %v (asked %d)", class, err, st.asked)
		}
		if err := check("dists/testing/InRelease", servefacts.Facts{Key: key, Tombstoned: true}); err != nil || st.asked != 2 {
			t.Errorf("%s: another suite: %v (asked %d)", class, err, st.asked)
		}
		if err := check(pool, servefacts.Facts{}); err != nil || st.asked != 2 {
			t.Errorf("%s: a package file: %v (asked %d)", class, err, st.asked)
		}
	}
}

func TestServeFactsKey(t *testing.T) {
	f := New()
	local := formats.RepoRef{ID: 1, Class: formats.Local}
	remote := formats.RepoRef{ID: 2, Class: formats.Remote}
	virtual := formats.RepoRef{ID: 3, Class: formats.Virtual}
	cases := []struct {
		name string
		repo formats.RepoRef
		path string
		want servefacts.Kind
	}{
		{"a package file of a local repository", local, "pool/h/hello/hello_2.10-3_amd64.deb", servefacts.None},
		{"a pool file outside the form", local, "pool/h/hello/hello.deb", servefacts.None},
		{"an index file of a local repository", local, "dists/stable/InRelease", servefacts.DebSuite},
		{"an index file of a virtual repository", virtual, "dists/stable/main/binary-amd64/Packages.gz", servefacts.DebSuite},
		{"a file beside the suites", local, "dists/stable", servefacts.None},
		{"the signing key", local, "signing-key.asc", servefacts.None},
		{"a pool file of a remote", remote, "pool/main/h/hello/hello_2.10-3_amd64.deb", servefacts.DebRemote},
		{"a flat file of a remote", remote, "binary/quader-hello_1.0_all.deb", servefacts.DebRemote},
		{"a release document of a remote", remote, "dists/bookworm/InRelease", servefacts.None},
		{"an index of a flat remote", remote, "binary/Packages.gz", servefacts.None},
		{"a by-hash file of a remote", remote, "dists/bookworm/main/binary-amd64/by-hash/SHA256/" + zeros, servefacts.None},
		{"a member's package file through a virtual repository", virtual, "members/deb-local/pool/h/hello/hello_2.10-3_amd64.deb", servefacts.None},
	}
	for _, c := range cases {
		if got := f.ServeFactsKey(nil, c.repo, formats.Path{Path: c.path}).Kind; got != c.want {
			t.Errorf("%s: kind %q, want %q", c.name, got, c.want)
		}
	}
}

// Inspect reads the package (R-DEB-007): input that is no ar archive is 422 deb_invalid_archive, a package gives its identity.
func TestInspectReadsThePackage(t *testing.T) {
	in := func(body []byte) formats.InspectInput {
		return formats.InspectInput{Body: bytesSpool(body), Limits: untrusted.DefaultLimits()}
	}
	_, err := New().Inspect(context.Background(), in([]byte("not an archive")))
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != errs.CodeDebInvalidArchive || e.Status() != 422 {
		t.Errorf("not an archive: %v", err)
	}
	_, err = New().Inspect(context.Background(), in(nil))
	if !errors.As(err, &e) || e.Code != errs.CodeDebInvalidArchive {
		t.Errorf("empty: %v", err)
	}
	d, err := debgen.Build(debgen.Hello("hello", "2.10-3", "amd64"))
	if err != nil {
		t.Fatal(err)
	}
	insp, err := New().Inspect(context.Background(), in(d.Bytes))
	if err != nil {
		t.Fatal(err)
	}
	if insp.Package != "hello" || insp.Version != "2.10-3" || insp.Properties["deb.architecture"] != "amd64" {
		t.Errorf("inspection = %+v", insp)
	}
}

type bytesSpool []byte

func (b bytesSpool) Open() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil }

func (b bytesSpool) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(b), nil }

func (b bytesSpool) Digests() formats.Digests { return formats.Digests{} }

func (b bytesSpool) Size() int64 { return int64(len(b)) }
