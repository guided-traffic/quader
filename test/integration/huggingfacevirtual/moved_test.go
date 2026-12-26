//go:build integration

package huggingfacevirtual

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// movedCase reads names the upstream moved through the virtual repository: the redirect names the virtual repository, from the upstream and
// then from the member's cache, whose upstream is not asked again, and a client that follows it reads the current name's model from the remote member; held, a model of the
// local member, is served from it though the upstream moved that name, and a former name the local member claims is answered by it alone
// (R-HF-002, R-HF-035, R-REPO-023). Integration; model infos of a few hundred bytes, about a tenth of a second.
func movedCase(t *testing.T, e *env, held string) {
	t.Run("R-HF-002 a former name redirects to the virtual repository's own address", func(t *testing.T) {
		e := e.at(t)
		const claimed = "claimed/tiny"
		e.stub.SetMode(hfstub.Mode{Moved: map[string]string{held: hfstub.ModelTiny, claimed: hfstub.ModelTiny}})
		e.stub.Reset()
		unfollowed := &http.Client{
			Transport: testenv.Client.Transport, Timeout: testenv.Client.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		var asked int64
		for _, from := range []string{"the upstream", "the cache"} {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, e.st.Origin(e.r.Addr("default"))+base(models)+"api/models/"+hfstub.MovedModel+"/revision/main", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = testenv.DefaultHost
			req.Header.Set("Authorization", "Bearer "+e.alice)
			res, err := unfollowed.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if want := base(models) + "api/models/" + hfstub.ModelTiny + "/revision/main"; res.StatusCode != http.StatusTemporaryRedirect || res.Header.Get("Location") != want {
				t.Errorf("from %s: %d %q, want 307 to %s", from, res.StatusCode, res.Header.Get("Location"), want)
			}
			if n := int64(e.stub.Counts().Total()); from == "the cache" && n != asked {
				t.Errorf("the second request asked the upstream %d times", n-asked)
			} else {
				asked = n
			}
		}
		if a := e.do(http.MethodGet, e.alice, "api/models/"+hfstub.MovedModel, nil); a.Status != http.StatusOK || a.Header.Get("Quader-Resolved-From") != hub {
			t.Errorf("the redirect followed: %d from %q %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
		}
		e.stub.Reset()
		if a := e.do(http.MethodGet, e.alice, "api/models/"+held, nil); a.Status != http.StatusOK || a.Header.Get("Quader-Resolved-From") != local {
			t.Errorf("the local member's model: %d from %q %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
		}
		if a := e.do(http.MethodGet, e.alice, "api/models/"+claimed, nil); a.Status != http.StatusNotFound {
			t.Errorf("a former name the local member claims: %d %s, want 404", a.Status, a.Body)
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("the names of the local member asked the upstream %d times", n)
		}
	})
}
