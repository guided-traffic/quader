package v1

import (
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/agent"
)

// The usage read's period and its order without PostgreSQL (R-AGENT-009): milliseconds, a handful of rows. The sums in PostgreSQL are
// the integration area agent's.

func TestR_AGENT_009_TheUsagePeriodIsNamedOrFromTo(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	for query, want := range map[string][2]string{
		"":                                {"2026-12-16", "2026-12-16"},
		"period=today":                    {"2026-12-16", "2026-12-16"},
		"period=7d":                       {"2026-12-10", "2026-12-16"},
		"period=90d":                      {"2026-09-18", "2026-12-16"},
		"from=2026-11-01&to=2026-11-30":   {"2026-11-01", "2026-11-30"},
		"from=2026-11-01&to=2026-11-01":   {"2026-11-01", "2026-11-01"},
		"period=7d&from=2026-11-01":       {},
		"from=2026-11-01":                 {},
		"from=2026-11-30&to=2026-11-01":   {},
		"from=2026-11-31&to=2026-12-01":   {},
		"period=week":                     {},
		"from=yesterday&to=2026-12-01":    {},
		"from=2026-12-01&to=2026-12-01Z0": {},
	} {
		q, err := ParseList(httptest.NewRequest("GET", "/api/v1/agent/usage?"+query, nil), agentUsageList, apiCfg())
		if err != nil {
			t.Fatalf("%q: %v", query, err)
		}
		from, to, err := agentPeriod(q, now)
		if want == [2]string{} {
			if err == nil {
				t.Errorf("%q: period %s to %s, want a 400", query, from, to)
			}
			continue
		}
		if err != nil || from != want[0] || to != want[1] {
			t.Errorf("%q: %s to %s (%v), want %s to %s", query, from, to, err, want[0], want[1])
		}
	}
}

func TestR_AGENT_009_TheUsagePagesWalkEveryCallerOnceInEverySort(t *testing.T) {
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	rows := []agent.UsageRow{
		{PrincipalID: "a", Kind: "user", Name: "ada", DisplayName: "Zora", PromptTokens: 500, CompletionTokens: 50, Turns: 3, LastUsedAt: at},
		{PrincipalID: "b", Kind: "user", Name: "bob", PromptTokens: 500, CompletionTokens: 10, Turns: 1, LastUsedAt: at.Add(time.Hour)},
		{PrincipalID: "c", Kind: "anonymous", PromptTokens: 900, CompletionTokens: 90, Turns: 7, LastUsedAt: at.Add(-time.Hour)},
		{PrincipalID: "d", Kind: "user", Name: "dan", PromptTokens: 20, CompletionTokens: 2, Turns: 1, LastUsedAt: at},
	}
	for _, sort := range agentUsageList.Sorts {
		for _, dir := range []string{"", "-"} {
			var seen []string
			cursor := ""
			for range len(rows) + 1 {
				query := "sort=" + dir + sort + "&limit=1"
				if cursor != "" {
					query += "&cursor=" + cursor
				}
				q, err := ParseList(httptest.NewRequest("GET", "/api/v1/agent/usage?"+query, nil), agentUsageList, apiCfg())
				if err != nil {
					t.Fatal(err)
				}
				page, ok := agentUsagePage(q, slices.Clone(rows))
				if !ok {
					t.Fatalf("%s%s: the cursor does not read back", dir, sort)
				}
				for _, u := range page.Items {
					seen = append(seen, u.PrincipalID)
				}
				if page.NextCursor == nil {
					break
				}
				cursor = *page.NextCursor
			}
			// The names are the ones the list shows, Zora's (ada) last (Q-UI-2608); the visitors have none.
			if want := []string{"c", "b", "d", "a"}; sort == "name" && dir == "" && !slices.Equal(seen, want) {
				t.Errorf("by name: %v, want %v", seen, want)
			}
			slices.Sort(seen)
			if !slices.Equal(seen, []string{"a", "b", "c", "d"}) {
				t.Errorf("sort %s%s walked %v", dir, sort, seen)
			}
		}
	}
}
