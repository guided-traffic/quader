package conan

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// newHost is a host over a twin of its own, with the steps run on it.
func newHost(t *testing.T, o formattest.HostOptions, steps ...func(h *formattest.Host) error) (*formattest.Host, *twin) {
	t.Helper()
	h := formattest.NewHost(noting{New()}, o)
	for _, s := range steps {
		if err := s(h); err != nil {
			t.Fatal(err)
		}
	}
	return h, o.Data.(*twin)
}

// answer sends one file of a revision and returns the status and the body.
func answer(t *testing.T, h *formattest.Host, r conantest.Revision, f conantest.File) (int, string) {
	t.Helper()
	res, err := put(h, r, f)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Header().Get("Content-Type"); res.Code >= 400 && got != mediaText {
		t.Fatalf("a refusal of type %q", got)
	}
	return res.Code, res.Body.String()
}

func keyOf(repoID int64, r conantest.Revision) rows.Key {
	return rows.Key{RepoID: repoID, Name: r.Ref.Name, Version: r.Ref.VersionText(), RRev: r.RRev, PackageID: r.PkgID, PRev: r.PRev}
}

func row(t *testing.T, st *twin, r conantest.Revision) rows.Revision {
	t.Helper()
	out, _, err := st.Revision(t.Context(), nil, keyOf(1, r))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR_CONAN_011_TheRefusalOfAFile: the sentence of each refusal of a single file, 400 in every case.
func TestR_CONAN_011_TheRefusalOfAFile(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	binary := conantest.Binary(recipe, "Linux", "one")
	file := func(n string) conantest.File { return conantest.File{Name: n, Data: []byte("x")} }
	for _, c := range []struct {
		name string
		rev  conantest.Revision
		file conantest.File
		want string
	}{
		{"a file Conan does not upload to a recipe", recipe, file("notes.txt"), "conan_invalid_upload: Conan does not upload the file notes.txt to a recipe revision."},
		{"a binary's archive in a recipe", recipe, file("conan_package.tgz"), "conan_invalid_upload: Conan does not upload the file conan_package.tgz to a recipe revision."},
		{"a recipe's file in a binary", binary, file("conanfile.py"), "conan_invalid_upload: Conan does not upload the file conanfile.py to a package revision."},
		{"a metadata file past its bound", recipe, file("metadata/" + strings.Repeat("aaaaaaa/", 128) + "a"), "conan_invalid_upload: Conan does not upload the file metadata/aaaaaaa/"},
		{
			"a binary before its recipe", conantest.Binary(conantest.Recipe("acme-core/1.0.0", "unknown"), "Linux", "one"), file("conaninfo.txt"),
			"conan_invalid_upload: The recipe revision of this binary is not in the repository; upload the recipe first.",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, _ := newHost(t, hostOptions(), uploaded(recipe))
			if code, body := answer(t, h, c.rev, c.file); code != 400 || !strings.HasPrefix(body, c.want) {
				t.Fatalf("%d %s", code, body)
			}
		})
	}
	t.Run("a body that is not the one of X-Checksum-Sha1", func(t *testing.T) {
		h, st := newHost(t, hostOptions())
		res, err := send(h, http.MethodPut, recipe.Path("conanfile.py"), []byte("cut"), func(r *http.Request) {
			r.Header.Set("X-Checksum-Sha1", recipe.File("conanfile.py").SHA1())
		})
		want := "conan_invalid_upload: The file arrived damaged: its SHA-1 is not the one the client sent."
		if err != nil || res.Code != 400 || res.Body.String() != want || len(st.revisions) != 0 {
			t.Fatalf("%d %s %v", res.Code, res.Body, err)
		}
	})
	t.Run("a reference outside Conan's rule", func(t *testing.T) {
		h, _ := newHost(t, hostOptions())
		res, err := send(h, http.MethodPut, "v2/conans/Acme/1.0.0/_/_/revisions/"+recipe.RRev+"/files/conanfile.py", []byte("x"))
		if err != nil || res.Code != 400 || !strings.HasPrefix(res.Body.String(), "conan_invalid_reference: ") {
			t.Fatalf("%d %s %v", res.Code, res.Body, err)
		}
	})
	t.Run("a file without X-Checksum-Sha1 is taken", func(t *testing.T) {
		h, _ := newHost(t, hostOptions())
		res, err := send(h, http.MethodPut, recipe.Path("conanfile.py"), []byte("x"))
		if err != nil || res.Code != 201 || res.Body.Len() != 0 {
			t.Fatalf("%d %s %v", res.Code, res.Body, err)
		}
	})
}

