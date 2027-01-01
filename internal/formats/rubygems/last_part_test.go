package rubygems

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/marshal"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// What a remote does with a file whose name ends in a content address or in the platform as the gem itself wrote it (names.Full): one gem
// of about 4 KB per file, built in the test.

// acme is a .gem of acme 1.0 for the platform, needing the Ruby.
func acme(platform string, ruby ...string) []byte {
	return gemtest.Gem(gemtest.Spec{Name: "acme", Version: "1.0", Platform: platform, RequiredRuby: ruby})
}

// address is the content address of n digits of the bytes.
func address(b []byte, n int) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])[:n]
}

// TestR_GEMS_004_ARemotesFileIsWhatItsNameSays: a remote stores a .gem at its platform as RubyGems writes it today, at the platform
// exactly as its specification writes it and at the address its own bytes have, and refuses one of another gem, version, platform or
// other bytes there; a file Quader does not read is held to an address all the same. Unit, milliseconds, a .gem of 4 KB per case.
func TestR_GEMS_004_ARemotesFileIsWhatItsNameSays(t *testing.T) {
	native, old, linux := acme("arm64-darwin", "~> 4.0.0"), acme("mswin32"), acme("i686-linux")
	other := gemtest.Gem(gemtest.Spec{Name: "other", Version: "1.0", Platform: "arm64-darwin"})
	second := gemtest.Gem(gemtest.Spec{Name: "acme", Version: "2.0", Platform: "arm64-darwin"})
	unread := []byte("not a gem")
	for _, c := range []struct {
		what, part string
		body       []byte
		stored     bool
	}{
		{"8 digits of the file's address", address(native, 8), native, true},
		{"12 digits of it", address(native, 12), native, true},
		{"all 64 of it", address(native, 64), native, true},
		{"the address of other bytes", address(second, 8), native, false},
		{"another gem's file at its own address", address(other, 8), other, false},
		{"another version's file at its own address", address(second, 8), second, false},
		{"a pure gem at its own address", address(acme(""), 8), acme(""), false},
		{"today's platform", "arm64-darwin", native, true},
		{"the gem's own spelling mswin32", "mswin32", old, true},
		{"today's spelling of the same file", "x86-mswin32", old, true},
		{"another old spelling of its platform", "i386-mswin32", old, false},
		{"the gem's own spelling i686-linux", "i686-linux", linux, true},
		{"another old spelling, i586-linux", "i586-linux", linux, false},
		{"an old spelling on a pure gem", "mswin32", acme(""), false},
		{"an old spelling on another platform's file", "mswin32", linux, false},
		{"two spellings RubyGems reads as the platform unknown", "x86_64-netbsd", acme("x86_64-windows"), false},
		{"the gem's own spelling x86_64-netbsd", "x86_64-netbsd", acme("x86_64-netbsd"), true},
		{"a file that is not read at its address", address(unread, 8), unread, true},
		{"a file that is not read at the address of other bytes", address(native, 8), unread, false},
	} {
		p := "gems/acme-1.0-" + c.part + ".gem"
		if _, ok := names.ParseGemPath(p); !ok {
			t.Errorf("%s: %s has no route", c.what, p)
			continue
		}
		ins, err := remoteAdapter{f: New()}.InspectFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: p}, formattest.Spool(c.body))
		switch {
		case c.stored && (err != nil || ins == nil):
			t.Errorf("%s: %v, want it stored", c.what, err)
		case !c.stored && codeOf(err) != errs.CodeUpstreamPackageMismatch:
			t.Errorf("%s: %v, want %s", c.what, err, errs.CodeUpstreamPackageMismatch)
		}
	}
}

// listing is an upstream that lists four files of acme 1.0: the pure gem, one of a platform, one at its content address for the same
// platform and one under a spelling of its own.
type listing struct {
	addr  string
	lines []string
	files map[string][]byte // by the last part of the name, "" for the pure gem
}

func newListing() listing {
	native := acme("arm64-darwin", "~> 4.0.0")
	l := listing{addr: address(native, 8)}
	l.files = map[string][]byte{"": acme(""), "arm64-darwin": acme("arm64-darwin"), l.addr: native, "mswin32": acme("mswin32")}
	l.lines = []string{
		"1.0 |checksum:" + address(l.files[""], 64) + ",created_at:2026-12-01T10:00:00Z",
		"1.0-arm64-darwin |checksum:" + address(l.files["arm64-darwin"], 64) + ",created_at:2026-12-01T10:00:01Z",
		"1.0-" + l.addr + " |checksum:" + address(native, 64) + ",ruby:~> 4.0.0,rubygems:>= 4.1.0.a,platform:arm64-darwin,created_at:2026-12-01T10:00:02Z",
		"1.0-mswin32 |checksum:" + address(l.files["mswin32"], 64) + ",created_at:2026-12-01T10:00:03Z",
	}
	return l
}

