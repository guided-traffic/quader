package rubygems

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// remoteHost is a remote repository over the fake upstream, with the twin as its data port.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return formattest.NewHost(New(), o)
}

// TestR_GEMS_015_TheCompactIndexOfRubygemsOrgIsReadFromItsIndexHost: a source on rubygems.org reads versions, names and info from
// index.rubygems.org, keeping the port, and the specs files, a .rz and a .gem from the source; any other source reads all of them from
// itself; a path of no file of the protocol has no upstream address.
func TestR_GEMS_015_TheCompactIndexOfRubygemsOrgIsReadFromItsIndexHost(t *testing.T) {
	a := remoteAdapter{f: New()}
	cases := []struct{ upstream, path, want string }{
		{"https://rubygems.org/", pathVersions, "https://index.rubygems.org/versions"},
		{"https://RubyGems.org/", "info/Acme_Tools", "https://index.rubygems.org/info/Acme_Tools"},
		{"https://rubygems.org:8443/", pathNames, "https://index.rubygems.org:8443/names"},
		{"https://rubygems.org/", fileSpecs, "https://rubygems.org/specs.4.8.gz"},
		{"https://rubygems.org/", "quick/Marshal.4.8/rack-3.2.9.gemspec.rz", "https://rubygems.org/quick/Marshal.4.8/rack-3.2.9.gemspec.rz"},
		{"https://rubygems.org/", "gems/rack-3.2.9.gem", "https://rubygems.org/gems/rack-3.2.9.gem"},
		{"https://gems.example.org/private/", pathVersions, "https://gems.example.org/private/versions"},
		{"https://gems.example.org/private/", "info/rack", "https://gems.example.org/private/info/rack"},
	}
	for _, c := range cases {
		u, _ := url.Parse(c.upstream)
		req, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: u}, formats.Path{Path: c.path}, "")
		if err != nil || req.URL.String() != c.want {
			t.Errorf("%s of %s: %v %v, want %s", c.path, c.upstream, req, err, c.want)
		}
	}
	u, _ := url.Parse("https://rubygems.org/")
	for _, p := range []string{"api/v1/gems", "notes.txt"} {
		if _, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: u}, formats.Path{Path: p}, ""); err == nil {
			t.Errorf("%s has an upstream address", p)
		}
	}
	if !a.AppendsOnly(formats.Path{Path: pathVersions}, "") || a.AppendsOnly(formats.Path{Path: "info/rack"}, "") {
		t.Error("versions alone is append-only")
	}
}

// TestR_GEMS_015_AnObjectStoresRefusalOfAFileIsItsAbsence: rubygems.org's store answers a .gem or a .rz it does not hold with 403 and an
// XML error [V-live]; that is the file's absence, and every other 401 or 403 is the engine's refusal.
func TestR_GEMS_015_AnObjectStoresRefusalOfAFileIsItsAbsence(t *testing.T) {
	a := remoteAdapter{f: New()}
	xml := http.Header{"Content-Type": {"application/xml"}}
	cases := []struct {
		path   string
		status int
		header http.Header
		want   bool
	}{
		{"gems/rack-9.9.9.gem", http.StatusForbidden, xml, true},
		{"quick/Marshal.4.8/rack-9.9.9.gemspec.rz", http.StatusForbidden, http.Header{"Content-Type": {"text/xml; charset=utf-8"}}, true},
		{"gems/rack-9.9.9.gem", http.StatusForbidden, http.Header{"Content-Type": {"text/html"}}, false},
		{"gems/rack-9.9.9.gem", http.StatusUnauthorized, xml, false},
		{"info/rack", http.StatusForbidden, xml, false},
		{pathVersions, http.StatusForbidden, xml, false},
	}
	for _, c := range cases {
		got := a.ReadRefusal(formats.Path{Path: c.path}, c.status, c.header)
		if got.Missing != c.want || got.Err != nil {
			t.Errorf("%d of %s (%v): %+v, want missing %t", c.status, c.path, c.header, got, c.want)
		}
	}
}