// TestR_CONAN_012_ARevisionIsCheckedWhenItsManifestArrives: each row of the table refuses the manifest and leaves the revision pending,
// and the same revision uploaded again with its right files completes.
func TestR_CONAN_012_ARevisionIsCheckedWhenItsManifestArrives(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	binary := conantest.Binary(recipe, "Linux", "one")
	lib := "lib/libacme-core.a"
	tgz := func(ms ...conantest.Member) []byte { return conantest.Tar(ms...) }
	for _, c := range []struct {
		name      string
		good, bad conantest.Revision
		want      string
	}{
		{
			"the manifest of another revision", recipe, recipe.With("conanmanifest.txt", conantest.Recipe("acme-core/1.0.0", "two").File("conanmanifest.txt").Data),
			"conan_revision_mismatch: The revision " + recipe.RRev + " is not the hash of its manifest, ",
		},
		{"a manifest that is none", recipe, recipe.With("conanmanifest.txt", []byte("x")), "conan_invalid_manifest: The manifest is not one Conan writes: "},
		{
			"another conanfile.py", recipe, recipe.With("conanfile.py", []byte("# other\n")),
			"conan_revision_mismatch: The manifest names conanfile.py with another MD5.",
		},
		{"no conanfile.py", recipe, recipe.Without("conanfile.py"), "conan_revision_mismatch: The recipe revision has no conanfile.py."},
		{
			"no archive of the sources", recipe, recipe.Without("conan_sources.tgz"),
			"conan_revision_mismatch: The manifest names export_source/include/acme-core.h, which no file of the revision holds.",
		},
		{"no archive of the binary", binary, binary.Without("conan_package.tgz"), "conan_revision_mismatch: The package revision has no conan_package archive."},
		{
			"a member with other content", binary, binary.With("conan_package.tgz", tgz(conantest.Member{Name: lib, Body: "two"})),
			"conan_revision_mismatch: The archive conan_package.tgz holds " + lib + ", which the manifest does not name with that MD5.",
		},
		{
			"a hard link to no file", binary, binary.With("conan_package.tgz", tgz(conantest.Member{Name: "lib/b.a", Hard: lib}, conantest.Member{Name: lib, Body: "one"})),
			"conan_invalid_archive: The archive conan_package.tgz is not one Quader reads: ",
		},
		{
			"a damaged archive", binary, binary.With("conan_package.tgz", []byte("no gzip")),
			"conan_invalid_archive: The archive conan_package.tgz is not one Quader reads: ",
		},
		{
			"the conaninfo.txt of another binary", binary, withInfo(binary, "[settings]\nos=Windows\n"),
			"conan_revision_mismatch: conaninfo.txt is not the binary " + binary.PkgID + ": its SHA-1 is ",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			steps := []func(*formattest.Host) error{started(c.bad)}
			if c.good.PkgID != "" {
				steps = slices.Insert(steps, 0, uploaded(recipe))
			}
			h, st := newHost(t, hostOptions(), steps...)
			if code, body := answer(t, h, c.bad, c.bad.File("conanmanifest.txt")); code != 400 || !strings.HasPrefix(body, c.want) {
				t.Fatalf("%d %s", code, body)
			}
			if r := row(t, st, c.bad); r.ID == 0 || r.Complete {
				t.Fatalf("the refused revision is %+v", r)
			}
			if err := uploaded(c.good)(h); err != nil {
				t.Fatal(err)
			}
			if r := row(t, st, c.good); !r.Complete {
				t.Fatal("the upload repeated with its right files does not complete")
			}
		})
	}
	t.Run("two archives of one kind", func(t *testing.T) {
		var b bytes.Buffer
		zw, _ := zstd.NewWriter(&b)
		gz, err := gzip.NewReader(bytes.NewReader(recipe.File("conan_sources.tgz").Data))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(zw, gz); err != nil || zw.Close() != nil { //nolint:gosec // the test's own hundred bytes
			t.Fatal(err)
		}
		two := recipe.With("conan_sources.tzst", b.Bytes())
		h, _ := newHost(t, hostOptions(), started(two))
		want := "conan_revision_mismatch: The revision holds two archives of one kind: conan_sources.tgz and conan_sources.tzst."
		if code, body := answer(t, h, two, two.File("conanmanifest.txt")); code != 400 || body != want {
			t.Fatalf("%d %s", code, body)
		}
	})
	t.Run("a manifest alone", func(t *testing.T) {
		h, _ := newHost(t, hostOptions())
		if code, body := answer(t, h, recipe, recipe.File("conanmanifest.txt")); code != 400 || body != "conan_revision_mismatch: The recipe revision has no conanfile.py." {
			t.Fatalf("%d %s", code, body)
		}
	})
}