// info is the info file of the lines at the indices given, all of them for none.
func (l listing) info(at ...int) []byte {
	if len(at) == 0 {
		at = []int{0, 1, 2, 3}
	}
	b := []byte("---\n")
	for _, i := range at {
		b = append(b, l.lines[i]+"\n"...)
	}
	return b
}

func acmePath(part string) string {
	if part == "" {
		return "gems/acme-1.0.gem"
	}
	return "gems/acme-1.0-" + part + ".gem"
}

// fill takes the file at the last part through the remote's gate, its inspection and its commit, as the engine does.
func (l listing) fill(t *testing.T, h *formattest.Host, part string) {
	t.Helper()
	ctx, p := context.Background(), formats.Path{Path: acmePath(part)}
	rq, err := h.NewRequest(ctx, http.MethodGet, p.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := remoteAdapter{f: New()}
	d, err := a.BeforeArtifact(ctx, h, rq, p)
	if err != nil {
		t.Fatalf("the gate of %s: %v", p.Path, err)
	}
	ins, err := a.InspectFill(ctx, h.FillContext(), p, formattest.Spool(l.files[part]))
	if err != nil {
		t.Fatalf("inspect %s: %v", p.Path, err)
	}
	if _, err := h.FillHeld(ctx, p, mediaGem, l.files[part], ins, d); err != nil {
		t.Fatalf("commit %s: %v", p.Path, err)
	}
}

// cached is a remote over the listing that holds all four files.
func cached(t *testing.T) (listing, *formattest.MemRemote, *formattest.Host) {
	t.Helper()
	l := newListing()
	up := &formattest.MemRemote{Docs: map[string][]byte{"info/acme": l.info()}, Artifacts: map[string][]byte{}, NegativeMisses: true}
	h := remoteHost(up)
	h.FormatData(ID).(*twin).storeDocument(h.Ref().ID, "info/acme", l.info())
	for part := range l.files {
		l.fill(t, h, part)
	}
	return l, up, h
}

// TestR_GEMS_015_ARemoteKeepsAFileUnderTheNameItsUpstreamLists: the row of each file names the last part of its path and keeps the
// upstream's line byte for byte; info stays the upstream's bytes, and holds the lines, with their key platform, after the upstream dropped
// them; the gate answers today's spelling of a platform the upstream lists in the gem's own with 404, before a request for the file. A copy of the
// version into a local repository keeps the files' names and lines, and gem yank finds its platforms. Unit, milliseconds, four gems of 4 KB.
func TestR_GEMS_015_ARemoteKeepsAFileUnderTheNameItsUpstreamLists(t *testing.T) {
	ctx := context.Background()
	l, up, h := cached(t)
	held := func(h *formattest.Host) map[string]string {
		t.Helper()
		files, err := h.FormatData(ID).(*twin).Files(ctx, nil, h.Ref().ID, "acme")
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, f := range files {
			out[f.Platform] = f.Line
		}
		return out
	}
	want := map[string]string{rows.Ruby: l.lines[0], "arm64-darwin": l.lines[1], l.addr: l.lines[2], "mswin32": l.lines[3]}
	check := func(what string, h *formattest.Host) {
		t.Helper()
		got := held(h)
		for part, line := range want {
			if got[part] != line {
				t.Errorf("%s keeps %q as %q, want %q", what, part, got[part], line)
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s holds %v", what, got)
		}
	}
	check("the remote", h)
	if got := served(t, h, "info/acme"); !bytes.Equal(got, l.info()) {
		t.Errorf("info %q, want the upstream's bytes", got)
	}
	renamed := formats.Path{Path: acmePath("x86-mswin32")}
	rq, err := h.NewRequest(ctx, http.MethodGet, renamed.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (remoteAdapter{f: New()}).BeforeArtifact(ctx, h, rq, renamed); codeOf(err) != errs.CodeNotFound {
		t.Errorf("the gate of a name the upstream does not list: %v, want %s", err, errs.CodeNotFound)
	}
	up.Docs["info/acme"] = l.info(0)
	h.FormatData(ID).(*twin).storeDocument(h.Ref().ID, "info/acme", l.info(0))
	got := string(served(t, h, "info/acme"))
	for _, line := range l.lines {
		if strings.Count(got, line+"\n") != 1 {
			t.Errorf("info after the upstream dropped three files lacks %q: %q", line, got)
		}
	}

	o := hostOptions()
	o.Data, o.RepoKey, o.RepoID, o.FirstID = h.FormatData(ID), "gems-release", 2, 1<<20
	dst := formattest.NewHost(New(), o)
	if err := copyGem(ctx, t, h, dst, gemtest.Spec{Name: "acme", Version: "1.0"}); err != nil {
		t.Fatal(err)
	}
	check("the local repository of a copy", dst)
	if info := string(served(t, dst, "info/acme")); !strings.Contains(info, l.lines[2]+"\n") {
		t.Errorf("the local's info %q lacks the line of the address", info)
	}
	for platform, want := range map[string][]string{"arm64-darwin": {l.addr, "arm64-darwin"}, "x86-mswin32": {"mswin32"}, l.addr: nil} {
		files, err := yankable(ctx, dst.FormatData(ID).(*twin), nil, 2, "acme", yankOf{name: "acme", version: "1.0", platform: platform}, "1.0")
		var got []string
		for _, f := range files {
			got = append(got, f.Platform)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) || (want == nil) != (codeOf(err) == errs.CodeNotFound) {
			t.Errorf("a yank of the platform %s names %q, %v; want every build for it, %q", platform, got, err, want)
		}
	}
}

// TestR_GEMS_005_AnUnlistedFilesLineNamesItAsItsPath: the line Quader writes for a file the stored info does not list names the last part
// of its path, and for a content address the platform of its specification. Unit, milliseconds, two gems of 4 KB.
func TestR_GEMS_005_AnUnlistedFilesLineNamesItAsItsPath(t *testing.T) {
	l := newListing()
	h := remoteHost(&formattest.MemRemote{NegativeMisses: true})
	for _, part := range []string{l.addr, "mswin32"} {
		l.fill(t, h, part)
	}
	files, _ := h.FormatData(ID).(*twin).Files(context.Background(), nil, h.Ref().ID, "acme")
	got := map[string]string{}
	for _, f := range files {
		got[f.Platform], _, _ = strings.Cut(f.Line, ",created_at:")
	}
	if want := "1.0-" + l.addr + " |checksum:" + address(l.files[l.addr], 64) + ",ruby:~> 4.0.0,platform:arm64-darwin"; got[l.addr] != want {
		t.Errorf("the line %q, want %q", got[l.addr], want)
	}
	if want := "1.0-mswin32 |checksum:" + address(l.files["mswin32"], 64); got["mswin32"] != want {
		t.Errorf("the line %q, want %q", got["mswin32"], want)
	}
}

// TestR_GEMS_004_AVersionWrittenWithAHyphenIsStoredAsItsLineReads: a pure gem whose specification writes its version as 1.0.0-beta.1 is
// listed as the version 1.0.0 with the last part beta.1, and a remote stores it as that file: its inspection, its version, its property and
// its row name what the path names, the row keeps the specification as read, and the line Quader writes where the stored info lists none
// is headed as the upstream's. A copy into a local repository keeps the row and the property. A path whose rest is not the specification's
// is refused. Unit, milliseconds, a .gem of 4 KB per case.
func TestR_GEMS_004_AVersionWrittenWithAHyphenIsStoredAsItsLineReads(t *testing.T) {
	ctx := context.Background()
	hyphen := gemtest.Spec{Name: "acme", Version: "1.0.0-beta.1"}
	body := gemtest.Gem(hyphen)
	pure := func(version string) []byte { return gemtest.Gem(gemtest.Spec{Name: "acme", Version: version}) }
	for _, c := range []struct {
		what, full string
		body       []byte
		stored     bool
	}{
		{"the version's rest as the last part", "acme-1.0.0-beta.1", body, true},
		{"the specification's own string", "acme-1.0.0.pre.beta.1", body, true},
		{"the same version written without the hyphen", "acme-1.0.0-beta.1", pure("1.0.0.pre.beta.1"), true},
		{"another rest", "acme-1.0.0-rc.1", body, false},
		{"another version before the rest", "acme-1.0.1-beta.1", body, false},
		{"the version without its rest", "acme-1.0.0", body, false},
		{"the release at the path of the pre-release", "acme-1.0.0-beta.1", pure("1.0.0"), false},
		{"a gem for a platform", "acme-1.0.0-beta.1", gemtest.Gem(gemtest.Spec{Name: "acme", Version: "1.0.0-beta.1", Platform: "java"}), false},
		{"another gem", "acme-1.0.0-beta.1", gemtest.Gem(gemtest.Spec{Name: "other", Version: "1.0.0-beta.1"}), false},
		{"a rest that is a content address", "acme-1.0.0-beefbeef", pure("1.0.0-beefbeef"), false},
		{"a version whose rest is the word ruby", "acme-1.0.0", pure("1.0.0-ruby"), false},
	} {
		ins, err := remoteAdapter{f: New()}.InspectFill(ctx, formats.RemoteContext{}, formats.Path{Path: "gems/" + c.full + ".gem"}, formattest.Spool(c.body))
		switch {
		case c.stored && err != nil:
			t.Errorf("%s: %v, want it stored", c.what, err)
		case c.stored:
			if want, _ := names.ParseFull(c.full); ins.Version != want.Version.String() || ins.Properties[propVersion] != ins.Version {
				t.Errorf("%s: recorded as %s with %v, want the path's %s", c.what, ins.Version, ins.Properties, want.Version)
			}
		case codeOf(err) != errs.CodeUpstreamPackageMismatch:
			t.Errorf("%s: %v, want %s", c.what, err, errs.CodeUpstreamPackageMismatch)
		}
	}

	h := remoteHost(&formattest.MemRemote{NegativeMisses: true})
	p := formats.Path{Path: "gems/acme-1.0.0-beta.1.gem"}
	ins, err := remoteAdapter{f: New()}.InspectFill(ctx, h.FillContext(), p, formattest.Spool(body))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, p, mediaGem, body, ins); err != nil {
		t.Fatal(err)
	}
	o := hostOptions()
	o.Data, o.RepoKey, o.RepoID, o.FirstID = h.FormatData(ID), "gems-release", 2, 1<<20
	dst := formattest.NewHost(New(), o)
	if err := copyGem(ctx, t, h, dst, gemtest.Spec{Name: "acme", Version: "1.0.0"}); err != nil {
		t.Fatal(err)
	}
	for what, h := range map[string]*formattest.Host{"the remote": h, "a copy": dst} {
		files, err := h.FormatData(ID).(*twin).Files(ctx, nil, h.Ref().ID, "acme")
		if err != nil || len(files) != 1 {
			t.Fatalf("%s holds %+v, %v", what, files, err)
		}
		if _, v, ok := h.VersionRows("acme", "1.0.0"); !ok || h.ItemProperties(v.LeadItem)[propVersion] != "1.0.0" {
			t.Errorf("%s has the property %s %q", what, propVersion, h.ItemProperties(v.LeadItem)[propVersion])
		}
		f := files[0]
		if f.Version != "1.0.0" || f.Platform != "beta.1" || f.Prerelease || !strings.HasPrefix(f.Line, "1.0.0-beta.1 |checksum:"+address(body, 64)) {
			t.Errorf("%s keeps %s %s, a pre-release: %v, with the line %q", what, f.Version, f.Platform, f.Prerelease, f.Line)
		}
	}
}

// TestR_GEMS_002_ARuleOnAGemHoldsForItsFileAtAnAddressOfDigits: a content address of digits alone could be a version; a delivery rule on
// the gem refuses the file, and the upstream is not asked for it. Unit, milliseconds, no gem.
func TestR_GEMS_002_ARuleOnAGemHoldsForItsFileAtAnAddressOfDigits(t *testing.T) {
	up := &formattest.MemRemote{Docs: map[string][]byte{}, NegativeMisses: true}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "acme", Effect: rc.Block}}}
	h := formattest.NewHost(New(), o)
	if r, err := send(h, http.MethodGet, "gems/acme-1.0-20261224.gem", nil); err != nil || r.Code != http.StatusForbidden {
		t.Errorf("a blocked gem's file: %d %v, want 403", r.Code, err)
	}
	if asked := up.Asked(); slices.Contains(asked, "artifact gems/acme-1.0-20261224.gem") {
		t.Errorf("the upstream was asked %v", asked)
	}
}

