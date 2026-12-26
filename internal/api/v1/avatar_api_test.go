package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/avatar"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// fakeAvatars is a store with one picture an owner, by the owner's kind and ID. It counts the reads of an image and of the store.
type fakeAvatars struct {
	pics         map[string]avatar.Record
	opens, looks int
	who          avatar.Who
	// moved is a change by somebody else between the read of the record and the locked change.
	moved *avatar.Record
}

func ownerKey(o avatar.Owner) string { return string(o.Kind) + ":" + o.ID }

func (f *fakeAvatars) Record(_ context.Context, o avatar.Owner) (avatar.Record, error) {
	f.looks++
	if rec, ok := f.pics[ownerKey(o)]; ok {
		return rec, nil
	}
	return avatar.Record{}, avatar.ErrNotFound
}

func (f *fakeAvatars) Put(_ context.Context, o avatar.Owner, who avatar.Who, _ string, body []byte, cut avatar.Cut) (avatar.Record, error) {
	f.who = who
	rec := avatar.Record{SHA256: fmt.Sprintf("%064x", len(body)), Cut: cut, Width: 64, Height: 64}
	f.pics[ownerKey(o)] = rec
	return rec, nil
}

func (f *fakeAvatars) Recut(_ context.Context, o avatar.Owner, _ avatar.Who, from avatar.Record, cut avatar.Cut) (avatar.Record, error) {
	if f.moved != nil {
		f.pics[ownerKey(o)] = *f.moved
	}
	if f.pics[ownerKey(o)].Tag() != from.Tag() {
		return avatar.Record{}, avatar.ErrChanged
	}
	from.Cut = cut
	f.pics[ownerKey(o)] = from
	return from, nil
}

func (f *fakeAvatars) Remove(_ context.Context, o avatar.Owner, _ avatar.Who) (bool, error) {
	_, had := f.pics[ownerKey(o)]
	delete(f.pics, ownerKey(o))
	return had, nil
}

func (f *fakeAvatars) HasIcon(_ context.Context, o avatar.Owner, d string) error {
	f.looks++
	for key, rec := range f.pics {
		if rec.SHA256 == d && (key == ownerKey(o) || o == avatar.Owner{Kind: avatar.KindUser} && strings.HasPrefix(key, "user:")) {
			return nil
		}
	}
	return avatar.ErrNotFound
}

func (f *fakeAvatars) OpenIcon(ctx context.Context, o avatar.Owner, d string) ([]byte, error) {
	f.opens++
	if err := f.HasIcon(ctx, o, d); err != nil {
		return nil, err
	}
	return []byte("\x89PNG-icon"), nil
}

func (f *fakeAvatars) OpenSource(ctx context.Context, o avatar.Owner) ([]byte, string, func(), error) {
	if _, err := f.Record(ctx, o); err != nil {
		return nil, "", nil, err
	}
	return []byte("\x89PNG-source"), strings.Repeat("ee", 32), func() {}, nil
}

func (f *fakeAvatars) RepositoryIcons(context.Context, []string) (map[string]string, error) {
	return nil, nil
}

// aliceID is the ID of the user [authed] signs in.
const aliceID = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10"

func pictureConfig() config.API {
	c := apiConfigForTest()
	c.MaxRequestBodyBytes = 1 << 10
	return c
}

func onePicture(key string) *fakeAvatars {
	return &fakeAvatars{pics: map[string]avatar.Record{key: {SHA256: strings.Repeat("ab", 32), Cut: avatar.CentreCut(), Width: 200, Height: 100}}}
}

// call sends a request through the whole chain. headers are names and values in turn.
func (s setup) call(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w
}

// answerOf is the status and the problem document of an answer without what names the request itself.
func answerOf(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	doc := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatalf("%d: no problem document: %s", w.Code, w.Body)
	}
	for _, own := range []string{"instance", "requestId", "traceId"} {
		delete(doc, own)
	}
	return fmt.Sprint(w.Code, " ", fmtJSON(t, doc))
}