// withInfo is a binary at the package ID of b whose conaninfo.txt and manifest agree on another text.
func withInfo(b conantest.Revision, info string) conantest.Revision {
	s := conantest.Sealed(b.Without("conanmanifest.txt").With("conaninfo.txt", []byte(info)), map[string]string{
		"conaninfo.txt": info, "lib/lib" + b.Ref.Name + ".a": "one",
	})
	return s
}

// TestR_CONAN_012_ACompletedRevisionJoinsItsVersion: the first recipe revision makes the version with conanfile.py as its lead, the next
// one moves the lead (Q-CONAN-42), a binary joins and leaves it; the audit facts name every file.
func TestR_CONAN_012_ACompletedRevisionJoinsItsVersion(t *testing.T) {
	one, two := conantest.Recipe("acme-core/1.0.0@acme/stable", "one"), conantest.Recipe("acme-core/1.0.0@acme/stable", "two")
	binary := conantest.Binary(one, "Linux", "one")
	o := hostOptions()
	asked := 0
	o.Resolver = proceedResolver{asked: &asked}
	h, st := newHost(t, o)
	lead := func() string {
		t.Helper()
		vs, _, err := h.Packages().Versions(t.Context(), h.Ref(), "acme-core")
		if err != nil || len(vs) != 1 || vs[0].Version != "1.0.0@acme/stable" {
			t.Fatalf("versions %+v, %v", vs, err)
		}
		for _, r := range []conantest.Revision{one, two, binary} {
			for _, f := range r.Files {
				it, found, err := h.Items().Stat(t.Context(), h.Ref(), formats.Path{Path: r.Stored(f.Name)})
				if err != nil {
					t.Fatal(err)
				}
				if found && it.Ref.ID == vs[0].LeadItem {
					return r.Stored(f.Name)
				}
			}
		}
		return ""
	}
	for _, s := range []struct {
		rev  conantest.Revision
		lead string
	}{{one, one.Stored("conanfile.py")}, {binary, one.Stored("conanfile.py")}, {two, two.Stored("conanfile.py")}} {
		if err := uploaded(s.rev)(h); err != nil {
			t.Fatal(err)
		}
		if got := lead(); got != s.lead {
			t.Fatalf("the lead is %q, want %q", got, s.lead)
		}
	}
	if asked != 2 {
		t.Fatalf("%d shadowing checks, want one at the first file and one at the first manifest", asked)
	}
	if len(st.published) != 3 || len(st.published[1].Files) != 3 || st.published[0].Claim == "" || st.published[1].Claim != "" {
		t.Fatalf("published %+v", st.published)
	}
	if a, b := row(t, st, one).RevisedAt, row(t, st, two).RevisedAt; a.IsZero() || !b.After(a) {
		t.Fatalf("the times %s and %s are not in the order of the commits", a, b)
	}
}

// TestR_CONAN_013_AMetadataFileIsNoPublish: a metadata file added to a copy of an upstream's version publishes nothing: no shadowing check
// is asked and the version stays the upstream's, while the first own recipe revision is checked (R-REPO-048). Milliseconds.
func TestR_CONAN_013_AMetadataFileIsNoPublish(t *testing.T) {
	asked := 0
	o := hostOptions()
	o.Resolver = meddling{run: func() error { asked++; return nil }}
	one, two := conantest.Recipe("acme-core/1.0.0", "one"), conantest.Recipe("acme-core/1.0.0", "two")
	h, _ := newHost(t, o, uploaded(one))
	h.MarkUpstream()
	for _, s := range []struct {
		rev      conantest.Revision
		upstream bool
		asks     bool
	}{{one.Just("metadata/logs/build.log", []byte("ok\n")), true, false}, {two, false, true}} {
		asked = 0
		if err := uploaded(s.rev)(h); err != nil {
			t.Fatal(err)
		}
		live, _, err := h.Packages().Versions(t.Context(), h.Ref(), "acme-core")
		if err != nil || len(live) != 1 || live[0].Upstream != s.upstream || asked > 0 != s.asks {
			t.Fatalf("the versions are %+v after %d checks, %v", live, asked, err)
		}
	}
}

