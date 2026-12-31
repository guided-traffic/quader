package v1

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_API_012_TheTagOfARepositoryReadFollowsItsActivityTime: lastActivityAt is in
// the representation and changes without a new revision, so the strong tag of a
// read changes with it and a conditional read after a download is not answered
// 304; a write accepts the tag of a read and still compares the revision only.
func TestR_API_012_TheTagOfARepositoryReadFollowsItsActivityTime(t *testing.T) {
	at := time.Date(2026, 10, 29, 9, 14, 3, 117000000, time.UTC)
	st := func(version int64, last time.Time) repository.Stored {
		return repository.Stored{Repository: repository.Repository{Version: version, LastActivityAt: last}}
	}
	t.Run("R-API-012 no activity: the plain revision tag", func(t *testing.T) {
		if got := repositoryETag(st(4, time.Time{}), "", nil, "", ""); got != `"4"` {
			t.Fatalf("%s", got)
		}
	})
	first := repositoryETag(st(4, at), "", nil, "", "")
	second := repositoryETag(st(4, at.Add(time.Minute)), "", nil, "", "")
	t.Run("R-API-012 the tag changes when only the activity time does", func(t *testing.T) {
		if first == second || first == `"4"` {
			t.Fatalf("%s %s", first, second)
		}
		if view := repositoryETag(st(4, at), consumerView, nil, "", ""); view == first {
			t.Fatalf("the view is part of the tag: %s", view)
		}
	})
	t.Run("R-API-012 a conditional read with the earlier tag is answered 200 once the activity moved", func(t *testing.T) {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("If-None-Match", first)
		if NotModified(httptest.NewRecorder(), r, second) {
			t.Fatal("304 with a stale activity time")
		}
		if !NotModified(httptest.NewRecorder(), r, first) {
			t.Fatal("no 304 for an unchanged representation")
		}
	})
	since := at.Add(-time.Hour)
	unresolved := &credentialCheckRep{State: credentialUnresolved, Detail: "the file partner.example/token cannot be read", Since: since}
	resolved := &credentialCheckRep{State: credentialResolved, Since: since}
	checked := repositoryETag(st(4, time.Time{}), "", unresolved, "", "")
	t.Run("R-REPO-033 the credential check of the replica is part of the tag: its state and its time move it", func(t *testing.T) {
		tags := map[string]bool{
			`"4"`: true, checked: true, repositoryETag(st(4, time.Time{}), "", resolved, "", ""): true,
			repositoryETag(st(4, at), "", unresolved, "", ""): true, first: true,
		}
		if len(tags) != 5 {
			t.Fatalf("two representations share a tag: %v", tags)
		}
		later := &credentialCheckRep{State: credentialUnresolved, Since: since.Add(time.Second)}
		if repositoryETag(st(4, time.Time{}), "", later, "", "") == checked {
			t.Fatal("a new failure since another time kept the tag")
		}
	})
	bound := repositoryETag(st(4, time.Time{}), "", nil, "tf.example.com", "")
	t.Run("R-TF-013 the host the endpoint binds is part of the tag: another host or none moves it", func(t *testing.T) {
		tags := map[string]bool{`"4"`: true, bound: true, repositoryETag(st(4, time.Time{}), "", nil, "tf.example.net", ""): true}
		if len(tags) != 3 {
			t.Fatalf("two representations share a tag: %v", tags)
		}
	})
	t.Run("R-EP-005 the client addresses are part of the tag where they are not the default endpoint's own", func(t *testing.T) {
		endpoint := config.ResolvedEndpoint{Name: "default", Default: true, Listen: ":8080", BaseURL: "https://quader.example.com", Hosts: []string{"quader.example.com"}, Surface: []string{"api"}}
		further := endpoint
		further.Name, further.Default = "pages", false
		tag := func(e config.ResolvedEndpoint, addresses ...string) (out string) {
			ep, err := httpserver.NewEndpoint(e, nil)
			if err != nil {
				t.Fatal(err)
			}
			askOn(t, ep, authed, func(*Options) {}, packagesDecider{}, func(ctx context.Context, _ *Server) { out = withAddresses(ctx, `"4"`, addresses) })
			return out
		}
		const own, other = "https://quader.example.com/files/it/a/", "https://clients.example.com/files/it/a/"
		if got := tag(endpoint, own); got != `"4"` {
			t.Errorf("the default endpoint's own addresses move the tag: %s", got)
		}
		tags := map[string]bool{`"4"`: true, tag(endpoint): true, tag(endpoint, other): true, tag(further, own): true}
		if len(tags) != 4 {
			t.Errorf("two representations share a tag: %v", tags)
		}
		for got := range tags {
			if p := repositoryPrecondition(Precondition{Present: true, Tag: got}); p != repository.MatchVersion(4) {
				t.Errorf("a write with the tag %s compares %+v, want the revision 4", got, p)
			}
		}
	})
	pictured := repositoryETag(st(4, time.Time{}), "", nil, "", strings.Repeat("ab", 32))
	t.Run("R-API-055 the repository's icon is part of the tag: another picture or none moves it", func(t *testing.T) {
		tags := map[string]bool{
			`"4"`: true, bound: true, pictured: true,
			repositoryETag(st(4, time.Time{}), "", nil, "", strings.Repeat("cd", 32)): true,
			repositoryETag(st(4, time.Time{}), "", nil, strings.Repeat("ab", 32), ""): true,
		}
		if len(tags) != 5 {
			t.Fatalf("two representations share a tag: %v", tags)
		}
	})
	t.Run("R-API-012 a write with the tag of a read compares the revision", func(t *testing.T) {
		withCheck := repositoryETag(st(4, at), "", unresolved, "", "")
		for tag, want := range map[string]int64{first: 4, `"4"`: 4, `"0"`: 0, `"x.1"`: 0, checked: 4, withCheck: 4, `"4.x.1"`: 0, bound: 4, pictured: 4} {
			r := httptest.NewRequest("PUT", "/", nil)
			r.Header.Set("If-Match", tag)
			pre, err := ParseIfMatch(r)
			if err != nil {
				t.Fatal(err)
			}
			got := repositoryPrecondition(pre)
			if want == 0 && got.Version != 9223372036854775807 {
				t.Errorf("%s: version %d", tag, got.Version)
			}
			if want != 0 && got.Version != want {
				t.Errorf("%s: version %d, want %d", tag, got.Version, want)
			}
		}
	})
}
