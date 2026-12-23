package rubygems

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
)

// TestR_STOR_019_ACopyKeepsAHeldGemsAttestations: a copy with overwrite that brings other attestations of a .gem the target holds is
// refused with rubygems_version_exists; attestations the target lacked are taken (Q-STOR-862). Milliseconds; the in-memory twin, one gem of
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
			if err := copyGem(ctx, t, src, dst, s); codeOf(err) != tc.code {
				t.Fatalf("the copy answered %v, want %q", err, tc.code)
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
