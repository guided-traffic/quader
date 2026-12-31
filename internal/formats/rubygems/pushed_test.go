package rubygems

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// built is a .gem of acme 1.0 as `gem build --content-addressable` builds it for the platform and the Ruby series; summary makes other bytes.
func built(platform, series, summary string) []byte {
	return gemtest.Gem(gemtest.Spec{
		Name: "acme", Version: "1.0", Platform: platform, Summary: summary,
		RequiredRuby: []string{"~> " + series + ".0"}, RequiredRubyGems: []string{">= 4.1.0.a"},
	})
}

// TestR_GEMS_010_AVersionHoldsABuildPerRuby: a content-addressable build is stored at its content address, one per version, platform and
// Ruby, beside the platform's plain .gem, with its line of info. Unit, milliseconds, four gems of 4 KB.
func TestR_GEMS_010_AVersionHoldsABuildPerRuby(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	push := func(gem []byte, code int, body string) {
		t.Helper()
		r, err := send(h, http.MethodPost, pathPush, gem, octets)
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != code || !strings.Contains(r.Body.String(), body) {
			t.Fatalf("push = %d %q, want %d %q", r.Code, r.Body.String(), code, body)
		}
	}
	r34, r40 := built("arm64-darwin", "3.4", ""), built("arm64-darwin", "4.0", "")
	for _, c := range []struct {
		part string
		gem  []byte
	}{
		{"arm64-darwin", acme("arm64-darwin")},
		{address(r34, 8), r34},
		{address(r40, 8), r40},
	} {
		part, gem := c.part, c.gem
		push(gem, http.StatusOK, "Successfully registered gem: acme (1.0-"+part+")")
		if got := served(t, h, "gems/acme-1.0-"+part+".gem"); !bytes.Equal(got, gem) {
			t.Errorf("%s serves %d other bytes", part, len(got))
		}
	}
	info := string(served(t, h, "info/acme"))
	for gem, ruby := range map[string]string{string(r34): "~> 3.4.0", string(r40): "~> 4.0.0"} {
		line := "\n1.0-" + address([]byte(gem), 8) + " |checksum:" + address([]byte(gem), 64) + ",ruby:" + ruby + ",rubygems:>= 4.1.0.a,platform:arm64-darwin,created_at:"
		if !strings.Contains(info, line) {
			t.Errorf("info %q lacks %q", info, line)
		}
	}
	push(r40, http.StatusOK, "Successfully registered gem: acme (1.0-"+address(r40, 8)+")")
	push(built("arm64-darwin", "4.0", "Built again."), http.StatusConflict, errs.CodeRubyGemsVersionExists+": This version of acme (1.0 for arm64-darwin and Ruby 4.0) is already published")
}

// TestR_GEMS_003_APushedFilesName: the last part of the name a push gives a .gem: none for a pure gem, the first digits of its SHA-256 for a
// build that pins one Ruby and is closed to every RubyGems that knows no content address, and the platform as RubyGems writes it today
// otherwise, however the gem spells it, since Bundler asks for that name alone. Unit, milliseconds, no gem.
func TestR_GEMS_003_APushedFilesName(t *testing.T) {
	sum := [32]byte{0x0a, 0x6f, 0xa4, 0x89, 0x6b}
	const addr = "0a6fa4896b"
	none, one, floor := "", "~> 4.0.0", ">= 4.1.0.a"
	held := func(parts ...string) (files []rows.File) {
		for _, p := range parts {
			files = append(files, rows.File{Version: "1.0", Platform: p, State: rows.StateTrashed})
		}
		return files
	}
	for _, c := range []struct {
		what, platform, original, ruby, rubygems string
		held                                     []rows.File
		part                                     string
	}{
		{"a pure gem", "ruby", "ruby", none, none, nil, "ruby"},
		{"a pure gem for one Ruby", "ruby", "ruby", one, floor, nil, "ruby"},
		{"a platform of today", "arm64-darwin", "arm64-darwin", none, none, nil, "arm64-darwin"},
		{"an own spelling of a platform RubyGems does not know", "x86_64-unknown", "x86_64-netbsd", none, none, nil, "x86_64-unknown"},
		{"an own spelling RubyGems renamed", "x86-linux", "i686-linux", none, none, nil, "x86-linux"},
		{"an own spelling of the machine that built it", "arm64-darwin-25", "arm64-darwin25", none, none, nil, "arm64-darwin-25"},
		{"a content-addressable build", "arm64-darwin", "arm64-darwin", one, floor, nil, addr[:8]},
		{"one with an own spelling", "x86_64-unknown", "x86_64-netbsd", one, floor, nil, addr[:8]},
		{"one that needs a later RubyGems", "arm64-darwin", "arm64-darwin", one, ">= 4.1.0.dev", nil, addr[:8]},
		{"one with an upper bound beside the floor", "arm64-darwin", "arm64-darwin", one, "~> 4.1&!= 4.1.2", nil, addr[:8]},
		{"one beside another file at its digits", "arm64-darwin", "arm64-darwin", one, floor, held(addr[:8], addr[:9]), addr[:10]},
		{"a RubyGems too old allowed", "arm64-darwin", "arm64-darwin", one, ">= 3.0", nil, "arm64-darwin"},
		{"no lower bound of RubyGems", "arm64-darwin", "arm64-darwin", one, "< 5", nil, "arm64-darwin"},
		{"any RubyGems", "arm64-darwin", "arm64-darwin", one, none, nil, "arm64-darwin"},
		{"any Ruby", "arm64-darwin", "arm64-darwin", none, floor, nil, "arm64-darwin"},
		{"two Rubies", "arm64-darwin", "arm64-darwin", ">= 3.4&< 4.1.dev", floor, nil, "arm64-darwin"},
		{"every Ruby 4", "arm64-darwin", "arm64-darwin", "~> 4.0", floor, nil, "arm64-darwin"},
		{"one Ruby from a patch release on", "arm64-darwin", "arm64-darwin", "~> 4.0.1", floor, nil, "arm64-darwin"},
	} {
		s := gemfile.Spec{Name: "acme", Version: gemver.MustParse("1.0"), Platform: c.platform, OriginalPlatform: c.original}
		var err error
		if s.RequiredRuby, err = gemver.ParseRequirement(c.ruby, "&"); err != nil {
			t.Fatal(err)
		}
		if s.RequiredRubyGems, err = gemver.ParseRequirement(c.rubygems, "&"); err != nil {
			t.Fatal(err)
		}
		if got := pushedName(s, sum, c.held); got.Platform != c.part || got.Name != "acme" || got.Version.String() != "1.0" {
			t.Errorf("%s: %+v, want the last part %s", c.what, got, c.part)
		}
	}
}