// TestR_GEMS_015_AnUpstreamDocumentIsReadBeforeItIsStored: an info file without its separator line, versions without one near its
// start and a specs file that is not gzip are refused with 502, nothing stored; an info file's readable lines name its versions once each.
func TestR_GEMS_015_AnUpstreamDocumentIsReadBeforeItIsStored(t *testing.T) {
	a := remoteAdapter{f: New()}
	prepare := func(p, doc string) (formats.Prepared, error) {
		return a.PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: p}, "", strings.NewReader(doc), int64(len(doc)))
	}
	for _, c := range []struct{ path, doc string }{
		{"info/rack", "<html>not here</html>"},
		{pathVersions, "<!DOCTYPE html>\n<html></html>\n"},
		{pathNames, "rack\nrails\n"},
		{fileSpecs, "not gzip"},
	} {
		if _, err := prepare(c.path, c.doc); err == nil {
			t.Errorf("%s %q was accepted", c.path, c.doc)
		}
	}
	got, err := prepare("info/rack", "---\n3.2.8 |checksum:aa\n3.2.9 |checksum:bb\n3.2.9-java |checksum:cc\n not a line\n")
	if err != nil {
		t.Fatal(err)
	}
	l, ok := a.ListedVersions(formats.Path{Path: "info/rack"}, "", got.Data)
	if !ok || len(l.Packages) != 1 || l.Packages[0].Name != "rack" || strings.Join(l.Packages[0].Versions, ",") != "3.2.8,3.2.9" {
		t.Fatalf("listed %+v %t", l, ok)
	}
	if pkg, v, ok := a.DeletedVersions(formats.Path{Path: "info/rack"}, ""); !ok || pkg != "rack" || v != "" {
		t.Errorf("a 404 of info/rack takes %q %q %t", pkg, v, ok)
	}
	if _, err := prepare(pathVersions, "created_at: 2026-12-01T00:00:00Z\n---\nrack 3.2.9 abc\n"); err != nil {
		t.Errorf("versions: %v", err)
	}
}

// TestR_GEMS_016_AnInfoFileKeepsTheLinesOfTheFilesTheRemoteHolds: the upstream's info file nothing narrows is served as its bytes, so its
// MD5 is the upstream's; a file the remote holds that the upstream no longer lists is appended in its stored line's form, after the
// upstream's lines in their order; a gem the upstream does not have whose file the remote holds is its held lines alone.
func TestR_GEMS_016_AnInfoFileKeepsTheLinesOfTheFilesTheRemoteHolds(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	h := remoteHost(up)
	got := served(t, h, names.InfoPath(kitGem))
	if !bytes.Equal(got, up.Docs[names.InfoPath(kitGem)]) {
		t.Fatalf("info %q, want the upstream's bytes", got)
	}
	dropped := kitRemote(kitKept)
	h = remoteHost(dropped)
	if err := holdRefused(h); err != nil {
		t.Fatal(err)
	}
	r, err := send(h, http.MethodGet, names.InfoPath(kitGem), nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("info: %v %v", r, err)
	}
	want := string(dropped.Docs[names.InfoPath(kitGem)]) + kitLine(kitRefused) + "\n"
	if r.Body.String() != want {
		t.Fatalf("info %q, want %q", r.Body.String(), want)
	}
	if etag := r.Header().Get("ETag"); etag != `"`+index.MD5([]byte(want))+`"` {
		t.Errorf("ETag %s", etag)
	}
	gone := &formattest.MemRemote{Docs: map[string][]byte{}, NegativeMisses: true}
	h = remoteHost(gone)
	if err := holdRefused(h); err != nil {
		t.Fatal(err)
	}
	if got := string(served(t, h, names.InfoPath(kitGem))); got != index.Separator+"\n"+kitLine(kitRefused)+"\n" {
		t.Errorf("info of a gem the upstream deleted: %q", got)
	}
	if r, _ := send(h, http.MethodGet, "info/kitother", nil); r.Code != http.StatusNotFound {
		t.Errorf("info of a gem nobody has: %d", r.Code)
	}
}

