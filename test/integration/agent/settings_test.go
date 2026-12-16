//go:build integration

package agent

import (
	"strings"
	"testing"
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

	t.Run("R-AGENT-001 the test lists the models of an unsaved endpoint with the key", func(t *testing.T) {
		e := e.at(t)
		a := e.do("POST", "/api/v1/settings/agent/test", e.admin, map[string]any{
			"endpointUrl": e.stub.URL(), "model": "stub-model", "apiKey": map[string]any{"value": key},
		})
		e.want(a, 200, "")
		res := a.JSON(t)
		if res["verdict"] != "accepted" || res["modelListed"] != true || e.stub.Listings() != 1 {
			t.Fatalf("%s", a.Body)
		}
		if auth := e.stub.Authorizations(); auth[len(auth)-1] != "Bearer "+key {
			t.Fatalf("the test sent Authorization %q", auth[len(auth)-1])
		}
		if strings.Contains(string(a.Body), key) {
			t.Fatal("the answer holds the key")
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

	t.Run("R-AGENT-001 the stored key goes to the endpoint and is not kept across a change of host", func(t *testing.T) {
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
		if !strings.Contains(string(a.Body), "secret_value_required") {
			t.Fatalf("%s", a.Body)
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
			// Only a caller the assistant is for learns where the questions go (R-AGENT-013): the endpoint's host by default.
			if service, named := got["service"]; named != c.allowed || (c.allowed && service != "127.0.0.1") {
				t.Fatalf("%s: %s", who, a.Body)
			}
		}
	})

	t.Run("R-AGENT-001 R-AGENT-013 the service's name is the host until an administrator names it, and the host again when cleared", func(t *testing.T) {
		e := e.at(t)
		status := func() any {
			return e.do("GET", "/api/v1/agent", "", nil, e.st.BrowserSession(e.bob).Headers()...).JSON(t)["service"]
		}
		a := e.patch(map[string]any{"serviceName": "Team model service"})
		e.want(a, 200, "")
		if a.JSON(t)["serviceName"] != "Team model service" || status() != "Team model service" {
			t.Fatalf("%s", a.Body)
		}
		e.want(e.patch(map[string]any{"serviceName": "two\nlines"}), 422, "validation_failed")
		a = e.patch(map[string]any{"serviceName": ""})
		e.want(a, 200, "")
		if a.JSON(t)["serviceName"] != "127.0.0.1" || status() != "127.0.0.1" {
			t.Fatalf("%s", a.Body)
		}
	})
}