func TestR_API_055_AConditionalReadAnswers304WithTheImagesCachePolicyAndWithoutReadingTheBlob(t *testing.T) {
	digest, other := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	fake := onePicture("user:" + aliceID)
	s := newSetup(t, func(o *Options) { o.Avatars = fake }, authed)

	t.Run("R-API-055 a matching If-None-Match is 304 with the immutable policy, and the blob stays closed", func(t *testing.T) {
		w := s.call("GET", "/api/v1/avatars/"+digest, "", "If-None-Match", `"`+digest+`"`)
		if w.Code != http.StatusNotModified || w.Header().Get("Cache-Control") != avatarCache || w.Header().Get("ETag") != `"`+digest+`"` {
			t.Fatalf("%d, Cache-Control %q, ETag %q", w.Code, w.Header().Get("Cache-Control"), w.Header().Get("ETag"))
		}
		if fake.opens != 0 {
			t.Errorf("the blob was opened %d times for a 304", fake.opens)
		}
	})
	t.Run("R-API-055 a 200 reads the blob once and carries the same policy", func(t *testing.T) {
		w := s.call("GET", "/api/v1/avatars/"+digest, "")
		if w.Code != http.StatusOK || fake.opens != 1 || w.Header().Get("Cache-Control") != avatarCache {
			t.Fatalf("%d, opens %d, Cache-Control %q", w.Code, fake.opens, w.Header().Get("Cache-Control"))
		}
	})
	t.Run("R-API-055 a digest no avatar has is 404 also with a matching tag", func(t *testing.T) {
		if w := s.call("GET", "/api/v1/avatars/"+other, "", "If-None-Match", `"`+other+`"`); w.Code != http.StatusNotFound {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	})
	t.Run("R-API-055 the source is kept by no cache", func(t *testing.T) {
		w := s.call("GET", "/api/v1/users/me/avatar/source", "")
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("%d, Cache-Control %q, Content-Type %q", w.Code, w.Header().Get("Cache-Control"), w.Header().Get("Content-Type"))
		}
	})
}

