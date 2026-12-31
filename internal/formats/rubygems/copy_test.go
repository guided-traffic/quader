package rubygems

import (
	"context"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// TestR_STOR_019_ACopyKeepsAHeldGemsAttestations: a copy with overwrite that brings other attestations of a .gem the target holds is
// refused with rubygems_version_exists; attestations the target lacked are taken and noted at the .gem, whose next copy takes them along,
// while the gem's revision and its info stay as they were (Q-STOR-862, R-GEMS-013). Milliseconds; the in-memory twin, one gem of
// 4 KB with a bundle of a few hundred bytes.
func TestR_STOR_019_ACopyKeepsAHeldGemsAttestations(t *testing.T) {
	ctx := context.Background()
	s := gemtest.Spec{Name: "acme", Version: "1.0.0"}
	att := gemtest.Path(s) + attestationsSuffix
	for _, tc := range []struct {
		name string
		held []byte
		code string
	}{
		{"attestations the target lacked", nil, ""},
		{"other attestations than the target's", []byte("[]"), errs.CodeRubyGemsVersionExists},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := hostOptions()
			src := formattest.NewHost(New(), o)
			o.RepoKey, o.RepoID, o.FirstID = "gems-release", 2, 1<<20
			dst := formattest.NewHost(New(), o)
			body, ct := gemtest.Multipart(gemtest.Gem(s), "["+gemtest.Bundle("acme-1.0.0.gem")+"]")
			if err := pushedBody(body, ct)(src); err != nil {
				t.Fatal(err)
			}
			if err := pushed(s)(dst); err != nil {
				t.Fatal(err)
			}
			if tc.held != nil {
				dst.PutItem(att, mediaAttestations, tc.held)
			}
			before, _, _ := o.Data.(*twin).Gem(ctx, nil, 2, "acme")
			rev := dst.RevSeq("acme")
			if err := copyGem(ctx, t, src, dst, s); codeOf(err) != tc.code {
				t.Fatalf("the copy answered %v, want %q", err, tc.code)
			}
			if tc.code == "" {
				if err := copyGem(ctx, t, src, dst, s); err != nil {
					t.Fatalf("the same copy again: %v", err)
				}
			}
			closure, err := New().VersionClosure(ctx, dst, dst.Ref(), formats.CopyVersion{Package: "acme", Version: "1.0.0", TargetPackage: "acme", TargetVersion: "1.0.0"})
			noted := slices.ContainsFunc(closure, func(c formats.ClosureItem) bool { return c.Source == att })
			if err != nil || noted != (tc.code == "") {
				t.Errorf("the target's closure names the attestations: %v (%v)", noted, err)
			}
			after, _, _ := o.Data.(*twin).Gem(ctx, nil, 2, "acme")
			if got := dst.RevSeq("acme"); got != rev || after.InfoMD5 != before.InfoMD5 || after.InfoMD5 == "" {
				t.Errorf("the revision went from %d to %d, the info's MD5 from %q to %q", rev, got, before.InfoMD5, after.InfoMD5)
			}
		})
	}
}

