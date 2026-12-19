package pub

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// removed is a row of the twin whose archive is gone: a tombstone of other bytes, or a version in the trash, removed at the time given.
func removed(t *testing.T, tw *twin, version, state string, at time.Time) {
	t.Helper()
	v, err := pubver.Parse(version)
	if err != nil {
		t.Fatal(err)
	}
	tw.mu.Lock()
	defer tw.mu.Unlock()
	if tw.pkg(1, "acme_core") < 0 {
		tw.packages = append(tw.packages, rows.Package{RepoID: 1, Fold: "acme_core", Name: "acme_core"})
	}
	tw.versions = append(tw.versions, rows.Version{
		RepoID: 1, Fold: "acme_core", Name: "acme_core", Version: version, Canonical: v.Canonical(), SortKey: pubver.Key(version),
		SHA256: [32]byte{1}, State: state, RemovedAt: at,
	})
}

// TestR_PUB_010_AVersionIsPublishedOnce holds the once-rule of an upload: the same bytes again are a repeat (204, nothing written); other
// bytes under a held version, a version equal in pub's order, a version in the trash and a tombstone younger than 90 days are 409
// pub_version_exists in the upload's XML; an older tombstone lets the version return. Through the test host over the twin, archives of
// about a kilobyte.
func TestR_PUB_010_AVersionIsPublishedOnce(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Data: tw, Resolver: proceedResolver{}})
	first := pubtest.Spec{Name: "acme_core", Version: "1.0.0-1"}
	if err := published(first)(h); err != nil {
		t.Fatal(err)
	}
	if err := published(first)(h); err != nil {
		t.Fatalf("a repeat of the same bytes: %v", err)
	}
	if n := len(tw.published); n != 1 {
		t.Errorf("a repeat recorded %d publishes, want 1", n)
	}
	now := time.Now()
	removed(t, tw, "2.0.0", rows.StateDeleted, now.Add(-10*24*time.Hour))
	removed(t, tw, "3.0.0", rows.StateTrashed, now.Add(-time.Hour))
	removed(t, tw, "4.0.0", rows.StateDeleted, now.Add(-91*24*time.Hour))
	for _, c := range []struct {
		spec pubtest.Spec
		want string
	}{
		{pubtest.Spec{Name: "acme_core", Version: "1.0.0-1", Readme: "other bytes\n"}, "is already published in it/main with other content"},
		{pubtest.Spec{Name: "acme_core", Version: "1.0.0-01"}, "equals the version 1.0.0-1 published in it/main"},
		{pubtest.Spec{Name: "acme_core", Version: "2.0.0"}, "is already published in it/main with other content"},
		{pubtest.Spec{Name: "acme_core", Version: "3.0.0"}, "is in the trash"},
	} {
		r, err := uploadArchive(h, pubtest.Archive(c.spec))
		if err != nil {
			t.Fatal(err)
		}
		if body := r.Body.String(); r.Code != http.StatusConflict || !strings.Contains(body, "<Code>pub_version_exists</Code>") ||
			!strings.Contains(body, c.want) {
			t.Errorf("%s: %d %s", c.spec.Version, r.Code, body)
		}
	}
	if err := published(pubtest.Spec{Name: "acme_core", Version: "4.0.0"})(h); err != nil {
		t.Errorf("a tombstone older than 90 days: %v", err)
	}
}

// TestR_PUB_003_ASecondSpellingOfANameIs409: a repository holds one spelling of a name ignoring case; a publish of another is 409
// pub_name_taken that names the held one. Through the test host over the twin, archives of about a kilobyte.
func TestR_PUB_003_ASecondSpellingOfANameIs409(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	if err := published(pubtest.Spec{Name: "acme_core", Version: "1.0.0"})(h); err != nil {
		t.Fatal(err)
	}
	r, err := uploadArchive(h, pubtest.Archive(pubtest.Spec{Name: "Acme_Core", Version: "1.1.0"}))
	if err != nil {
		t.Fatal(err)
	}
	if body := r.Body.String(); r.Code != http.StatusConflict || !strings.Contains(body, "<Code>pub_name_taken</Code>") ||
		!strings.Contains(body, "publish it as acme_core") {
		t.Fatalf("%d %s", r.Code, body)
	}
}
