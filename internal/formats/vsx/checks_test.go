package vsx

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

func localHost() *formattest.Host { return formattest.NewHost(New(), localOptions()) }

// answerCode reads the code and the text of a refusal in Open VSX's shape, as ovsx prints it.
func answerCode(t *testing.T, resp *formattest.Response) (code, text string) {
	t.Helper()
	var b struct{ Error, Code string }
	if err := json.Unmarshal(resp.Body.Bytes(), &b); err != nil {
		t.Fatalf("answer %s: %v", resp.Body, err)
	}
	return b.Code, b.Error
}

// TestR_VSX_028_APublishRefusesWhatIsNoExtension sends each body a publish refuses before it asks anything of the repository: the status,
// the code and the sentence ovsx prints. In memory, .vsix files of under a kilobyte.
func TestR_VSX_028_APublishRefusesWhatIsNoExtension(t *testing.T) {
	good := vsxtest.Spec{Namespace: "acme", Name: "hello", Version: "1.0.0"}
	as := func(edit func(*vsxtest.Spec)) vsxtest.Spec {
		s := good
		edit(&s)
		return s
	}
	many := make([]string, maxReferences+1)
	for i := range many {
		many[i] = "a.b" + strconv.Itoa(i)
	}
	engine := bytes.Replace(vsxtest.PackageJSON(good), []byte("^1.90.0"), bytes.Repeat([]byte("1"), maxEngine+1), 1)
	for _, c := range []struct {
		name, code, text string
		body             []byte
		status           int
	}{
		{"no zip", errs.CodeVSXInvalidPackage, "The body is no .vsix Quader reads", []byte("hello"), http.StatusBadRequest},
		{"an empty body", errs.CodeVSXInvalidPackage, "The body is no .vsix Quader reads", nil, http.StatusBadRequest},
		{"no manifest", errs.CodeVSXInvalidPackage, "extension.vsixmanifest", vsxtest.VSIXOf(nil, vsxtest.PackageJSON(good)), http.StatusBadRequest},
		{"no package.json", errs.CodeVSXInvalidPackage, "extension/package.json", vsxtest.VSIXOf(vsxtest.VSIXManifest(good), nil), http.StatusBadRequest},
		{
			"two versions", errs.CodeVSXInvalidPackage, "names the version 1.0.1 in extension/package.json and 1.0.0 in extension.vsixmanifest",
			vsxtest.VSIXOf(vsxtest.VSIXManifest(good), vsxtest.PackageJSON(as(func(s *vsxtest.Spec) { s.Version = "1.0.1" }))), http.StatusBadRequest,
		},
		{
			"two publishers", errs.CodeVSXInvalidPackage, "names the publisher other in",
			vsxtest.VSIXOf(vsxtest.VSIXManifest(good), vsxtest.PackageJSON(as(func(s *vsxtest.Spec) { s.Namespace = "other" }))), http.StatusBadRequest,
		},
		{"a version that is no SemVer", errs.CodeVSXInvalidVersion, "Invalid semantic version. See https://semver.org/.", vsxtest.VSIX(as(func(s *vsxtest.Spec) { s.Version = "1.0" })), http.StatusBadRequest},
		{"a namespace of forbidden characters", errs.CodeVSXInvalidName, "", vsxtest.VSIX(as(func(s *vsxtest.Spec) { s.Namespace = "ac me" })), http.StatusBadRequest},
		{"a platform Open VSX does not know", errs.CodeVSXInvalidPlatform, "", vsxtest.VSIX(as(func(s *vsxtest.Spec) { s.Platform = "linux-x65" })), http.StatusBadRequest},
		{"an engine longer than its bound", errs.CodeTooLarge, "255 bytes", vsxtest.VSIXOf(vsxtest.VSIXManifest(good), engine), http.StatusRequestEntityTooLarge},
		{"a pack larger than its bound", errs.CodeTooLarge, "1000 extensions", vsxtest.VSIX(as(func(s *vsxtest.Spec) { s.Pack = many })), http.StatusRequestEntityTooLarge},
	} {
		h := localHost()
		resp, err := publish(h, c.body, c.status)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if code, text := answerCode(t, resp); code != c.code || !strings.Contains(text, c.text) {
			t.Errorf("%s: %s %q, want %s and %q", c.name, code, text, c.code, c.text)
		}
		if _, found, _ := h.Packages().Package(context.Background(), h.Ref(), "acme.hello"); found {
			t.Errorf("%s: a refused publish left a package", c.name)
		}
	}
	// The names of the two members are compared without case, as the ID is.
	other := as(func(s *vsxtest.Spec) { s.Namespace, s.Name = "Acme", "Hello" })
	if _, err := publish(localHost(), vsxtest.VSIXOf(vsxtest.VSIXManifest(good), vsxtest.PackageJSON(other)), http.StatusCreated); err != nil {
		t.Error(err)
	}
}