// TestR_GEMS_010_ABuildOnce: the same bytes as a live file of the version are the repeat of a push under whatever name, of a copy under its
// own name alone; a build of a held one's platform and Ruby with other bytes is refused as its file's own name is, live, in the trash and
// for 90 days after a delete, and one of another Ruby or platform is not. Unit, milliseconds, two gems of 4 KB.
func TestR_GEMS_010_ABuildOnce(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	in := incomingOf(t, built("arm64-darwin", "4.0", ""))
	other := incomingOf(t, built("arm64-darwin", "4.0", "Built again."))
	row := func(part string, sha [32]byte, platform, ruby, state string, removed time.Time) rows.File {
		line := "1.0-" + part + " |checksum:" + strings.Repeat("0", 64) + ",ruby:" + ruby + ",rubygems:>= 4.1.0.a,platform:" + platform
		return rows.File{RepoID: 1, Fold: "acme", Name: "acme", Version: "1.0", Platform: part, SHA256: sha, Line: line, State: state, RemovedAt: removed}
	}
	held := func(platform, ruby, state string, days int) []rows.File {
		return []rows.File{row(other.full.Platform, other.gem.SHA256, platform, ruby, state, now.Add(-time.Duration(days)*24*time.Hour))}
	}
	mine := []rows.File{{RepoID: 1, Fold: "acme", Name: "acme", Version: "1.0", Platform: "arm64-darwin", SHA256: in.gem.SHA256, State: rows.StateLive}}
	const taken, trashed = "(1.0 for arm64-darwin and Ruby 4.0) is already published", "(1.0 for arm64-darwin and Ruby 4.0) is in the trash"
	for _, c := range []struct {
		name   string
		files  []rows.File
		copied bool
		repeat bool
		says   string
	}{
		{"its bytes under another name", mine, false, true, ""},
		{"a copy beside its bytes under another name", mine, true, false, ""},
		{"a held build of its platform and Ruby", held("arm64-darwin", "~> 4.0.0", rows.StateLive, 0), false, false, taken},
		{"the same for a copy", held("arm64-darwin", "~> 4.0.0", rows.StateLive, 0), true, false, taken},
		{"one whose line writes the platform with an operator", held("= arm64-darwin", "~> 4.0.0", rows.StateLive, 0), false, false, taken},
		{"one in the trash", held("arm64-darwin", "~> 4.0.0", rows.StateTrashed, 0), false, false, trashed},
		{"one deleted 89 days ago", held("arm64-darwin", "~> 4.0.0", rows.StateDeleted, 89), false, false, taken},
		{"one deleted 91 days ago", held("arm64-darwin", "~> 4.0.0", rows.StateDeleted, 91), false, false, ""},
		{"one for another Ruby", held("arm64-darwin", "~> 3.4.0", rows.StateLive, 0), false, false, ""},
		{"one for another platform", held("x86_64-linux", "~> 4.0.0", rows.StateLive, 0), false, false, ""},
		{"the platform's plain file", []rows.File{row("arm64-darwin", other.gem.SHA256, "", "~> 4.0.0", rows.StateLive, now)}, false, false, ""},
	} {
		st := newTwin()
		st.gems, st.files = []rows.Gem{{RepoID: 1, Fold: "acme", Name: "acme"}}, c.files
		k := in.key()
		k.placed = c.copied
		repeat, _, err := admissible(context.Background(), st, nil, 1, k, now)
		detail := ""
		if e, ok := errs.As(err); ok && e.Code == errs.CodeRubyGemsVersionExists {
			detail = e.Detail
		} else if err != nil {
			t.Fatal(err)
		}
		if (repeat != nil) != c.repeat || (detail == "") != (c.says == "") || !strings.Contains(detail, c.says) {
			t.Errorf("%s: the repeat %v, %q; want %v, %q", c.name, repeat, detail, c.repeat, c.says)
		}
	}
}

