package npm

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
)

// TestR_NPM_007_APublishWhoseAnswerWasLostIsAcknowledgedWhenRetried: an edge reset the connection after the publish committed, so
// the client never read the 201 and sends the same request again. The retry is answered 201 with the npm-notice that names the
// first publish, writes nothing but the acknowledgement and is counted; the same version with other bytes, or from another
// principal, is 409 (Q-NPM-11). The reset is not modelled: what the replica sees is the same request a second time. Microseconds,
// one tarball of a few hundred bytes.
func TestR_NPM_007_APublishWhoseAnswerWasLostIsAcknowledgedWhenRetried(t *testing.T) {
	rf := newRepo(t)
	repo := rf.h.Ref().Name.String()
	met := boundMetrics(t, rf.f, rf.h, repo)
	body := string(pubBody(t, "@acme/ui", "1.0.3", "latest", nil))
	first := rf.do(http.MethodPut, escape("@acme/ui"), body)
	if first.Code != 201 || first.Header().Get("npm-notice") != "" {
		t.Fatalf("the first publish: %d, notice %q, %s", first.Code, first.Header().Get("npm-notice"), first.Body)
	}
	rev, published := rf.rev("@acme/ui"), len(rf.st.Published)

	again := rf.do(http.MethodPut, escape("@acme/ui"), body)
	notice := again.Header().Get("npm-notice")
	if again.Code != 201 || !strings.HasPrefix(notice, "@acme/ui@1.0.3 was already published by you at ") || !strings.HasSuffix(notice, "; nothing changed") {
		t.Fatalf("the retry: %d, notice %q, %s", again.Code, notice, again.Body)
	}
	if got := jsonOf(t, again); got["ok"] != true || got["id"] != "@acme/ui" || got["rev"] != rev {
		t.Errorf("the retry's answer %v, want the package's revision %s", got, rev)
	}
	if rf.rev("@acme/ui") != rev || len(rf.st.Published) != published || len(rf.st.Retries) != 1 || rf.st.Retries[0].Version != "1.0.3" {
		t.Errorf("the retry wrote: rev %s (was %s), %d publishes (were %d), retries %+v", rf.rev("@acme/ui"), rev, len(rf.st.Published), published, rf.st.Retries)
	}
	if got := counted(t, met, "quader_npm_publish_retries_acknowledged_total", "repo", repo); got != 1 {
		t.Errorf("quader_npm_publish_retries_acknowledged_total = %v, want 1", got)
	}

	t.Run("R-NPM-008 the same version with other bytes is 409", func(t *testing.T) {
		other := string(pubBody(t, "@acme/ui", "1.0.3", "latest", map[string]any{"description": "other bytes"}))
		r := rf.do(http.MethodPut, escape("@acme/ui"), other)
		if r.Code != 409 || errorBodyOf(t, r.ResponseRecorder).Code != "npm_version_exists" || r.Header().Get("npm-notice") != "" {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
	})
	t.Run("R-NPM-007 the same request from another principal is no retry", func(t *testing.T) {
		bob := authz.Subject{Kind: "user", ID: "22222222-2222-2222-2222-222222222222", Name: "bob"}
		r := rf.doAs(bob, http.MethodPut, escape("@acme/ui"), body)
		if r.Code != 409 || errorBodyOf(t, r.ResponseRecorder).Code != "npm_version_exists" {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
	})
	if n := counted(t, met, "quader_npm_publish_retries_acknowledged_total", "repo", repo); len(rf.st.Retries) != 1 || n != 1 {
		t.Errorf("after the refusals: %d acknowledgements recorded, %v counted; want the one retry", len(rf.st.Retries), n)
	}
}