// TestR_VSX_027_AVSIXPastTheBoundIsRefusedBeforeItIsRead refuses a declared length above 256 MiB without a byte read, and ends a chunked
// body at the first byte past the bound, both 413 with the bound's key.
func TestR_VSX_027_AVSIXPastTheBoundIsRefusedBeforeItIsRead(t *testing.T) {
	h := localHost()
	rq, err := h.NewRequest(context.Background(), http.MethodPost, pathPublish, strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	rq.ContentLength = maxVSIXBytes + 1
	resp := h.ServeRequest(rq, false)
	if code, text := answerCode(t, resp); resp.Code != http.StatusRequestEntityTooLarge || code != errs.CodeTooLarge || !strings.Contains(text, "268435456") {
		t.Errorf("a declared length above the bound answers %d %s %q", resp.Code, code, text)
	}
	if n := h.SpooledBytes(); n != 0 {
		t.Errorf("%d bytes were spooled", n)
	}
	b := &boundedBody{r: strings.NewReader("ab"), n: maxVSIXBytes - 1}
	n, err := b.Read(make([]byte, 8))
	e, ok := errs.As(err)
	if n != 0 || !ok || e.Kind != errs.TooLarge {
		t.Fatalf("the byte past the bound reads %d, %v", n, err)
	}
	if e.Bound == nil || e.Bound.Key != errs.BoundVsixBytes || e.Bound.Limit != maxVSIXBytes {
		t.Errorf("bound %+v", e.Bound)
	}
}

// TestR_VSX_028_AVersionIsPublishedOncePerPlatform publishes the same bytes again (201, one event), other bytes (409 with the sentence
// ovsx's --skip-duplicate reads), a platform of the same version, bytes of a version in the trash (409 that names the restore) and any
// bytes of a version purged from it.
func TestR_VSX_028_AVersionIsPublishedOncePerPlatform(t *testing.T) {
	h := localHost()
	tw := h.FormatData(ID).(*twin)
	s, linux := kitSpec("1.0.0", ""), kitSpec("1.0.0", "linux-x64")
	other, otherLinux := vsxtest.VSIXWith(s, []byte("other")), vsxtest.VSIXWith(linux, []byte("other"))
	refused := func(body []byte, want string) {
		t.Helper()
		resp, err := publish(h, body, http.StatusConflict)
		if err != nil {
			t.Fatal(err)
		}
		if code, text := answerCode(t, resp); code != errs.CodeVSXVersionExists || text != want {
			t.Errorf("refused with %s %q, want %q", code, text, want)
		}
	}
	first, err := publish(h, vsxtest.VSIX(s), http.StatusCreated)
	if err != nil {
		t.Fatal(err)
	}
	if got := first.Header().Get("Location"); !strings.HasSuffix(got, "/api/kit/core/1.0.0") {
		t.Errorf("Location %q", got)
	}
	again, err := publish(h, vsxtest.VSIX(s), http.StatusCreated)
	if err != nil {
		t.Fatal(err)
	}
	if again.Body.String() != first.Body.String() || len(tw.published) != 1 {
		t.Errorf("the repeat answers\n%s\nand %d events were recorded; the first answered\n%s", again.Body, len(tw.published), first.Body)
	}
	refused(other, "Extension kit.core 1.0.0 is already published.")
	resp, err := publish(h, vsxtest.VSIX(linux), http.StatusCreated)
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Header().Get("Location"); !strings.HasSuffix(got, "/api/kit/core/linux-x64/1.0.0") {
		t.Errorf("Location of a platform %q", got)
	}
	refused(otherLinux, "Extension kit.core 1.0.0@linux-x64 is already published.")
	if vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), "kit.core"); err != nil || len(vs) != 1 {
		t.Errorf("versions %+v (%v), want one of two platforms", vs, err)
	}

	l, _ := parseStored(s.VSIXPath())
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "api/version", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(context.Background(), rq, "trash", l.stored()); err != nil {
		t.Fatal(err)
	}
	const trashed = "Extension kit.core 1.0.0 was published before and lies in the repository's trash; restore it there, or publish a new version."
	refused(other, trashed)
	refused(vsxtest.VSIX(s), trashed)
	if err := h.Purge(context.Background(), rq, l.stored()); err != nil {
		t.Fatal(err)
	}
	if _, err := publish(h, other, http.StatusCreated); err != nil {
		t.Errorf("a purged version is not free: %v", err)
	}
}