// TestR_GEMS_006_ASpecsFileNamesNoContentAddress: the specs files of a virtual repository name a file under its own spelling and leave
// one at a content address out, which its versions and info keep. Unit, milliseconds, no gem's bytes.
func TestR_GEMS_006_ASpecsFileNamesNoContentAddress(t *testing.T) {
	o := hostOptions()
	withVirtual(&o)
	h := formattest.NewHost(New(), o)
	tw := h.FormatData(ID).(*twin)
	tw.buildsFor(h)
	l := newListing()
	if _, err := tw.LockGem(context.Background(), nil, 7, "acme", "acme"); err != nil {
		t.Fatal(err)
	}
	for i, platform := range []string{rows.Ruby, "arm64-darwin", l.addr, "mswin32"} {
		if err := tw.PutFile(context.Background(), nil, rows.File{RepoID: 7, Fold: "acme", Name: "acme", Version: "1.0", Platform: platform, Line: l.lines[i]}); err != nil {
			t.Fatal(err)
		}
	}
	if err := refreshInfo(context.Background(), tw, nil, 7, "acme"); err != nil {
		t.Fatal(err)
	}
	v := gemver.MustParse("1.0")
	want := marshal.SpecsGz([]marshal.Tuple{
		{Name: "acme", Version: v, Platform: "arm64-darwin"}, {Name: "acme", Version: v, Platform: "mswin32"}, {Name: "acme", Version: v, Platform: rows.Ruby},
	})
	if got := served(t, h, fileSpecs); !bytes.Equal(got, want) {
		t.Errorf("%s is not the pure gem, arm64-darwin and mswin32", fileSpecs)
	}
	if got := string(served(t, h, pathVersions)); !strings.Contains(got, ",1.0-"+l.addr+",") {
		t.Errorf("versions %q lacks the file at the address", got)
	}
	if got := string(served(t, h, "info/acme")); !strings.Contains(got, l.lines[2]+"\n") {
		t.Errorf("info %q lacks the address's line", got)
	}
}