// TestR_API_055_AChangeOfTheCut covers the merge patch and its precondition on the caller's own picture; the operations of the three
// kinds share the code.
func TestR_API_055_AChangeOfTheCut(t *testing.T) {
	const path = "/api/v1/users/me/avatar"
	fresh := func() (setup, *fakeAvatars, string) {
		fake := onePicture("user:" + aliceID)
		s := newSetup(t, func(o *Options) { o.Avatars = fake; o.API.Config = pictureConfig() }, authed)
		return s, fake, s.call("GET", path, "").Header().Get("ETag")
	}
	patch := func(s setup, body string, headers ...string) *httptest.ResponseRecorder {
		return s.call("PATCH", path, body, append([]string{"Content-Type", "application/merge-patch+json"}, headers...)...)
	}
	for _, c := range []struct {
		body string
		want avatar.Cut
	}{
		{`{"cut":{"zoom":2.5}}`, avatar.Cut{Zoom: 2.5, X: 0.25, Y: 0.75}},
		{`{"cut":{"zoom":null,"x":0}}`, avatar.Cut{Zoom: 1, X: 0, Y: 0.75}},
		{`{"cut":null}`, avatar.CentreCut()},
		{`{}`, avatar.Cut{Zoom: 3, X: 0.25, Y: 0.75}},
	} {
		t.Run("R-API-055 a merge patch: what is absent stays, null is the centre square's: "+c.body, func(t *testing.T) {
			s, fake, _ := fresh()
			rec := fake.pics["user:"+aliceID]
			rec.Cut = avatar.Cut{Zoom: 3, X: 0.25, Y: 0.75}
			fake.pics["user:"+aliceID] = rec
			w := patch(s, c.body, "If-Match", rec.Tag())
			if got := fake.pics["user:"+aliceID]; w.Code != http.StatusOK || got.Cut != c.want || w.Header().Get("ETag") != got.Tag() {
				t.Fatalf("%d %s: %+v, want %+v", w.Code, w.Body, got.Cut, c.want)
			}
		})
	}
	t.Run("R-API-012 without If-Match it is 428", func(t *testing.T) {
		s, _, _ := fresh()
		if w := patch(s, `{"cut":{"zoom":2}}`); w.Code != http.StatusPreconditionRequired {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	})
	t.Run("R-API-012 two changes with one tag: the second is 412 with the present tag, though the source is the same", func(t *testing.T) {
		s, fake, tag := fresh()
		if w := patch(s, `{"cut":{"zoom":2}}`, "If-Match", tag); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		now := fake.pics["user:"+aliceID]
		w := patch(s, `{"cut":{"zoom":3}}`, "If-Match", tag)
		if w.Code != http.StatusPreconditionFailed || !strings.Contains(w.Body.String(), strings.Trim(now.Tag(), `"`)) || fake.pics["user:"+aliceID] != now {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	})
	t.Run("R-API-012 a change between the read and the lock is 412 with the present tag", func(t *testing.T) {
		s, fake, tag := fresh()
		moved := avatar.Record{SHA256: strings.Repeat("cd", 32), Cut: avatar.Cut{Zoom: 4, X: 0.5, Y: 0.5}, Width: 200, Height: 100}
		fake.moved = &moved
		w := patch(s, `{"cut":{"zoom":2}}`, "If-Match", tag)
		if w.Code != http.StatusPreconditionFailed || !strings.Contains(w.Body.String(), strings.Trim(moved.Tag(), `"`)) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	})
	t.Run("R-API-055 a number outside its range is 422 and named", func(t *testing.T) {
		s, _, tag := fresh()
		for body, pointer := range map[string]string{`{"cut":{"zoom":8.5}}`: "/cut/zoom", `{"cut":{"x":-0.1}}`: "/cut/x", `{"cut":{"y":1.01}}`: "/cut/y"} {
			if w := patch(s, body, "If-Match", tag); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"`+pointer+`"`) || !strings.Contains(w.Body.String(), "out_of_range") {
				t.Errorf("%s: %d %s", body, w.Code, w.Body)
			}
		}
		for query, name := range map[string]string{"zoom=0.5": "zoom", "x=NaN": "x", "y=2": "y"} {
			if w := s.call("PUT", path+"?"+query, "png", "Content-Type", "image/png"); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"`+name+`"`) {
				t.Errorf("%s: %d %s", query, w.Code, w.Body)
			}
		}
	})
}

// repositoryDecider answers the decision point's two questions about a repository from one list of keys.
type repositoryDecider struct{ readsKeys }

func (d repositoryDecider) DecideOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	return authz.Decision{Outcome: authz.DenyHidden}
}