// meddling is a resolver whose shadowing check at the manifest runs another upload first, as another replica may.
type meddling struct {
	proceedResolver
	run func() error
}

func (m meddling) ShadowCheck(ctx context.Context, rq *formats.Request, name string) (formats.ShadowOutcome, error) {
	if err := m.run(); err != nil {
		return formats.ShadowOutcome{}, err
	}
	return m.proceedResolver.ShadowCheck(ctx, rq, name)
}

// TestR_CONAN_012_ACompletionChecksTheFilesItCommits: a file replaced between the checks and the commit sends the completion back to the
// checks, which read the new file; the same revision completed by another upload meanwhile answers as a complete one; a revision that
// keeps changing ends in 503 with Retry-After.
func TestR_CONAN_012_ACompletionChecksTheFilesItCommits(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	manifest := recipe.File("conanmanifest.txt")
	for _, c := range []struct {
		name string
		run  func(h *formattest.Host, round int) error
		code int
		want string
	}{
		{"a wrong file", func(h *formattest.Host, round int) error {
			if round > 1 {
				return nil
			}
			return uploaded(only(recipe.With("conanfile.py", []byte("# other\n")), "conanfile.py"))(h)
		}, 400, "conan_revision_mismatch: The manifest names conanfile.py with another MD5."},
		{"the same revision completed", func(h *formattest.Host, round int) error {
			if round > 1 {
				return nil
			}
			return uploaded(only(recipe, "conanmanifest.txt"))(h)
		}, 201, ""},
		{"a file that comes and goes", func(h *formattest.Host, round int) error {
			// The same member in another gzip stream: valid each time, and never the bytes the checks read.
			tgz := conantest.Tar(conantest.Member{Name: "include/acme-core.h", Body: "// one\n"})
			tgz[4] = byte(round)
			return uploaded(only(recipe.With("conan_sources.tgz", tgz), "conan_sources.tgz"))(h)
		}, 503, "unavailable: Other uploads changed the revision " + recipe.RRev + " while this one ran; try again."},
	} {
		t.Run(c.name, func(t *testing.T) {
			var h *formattest.Host
			round, inside := 0, false
			o := hostOptions()
			o.Resolver = meddling{run: func() error {
				if h == nil || inside {
					return nil
				}
				round, inside = round+1, true
				defer func() { inside = false }()
				return c.run(h, round)
			}}
			// The first file of the seed runs the check too: h is nil until the files stand.
			seeded, _ := newHost(t, o, started(recipe))
			h = seeded
			res, err := put(h, recipe, manifest)
			if err != nil || res.Code != c.code || res.Body.String() != c.want {
				t.Fatalf("%d %q %v", res.Code, res.Body, err)
			}
			if (res.Header().Get("Retry-After") != "") != (c.code == 503) {
				t.Fatalf("Retry-After %q", res.Header().Get("Retry-After"))
			}
		})
	}
}