// TestR_GEMS_016_TheStoredVersionsIsServedWithRanges: versions is served as stored with its ETag and Repr-Digest; Bundler's tail request
// is answered 206 with the bytes from its offset, If-None-Match with 304, a range past the end with 416, and more than one range whole.
func TestR_GEMS_016_TheStoredVersionsIsServedWithRanges(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	doc := up.Docs[pathVersions]
	h := remoteHost(up)
	get := func(hdr ...string) *formattest.Response {
		t.Helper()
		r, err := send(h, http.MethodGet, pathVersions, nil, func(r *http.Request) {
			for i := 0; i+1 < len(hdr); i += 2 {
				r.Header.Set(hdr[i], hdr[i+1])
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	sum := sha256.Sum256(doc)
	whole := get()
	if whole.Code != http.StatusOK || !bytes.Equal(whole.Body.Bytes(), doc) || whole.Header().Get("ETag") != `"`+hex.EncodeToString(sum[:])+`"` ||
		whole.Header().Get("Repr-Digest") == "" {
		t.Fatalf("versions: %d %q %v", whole.Code, whole.Body.String(), whole.Header())
	}
	off := len(doc) - 10
	tail := get("Range", "bytes="+itoa(off)+"-")
	if tail.Code != http.StatusPartialContent || !bytes.Equal(tail.Body.Bytes(), doc[off:]) ||
		tail.Header().Get("Content-Range") != "bytes "+itoa(off)+"-"+itoa(len(doc)-1)+"/"+itoa(len(doc)) ||
		tail.Header().Get("Repr-Digest") != whole.Header().Get("Repr-Digest") {
		t.Fatalf("tail: %d %q %v", tail.Code, tail.Body.String(), tail.Header())
	}
	if r := get("If-None-Match", whole.Header().Get("ETag"), "Range", "bytes=1-"); r.Code != http.StatusNotModified {
		t.Errorf("If-None-Match: %d", r.Code)
	}
	if r := get("Range", "bytes="+itoa(len(doc))+"-"); r.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("a range past the end: %d", r.Code)
	}
	if r := get("Range", "bytes=0-1,4-5"); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), doc) {
		t.Errorf("two ranges: %d", r.Code)
	}
	if r := get("Range", "bytes=-4"); r.Code != http.StatusPartialContent || !bytes.Equal(r.Body.Bytes(), doc[len(doc)-4:]) {
		t.Errorf("the last bytes: %d %q", r.Code, r.Body.String())
	}
}

// TestR_GEMS_015_ARemoteGemIsRecordedWithItsUpstreamLine: a .gem's fill is read and recorded with the line the stored info file gives it,
// and one the info file does not list with the line of its specification and gem.unchecked (R-GEMS-017).
func TestR_GEMS_015_ARemoteGemIsRecordedWithItsUpstreamLine(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	h := remoteHost(up)
	if err := storedInfo(up)(h); err != nil {
		t.Fatal(err)
	}
	a := remoteAdapter{f: New()}
	tw := h.FormatData(ID).(*twin)
	for _, c := range []struct {
		v         string
		unchecked bool
	}{{kitKept, false}, {"3.0.0", true}} {
		gem := gemtest.Gem(kitSpec(c.v))
		p := formats.Path{Path: gemtest.Path(kitSpec(c.v))}
		ins, err := a.InspectFill(context.Background(), h.FillContext(), p, formattest.Spool(gem))
		if err != nil || ins == nil {
			t.Fatalf("inspect %s: %v %v", c.v, ins, err)
		}
		var held formats.Digests // the engine held a listed .gem to its line's checksum
		if !c.unchecked {
			held = formattest.Spool(gem).Digests()
			held.SHA512, held.SHA1, held.MD5 = nil, nil, nil
		}
		res, err := h.FillHeld(context.Background(), p, mediaGem, gem, ins, held)
		if err != nil {
			t.Fatalf("commit %s: %v", c.v, err)
		}
		if got := h.ItemProperties(res.Item.ID)[propUnchecked] == "true"; got != c.unchecked {
			t.Errorf("%s: gem.unchecked %t, want %t", c.v, got, c.unchecked)
		}
		files, _ := tw.Files(context.Background(), nil, h.Ref().ID, kitGem)
		var row rows.File
		for _, f := range files {
			if f.Version == c.v {
				row = f
			}
		}
		wantLine := kitLine(c.v)
		if c.unchecked {
			wantLine = c.v + " |checksum:" + hex.EncodeToString(row.SHA256[:])
		}
		if !strings.HasPrefix(row.Line, wantLine) || row.State != rows.StateLive {
			t.Errorf("%s: row %+v, want the line %q", c.v, row, wantLine)
		}
	}
	other := gemtest.Gem(kitSpec("2.0.0"))
	if _, err := a.InspectFill(context.Background(), h.FillContext(), formats.Path{Path: gemtest.Path(kitSpec(kitKept))}, formattest.Spool(other)); err == nil {
		t.Error("a .gem of another version at the path was accepted")
	}
}

// TestR_ARCH_028_ALineTheDatabaseDoesNotTakeIsTheGemsOwn: a .gem whose line in the upstream's info file holds text the database does not
// take, in a member Quader does not know, is recorded with the line of its specification, as one the file does not list; no line is
// cleaned, because a client compares it with the gem (Q-ARCH-1596). Unit, a gem of 4 KB, milliseconds.
func TestR_ARCH_028_ALineTheDatabaseDoesNotTakeIsTheGemsOwn(t *testing.T) {
	for _, note := range []string{"a\x00b", "Caf\xe9"} {
		h := remoteHost(kitRemote(kitKept))
		tw := h.FormatData(ID).(*twin)
		tw.storeDocument(h.Ref().ID, names.InfoPath(kitGem), []byte("---\n"+kitLine(kitKept)+",note:"+note+"\n"))
		gem := gemtest.Gem(kitSpec(kitKept))
		fillAt(t, h, gemtest.Path(kitSpec(kitKept)), gem, formattest.Spool(gem).Digests())
		sum := sha256.Sum256(gem)
		want := kitKept + " |checksum:" + hex.EncodeToString(sum[:])
		if len(tw.files) != 1 || !strings.HasPrefix(tw.files[0].Line, want) || !storedtext.Text(tw.files[0].Line) || strings.Contains(tw.files[0].Line, "note") {
			t.Errorf("rows %+v, want one with the line %q of its specification", tw.files, want)
		}
	}
}

// TestR_GEMS_017_AGemIsRecordedCheckedExactlyWhenItsFillWasHeldToItsLine: what a .gem's row records of its check is what the engine held
// that fill to, whatever another request made of the remote's stored info file between the gate and the commit (Q-GEMS-55). The gate
// announces the line's checksum; then the info file is refreshed (the injected step between the engine's check and the commit); then
// the fill commits. A gem held to its line carries no gem.unchecked, also when the refreshed file no longer lists it or names another
// checksum; a gem nothing held carries it, also when the file lists it by the commit; and every recorded line names the stored bytes.
// The version is stored as one the upstream no longer offers exactly when the stored info file names it on no platform
// (repositories-and-proxy.md R-REPO-079). One gem of a few hundred bytes per case.
func TestR_GEMS_017_AGemIsRecordedCheckedExactlyWhenItsFillWasHeldToItsLine(t *testing.T) {
	ctx := context.Background()
	gem := gemtest.Gem(kitSpec(kitKept))
	sum := sha256.Sum256(gem)
	p := gemtest.Path(kitSpec(kitKept))
	info := names.InfoPath(kitGem)
	// An info file that names another checksum for the version, and one whose line names none.
	otherSum := []byte(index.Separator + "\n" + kitKept + " |checksum:" + strings.Repeat("ab", 32) + "\n")
	noSum := []byte(index.Separator + "\n" + kitKept + " |created_at:2026-12-01T10:00:00Z\n")
	otherPlatform := []byte(index.Separator + "\n" + kitKept + "-java |checksum:" + strings.Repeat("ab", 32) + "\n")
	for _, c := range []struct {
		name string
		// gate is the info file the gate reads, nil for none at the upstream; refreshed is the stored info file by the commit.
		gate, refreshed []byte
		held            bool
		line            string
		unlisted        bool
	}{
		{"held, the refreshed file lists it as checked", kitInfo(kitKept), kitInfo(kitKept), true, kitLine(kitKept), false},
		{"held, the upstream yanked it before the commit", kitInfo(kitKept), kitInfo(kitRefused), true, "", true},
		{"held, the refreshed line names another checksum", kitInfo(kitKept), otherSum, true, "", false},
		{"held, the refreshed file lists another platform alone", kitInfo(kitKept), otherPlatform, true, "", false},
		{"not held, no info at the gate, listed by the commit", nil, kitInfo(kitKept), false, kitLine(kitKept), false},
		{"not held, no info at the gate and none stored", nil, nil, false, "", false},
		{"not held, the line names no checksum", noSum, noSum, false, "", false},
	} {
		t.Run("R-GEMS-017 "+c.name, func(t *testing.T) {
			up := kitRemote(kitKept)
			h := remoteHost(up)
			tw := h.FormatData(ID).(*twin)
			if c.gate == nil {
				delete(up.Docs, info)
				up.NegativeMisses = true // the upstream's 404 of the info file, as the engine answers it
			} else {
				up.Docs[info] = c.gate
				tw.storeDocument(h.Ref().ID, info, c.gate)
			}
			rq, err := h.NewRequest(ctx, http.MethodGet, p, nil)
			if err != nil {
				t.Fatal(err)
			}
			announced, err := h.Format().Remote().BeforeArtifact(ctx, h, rq, formats.Path{Path: p})
			if err != nil {
				t.Fatalf("the gate: %v", err)
			}
			if c.held != (announced.SHA256 != nil) {
				t.Fatalf("the gate announced %x, want a checksum %t", announced.SHA256, c.held)
			}
			// Another request refreshes the stored info file after the engine held the body and before the fill commits.
			tw.storeDocument(h.Ref().ID, info, c.refreshed)
			ins, err := remoteAdapter{f: New()}.InspectFill(ctx, h.FillContext(), formats.Path{Path: p}, formattest.Spool(gem))
			if err != nil || ins == nil {
				t.Fatalf("inspect: %v %v", ins, err)
			}
			// The engine hands the commit what it held the body to: the announced digests (proxy heldTo).
			res, err := h.FillHeld(ctx, formats.Path{Path: p}, mediaGem, gem, ins, announced)
			if err != nil {
				t.Fatalf("commit: %v", err)
			}
			if got := h.ItemProperties(res.Item.ID)[propUnchecked]; (got == "true") == c.held {
				t.Errorf("gem.unchecked %q, want it set %t", got, !c.held)
			}
			if vs := h.StoredVersions(); len(vs) != 1 || vs[0].Version != kitKept || vs[0].Unlisted != c.unlisted {
				t.Errorf("stored %+v, want %s unlisted %t", vs, kitKept, c.unlisted)
			}
			files, _ := tw.Files(ctx, nil, h.Ref().ID, kitGem)
			if len(files) != 1 || files[0].SHA256 != sum {
				t.Fatalf("rows %+v", files)
			}
			want := c.line
			if want == "" {
				want = kitKept + " |checksum:" + hex.EncodeToString(sum[:])
			}
			if !strings.HasPrefix(files[0].Line, want) {
				t.Errorf("the line %q, want %q", files[0].Line, want)
			}
		})
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// served sends a GET and wants 200.
func served(t *testing.T, h *formattest.Host, p string) []byte {
	t.Helper()
	r, err := send(h, http.MethodGet, p, nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("GET %s: %v %v", p, r, err)
	}
	return r.Body.Bytes()
}

// TestR_GEMS_020_ARemoteWithRulesServesItsBuild: a remote whose delivery rules refuse a gem serves the build of its index, versions and
// names without the gem's lines, as stored with an ETag, and the specs files.
func TestR_GEMS_020_ARemoteWithRulesServesItsBuild(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	up.Docs[pathVersions] = append(up.Docs[pathVersions], []byte("other 1.0.0 0123456789abcdef0123456789abcdef\n")...)
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: kitGem, Effect: rc.Block}}}
	h := formattest.NewHost(New(), o)
	tw := h.FormatData(ID).(*twin)
	tw.buildsFor(h)
	// What the engine stores of the upstream's versions, as the build reads it (StoredBlob).
	tw.storeDocument(h.Ref().ID, pathVersions, up.Docs[pathVersions])
	r, err := send(h, http.MethodGet, pathVersions, nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("versions: %v %v", r, err)
	}
	if got := r.Body.String(); !strings.HasSuffix(got, "\n---\nother 1.0.0 0123456789abcdef0123456789abcdef\n") || r.Header().Get("ETag") == "" {
		t.Errorf("versions %q %v", got, r.Header())
	}
	if got := string(served(t, h, pathNames)); got != "---\nother\n" {
		t.Errorf("names %q", got)
	}
	if r, _ := send(h, http.MethodGet, fileSpecs, nil); r.Code != http.StatusOK {
		t.Errorf("specs: %d", r.Code)
	}
}

