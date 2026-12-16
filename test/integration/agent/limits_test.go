//go:build integration

package agent

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestR_AGENT_009_TheDailyLimitIsPerUser: with turnsPerDay 2 the third turn of a user answers 429 agent_limit_reached with
// Retry-After at the next UTC midnight, before the model is called, and another user's turn passes; the counters are a row per user
// and day. One replica, four turns of a few hundred bytes.
func TestR_AGENT_009_TheDailyLimitIsPerUser(t *testing.T) {
	e := newEnv(t)
	e.on(map[string]any{"limits": map[string]any{"turnsPerDay": 2}})

	for i := range 2 {
		e.want(e.turn(e.bob, ask("turn "+strconv.Itoa(i))).Answer, 200, "")
	}
	calls := e.stub.Calls()
	third := e.turn(e.bob, ask("turn 3"))
	e.want(third.Answer, 429, "agent_limit_reached")
	retry, err := strconv.Atoi(third.Header.Get("Retry-After"))
	now := time.Now().UTC()
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	if err != nil || retry <= 0 || time.Duration(retry)*time.Second > midnight.Sub(now)+time.Minute {
		t.Fatalf("Retry-After %q", third.Header.Get("Retry-After"))
	}
	if e.stub.Calls() != calls {
		t.Fatal("a refused turn called the model")
	}
	e.want(e.turn(e.ada, ask("another user")).Answer, 200, "")
	if n := e.st.Number("SELECT turns FROM agent_usage WHERE principal_id = $1::uuid AND day = (now() AT TIME ZONE 'UTC')::date", e.bob.ID); n != 2 {
		t.Fatalf("bob's turns: %d", n)
	}
	if n := e.st.Number("SELECT tokens FROM agent_usage WHERE principal_id = $1::uuid", e.bob.ID); n <= 0 {
		t.Fatalf("bob's tokens: %d", n)
	}
	if strings.Contains(e.r.Metrics(t), `quader_agent_turns_total{outcome="limited"} 1`) == false {
		t.Fatal("the refused turn is not counted as limited")
	}
}
