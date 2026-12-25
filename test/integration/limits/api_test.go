//go:build integration

package limits

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_LIM_031_R_LIM_011_R_LIM_035_TheProfilesTheRulesAndTheirExplanation: the profiles API with its refusals (R-LIM-031), a rule
// that gives a profile with overrides to one "who" at a repository and the refusals of R-LIM-011, and the explanation of the rule
// that applies to a subject, for an administrator and for the caller itself (R-LIM-035). One replica, rows and JSON, no download.
func TestR_LIM_031_R_LIM_011_R_LIM_035_TheProfilesTheRulesAndTheirExplanation(t *testing.T) {
	e := newEnv(t)
	do := func(method, path, token string, body any, hdr ...string) testenv.Answer {
		t.Helper()
		return e.st.Do(e.r, method, path, token, body, hdr...)
	}
	want := func(a testenv.Answer, status int, code string) {
		t.Helper()
		if a.Status != status || (code != "" && a.Code(t) != code) {
			t.Fatalf("%d %s, want %d %s", a.Status, a.Body, status, code)
		}
	}
	const profiles = "/api/v1/limits/profiles"
	partners := map[string]any{
		"key": "partners", "name": "Partners", "description": "External partners with a contract",
		"figures": map[string]any{"requestsPerSecond": 50, "requestsBurst": 200, "parallelTransfers": 6},
	}

	t.Run("R-LIM-031 a profile is created with every figure in its answer, once, and with figures only", func(t *testing.T) {
		a := do("POST", profiles, e.admin, partners)
		want(a, 201, "")
		p := a.JSON(t)
		figures, _ := p["figures"].(map[string]any)
		if a.Header.Get("Location") != profiles+"/partners" || p["builtin"] != false || len(figures) != 11 ||
			figures["parallelTransfers"] != float64(6) || figures["bytesPerDay"] != nil {
			t.Fatalf("%s %s", a.Header.Get("Location"), a.Body)
		}
		if _, has := figures["bytesPerDay"]; !has {
			t.Fatalf("a figure missing from the write is not null in the answer: %s", a.Body)
		}
		want(do("POST", profiles, e.admin, partners), 409, "already_exists")
		bad := map[string]any{"key": "broken", "name": "Broken", "figures": map[string]any{"requestsPerSecond": -1}}
		want(do("POST", profiles, e.admin, bad), 422, "invalid_figure")
	})
	t.Run("R-LIM-031 one profile is read by its key, an unknown key is 404", func(t *testing.T) {
		if a := do("GET", profiles+"/partners", e.admin, nil); a.Status != 200 || a.JSON(t)["name"] != "Partners" || a.Header.Get("ETag") == "" {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		want(do("GET", profiles+"/nope", e.admin, nil), 404, "")
	})
	t.Run("R-LIM-031 a replacement needs If-Match and the version read, and a figure it leaves out is unlimited", func(t *testing.T) {
		next := map[string]any{"name": "Partners", "description": "", "figures": map[string]any{"requestsPerSecond": 40, "requestsBurst": 100}}
		want(do("PUT", profiles+"/partners", e.admin, next), 428, "")
		want(do("PUT", profiles+"/partners", e.admin, next, "If-Match", `"999"`), 412, "")
		tag := do("GET", profiles+"/partners", e.admin, nil).Header.Get("ETag")
		a := do("PUT", profiles+"/partners", e.admin, next, "If-Match", tag)
		want(a, 200, "")
		if f, _ := a.JSON(t)["figures"].(map[string]any); f["requestsPerSecond"] != float64(40) || f["parallelTransfers"] != nil {
			t.Fatalf("%s", a.Body)
		}
	})
	t.Run("R-LIM-031 the figures of Unlimited stay empty and a built-in profile is not deleted", func(t *testing.T) {
		figure := map[string]any{"name": "Unlimited", "description": "", "figures": map[string]any{"requestsPerSecond": 1}}
		want(do("PUT", profiles+"/unlimited", e.admin, figure, "If-Match", "*"), 409, "profile_immutable")
		want(do("DELETE", profiles+"/standard", e.admin, nil), 409, "profile_builtin")
	})

	rules := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rFiles + "/limits/assignments"
	reader := map[string]any{"kind": "user", "user": "reader"}
	var ruleID string
	t.Run("R-LIM-011 a rule gives a profile to one user at a repository; an override sets one figure, null makes it unlimited", func(t *testing.T) {
		rule := map[string]any{
			"who": reader, "profile": "partners", "note": "nightly mirror",
			"overrides": map[string]any{"cachedBytesPerHour": 1000, "requestsPerSecond": nil, "requestsBurst": nil},
		}
		a := do("POST", rules, e.admin, rule, "Idempotency-Key", testenv.RandHex(8))
		want(a, 201, "")
		r := a.JSON(t)
		ruleID, _ = r["id"].(string)
		eff, _ := r["effective"].(map[string]any)
		who, _ := r["who"].(map[string]any)
		if eff["cachedBytesPerHour"] != float64(1000) || eff["requestsPerSecond"] != nil || eff["requestsBurst"] != nil || eff["parallelTransfers"] != nil ||
			who["user"] != "reader" || r["note"] != "nightly mirror" {
			t.Fatalf("%s", a.Body)
		}
	})
	t.Run("R-LIM-011 one rule per who at a place; administrators only at the instance; a note of at most 512 characters", func(t *testing.T) {
		want(do("POST", rules, e.admin, map[string]any{"who": reader, "profile": "standard"}, "Idempotency-Key", testenv.RandHex(8)),
			409, "assignment_exists")
		admins := map[string]any{"kind": "every", "callerKind": "administrator"}
		want(do("POST", rules, e.admin, map[string]any{"who": admins, "profile": "unlimited"}, "Idempotency-Key", testenv.RandHex(8)),
			422, "invalid_who")
		long := map[string]any{"who": map[string]any{"kind": "every", "callerKind": "ci"}, "profile": "standard", "note": strings.Repeat("n", 513)}
		want(do("POST", rules, e.admin, long, "Idempotency-Key", testenv.RandHex(8)), 422, "")
		first := map[string]any{"who": map[string]any{"kind": "address", "prefix": "198.51.100.0/24"}, "profile": "anonymous"}
		want(do("POST", rules, e.admin, first, "Idempotency-Key", testenv.RandHex(8)), 201, "")
		same := map[string]any{"who": map[string]any{"kind": "address", "prefix": "198.51.100.7/24"}, "profile": "anonymous"}
		want(do("POST", rules, e.admin, same, "Idempotency-Key", testenv.RandHex(8)), 409, "assignment_exists")
	})
	t.Run("R-LIM-011 a rule is found at its own place only: another repository, the project and the instance do not know its ID", func(t *testing.T) {
		want(do("POST", "/api/v1/projects/"+testenv.DefaultProject+"/repositories", e.admin,
			map[string]any{"key": "files-other", "class": "local", "format": "generic"}), 201, "")
		update := map[string]any{"who": reader, "profile": "standard", "overrides": map[string]any{}, "note": "moved"}
		for _, place := range []string{
			"/api/v1/projects/" + testenv.DefaultProject + "/repositories/files-other/limits/assignments/",
			"/api/v1/projects/" + testenv.DefaultProject + "/limits/assignments/",
			"/api/v1/limits/assignments/",
		} {
			want(do("GET", place+ruleID, e.admin, nil), 404, "")
			want(do("PUT", place+ruleID, e.admin, update, "If-Match", "*"), 404, "")
			want(do("DELETE", place+ruleID, e.admin, nil, "If-Match", "*"), 404, "")
		}
		a := do("GET", rules+"/"+ruleID, e.admin, nil)
		want(a, 200, "")
		if r := a.JSON(t); r["profile"] != "partners" || r["note"] != "nightly mirror" {
			t.Fatalf("the rule after the foreign calls: %s", a.Body)
		}
	})
	t.Run("R-LIM-031 a profile a rule names is not deleted", func(t *testing.T) {
		want(do("DELETE", profiles+"/partners", e.admin, nil), 409, "profile_in_use")
	})

	e.st.AwaitLimits(t)
	t.Run("R-LIM-035 the explanation names the steps, the rule, the effective figures and where a figure came from", func(t *testing.T) {
		a := do("GET", "/api/v1/limits/explain?subject=user/reader&repository="+testenv.DefaultProject+"/"+rFiles, e.admin, nil)
		want(a, 200, "")
		x := a.JSON(t)
		steps, _ := x["steps"].([]any)
		place, _ := x["place"].(map[string]any)
		rule, _ := x["rule"].(map[string]any)
		eff, _ := x["effective"].(map[string]any)
		sources, _ := x["figureSources"].(map[string]any)
		if len(steps) == 0 || place["kind"] != "repository" || rule["id"] != ruleID || rule["profile"] != "partners" ||
			eff["cachedBytesPerHour"] != float64(1000) || sources["cachedBytesPerHour"] != "override" || x["ceiling"] != nil ||
			x["administrator"] != false {
			t.Fatalf("%s", a.Body)
		}
		if last, _ := steps[len(steps)-1].(map[string]any); last["outcome"] != "matched" {
			t.Fatalf("the last step tried is not the one that matched: %s", a.Body)
		}
	})
	t.Run("R-LIM-035 the caller reads its own explanation, and only an administrator of the limits another's", func(t *testing.T) {
		a := do("GET", "/api/v1/users/me/limits?repository="+testenv.DefaultProject+"/"+rFiles, e.reader, nil)
		want(a, 200, "")
		if rule, _ := a.JSON(t)["rule"].(map[string]any); rule["id"] != ruleID {
			t.Fatalf("%s", a.Body)
		}
		want(do("GET", "/api/v1/limits/explain?subject=user/reader&repository="+testenv.DefaultProject+"/"+rFiles, e.reader, nil), 403, "")
	})
	t.Run("R-LIM-031 a profile no rule names any more is deleted", func(t *testing.T) {
		want(do("DELETE", rules+"/"+ruleID, e.admin, nil, "If-Match", "*"), 204, "")
		want(do("DELETE", profiles+"/partners", e.admin, nil), 204, "")
		want(do("GET", profiles+"/partners", e.admin, nil), 404, "")
	})
}