// TestR_API_055_APictureTellsNobodyThatItsOwnerExists: who may not see a project or a repository gets, for its picture and with the right
// digest, the answer of one that does not exist; and while nothing is public a caller without a credential gets one 401, before the owner
// or the picture is looked up.
func TestR_API_055_APictureTellsNobodyThatItsOwnerExists(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	hidden := project.Project{ID: "id-web", Key: "web", Visibility: "private"}
	for _, c := range []struct {
		name              string
		anonymous, public bool
		want              int
	}{
		{"signed in", false, true, 404},
		{"without a credential, while something is public", true, true, 404},
		{"without a credential, while nothing is public", true, false, 401},
	} {
		t.Run("R-API-055 "+c.name, func(t *testing.T) {
			fake := onePicture("project:id-web")
			gets := 0
			authn := authed
			if c.anonymous {
				authn = nil
			}
			s := newSetup(t, func(o *Options) {
				o.Avatars = fake
				o.Access = projectCaller{anonymous: c.anonymous}
				o.Authz.Projects = countingProjects{fakeProjects{all: []project.Project{hidden}}, &gets}
				o.Repositories.PublicContent = func(context.Context) bool { return c.public }
				o.Repositories.Service = &repository.Service{}
				o.Repositories.Authz = repositoryDecider{readsKeys{readable: map[qname.Repo]bool{}}}
			}, authn)
			// The fake words a missing project otherwise than the service does.
			reword := strings.NewReplacer("no such project", `The project \"nope\" does not exist.`, "web", "nope")
			for _, pair := range [][2]string{
				{"/api/v1/projects/web/avatar/", "/api/v1/projects/nope/avatar/"},
				{"/api/v1/projects/web/repositories/npm/avatar/", "/api/v1/projects/nope/repositories/npm/avatar/"},
			} {
				stored, missing := s.call("GET", pair[0]+digest, ""), s.call("GET", pair[1]+digest, "")
				a := reword.Replace(answerOf(t, stored))
				if b := reword.Replace(answerOf(t, missing)); stored.Code != c.want || a != b {
					t.Errorf("%s: %s\n%s: %s\nwant one %d", pair[0], a, pair[1], b, c.want)
				}
			}
			if fake.looks != 0 {
				t.Errorf("the pictures were looked up %d times for a caller who may not see the owner", fake.looks)
			}
			if !c.public && gets != 0 {
				t.Errorf("the project was read %d times before the 401", gets)
			}
		})
	}
	t.Run("R-API-055 a visitor without a credential reads the picture of a public project, and the user route does not know it", func(t *testing.T) {
		open := hidden
		open.Visibility = "public"
		s := newSetup(t, func(o *Options) {
			o.Avatars = onePicture("project:id-web")
			o.Access = projectCaller{anonymous: true}
			o.Authz.Projects = fakeProjects{all: []project.Project{open}}
			o.Repositories.PublicContent = func(context.Context) bool { return true }
		}, nil)
		if w := s.call("GET", "/api/v1/projects/web/avatar/"+digest, ""); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
			t.Errorf("%d %s", w.Code, w.Body)
		}
		if w := s.call("GET", "/api/v1/projects/web/avatar/"+strings.Repeat("cd", 32), ""); w.Code != 404 {
			t.Errorf("another digest: %d", w.Code)
		}
		if w := s.call("GET", "/api/v1/projects/web/avatar", ""); w.Code != 401 {
			t.Errorf("the record: %d, want 401", w.Code)
		}
		if w := s.call("GET", "/api/v1/avatars/"+digest, ""); w.Code != 401 {
			t.Errorf("the user route: %d, want 401", w.Code)
		}
	})
}