// TestR_GEMS_013_ACopyKeepsAYankedPlatform: a copy of a version with one platform yanked keeps that yank and its reason and lists the
// other platform, also where the target holds the version without the yanked file; into a version the target holds yanked, every new file
// is yanked with it (Q-GEMS-39). Milliseconds; the in-memory twin, two gems of 4 KB.
func TestR_GEMS_013_ACopyKeepsAYankedPlatform(t *testing.T) {
	ctx := context.Background()
	ruby, linux := gemtest.Spec{Name: "acme", Version: "1.0.0"}, gemtest.Spec{Name: "acme", Version: "1.0.0", Platform: "x86_64-linux"}
	for _, tc := range []struct {
		name         string
		held, yanked bool
		want         map[string]string
	}{
		{"into an empty repository", false, false, map[string]string{"ruby": "", "x86_64-linux": "yanked: broken build"}},
		{"into the version with one file", true, false, map[string]string{"ruby": "", "x86_64-linux": "yanked: broken build"}},
		{"into a yanked version", true, true, map[string]string{"ruby": "yanked: withdrawn", "x86_64-linux": "yanked: withdrawn"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := hostOptions()
			src, st := formattest.NewHost(New(), o), o.Data.(*twin)
			o.RepoKey, o.RepoID, o.FirstID = "gems-release", 2, 1<<20
			dst := formattest.NewHost(New(), o)
			for _, s := range []gemtest.Spec{ruby, linux} {
				if err := pushed(s)(src); err != nil {
					t.Fatal(err)
				}
			}
			if tc.held {
				if err := pushed(ruby)(dst); err != nil {
					t.Fatal(err)
				}
			}
			for _, c := range []rows.YankChange{
				{RepoID: 1, Files: []string{"x86_64-linux"}, Reason: "broken build"},
				{RepoID: 2, Files: []string{"ruby"}, Reason: "withdrawn"},
			} {
				if c.RepoID == 2 && !tc.yanked {
					continue
				}
				c.Fold, c.Version, c.Yanked = "acme", "1.0.0", true
				if changed, err := st.SetYank(ctx, nil, c); err != nil || !changed {
					t.Fatalf("the yank of %q in %d: %v %v", c.Files, c.RepoID, changed, err)
				}
			}
			if err := copyGem(ctx, t, src, dst, ruby); err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, f := range st.files {
				if f.RepoID != 2 {
					continue
				}
				got[f.Platform] = ""
				if f.Yanked {
					got[f.Platform] = "yanked: " + f.YankReason
				}
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("the copy holds %q, want %q", got, tc.want)
			}
		})
	}
}

// TestR_GEMS_013_ACopyOfARemotesSpelling: a gem a remote holds under a name with a capital is stored in a local repository with its version,
// its row and its properties, and is refused where that repository holds the name in another spelling (R-GEMS-003). Milliseconds; the
// in-memory twin, two gems of 4 KB.
func TestR_GEMS_013_ACopyOfARemotesSpelling(t *testing.T) {
	ctx := context.Background()
	upstreams, own := gemtest.Spec{Name: "Acme", Version: "1.0.0"}, gemtest.Spec{Name: "acme", Version: "0.9.0"}
	for _, tc := range []struct {
		name string
		held bool
		code string
	}{
		{"into an empty repository", false, ""},
		{"into one that holds the other spelling", true, errs.CodeRubyGemsNameTaken},
	} {
		t.Run("R-GEMS-013 "+tc.name, func(t *testing.T) {
			o := hostOptions()
			st := o.Data.(*twin)
			remote := o
			remote.Class, remote.RemoteURL, remote.Remote = formats.Remote, kitUpstream, kitRemote(kitKept)
			src := formattest.NewHost(New(), remote)
			o.RepoKey, o.RepoID, o.FirstID = "gems-release", 2, 1<<20
			dst := formattest.NewHost(New(), o)
			item := fillAt(t, src, gemtest.Path(upstreams), gemtest.Gem(upstreams), formats.Digests{})
			if tc.held {
				if err := pushed(own)(dst); err != nil {
					t.Fatal(err)
				}
			}
			if err := copyGem(ctx, t, src, dst, upstreams); codeOf(err) != tc.code {
				t.Fatalf("the copy answered %v, want %q", err, tc.code)
			}
			_, v, ok := dst.VersionRows("Acme", "1.0.0")
			if ok != (tc.code == "") {
				t.Fatalf("the target's version: %t", ok)
			}
			if !ok {
				return
			}
			held, _, _ := st.Gem(ctx, nil, 2, "acme")
			files, _ := st.Files(ctx, nil, 2, "acme")
			if held.Name != "Acme" || len(files) != 1 || files[0].SHA256 != st.files[0].SHA256 || held.InfoMD5 == "" {
				t.Errorf("the target holds %+v with the rows %+v", held, files)
			}
			want := src.ItemProperties(item.ID)
			delete(want, propUnchecked)
			if got := dst.ItemProperties(v.LeadItem); !maps.Equal(got, want) {
				t.Errorf("the copy's properties %v, want %v", got, want)
			}
		})
	}
}