// TestR_VSX_028_ARowKeepsWhatTheVSIXSays holds the contents of a .vsix's row (Q-VSX-85) to the manifest and package.json, each text and
// list cut to its bound and valid, and the documents the archive holds.
func TestR_VSX_028_ARowKeepsWhatTheVSIXSays(t *testing.T) {
	info := vsix.Info{
		Package: vsix.Package{Publisher: "acme", Name: "hello", Version: "1.0.0", License: "MIT", Bugs: "https://b.example", Description: "of package.json", Engine: "^1.90.0"},
		Manifest: vsix.Manifest{
			Publisher: "Acme", Name: "Hello", Version: "1.0.0", DisplayName: strings.Repeat("é", 200), Tags: make([]string, maxShownEntries+5),
			Categories: []string{"Linters\x00", "a\xffb"}, Dependencies: []string{"acme.base", "no id"}, PreRelease: true,
		},
		Documents: map[string]string{vsix.AssetDetails: "extension/readme.md", vsix.AssetIcon: "extension/icon.png"},
	}
	c, assets := contentsOf(info)
	if len(c.DisplayName) != 254 || strings.Trim(c.DisplayName, "é") != "" {
		t.Errorf("display name of %d bytes: %q", len(c.DisplayName), c.DisplayName)
	}
	if c.Namespace != "Acme" || c.Description != "of package.json" || c.License != "MIT" || c.Bugs != "https://b.example" || !c.PreRelease {
		t.Errorf("contents %+v", c)
	}
	if len(c.Tags) != maxShownEntries || !slices.Equal(c.Categories, []string{"Linters", "a\uFFFDb"}) || !slices.Equal(c.Dependencies, []string{"acme.base"}) {
		t.Errorf("lists: %d tags, %q, %q", len(c.Tags), c.Categories, c.Dependencies)
	}
	if !slices.Equal(assets, []string{rows.AssetVSIXManifest, rows.AssetReadme, rows.AssetIcon}) {
		t.Errorf("assets %v", assets)
	}
}

// TestR_VSX_008_TheReadmeIsReadByWhoReadsTheWiki answers a caller who reads the artifacts and not the wiki (Q-VSX-73): no answer lists
// the readme and no route hands it out, of a local's .vsix and of a remote's stored one, while the changelog's place, package.json and
// the .vsix are answered.
func TestR_VSX_008_TheReadmeIsReadByWhoReadsTheWiki(t *testing.T) {
	s := localSpec(kitKept, "")
	get := func(h *formattest.Host, p string) *formattest.Response {
		t.Helper()
		resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	details := assetPath(s, assetDetails)
	member := "vscode/unpkg/kit/core/" + kitKept + "/extension/"
	for _, class := range []formats.Class{formats.Local, formats.Remote} {
		for _, denied := range []bool{false, true} {
			o := localOptions()
			if class == formats.Remote {
				o = remoteOptions()
			}
			o.WikiDenied = denied
			h := formattest.NewHost(New(), o)
			if err := holdVSIX(s)(h); err != nil {
				t.Fatal(err)
			}
			want := http.StatusOK
			if denied {
				want = http.StatusNotFound
			}
			if got := get(h, member+"readme.md").Code; got != want {
				t.Errorf("%s, wiki denied %v: the readme's member answers %d, want %d", class, denied, got, want)
			}
			if got := get(h, member+"package.json").Code; got != http.StatusOK {
				t.Errorf("%s, wiki denied %v: package.json answers %d", class, denied, got)
			}
			if class == formats.Remote {
				continue // its listings and documents come from the upstream's pages: the integration area vsxremote
			}
			if got := get(h, details).Code; got != want {
				t.Errorf("wiki denied %v: Content.Details answers %d, want %d", denied, got, want)
			}
			if got := get(h, s.Dir()+s.FileName(".readme")).Code; got != want {
				t.Errorf("wiki denied %v: the readme's file answers %d, want %d", denied, got, want)
			}
			for _, p := range []string{"api/kit/core", "vscode/gallery/kit/core/latest", "api/-/search?query=kit"} {
				if got := strings.Contains(strings.ToLower(get(h, p).Body.String()), "readme"); got && denied {
					t.Errorf("%s names the readme to a caller who may not read it", p)
				} else if !got && !denied && p == "api/kit/core" {
					t.Errorf("%s does not name the readme", p)
				}
			}
			ask := ask(t, h, lookupBody(950, `{"filterType":7,"value":"kit.core"}`))
			var listed bool
			for _, f := range ask.Results[0].Extensions[0].Versions[0].Files {
				listed = listed || f.AssetType == assetDetails
			}
			if listed == denied {
				t.Errorf("wiki denied %v: the gallery lists Content.Details %v", denied, listed)
			}
		}
	}
}

// TestR_VSX_013_AFillRaisesTheRevision: a remote's fill of a .vsix and of another platform's changes what the package's documents say.
func TestR_VSX_013_AFillRaisesTheRevision(t *testing.T) {
	h := testHost(kitRemote(kitKept))
	var was formats.RevSeq
	for _, tp := range []string{"", "linux-x64"} {
		if err := filledVSIX(kitSpec(kitKept, tp))(h); err != nil {
			t.Fatal(err)
		}
		if now := h.RevSeq("kit.core"); now <= was {
			t.Errorf("the revision after the fill of %q is %d, was %d", tp, now, was)
		} else {
			was = now
		}
	}
}
