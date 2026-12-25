//go:build integration

package agent

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/agentstub"
)

// TestR_AGENT_001_TheModelEndpointIsAnInstanceSetting: the assistant is off until an endpoint and a model are set; the endpoint is
// https or http to loopback; the key is written, sealed, never returned and never logged; the test lists the stub's models before
// the setting is saved. One replica, JSON of a few hundred bytes.
func TestR_AGENT_001_TheModelEndpointIsAnInstanceSetting(t *testing.T) {
	e := newEnv(t)
	key := "stub-" + strings.Repeat("k", 28) // the endpoint's key, assembled at run time

	t.Run("R-AGENT-001 without an endpoint the assistant is off and a turn answers 409 agent_off", func(t *testing.T) {
		e := e.at(t)
		a := e.do("GET", "/api/v1/agent", "", nil, e.st.BrowserSession(e.bob).Headers()...)
		e.want(a, 200, "")
		if a.JSON(t)["available"] != false {
			t.Fatalf("%s", a.Body)
		}
		e.want(e.turn(e.bob, ask("hello")).Answer, 409, "agent_off")
		if e.stub.Calls() != 0 {
			t.Fatal("the stub was called")
		}
	})

	t.Run("R-AGENT-001 plain http to another host is refused 400 agent_endpoint_insecure, with a key or without", func(t *testing.T) {
		e := e.at(t)
		e.want(e.patch(map[string]any{"endpointUrl": "http://10.0.0.5:8000/v1", "model": "m"}), 400, "agent_endpoint_insecure")
		e.want(e.patch(map[string]any{"endpointUrl": "http://10.0.0.5:8000/v1", "model": "m", "apiKey": map[string]any{"value": key}}),
			400, "agent_endpoint_insecure")
	})

	t.Run("R-AGENT-001 R-UI-288 the test of an unsaved endpoint streams its stages, and its tool call reaches the model with the key", func(t *testing.T) {
		e := e.at(t)
		e.stub.Script(agentstub.Reply{Calls: []agentstub.Call{{ID: "c1", Name: "current_time", Arguments: "{}"}}})
		calls := e.stub.Calls()
		a := e.endpointTest(map[string]any{"endpointUrl": e.stub.URL(), "model": "stub-model", "apiKey": map[string]any{"value": key}})
		e.want(a.Answer, 200, "")
		var names []string
		for _, ev := range a.all("stage") {
			names = append(names, decode(t, ev)["name"].(string))
		}
		if got := strings.Join(names, " "); got != "address dns tcp tls http authentication models tool_call" ||
			!strings.Contains(a.last("start"), `"tool_call"`) {
			t.Fatalf("stages %q: %s", got, a.Body)
		}
		if done := decode(t, a.last("done")); done["passed"] != true || e.stub.Calls() != calls+1 {
			t.Fatalf("%s", a.Body)
		}
		if auth := e.stub.Authorizations(); auth[len(auth)-1] != "Bearer "+key {
			t.Fatalf("the tool call sent Authorization %q", auth[len(auth)-1])
		}
		if strings.Contains(string(a.Body), key) {
			t.Fatal("the answer holds the key")
		}
	})

	t.Run("R-AGENT-001 R-UI-288 plain http to another host fails the test's stage Address, and nothing is sent", func(t *testing.T) {
		e := e.at(t)
		before := len(e.stub.Authorizations())
		a := e.endpointTest(map[string]any{"endpointUrl": "http://10.0.0.5:8000/v1", "model": "m", "apiKey": map[string]any{"value": key}})
		e.want(a.Answer, 200, "")
		done := decode(t, a.last("done"))
		stages, _ := done["stages"].([]any)
		first, _ := stages[0].(map[string]any)
		if done["passed"] != false || first["name"] != "address" || first["reason"] != "agent_endpoint_insecure" ||
			len(a.all("stage")) != 1 || len(e.stub.Authorizations()) != before {
			t.Fatalf("%s", a.Body)
		}
	})

	t.Run("R-AGENT-001 http to loopback is saved; the key reads as set and is in no answer", func(t *testing.T) {
		e := e.at(t)
		a := e.patch(map[string]any{"endpointUrl": e.stub.URL(), "model": "stub-model", "apiKey": map[string]any{"value": key}})
		e.want(a, 200, "")
		got := a.JSON(t)
		if got["available"] != true || strings.Contains(string(a.Body), key) {
			t.Fatalf("%s", a.Body)
		}
		if k, _ := got["apiKey"].(map[string]any); k["set"] != true {
			t.Fatalf("apiKey = %v", got["apiKey"])
		}
		for _, path := range []string{"/api/v1/settings/agent", "/api/v1/agent"} {
			if a := e.do("GET", path, e.admin, nil); strings.Contains(string(a.Body), key) {
				t.Fatalf("%s holds the key", path)
			}
		}
		if n := e.st.Number("SELECT count(*) FROM agent_settings WHERE api_key LIKE '%' || $1 || '%'", key); n != 0 {
			t.Fatal("the key is stored in clear")
		}
		if n := e.st.Number("SELECT count(*) FROM audit_event WHERE action = 'settings.agent.changed' AND details::text NOT LIKE '%' || $1 || '%'", key); n != 1 {
			t.Fatalf("%d audit events without the key, want 1", n)
		}
		if strings.Contains(e.r.Logs.String(), key) {
			t.Fatal("a log line holds the key")
		}
	})

	t.Run("R-AGENT-001 the stored key goes to the endpoint and is not kept across a change of host or port", func(t *testing.T) {
		e := e.at(t)
		e.stub.Script()
		turn := e.turn(e.bob, ask("hello"))
		e.want(turn.Answer, 200, "")
		if auth := e.stub.Authorizations(); auth[len(auth)-1] != "Bearer "+key {
			t.Fatalf("the turn sent Authorization %q", auth[len(auth)-1])
		}
		e.want(e.patch(map[string]any{"endpointUrl": strings.Replace(e.stub.URL(), "127.0.0.1", "localhost", 1)}), 422, "validation_failed")
		a := e.do("POST", "/api/v1/settings/agent/test", e.admin, map[string]any{
			"endpointUrl": strings.Replace(e.stub.URL(), "127.0.0.1", "localhost", 1), "apiKey": map[string]any{"set": true},
		})
		e.want(a, 422, "validation_failed")
		if !strings.Contains(string(a.Body), `"reason":"value_needed"`) {
			t.Fatalf("%s", a.Body)
		}
		// Another port of the same host is another receiver: nothing reaches it.
		other := agentstub.New(t)
		a = e.do("POST", "/api/v1/settings/agent/test", e.admin, map[string]any{"endpointUrl": other.URL(), "apiKey": map[string]any{"set": true}})
		e.want(a, 422, "validation_failed")
		if !strings.Contains(string(a.Body), `"reason":"value_needed"`) || other.Calls()+other.Listings() != 0 {
			t.Fatalf("%d calls, %d listings: %s", other.Calls(), other.Listings(), a.Body)
		}
	})

	t.Run("R-AGENT-001 a session without settings:read reads no setting; every caller reads whether the assistant is on and for it", func(t *testing.T) {
		e := e.at(t)
		e.want(e.do("GET", "/api/v1/settings/agent", "", nil, e.st.BrowserSession(e.bob).Headers()...), 403, "")
		for who, c := range map[string]struct {
			token   string
			hdr     []string
			allowed bool
		}{
			"bob's session":             {hdr: e.st.BrowserSession(e.bob).Headers(), allowed: true},
			"a visitor":                 {},
			"the administrator's token": {token: e.admin},
		} {
			a := e.do("GET", "/api/v1/agent", c.token, nil, c.hdr...)
			got := a.JSON(t)
			if a.Status != 200 || got["available"] != true || got["allowed"] != c.allowed {
				t.Fatalf("%s: %d %s", who, a.Status, a.Body)
			}
			// The answer names nothing of the endpoint, to a caller the assistant is for neither (R-AGENT-013).
			if len(got) != 2 {
				t.Fatalf("%s: %s", who, a.Body)
			}
		}
	})
}