// TestR_API_055_WhoSetsAPicture: the picture of a project and of a repository is set, cut anew, removed and read whole by the Owner of the
// project and by the holder of the capability that changes its settings, and by nobody else; the product's own project has none. A
// repository's admitted caller is seen by the 503 of the test's missing repository service.
func TestR_API_055_WhoSetsAPicture(t *testing.T) {
	const repo = "/api/v1/projects/web/repositories/npm/avatar"
	for _, c := range []struct {
		name            string
		caller          projectCaller
		project, onRepo bool
		refused         int // of a caller the declaration does not admit: 404 when it does not see the project
	}{
		{"an Owner", projectCaller{owns: map[string]bool{"web": true}, members: map[string]authz.ProjectRole{"web": authz.ProjectRoleOwner}}, true, true, 0},
		{"a holder of projects:write", projectCaller{caps: map[string]bool{"projects:write": true}}, true, false, 404},
		{"a holder of repositories:write-config", projectCaller{caps: map[string]bool{"repositories:write-config": true}}, false, true, 404},
		{"a Maintainer", projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleMaintainer}}, false, false, 403},
		{"a holder of projects:read", projectCaller{caps: map[string]bool{"projects:read": true}}, false, false, 403},
		{"a stranger", projectCaller{}, false, false, 404},
	} {
		t.Run("R-API-055 "+c.name, func(t *testing.T) {
			fake := onePicture("project:id-web")
			s := newSetup(t, func(o *Options) {
				o.Avatars = fake
				o.Access = c.caller
				o.API.Config = pictureConfig()
				o.Authz.Projects = fakeProjects{all: []project.Project{{ID: "id-web", Key: "web", Visibility: "internal"}}}
			}, authed)
			tag := fake.pics["project:id-web"].Tag()
			for _, req := range []struct {
				method, suffix, body string
				headers              []string
			}{
				{"GET", "", "", nil},
				{"GET", "/source", "", nil},
				{"PATCH", "", `{"cut":{"zoom":2}}`, []string{"Content-Type", "application/merge-patch+json", "If-Match", tag}},
				{"PUT", "?zoom=2", "png", []string{"Content-Type", "image/png"}},
				{"DELETE", "", "", nil},
			} {
				if got := s.call(req.method, "/api/v1/projects/web/avatar"+req.suffix, req.body, req.headers...).Code; (got/100 == 2) != c.project || !c.project && got != c.refused {
					t.Errorf("project %s%s: %d, want it admitted: %v", req.method, req.suffix, got, c.project)
				}
				if got := s.call(req.method, repo+req.suffix, req.body, req.headers...).Code; (got == 503) != c.onRepo || !c.onRepo && got != c.refused {
					t.Errorf("repository %s%s: %d, want it admitted: %v", req.method, req.suffix, got, c.onRepo)
				}
			}
			if c.project && fake.who.Self {
				t.Error("the change of a project's picture is recorded as a user's own")
			}
		})
	}
	t.Run("R-AUTHZ-041 the project upstream and its repositories: 409, before anything is read", func(t *testing.T) {
		fake := onePicture("project:id-up")
		s := newSetup(t, func(o *Options) {
			o.Avatars = fake
			o.API.Config = pictureConfig()
			o.Authz.Projects = fakeProjects{all: []project.Project{{ID: "id-up", Key: "upstream", Visibility: "internal"}}}
			o.Repositories.Service = &repository.Service{}
		}, authed)
		for _, owner := range []string{"/api/v1/projects/upstream", "/api/v1/projects/upstream/repositories/npmjs"} {
			for method, headers := range map[string][]string{
				"PUT": {"Content-Type", "image/png"}, "PATCH": {"Content-Type", "application/merge-patch+json", "If-Match", "*"}, "DELETE": nil,
			} {
				if w := s.call(method, owner+"/avatar", `{}`, headers...); w.Code != 409 || !strings.Contains(w.Body.String(), "managed_by_product") {
					t.Errorf("%s %s: %d %s", method, owner, w.Code, w.Body)
				}
			}
		}
		if fake.looks != 0 {
			t.Errorf("%d lookups", fake.looks)
		}
	})
}

// refusingAvatars is a store that answers every upload with err.
type refusingAvatars struct {
	*fakeAvatars
	err error
}

func (f refusingAvatars) Put(context.Context, avatar.Owner, avatar.Who, string, []byte, avatar.Cut) (avatar.Record, error) {
	return avatar.Record{}, f.err
}

func TestR_API_055_AnUploadABusyServerCouldNotDecodeInTimeIsToldToTryAgain(t *testing.T) {
	put := func(err error) *httptest.ResponseRecorder {
		s := newSetup(t, func(o *Options) { o.Avatars = refusingAvatars{onePicture("user:" + aliceID), err} }, authed)
		return s.call("PUT", "/api/v1/users/me/avatar", "\x89PNG", "Content-Type", "image/png")
	}
	w := put(fmt.Errorf("%w: %w", avatar.ErrBusy, context.DeadlineExceeded))
	if got := answerOf(t, w); w.Code != http.StatusServiceUnavailable || !strings.Contains(got, `"server_busy"`) || strings.Contains(got, "image_complex") ||
		strings.Contains(got, "other images") || w.Header().Get("Retry-After") != "1" {
		t.Errorf("a decode stopped by its deadline: %s, Retry-After %q", got, w.Header().Get("Retry-After"))
	}
	w = put(avatar.ErrComplex)
	if got := answerOf(t, w); w.Code != http.StatusUnprocessableEntity || !strings.Contains(got, `"image_complex"`) || strings.Contains(got, "too long") {
		t.Errorf("an image of too many scans: %s", got)
	}
}