// TestR_GEMS_024_AVersionsPlatformsAreNoContentAddress: a version of several files is described by its pure gem, else by a file that is at
// no content address; its files and the dependencies of some of them name the platform a file at an address was built for, each once, and
// the platform a gem writes in a spelling of its own as its file does. Unit, under a millisecond, no gem's bytes.
func TestR_GEMS_024_AVersionsPlatformsAreNoContentAddress(t *testing.T) {
	racc := gemfile.Dependency{Name: "racc", Type: gemfile.Runtime, Requirement: gemver.Default()}
	file := func(part, platform, summary string, deps ...gemfile.Dependency) rows.ViewFile {
		spec, err := json.Marshal(gemfile.Spec{Name: "acme", Version: gemver.MustParse("1.0"), Platform: platform, Dependencies: deps})
		if err != nil {
			t.Fatal(err)
		}
		return rows.ViewFile{Platform: part, Summary: summary, Spec: spec}
	}
	pure, darwin := file(rows.Ruby, rows.Ruby, "pure"), file("arm64-darwin", "arm64-darwin", "darwin", racc)
	win := file("mswin32", "x86-mswin32", "win")
	a1, a2 := file("0a6fa489", "arm64-darwin", "a1", racc), file("1bc2ffee", "x86_64-linux", "a2", racc)
	a3 := file("20261224", "arm64-darwin", "a3", racc)
	for _, c := range []struct {
		name      string
		files     []rows.ViewFile
		summary   string
		platforms string
		racc      string
	}{
		{
			"a pure gem",
			[]rows.ViewFile{a1, a2, a3, darwin, win, pure},
			"pure",
			"arm64-darwin arm64-darwin arm64-darwin mswin32 ruby x86_64-linux", "arm64-darwin x86_64-linux",
		},
		{"no pure gem", []rows.ViewFile{a1, a2, win}, "win", "arm64-darwin mswin32 x86_64-linux", "arm64-darwin x86_64-linux"},
		{"content addresses alone", []rows.ViewFile{a1, a2}, "a1", "arm64-darwin x86_64-linux", ""},
	} {
		d := describe(c.files, formats.Local, formats.ViewDetails)
		b, err := json.Marshal(d.Metadata)
		if err != nil {
			t.Fatal(err)
		}
		var md struct {
			Platforms []struct{ Platform string }
			Deps      []struct{ Platforms []string } `json:"dependencies"`
		}
		if err := json.Unmarshal(b, &md); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range md.Platforms {
			got = append(got, p.Platform)
		}
		if d.Description != c.summary || strings.Join(got, " ") != c.platforms {
			t.Errorf("%s: %q with the platforms %v", c.name, d.Description, got)
		}
		if len(md.Deps) != 1 || strings.Join(md.Deps[0].Platforms, " ") != c.racc {
			t.Errorf("%s: dependencies %+v, want racc of %q", c.name, md.Deps, c.racc)
		}
	}
}