// TestR_GEMS_011_ADeployNamesTheFileAsAPushDoes: a deploy of a content-addressable build at its platform's path, and of a gem at a platform
// RubyGems renamed, answers 422 with the path the file belongs at, which takes it; the same bytes again answer the held file. The inspection
// takes the file's address of any length and no other name. Unit, milliseconds, two gems of 4 KB.
func TestR_GEMS_011_ADeployNamesTheFileAsAPushDoes(t *testing.T) {
	ctx, h := context.Background(), formattest.NewHost(New(), hostOptions())
	deploy := func(gem []byte, p string) (formats.Deployed, error) {
		rq, err := h.NewRequest(ctx, http.MethodGet, p, bytes.NewReader(gem))
		if err != nil {
			t.Fatal(err)
		}
		return New().RawDeploy(ctx, rq, formats.Digests{})
	}
	gem := built("arm64-darwin", "4.0", "")
	for _, c := range []struct {
		gem           []byte
		wrong, belong string
	}{
		{gem, "gems/acme-1.0-arm64-darwin.gem", "gems/acme-1.0-" + address(gem, 8) + ".gem"},
		{acme("i686-linux"), "gems/acme-1.0-i686-linux.gem", "gems/acme-1.0-x86-linux.gem"},
	} {
		_, err := deploy(c.gem, c.wrong)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeRubyGemsDeployPath || e.Extensions["canonicalPath"] != c.belong {
			t.Errorf("%s: %v, want the path %s", c.wrong, err, c.belong)
		}
		for _, created := range []bool{true, false} {
			if d, err := deploy(c.gem, c.belong); err != nil || d.Path != c.belong || d.Created != created {
				t.Errorf("%s: %+v, %v, want created %v", c.belong, d, err, created)
			}
		}
	}
	for part, code := range map[string]string{
		address(gem, 8): "", address(gem, 12): "", address(acme(""), 8): errs.CodeContentRefused, "arm64-darwin": errs.CodeContentRefused,
	} {
		in := formats.InspectInput{Path: formats.Path{Path: "gems/acme-1.0-" + part + ".gem"}, Body: formattest.Spool(gem), Limits: untrusted.DefaultLimits()}
		if _, err := New().Inspect(ctx, in); codeOf(err) != code {
			t.Errorf("the inspection at %s: %v, want %q", part, err, code)
		}
	}
}

// TestR_GEMS_010_AHeldPlatformInAnotherSpelling: a push of a platform the version holds live under another spelling, which a copy keeps, is
// refused; the same bytes are its repeat, a copy keeps every spelling, two platforms RubyGems does not know are two files (H-5016), and a
// build at a content address stands beside the platform's own file. Unit, milliseconds, one gem of 4 KB.
func TestR_GEMS_010_AHeldPlatformInAnotherSpelling(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, pushed, held string
		same, copied       bool
		state              string
		code               string
	}{
		{name: "a spelling of its own", pushed: "x86-mswin32", held: "mswin32", code: errs.CodeRubyGemsVersionExists},
		{name: "a platform with the Ruby it names", pushed: "x64-mingw-ucrt", held: "x64-mingw-ucrt-3.2", code: errs.CodeRubyGemsVersionExists},
		{name: "the same bytes", pushed: "x86-mswin32", held: "mswin32", same: true},
		{name: "a copy", pushed: "x86-mswin32", held: "mswin32", copied: true},
		{name: "one in the trash", pushed: "x86-mswin32", held: "mswin32", state: rows.StateTrashed},
		{name: "another platform", pushed: "x86-mswin32", held: "x64-mingw32"},
		{name: "the pure gem", pushed: "x86-mswin32", held: rows.Ruby},
		{name: "two platforms RubyGems does not know", pushed: "x86_64-windows", held: "x86_64-netbsd"},
		{name: "a file at a content address", pushed: "x86-mswin32", held: "a6fa4896"},
	} {
		in := incomingOf(t, acme(c.pushed))
		f := rows.File{RepoID: 1, Fold: "acme", Name: "acme", Version: "1.0", Platform: c.held, State: rows.StateLive}
		if c.same {
			f.SHA256 = in.gem.SHA256
		}
		if c.state != "" {
			f.State = c.state
		}
		st := newTwin()
		st.gems, st.files = []rows.Gem{{RepoID: 1, Fold: "acme", Name: "acme"}}, []rows.File{f}
		k := in.key()
		k.placed = c.copied
		repeat, _, err := admissible(context.Background(), st, nil, 1, k, now)
		if codeOf(err) != c.code || (repeat != nil) != c.same {
			t.Errorf("%s: the repeat %v, %v; want %v, %q", c.name, repeat, err, c.same, c.code)
		}
	}
}
