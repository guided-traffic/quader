package npm

import (
	"context"
	"io"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// copyInto copies pkg@version of the source into dst as the platform does: it links the version's items into dst and hands
// OnItemsCopied the event with the target's configuration document, changed by edits.
func copyInto(t *testing.T, src *repoFixture, dst *formattest.Host, pkg, version string, targetConfig []byte, edits ...func(*formats.CopyEvent)) error {
	t.Helper()
	sp, sv, ok := src.h.VersionRows(pkg, version)
	if !ok {
		t.Fatalf("the source holds no %s@%s", pkg, version)
	}
	ev := formats.CopyEvent{
		Source: src.h.Ref(), Target: dst.Ref(), Package: pkg, Version: version, TargetPackage: pkg, TargetVersion: version,
		SourcePackage: sp, SourceVersion: sv, Actor: alice().ID, Data: src.st, TargetConfig: targetConfig,
	}
	for p := range src.h.LiveItems(pkg + "/") {
		it, ok, err := src.h.Items().Stat(t.Context(), src.h.Ref(), formats.Path{Path: p})
		if err != nil || !ok || it.Ref.ID != sv.LeadItem {
			continue
		}
		rc, err := src.h.Items().Open(t.Context(), it)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		d := dst.PutItem(p, "application/octet-stream", b)
		ev.Items = append(ev.Items, formats.CopiedItem{Source: it.Ref, Target: d, Version: sv.ID, Size: int64(len(b))})
	}
	rq, err := dst.NewRequest(t.Context(), "PUT", escape(pkg), nil)
	if err != nil {
		t.Fatal(err)
	}
	rq.Subject = alice()
	for _, edit := range edits {
		edit(&ev)
	}
	return dst.WriteCopy(t.Context(), rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return src.f.OnItemsCopied(t.Context(), tx, ev)
	})
}

// TestR_NPM_016_ACopyMovesLatestByTheTargetsGuard: a version copied into a repository that holds a newer one leaves latest where it is
// under the target's default npm.latestGuard and moves it there when the target turned the guard off, whatever the source's setting
// (R-STOR-119). Milliseconds, the in-memory host, two tarballs of bytes.
func TestR_NPM_016_ACopyMovesLatestByTheTargetsGuard(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config []byte
		want   string
	}{
		{"the default guard keeps latest", nil, "2.0.0"},
		{"a guard turned off lets the copy move latest", []byte(`{"npm":{"latestGuard":false}}`), "1.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := newRepo(t)
			src.publish("lib", "1.0.0")
			opts := src.opts
			opts.RepoKey, opts.RepoID, opts.FirstID = "npm-release", 2, 1<<20
			dst := formattest.NewHost(src.f, opts)
			if err := serveOK(dst, "PUT", "lib", pubBody(t, "lib", "2.0.0", "latest", nil), 201); err != nil {
				t.Fatal(err)
			}
			if err := copyInto(t, src, dst, "lib", "1.0.0", tc.config); err != nil {
				t.Fatalf("OnItemsCopied: %v", err)
			}
			tags, ok, err := src.st.DistTags(context.Background(), 2, "lib")
			if err != nil || !ok || tags.Tags["latest"] != tc.want {
				t.Errorf("the target's latest is %q (%v %v), want %s", tags.Tags["latest"], ok, err, tc.want)
			}
		})
	}
}

// undescribedSource is a source whose row of the copied version is not written yet: a remote's cached version before its description
// (R-NPM-050).
type undescribedSource struct{ *countingStore }

func (undescribedSource) CopySource(context.Context, formats.Tx, int64) (rows.CopySource, bool, error) {
	return rows.CopySource{}, false, nil
}

// TestR_NPM_008_ACopyOfAnUndescribedVersionSaysWhatBringsItsRow: a copy of a remote's version whose row is not written yet is refused
// with 409 not_described_yet and queues the description again outside the refused unit, so that "Copy it again in a moment" holds also
// after a description that ended after its attempts (Q-NPM-132, Q-NPM-133); a local version without its row is refused with conflict,
// without a promise, and queues nothing. Milliseconds, the in-memory host, one tarball of bytes.
func TestR_NPM_008_ACopyOfAnUndescribedVersionSaysWhatBringsItsRow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		class  formats.Class
		code   string
		text   string
		queued []string
	}{
		{
			"a remote's version queues its description again", formats.Remote, errs.CodeNotDescribedYet,
			"lib@1.0.0 is not described in the source yet: a copy stores what the remote reads of the cached tarball (its package.json and " +
				"README) in the background. Copy it again in a moment.",
			[]string{"!1/lib"},
		},
		{"a local version is not copied", formats.Local, errs.CodeConflict, "lib@1.0.0 is not described in the source; it is not copied.", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := newRepo(t)
			src.publish("lib", "1.0.0")
			opts := src.opts
			opts.RepoKey, opts.RepoID, opts.FirstID = "npm-release", 2, 1<<20
			dst := formattest.NewHost(src.f, opts)
			before := len(src.st.Describes)
			err := copyInto(t, src, dst, "lib", "1.0.0", nil, func(ev *formats.CopyEvent) {
				ev.Source.Class, ev.Data = tc.class, undescribedSource{src.st}
			})
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.Conflict || e.Code != tc.code || e.Detail != tc.text {
				t.Fatalf("the copy answered %v, want 409 %s %q", err, tc.code, tc.text)
			}
			if got := src.st.Describes[before:]; !slices.Equal(got, tc.queued) {
				t.Errorf("the copy queued %q, want %q", got, tc.queued)
			}
		})
	}
}

// TestR_STOR_019_ACopyKeepsAHeldVersionsProvenance: a copy of a version the target holds with the same tarball completes it with the
// provenance bundle it lacked, and is refused with npm_version_exists when an overwrite replaced the bundle the target's version has: a
// publish cannot exchange it either (Q-STOR-862). Milliseconds, the in-memory host, one tarball and bundles of bytes.
func TestR_STOR_019_ACopyKeepsAHeldVersionsProvenance(t *testing.T) {
	for _, tc := range []struct {
		name     string
		replaced []byte
		code     string
	}{
		{"a bundle the version lacked", nil, ""},
		{"another bundle than the version's", make([]byte, 32), errs.CodeNPMVersionExists},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := newRepo(t)
			src.publish("lib", "1.0.0")
			opts := src.opts
			opts.RepoKey, opts.RepoID, opts.FirstID = "npm-release", 2, 1<<20
			dst := formattest.NewHost(src.f, opts)
			if err := copyInto(t, src, dst, "lib", "1.0.0", nil); err != nil {
				t.Fatalf("the first copy: %v", err)
			}
			before := dst.RevSeq("lib")
			const bundle = "lib/-/lib-1.0.0.sigstore"
			err := copyInto(t, src, dst, "lib", "1.0.0", nil, func(ev *formats.CopyEvent) {
				ev.Items[0].Unchanged = true
				ev.Items = append(ev.Items, formats.CopiedItem{
					Target: dst.PutItem(bundle, "application/json", []byte("{}")), Version: ev.SourceVersion.ID, Size: 2, Replaced: tc.replaced,
				})
			})
			if tc.code != "" {
				if e, ok := errs.As(err); !ok || e.Kind != errs.Conflict || e.Code != tc.code {
					t.Fatalf("the copy answered %v, want 409 %s", err, tc.code)
				}
				return
			}
			if err != nil || dst.RevSeq("lib") == before {
				t.Fatalf("the copy that completes the version: %v, revision moved %v", err, dst.RevSeq("lib") != before)
			}
		})
	}
}
