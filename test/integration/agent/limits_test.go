//go:build integration

package agent

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/agent"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/agentstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_AGENT_009_AUsersLimits: a user's turns run one at a time on every replica (Q-AGENT-33), and a user's day has a budget of
// turns. One replica and a pool of the test's own, nine turns of a few hundred bytes.
func TestR_AGENT_009_AUsersLimits(t *testing.T) {
	e := newEnv(t)
	e.on(nil)

	// While a turn of bob runs on the replica web-1, held at the stub, a second replica's admission of bob (the turns' counters on a
	// pool of their own, which shares nothing with web-1 but PostgreSQL) and a second turn of bob on web-1 are refused 409
	// agent_turn_running before the model is called and count nothing; ada's turn passes. Once the held turn's done has arrived, the
	// second replica admits bob at once; a claim its replica never ends lapses.
	t.Run("R-AGENT-009 a user's turns run one at a time on every replica", func(t *testing.T) {
		e := e.at(t)
		ctx := context.Background()
		db, err := postgres.Open(ctx, e.st.DatabaseConfig(), "it-agent-2", "web", testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		other := agent.NewUsage(db)
		conn := agent.Connection{TurnsPerDay: 200, TokensPerDay: 2_000_000}
		refused := func(err error) bool {
			x, ok := errs.As(err)
			return ok && x.Code == errs.CodeAgentTurnRunning
		}

		hold := make(chan struct{})
		release := sync.OnceFunc(func() { close(hold) })
		t.Cleanup(release) // before the stub's: its Close waits for the held call
		e.stub.Script(agentstub.Reply{Text: "held", Hold: hold})
		calls := e.stub.Calls()
		// The held turn runs on a goroutine of its own, which must not stop a test: it sends the request itself and hands back the
		// status, or the error, to the subtest.
		first := make(chan heldTurn, 1)
		req := e.request(e.bob, ask("first"))
		go func() {
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				first <- heldTurn{err: err}
				return
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			first <- heldTurn{status: res.StatusCode, body: body, err: err}
		}()
		for deadline := time.Now().Add(10 * time.Second); e.stub.Calls() == calls; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the first turn never reached the model")
			}
		}

		if _, err := other.Admit(ctx, agent.Caller{ID: e.bob.ID}, time.Now(), conn); !refused(err) {
			t.Fatalf("the second replica admitted bob while his turn runs on web-1: %v", err)
		}
		e.want(e.turn(e.bob, ask("second")).Answer, 409, "agent_turn_running")
		if e.stub.Calls() != calls+1 {
			t.Fatal("a refused turn called the model")
		}
		e.want(e.turn(e.ada, ask("another user")).Answer, 200, "")
		if n := e.st.Number("SELECT turns FROM agent_usage WHERE principal_id = $1::uuid", e.bob.ID); n != 1 {
			t.Fatalf("bob's turns: %d, want 1: a refused turn counts nothing", n)
		}

		release()
		if a := <-first; a.err != nil || a.status != 200 || !strings.Contains(string(a.body), "event: done") {
			t.Fatalf("the held turn: %d %v %s", a.status, a.err, a.body)
		}
		claim, err := other.Admit(ctx, agent.Caller{ID: e.bob.ID}, time.Now(), conn)
		if err != nil {
			t.Fatalf("after done the second replica refuses bob: %v", err)
		}

		// The replica that took this claim dies with it: the claim lapses at its time, the database's.
		e.st.Exec("UPDATE agent_turn SET until = now() - interval '1 second' WHERE principal_id = $1::uuid", e.bob.ID)
		e.want(e.turn(e.bob, ask("after a replica died")).Answer, 200, "")
		if err := other.Release(ctx, e.bob.ID, claim); err != nil {
			t.Fatal(err)
		}
		if n := e.st.Number("SELECT count(*) FROM agent_turn"); n != 0 {
			t.Fatalf("%d claims left after every turn ended", n)
		}
	})

	// With turnsPerDay 2 the third turn of a user answers 429 agent_limit_reached with Retry-After at the next UTC midnight, before
	// the model is called, and another user's turn passes; the counters are a row per user and day.
	t.Run("R-AGENT-009 the daily limit is per user", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec("DELETE FROM agent_usage")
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
		if n := e.st.Number("SELECT prompt_tokens + completion_tokens FROM agent_usage WHERE principal_id = $1::uuid", e.bob.ID); n <= 0 {
			t.Fatalf("bob's tokens: %d", n)
		}
		if strings.Contains(e.r.Metrics(t), `quader_agent_turns_total{outcome="limited"} 1`) == false {
			t.Fatal("the refused turn is not counted as limited")
		}
	})
}

// heldTurn is the answer of a turn sent on a goroutine of its own.
type heldTurn struct {
	status int
	body   []byte
	err    error
}