// TestR_GEMS_025_ARemotesFillWritesWhatTheVersionDeclares: the fill of a .gem writes its version's facts as a push does, from the
// specification the fill read and kept: the runtime dependency and the Ruby it needs, and not the development dependency.
func TestR_GEMS_025_ARemotesFillWritesWhatTheVersionDeclares(t *testing.T) {
	spec := gemtest.Spec{Name: kitGem, Version: "4.0.0", RequiredRuby: []string{">= 3.2"}, Deps: []gemtest.Dep{
		{Name: "rack", Req: []string{">= 2.0"}}, {Name: "rspec", Req: []string{"~> 3.0"}, Development: true},
	}}
	h := remoteHost(kitRemote(kitKept))
	tw := h.FormatData(ID).(*twin)
	gem := gemtest.Gem(spec)
	p := formats.Path{Path: gemtest.Path(spec)}
	ins, err := remoteAdapter{f: New()}.InspectFill(context.Background(), h.FillContext(), p, formattest.Spool(gem))
	if err != nil || ins == nil {
		t.Fatalf("inspect: %v %v", ins, err)
	}
	if _, err := h.Fill(context.Background(), p, mediaGem, gem, ins); err != nil {
		t.Fatal(err)
	}
	var written []twinVersion
	for _, v := range tw.versions {
		written = append(written, v)
	}
	if want := (twinVersion{repoID: h.Ref().ID, fold: names.Fold(kitGem), version: spec.Version}); len(written) != 1 || written[0] != want {
		t.Fatalf("the facts written: %+v, want those of %+v", written, want)
	}
	// The facts are read from the kept specification (formatdata/rubygems' PutVersionFacts), so it holds what the .gem declares.
	var kept gemfile.Spec
	if len(tw.files) != 1 {
		t.Fatalf("files: %+v", tw.files)
	}
	if err := json.Unmarshal(tw.files[0].Spec, &kept); err != nil {
		t.Fatal(err)
	}
	if deps := kept.Runtime(); len(deps) != 1 || deps[0].Name != "rack" || deps[0].Requirement.String() != ">= 2.0" {
		t.Errorf("runtime dependencies %+v, want rack >= 2.0 alone", deps)
	}
	if kept.RequiredRuby.String() != ">= 3.2" {
		t.Errorf("required Ruby %q, want >= 3.2", kept.RequiredRuby.String())
	}
}
