package deb

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// downUpstream is an upstream whose every document read fails, as one that does not answer.
type downUpstream struct{ idUpstream }

func (downUpstream) Document(context.Context, string, string) ([]byte, bool, error) {
	return nil, false, errors.New("the upstream does not answer")
}

// TestR_CUR_007_ADebianLevelListsWhatItsReleaseNamesAndMarksTheUnread: a suite lists the components of its parsed indexes and those its
// release names, a component the architectures likewise, and each level Quader has not read an index of is Unread, for Read the index
// (Q-CUR-272); the root asks no request; a component the release does not name is unknown; a release that does not read leaves the
// parsed levels listed. From download.docker.com's InRelease of trixie recorded on 2026-11-24 and the catalogue twin, which parsed
// trixie/stable/binary-amd64 alone. Milliseconds, one document of 32 KB.
func TestR_CUR_007_ADebianLevelListsWhatItsReleaseNamesAndMarksTheUnread(t *testing.T) {
	in, err := os.ReadFile(filepath.Join("testdata", "catalogue", "trixie-InRelease"))
	if err != nil {
		t.Fatal(err)
	}
	twin, err := newCatalogueTwin()
	if err != nil {
		t.Fatal(err)
	}
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: twin, Resolver: noShadow{}}), nil, nil)
	a := remoteAdapter{f: f}
	ctx := context.Background()
	archs := []string{"amd64", "arm64", "armhf", "ppc64el", "s390x"}
	for name, c := range map[string]struct {
		path           []string
		levels, unread []string
		unknown        bool
		reads          int
	}{
		"the root":                              {nil, []string{"bookworm", "trixie"}, nil, false, 0},
		"a suite":                               {[]string{"trixie"}, []string{"edge", "nightly", "stable", "test"}, []string{"edge", "nightly", "test"}, false, 1},
		"a component with a parsed index":       {[]string{"trixie", "stable"}, archs, []string{"arm64", "armhf", "ppc64el", "s390x"}, false, 1},
		"a component without one":               {[]string{"trixie", "edge"}, archs, archs, false, 1},
		"a component the release does not name": {[]string{"trixie", "unstable"}, nil, nil, true, 1},
		"a suite without a release":             {[]string{"trixy"}, nil, nil, true, 2},
	} {
		t.Run("R-CUR-007 "+name, func(t *testing.T) {
			u := idUpstream{&releases{docs: map[string][]byte{"dists/trixie/InRelease": in}}}
			p, err := a.Children(ctx, u, discover.LevelRequest{Level: discover.LevelRef{Path: c.path}, Limit: 200})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(p.Levels, c.levels) || !slices.Equal(p.Unread, c.unread) || (p.Unknown != nil) != c.unknown || u.reads != c.reads {
				t.Fatalf("levels %v, unread %v, unknown %v, %d reads; want %v, %v, %v, %d", p.Levels, p.Unread, p.Unknown != nil, u.reads,
					c.levels, c.unread, c.unknown, c.reads)
			}
		})
	}

	t.Run("R-CUR-007 a page names the unread of its own levels", func(t *testing.T) {
		u := idUpstream{&releases{docs: map[string][]byte{"dists/trixie/InRelease": in}}}
		p, err := a.Children(ctx, u, discover.LevelRequest{Level: discover.LevelRef{Path: []string{"trixie"}}, Limit: 2})
		if err != nil || !slices.Equal(p.Levels, []string{"edge", "nightly"}) || !slices.Equal(p.Unread, []string{"edge", "nightly"}) || p.Done {
			t.Fatalf("%v: %+v", err, p)
		}
		p, err = a.Children(ctx, u, discover.LevelRequest{Level: discover.LevelRef{Path: []string{"trixie"}}, Limit: 2, Cursor: p.Cursor})
		if err != nil || !slices.Equal(p.Levels, []string{"stable", "test"}) || !slices.Equal(p.Unread, []string{"test"}) || !p.Done {
			t.Fatalf("%v: %+v", err, p)
		}
	})

	t.Run("R-CUR-007 a release that does not read leaves what Quader parsed", func(t *testing.T) {
		p, err := a.Children(ctx, downUpstream{idUpstream{&releases{}}}, discover.LevelRequest{Level: discover.LevelRef{Path: []string{"trixie"}}, Limit: 200})
		if err != nil || !slices.Equal(p.Levels, []string{"stable"}) || len(p.Unread) != 0 {
			t.Fatalf("%v: %+v", err, p)
		}
		if _, err := a.Children(ctx, downUpstream{idUpstream{&releases{}}}, discover.LevelRequest{Level: discover.LevelRef{Path: []string{"sid"}}, Limit: 200}); err == nil {
			t.Fatal("a suite Quader holds nothing of, whose release does not read, answers no error")
		}
	})
}
