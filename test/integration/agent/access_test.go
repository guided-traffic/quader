//go:build integration

package agent

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/agentstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// publicRepo is a repository whose project and artifacts are public, which a visitor reads.
const publicRepo = "npm-open"

// TestR_AGENT_001_R_AGENT_002_R_AGENT_009_WhoUsesTheAssistantAndWhatEachUsed: the switch and the lists of who may use the assistant,
// checked at the admission before the model is called (R-AGENT-001); the anonymous visitors' turn with anonymous rights (R-AGENT-002);
// each caller's prompt and completion tokens, read by an administrator (R-AGENT-009). One replica of the role web on the stack's
// Valkey, which counts the visitors' bucket per address; one of the role api for the usage read; each turn moves a few kilobytes to
// the stub.
func TestR_AGENT_001_R_AGENT_002_R_AGENT_009_WhoUsesTheAssistantAndWhatEachUsed(t *testing.T) {
	e := newEnvOn(t, true)
	carl := e.st.User("carl", "helpers")
	e.st.Repository(publicRepo, "local", "npm", `{}`)
	e.want(e.do("PUT", "/api/v1/projects/"+testenv.DefaultProject+"/visibility", e.admin, map[string]any{"level": "public"}, "If-Match", "*"), 200, "")
	e.want(e.do("PATCH", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+publicRepo, e.admin,
		map[string]any{"visibility": map[string]any{"artifacts": "public"}}, "If-Match", "*", "Content-Type", "application/merge-patch+json"), 200, "")
	testenv.WaitFor(t, "a visitor reads the public repository", 20*time.Second, func() bool {
		return e.do("GET", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+publicRepo, "", nil).Status == http.StatusOK
	})
	e.on(nil)

	// A user on the deny list, or a member of a group on it, is refused 403 agent_not_allowed before the model is called and counts
	// nothing; the status the panel reads says so; another user passes.
	t.Run("R-AGENT-001 a user the deny list names is refused 403 agent_not_allowed and counts nothing", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec("DELETE FROM agent_usage")
		e.want(e.patch(map[string]any{"access": map[string]any{"deny": []string{"user:bob", "group:helpers"}}}), 200, "")
		calls := e.stub.Calls()
		e.want(e.turn(e.bob, ask("hello")).Answer, 403, "agent_not_allowed")
		e.want(e.turn(carl, ask("hello")).Answer, 403, "agent_not_allowed")
		if e.stub.Calls() != calls {
			t.Fatal("a refused turn called the model")
		}
		if n := e.st.Number("SELECT count(*) FROM agent_usage"); n != 0 {
			t.Fatalf("%d usage rows after refused turns, want 0", n)
		}
		if a := e.do("GET", "/api/v1/agent", "", nil, e.st.BrowserSession(e.bob).Headers()...); a.JSON(t)["allowed"] != false {
			t.Fatalf("bob's status: %s", a.Body)
		}
		e.want(e.turn(e.ada, ask("hello")).Answer, 200, "")
	})

	// With the switch of the signed-in users off, a member of a group on the allow list passes and a user on no list is refused; the
	// setting answers the lists by their names.
	t.Run("R-AGENT-001 with the switch off a member of a group on the allow list passes", func(t *testing.T) {
		e := e.at(t)
		a := e.patch(map[string]any{"access": map[string]any{"signedIn": false, "deny": []string{}, "allow": []string{"group:helpers"}}})
		e.want(a, 200, "")
		if !strings.Contains(string(a.Body), `"ref":"group:helpers"`) {
			t.Fatalf("the allow list is not answered by its name: %s", a.Body)
		}
		e.want(e.turn(carl, ask("hello")).Answer, 200, "")
		e.want(e.turn(e.bob, ask("hello")).Answer, 403, "agent_not_allowed")
		e.want(e.patch(map[string]any{"access": map[string]any{"allow": []string{"user:nobody"}}}), 422, "validation_failed")
		e.want(e.patch(map[string]any{"access": map[string]any{"signedIn": true, "allow": []string{}}}), 200, "")
	})

	// A visitor is refused while the anonymous switch is off; with it on, the visitor's read tool answers what the API answers a
	// visitor: the public repository, and the 401 of the one of a project the visitor does not see. The turn counts in the one row of
	// the anonymous visitors.
	t.Run("R-AGENT-002 a visitor's turn reads what is public and nothing else, and only with the anonymous switch on", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec("DELETE FROM agent_usage")
		e.want(e.do("POST", "/api/v1/agent/turns", "", ask("hello")), 403, "agent_not_allowed")
		e.want(e.patch(map[string]any{"access": map[string]any{"anonymous": true}}), 200, "")
		if a := e.do("GET", "/api/v1/agent", "", nil); a.JSON(t)["allowed"] != true {
			t.Fatalf("a visitor's status: %s", a.Body)
		}
		read := func(id, project, repo string) agentstub.Call {
			return agentstub.Call{ID: id, Name: "api_read", Arguments: `{"operation":"getRepository","params":{"projectKey":"` + project + `","repoKey":"` + repo + `"}}`}
		}
		e.stub.Script(
			agentstub.Reply{Calls: []agentstub.Call{read("p1", testenv.DefaultProject, publicRepo), read("p2", "vault", "npm-private")}},
			agentstub.Reply{Text: "One is public.", Usage: &agentstub.Usage{Prompt: 40, Completion: 4}},
		)
		before := len(e.stub.Bodies())
		a := e.do("POST", "/api/v1/agent/turns", "", ask("which repositories can I see?"))
		e.want(a, 200, "")
		bodies := e.stub.Bodies()[before:]
		if len(bodies) != 2 {
			t.Fatalf("%d calls, want 2", len(bodies))
		}
		second := string(bodies[1])
		if !strings.Contains(second, `HTTP 200`) || !strings.Contains(second, publicRepo) || !strings.Contains(second, `HTTP 401`) ||
			strings.Contains(second, `\"key\":\"npm-private\"`) {
			t.Fatalf("the visitor's reads are not the API's answers to a visitor: %s", second)
		}
		if !strings.Contains(string(bodies[0]), "not signed in") {
			t.Fatal("the visitor's turn has not the visitors' system prompt")
		}
		if n := e.st.Number("SELECT turns FROM agent_usage WHERE principal_id = '00000000-0000-0000-0000-000000000001'::uuid"); n != 1 {
			t.Fatalf("the anonymous row counts %d turns, want 1", n)
		}

		// The visitors' shared day: a turn the endpoint charges 1,000 tokens spends a budget of 1,000, and the next visitor is refused
		// 429 agent_limit_reached until the next UTC midnight, before the model is called and without a count.
		e.want(e.patch(map[string]any{"limits": map[string]any{"anonymous": map[string]any{"tokensPerDay": 1000, "turnsPerHour": 3600}}}), 200, "")
		e.st.Exec("DELETE FROM agent_usage")
		e.stub.Script(agentstub.Reply{Text: "Spent.", Usage: &agentstub.Usage{Prompt: 1000, Completion: 0}})
		e.want(e.do("POST", "/api/v1/agent/turns", "", ask("spend the day")), 200, "")
		now, calls := time.Now().UTC(), e.stub.Calls()
		e.refused(calls, e.do("POST", "/api/v1/agent/turns", "", ask("one more")), time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC).Sub(now), 1)

		// The address's bucket, counted by the cluster limiter in the stack's own Valkey keyspace: with 4 questions per hour, two of
		// them taken by the turns above (the day's refusal gave its turn back), the address is answered twice more and then refused 429 agent_limit_reached, before the
		// model is called and without a count. The cluster limiter counts in a sliding window of an hour, so the Retry-After of a full
		// window is the rest of the current one and a quarter of the next (the four turns, as the previous window, have to fall to three):
		// up to an hour and a quarter when the refusal comes early in a window.
		e.want(e.patch(map[string]any{"limits": map[string]any{"anonymous": map[string]any{"tokensPerDay": 200000, "turnsPerHour": 4}}}), 200, "")
		e.st.Exec("DELETE FROM agent_usage")
		series := `quader_ratelimit_decisions_total{limiter="agent.anonymous_turns",mode="cluster",outcome="refused"}`
		refusedBefore := max(0, testenv.MetricValue(e.r.Metrics(t), series))
		var last testenv.Answer
		answered := 0
		for range 5 {
			if calls, last = e.stub.Calls(), e.do("POST", "/api/v1/agent/turns", "", ask("again")); last.Status != http.StatusOK {
				break
			}
			answered++
		}
		if answered != 2 {
			t.Fatalf("the address was answered %d times before its refusal, want 2", answered)
		}
		e.refused(calls, last, time.Hour+time.Hour/4, int64(answered))
		if got := testenv.MetricValue(e.r.Metrics(t), series); got != refusedBefore+1 {
			t.Fatalf("the cluster limiter refused %v times, want %v: the refusal did not come from Valkey", got, refusedBefore+1)
		}
		e.want(e.patch(map[string]any{"limits": map[string]any{"anonymous": map[string]any{"turnsPerHour": 20}}}), 200, "")
		e.want(e.patch(map[string]any{"access": map[string]any{"anonymous": false}}), 200, "")
		e.want(e.do("POST", "/api/v1/agent/turns", "", ask("hello")), 403, "agent_not_allowed")
	})

	// An administrator reads each caller's turns and tokens in and out of a period, on the role api as on web; the visitors are one
	// row; a session without usage:read reads nothing.
	t.Run("R-AGENT-009 the usage read shows each caller's tokens in and out", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec("DELETE FROM agent_usage")
		e.stub.Script(agentstub.Reply{Text: "Counted.", Usage: &agentstub.Usage{Prompt: 300, Completion: 20}})
		e.want(e.turn(e.bob, ask("count me")).Answer, 200, "")
		e.st.Exec(`INSERT INTO agent_usage (principal_id, day, turns, prompt_tokens, completion_tokens, tool_calls, last_used_at)
			VALUES ('00000000-0000-0000-0000-000000000001'::uuid, (now() AT TIME ZONE 'UTC')::date, 2, 70, 7, 1, now())`)
		api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-1", Role: "api"})
		for _, r := range []*testenv.Replica{e.r, api} {
			a := e.st.Do(r, "GET", "/api/v1/agent/usage?period=7d&sort=-promptTokens", e.admin, nil)
			e.want(a, 200, "")
			var got struct {
				Sums  map[string]int64 `json:"sums"`
				Items []struct {
					Kind             string `json:"kind"`
					Ref              string `json:"ref"`
					Turns            int64  `json:"turns"`
					PromptTokens     int64  `json:"promptTokens"`
					CompletionTokens int64  `json:"completionTokens"`
				} `json:"items"`
			}
			if err := json.Unmarshal(a.Body, &got); err != nil {
				t.Fatal(err)
			}
			if len(got.Items) != 2 || got.Items[0].Ref != "user:bob" || got.Items[0].PromptTokens != 300 || got.Items[0].CompletionTokens != 20 ||
				got.Items[0].Turns != 1 || got.Items[1].Kind != "anonymous" || got.Items[1].PromptTokens != 70 || got.Items[1].CompletionTokens != 7 ||
				got.Sums["promptTokens"] != 370 || got.Sums["completionTokens"] != 27 || got.Sums["turns"] != 3 {
				t.Fatalf("%s: %s", r.Name, a.Body)
			}
		}
		e.want(e.do("GET", "/api/v1/agent/usage", "", nil, e.st.BrowserSession(e.bob).Headers()...), 403, "")
		e.want(e.do("GET", "/api/v1/agent/usage?period=7d&from=2026-01-01&to=2026-01-02", e.admin, nil), 422, "")
	})
}

// refused checks a visitor's turn the admission refused: 429 agent_limit_reached with a Retry-After within bound, no call of the model
// beyond the calls before it, and the visitors' row still at turns.
func (e *env) refused(calls int, a testenv.Answer, bound time.Duration, turns int64) {
	e.t.Helper()
	e.want(a, 429, "agent_limit_reached")
	retry, err := strconv.Atoi(a.Header.Get("Retry-After"))
	if err != nil || retry <= 0 || time.Duration(retry)*time.Second > bound+time.Minute {
		e.t.Fatalf("Retry-After %q, want within %s", a.Header.Get("Retry-After"), bound)
	}
	if e.stub.Calls() != calls {
		e.t.Fatal("a refused turn called the model")
	}
	if n := e.st.Number("SELECT coalesce(sum(turns), 0) FROM agent_usage WHERE principal_id = '00000000-0000-0000-0000-000000000001'::uuid"); n != turns {
		e.t.Fatalf("the visitors' row counts %d turns after the refusal, want %d", n, turns)
	}
}