// TestR_CONAN_013_ACompleteRevisionNeverChanges: the same bytes again are 201 and store nothing, other bytes are refused, a file below
// metadata/ is added with deploy and replaced with overwrite.
func TestR_CONAN_013_ACompleteRevisionNeverChanges(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	o := hostOptions()
	overwrite := false
	o.Allow = func(x formats.Target) error {
		if slices.Contains(x.Actions, formats.ActionOverwrite) && !overwrite {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "no overwrite")
		}
		return nil
	}
	h, st := newHost(t, o, uploaded(recipe), uploaded(recipe))
	if len(st.published) != 1 {
		t.Fatalf("%d completions of one revision", len(st.published))
	}
	want := "conan_revision_complete: The revision " + recipe.RRev + " is complete; new content is a new revision."
	for _, f := range []string{"conanfile.py", "conan_export.tgz", "conanmanifest.txt"} {
		if code, body := answer(t, h, recipe, conantest.File{Name: f, Data: []byte("other")}); code != 400 || body != want {
			t.Fatalf("%s: %d %s", f, code, body)
		}
	}
	log := func(text string) conantest.File {
		return conantest.File{Name: "metadata/logs/build.log", Data: []byte(text)}
	}
	for _, s := range []struct {
		text      string
		overwrite bool
		code      int
	}{{"one", false, 201}, {"one", false, 201}, {"two", false, 403}, {"two", true, 201}} {
		overwrite = s.overwrite
		if code, body := answer(t, h, recipe, log(s.text)); code != s.code {
			t.Fatalf("%+v: %d %s", s, code, body)
		}
	}
	files, err := st.Files(t.Context(), nil, row(t, st, recipe).ID)
	if err != nil || len(files) != 4 || files[3].Path != "metadata/logs/build.log" {
		t.Fatalf("files %+v, %v", files, err)
	}
}

// TestR_CONAN_014_APendingFileIsNotServed: a file is served on no route before its revision completes, and from then on it is.
func TestR_CONAN_014_APendingFileIsNotServed(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	h, _ := newHost(t, hostOptions(), started(recipe))
	f := New()
	check := func() error {
		it, found, err := h.Items().Stat(t.Context(), h.Ref(), formats.Path{Path: recipe.Stored("conanfile.py")})
		if err != nil || !found {
			t.Fatalf("found %v, %v", found, err)
		}
		return f.ServeCheck(t.Context(), h, h.Ref(), it.Ref, 0)
	}
	if e, ok := errs.As(check()); !ok || e.Kind != errs.NotFound {
		t.Fatalf("a pending file: %v", e)
	}
	if err := uploaded(only(recipe, "conanmanifest.txt"))(h); err != nil {
		t.Fatal(err)
	}
	if err := check(); err != nil {
		t.Fatalf("a file of a complete revision: %v", err)
	}
}

// TestR_CONAN_014_ARepeatedFileIsAnArrival: the same bytes of a pending file sent again store nothing and still note the arrival of a file
// on the revision, so that the sweep of unfinished uploads counts its time from the last request of an upload that goes on.
func TestR_CONAN_014_ARepeatedFileIsAnArrival(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	first := only(recipe, "conanfile.py")
	h, st := newHost(t, hostOptions(), uploaded(first))
	before := st.at(keyOf(1, recipe)).arrivals
	if err := uploaded(first)(h); err != nil {
		t.Fatal(err)
	}
	if got := st.at(keyOf(1, recipe)).arrivals - before; got != 1 {
		t.Fatalf("the repeated file noted %d arrivals, want one", got)
	}
	if files, err := st.Files(t.Context(), nil, row(t, st, recipe).ID); err != nil || len(files) != 1 {
		t.Fatalf("files %+v, %v", files, err)
	}
}

// TestR_CONAN_011_AFirstUploadAsksForShadowing: a name a remote serves is refused at the revision's first file, whose body is not stored.
func TestR_CONAN_011_AFirstUploadAsksForShadowing(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	o := hostOptions()
	o.Resolver = refusing{}
	h, st := newHost(t, o)
	code, body := answer(t, h, recipe, recipe.Files[0])
	if code != 403 || body != "shadows_remote_package: A remote serves acme-core." || len(st.revisions) != 0 || h.SpooledBytes() != 0 {
		t.Fatalf("%d %s, %d bytes spooled", code, body, h.SpooledBytes())
	}
}

type refusing struct{ formattest.Resolver }

func (refusing) ShadowCheck(_ context.Context, _ *formats.Request, name string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Refusal: errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, "A remote serves "+name+".")}, nil
}

// TestR_CONAN_011_OnlyAnUploadWrites: the commit hook refuses a file that no upload of the format brought (Q-CONAN-14).
func TestR_CONAN_011_OnlyAnUploadWrites(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	h, _ := newHost(t, hostOptions())
	_, err := h.Fill(t.Context(), formats.Path{Path: recipe.Stored("conanfile.py")}, mediaText, []byte("x"), nil)
	if e, ok := errs.As(err); !ok || e.Kind != errs.Conflict {
		t.Fatalf("a write of another kind: %v", err)
	}
}