// TestR_GEMS_013_ACopyHoldsABuildOncePerPlatformAndRuby: a version of a remote with two builds for one platform and one Ruby is not
// copied, and nothing of it is; one with a build per Ruby is, whole, and the same copy again changes nothing. Milliseconds; the in-memory
// twin, two gems of 4 KB each.
func TestR_GEMS_013_ACopyHoldsABuildOncePerPlatformAndRuby(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		other []byte
		code  string
	}{
		{"two builds for one Ruby", built("arm64-darwin", "4.0", "Built again."), errs.CodeRubyGemsVersionExists},
		{"a build per Ruby", built("arm64-darwin", "3.4", ""), ""},
	} {
		t.Run("R-GEMS-013 "+tc.name, func(t *testing.T) {
			o := hostOptions()
			st := o.Data.(*twin)
			remote := o
			remote.Class, remote.RemoteURL, remote.Remote = formats.Remote, kitUpstream, kitRemote(kitKept)
			src := formattest.NewHost(New(), remote)
			o.RepoKey, o.RepoID, o.FirstID = "gems-release", 2, 1<<20
			dst := formattest.NewHost(New(), o)
			for _, gem := range [][]byte{built("arm64-darwin", "4.0", ""), tc.other} {
				fillAt(t, src, "gems/acme-1.0-"+address(gem, 8)+".gem", gem, formats.Digests{})
			}
			acme10 := gemtest.Spec{Name: "acme", Version: "1.0"}
			err := copyGem(ctx, t, src, dst, acme10)
			if codeOf(err) != tc.code {
				t.Fatalf("the copy answered %v, want %q", err, tc.code)
			}
			if tc.code != "" {
				if e, _ := errs.As(err); !strings.Contains(e.Detail, "(1.0 for arm64-darwin and Ruby 4.0)") {
					t.Errorf("the refusal %q names no platform and Ruby", e.Detail)
				}
				if files, _ := st.Files(ctx, nil, 2, "acme"); len(files) != 0 {
					t.Errorf("the target holds the rows %+v", files)
				}
				return
			}
			rev := dst.RevSeq("acme")
			if err := copyGem(ctx, t, src, dst, acme10); err != nil || dst.RevSeq("acme") != rev {
				t.Errorf("the same copy again: %v, the revision from %d to %d", err, rev, dst.RevSeq("acme"))
			}
			if files, _ := st.Files(ctx, nil, 2, "acme"); len(files) != 2 {
				t.Errorf("the target holds the rows %+v, want both builds", files)
			}
		})
	}
}

// copyGem copies the version of s from src into dst as the platform does with overwrite: the closure's files linked at their paths,
// Unchanged where dst holds the same bytes and Replaced where it holds others, then OnItemsCopied in dst's transaction.
func copyGem(ctx context.Context, t *testing.T, src, dst *formattest.Host, s gemtest.Spec) error {
	t.Helper()
	sp, sv, ok := src.VersionRows(s.Name, s.Version)
	if !ok {
		t.Fatalf("the source holds no %s %s", s.Name, s.Version)
	}
	closure, err := New().VersionClosure(ctx, src, src.Ref(), formats.CopyVersion{Package: s.Name, Version: s.Version, TargetPackage: s.Name, TargetVersion: s.Version})
	if err != nil {
		t.Fatal(err)
	}
	ev := formats.CopyEvent{
		Source: src.Ref(), Target: dst.Ref(), Package: s.Name, Version: s.Version, TargetPackage: s.Name, TargetVersion: s.Version,
		SourcePackage: sp, SourceVersion: sv, Actor: "alice", Data: dst.FormatData(ID),
	}
	held := dst.LiveItems("")
	for _, c := range closure {
		it, ok, err := src.Items().Stat(ctx, src.Ref(), formats.Path{Path: c.Source})
		if err != nil || !ok {
			t.Fatalf("the source's %s: %v %v", c.Source, ok, err)
		}
		rc, err := src.Items().Open(ctx, it)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		ci := formats.CopiedItem{Source: it.Ref, Version: it.Version, SHA256: it.Digests.SHA256, Size: it.Size}
		h, had := held[c.Target]
		if had && string(h[:]) == string(it.Digests.SHA256) {
			d, _, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: c.Target})
			ci.Target, ci.Unchanged = d.Ref, true
		} else {
			ci.Target = dst.PutItem(c.Target, it.MediaType, data)
			if had {
				ci.Replaced = h[:]
			}
		}
		ev.Items = append(ev.Items, ci)
	}
	rq, err := dst.NewRequest(ctx, http.MethodPost, pathPush, nil)
	if err != nil {
		t.Fatal(err)
	}
	return dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return New().OnItemsCopied(ctx, tx, ev)
	})
}
