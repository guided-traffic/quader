package npm

import (
	"context"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// copyInto copies pkg@version of the source into dst as the platform does: it links the version's items into dst and hands
// OnItemsCopied the event with the target's configuration document.
func copyInto(t *testing.T, src *repoFixture, dst *formattest.Host, pkg, version string, targetConfig []byte) error {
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
	return dst.Write(t.Context(), rq, func(tx formats.Tx, w formats.PackageWriter) error {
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