// TestR_CONAN_008_Login: authenticate answers the token of the Basic credentials the authentication stage accepted, whatever kind of
// token it is and whatever the user name, on a host that offers no command-line login; every other request is 401 with the challenge the
// client logs in on, as is check_credentials of an anonymous caller.
func TestR_CONAN_008_Login(t *testing.T) {
	get := func(caller authz.Subject, path string, mod func(*http.Request)) *formattest.Response {
		t.Helper()
		o := hostOptions()
		o.Subject, o.Logins = caller, formats.NoCommandLineLogins()
		h, _ := newHost(t, o)
		res, err := send(h, http.MethodGet, path, nil, mod)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	basic := func(password string) func(*http.Request) {
		return func(r *http.Request) { r.SetBasicAuth("anyone", password) }
	}
	none := func(*http.Request) {}
	accepted, anonymous := authz.Subject{Kind: principal.KindUser, Name: "carol"}, authz.Subject{Anonymous: true}
	secret := func(kind string) string { return strings.Join([]string{"qdr", kind, "test"}, "_") }
	for kind, caller := range map[string]authz.Subject{
		"pat": accepted,
		"sat": {Kind: principal.KindServiceAccount, Name: "web/build"},
		"cit": {Kind: principal.KindCI, Name: "gitlab/web/release"},
	} {
		res := get(caller, pathAuthenticate, basic(secret(kind)))
		if res.Code != 200 || res.Body.String() != secret(kind) || res.Header().Get("Cache-Control") != "no-store" || res.Header().Get("Content-Type") != mediaText {
			t.Errorf("%s: %d %v %s", kind, res.Code, res.Header(), res.Body)
		}
	}
	for name, r := range map[string]*formattest.Response{
		"an empty password":                        get(accepted, pathAuthenticate, basic("")),
		"a token as Bearer":                        get(accepted, pathAuthenticate, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+secret("pat")) }),
		"no credentials":                           get(anonymous, pathAuthenticate, none),
		"a password of a caller nobody accepted":   get(anonymous, pathAuthenticate, basic(secret("pat"))),
		"check_credentials of an anonymous caller": get(anonymous, pathCheckLogin, none),
	} {
		if r.Code != 401 || r.Header().Get("WWW-Authenticate") != `Basic realm="quader"` {
			t.Errorf("%s: %d %q", name, r.Code, r.Header().Get("WWW-Authenticate"))
		}
	}
}

// TestR_CONAN_010_ErrorsAreOneLineOfText: what the client prints is "<code>: <sentence>", a cause stays in the log, a 405 names its
// methods and a wait is a whole number of seconds.
func TestR_CONAN_010_ErrorsAreOneLineOfText(t *testing.T) {
	h, _ := newHost(t, hostOptions())
	for _, c := range []struct {
		method, path string
		code         int
		want         string
	}{
		{http.MethodGet, "v2/conans/acme-core/1.0.0/_/_/latest", 404, "not_found: "},
		{http.MethodGet, "v2/conans/acme-core/1.0.0/_/stable/latest", 400, "conan_invalid_reference: "},
		{http.MethodDelete, "v2/conans/acme-core/1.0.0/_/_/revisions/" + exRRev, 404, "not_found: "},
	} {
		res, err := send(h, c.method, c.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if body := res.Body.String(); res.Code != c.code || !strings.HasPrefix(body, c.want) || strings.ContainsAny(body, "\r\n") {
			t.Errorf("%s %s: %d %q", c.method, c.path, res.Code, body)
		}
	}
	_, _, err := New().Match(http.MethodDelete, "v2/conans/acme-core/1.0.0/_/_/latest")
	rec := httptest.NewRecorder()
	New().WriteError(rec, httptest.NewRequest(http.MethodDelete, "/", http.NoBody), err)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" || !strings.HasPrefix(rec.Body.String(), "method_not_allowed: ") {
		t.Errorf("a method the path does not take: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if err := ioError(context.Canceled); err == nil || strings.Contains(err.Error(), "internal") {
		t.Errorf("a request that ended: %v", err)
	}
	if err := errors.New("other"); !errors.Is(ioError(err), err) {
		t.Error("another error changes")
	}
}

// TestR_CONAN_010_AWaitIsToldUpToThirtySeconds: the client sleeps a Retry-After before it reports anything, so a long wait is told as 30
// s and stays whole in the sentence it prints; a wait up to that is told as it is (R-BAS-091).
func TestR_CONAN_010_AWaitIsToldUpToThirtySeconds(t *testing.T) {
	for wait, want := range map[time.Duration]string{time.Second: "1", 30 * time.Second: "30", time.Hour: "30"} {
		rec := httptest.NewRecorder()
		New().WriteError(rec, httptest.NewRequest(http.MethodGet, "/", http.NoBody),
			errs.E(errs.RateLimited, errs.CodeRateLimited, "Try again in "+wait.String()+".", errs.WithRetryAfter(wait)))
		if got := rec.Header().Get("Retry-After"); rec.Code != http.StatusTooManyRequests || got != want || !strings.Contains(rec.Body.String(), wait.String()) {
			t.Errorf("a wait of %s: %d, Retry-After %q, want %q: %s", wait, rec.Code, got, want, rec.Body)
		}
	}
}

// TestR_CONAN_005_Paths: a client's path of a file and its stored path lead to each other, `_` for a missing user and channel, a user
// without a channel included; a path that is no file of a revision is none.
func TestR_CONAN_005_Paths(t *testing.T) {
	f := New()
	for ref, dir := range map[string]string{
		"zlib/1.3.1": "zlib/1.3.1/_/_/", "zlib/1.3.1@acme": "zlib/1.3.1/acme/_/", "zlib/1.3.1@acme/stable": "zlib/1.3.1/acme/stable/",
	} {
		recipe := conantest.Recipe(ref, "one")
		binary := conantest.Binary(recipe, "Linux", "one")
		for client, stored := range map[string]string{
			recipe.Path("conanfile.py"):                                          dir + recipe.RRev + "/export/conanfile.py",
			recipe.Path("metadata/logs/b.log"):                                   dir + recipe.RRev + "/export/metadata/logs/b.log",
			binary.Path("conan_package.tzst"):                                    dir + recipe.RRev + "/package/" + binary.PkgID + "/" + binary.PRev + "/conan_package.tzst",
			binary.Path("metadata/sign/pkg.sig"):                                 dir + recipe.RRev + "/package/" + binary.PkgID + "/" + binary.PRev + "/metadata/sign/pkg.sig",
			binary.Path("conanmanifest.txt"):                                     dir + recipe.RRev + "/package/" + binary.PkgID + "/" + binary.PRev + "/conanmanifest.txt",
			"v2/conans/" + dir + "latest":                                        "v2/conans/" + dir + "latest",
			"v2/conans/" + dir + "revisions":                                     "v2/conans/" + dir + "revisions",
			recipe.Dir() + "/files":                                              recipe.Dir() + "/files",
			strings.ReplaceAll(recipe.Dir(), "z", "%7A") + "/files/conanfile.py": dir + recipe.RRev + "/export/conanfile.py",
		} {
			got, ok := f.StoredPath(client)
			if !ok || got != stored {
				t.Errorf("%s is stored at %q (%v), want %q", client, got, ok, stored)
			}
			if strings.HasPrefix(client, "v2/conans/"+dir) && strings.Contains(client, "/files/") {
				if back, ok := f.DownloadPath(stored); !ok || back != client {
					t.Errorf("%s is downloaded at %q (%v)", stored, back, ok)
				}
			}
			if _, err := repository.CleanPath(stored); err != nil {
				t.Errorf("%s: %v", stored, err)
			}
		}
	}
	for _, p := range []string{
		"", "conanfile.py", "zlib/1.3.1/_/_/" + exRRev + "/conanfile.py", "zlib/1.3.1/_/_/" + exRRev + "/export/notes.txt",
		"zlib/1.3.1/_/_/" + strings.ToUpper(exRRev) + "/export/conanfile.py", "zlib/1.3.1/_/stable/" + exRRev + "/export/conanfile.py",
		"zlib/1.3.1/_/_/" + exRRev + "/package/" + exPkgID + "/conaninfo.txt", "zlib/1.3.1/_/_/" + exRRev + "/package/" + exPkgID + "/" + exPkgID + "/conaninfo.txt",
		"zlib/1.3.1/_/_/" + exRRev + "/export/metadata/../conanfile.py",
	} {
		if _, ok := f.DownloadPath(p); ok {
			t.Errorf("%q is a file of a revision", p)
		}
	}
}
