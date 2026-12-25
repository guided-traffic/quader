package v1

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/agent"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// What each caller used of the assistant (agent.md R-AGENT-009, Q-API-592): the sums of a period per user and for the anonymous callers
// together, read with usage:read (Q-AUTHZ-454). A period holds one row per caller who took a turn in it, a few thousand at most, so the
// rows are summed in PostgreSQL, sorted here and paged by the place of the last row.

var agentUsageList = ListSpec{
	Filters: []string{"period", "from", "to"},
	// The callers who cost the most first.
	Sorts: []string{
		"-promptTokens", "promptTokens", "-completionTokens", "completionTokens", "-turns", "turns", "-toolCalls", "toolCalls",
		"-lastUsedAt", "lastUsedAt", "name", "-name",
	},
}

// agentPeriodDays is a period by name: the days back from today, today included; 0 for a name that is no period.
func agentPeriodDays(period string) int {
	switch period {
	case "today":
		return 1
	case "7d":
		return 7
	case "30d":
		return 30
	case "90d":
		return 90
	}
	return 0
}

// ListAgentUsage implements GET /api/v1/agent/usage.
func (s *Server) ListAgentUsage(w http.ResponseWriter, r *http.Request, _ gen.ListAgentUsageParams) {
	q, err := ParseList(r, agentUsageList, s.o.API.Paging)
	var from, to string
	if err == nil {
		from, to, err = agentPeriod(q, time.Now())
	}
	if err == nil && s.o.Agent.Usage == nil {
		err = unavailable("The assistant's usage")
	}
	var rows []agent.UsageRow
	if err == nil {
		rows, err = s.o.Agent.Usage.Sums(r.Context(), from, to)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	var sums gen.AgentUsageSums
	for _, u := range rows {
		sums.Turns += u.Turns
		sums.PromptTokens += u.PromptTokens
		sums.CompletionTokens += u.CompletionTokens
		sums.ToolCalls += u.ToolCalls
	}
	page, ok := agentUsagePage(q, rows)
	if !ok {
		httpserver.Problem(w, r, invalidCursor())
		return
	}
	out := gen.AgentUsageList{
		From: agentDate(from), To: agentDate(to), Sums: sums, Items: make([]gen.AgentUsageRow, 0, len(page.Items)),
		NextCursor: page.NextCursor,
	}
	for _, u := range page.Items {
		out.Items = append(out.Items, agentUsageRep(u))
	}
	if page.NextCursor != nil {
		w.Header().Set("Link", "<"+nextURL(r, *page.NextCursor)+`>; rel="next"`)
	}
	writeJSON(w, r, http.StatusOK, out)
}

// agentUsagePage sorts a period's rows as the query asks and cuts the page after the cursor's row; false for a cursor no page wrote.
func agentUsagePage(q ListQuery, rows []agent.UsageRow) (Page[agent.UsageRow], bool) {
	less := agentUsageOrder(q.Sort, q.Desc)
	slices.SortFunc(rows, less)
	if q.After != nil {
		after, ok := agentUsageAfter(q.After)
		if !ok {
			return Page[agent.UsageRow]{}, false
		}
		at := slices.IndexFunc(rows, func(u agent.UsageRow) bool { return less(u, after) > 0 })
		if at < 0 {
			at = len(rows)
		}
		rows = rows[at:]
	}
	return NewPage(q, rows, agentUsageKey), true
}

// agentPeriod is the period of a request: a named one, or from and to; both is refused, as are from or to alone and to before from.
func agentPeriod(q ListQuery, now time.Time) (from, to string, err error) {
	period, f, t := q.First("period"), q.First("from"), q.First("to")
	switch {
	case period != "" && (f != "" || t != ""):
		return "", "", refusedParam(errs.InvalidValue("period", errs.ReasonExactlyOne, "names a period of its own; give it, or from and to"))
	case f != "" || t != "":
		ft, ferr := time.Parse(time.DateOnly, f)
		tt, terr := time.Parse(time.DateOnly, t)
		switch {
		case f == "" || t == "":
			return "", "", refusedParam(errs.InvalidValue("from", errs.ReasonNeedsOther, "from and to come together"))
		case ferr != nil:
			return "", "", unreadParam("from", errs.ReasonTime, "is a date, YYYY-MM-DD")
		case terr != nil:
			return "", "", unreadParam("to", errs.ReasonTime, "is a date, YYYY-MM-DD")
		case tt.Before(ft):
			return "", "", refusedParam(errs.InvalidValue("to", errs.ReasonOrder, "is not before from"))
		}
		return f, t, nil
	}
	if period == "" {
		period = "today"
	}
	days := agentPeriodDays(period)
	if days == 0 {
		return "", "", refusedParam(errs.NotOneOf("period", "today", "7d", "30d", "90d"))
	}
	return agent.RetentionStart(now, days), agent.Day(now), nil
}

// agentUsageOrder compares two rows by the sort field, the principal's ID the tie-breaker, in the direction asked.
func agentUsageOrder(field string, desc bool) func(a, b agent.UsageRow) int {
	return func(a, b agent.UsageRow) int {
		var c int
		switch field {
		case "name":
			c = cmp.Compare(orderByShown(a.DisplayName, a.Name), orderByShown(b.DisplayName, b.Name))
		case "turns":
			c = cmp.Compare(a.Turns, b.Turns)
		case "completionTokens":
			c = cmp.Compare(a.CompletionTokens, b.CompletionTokens)
		case "toolCalls":
			c = cmp.Compare(a.ToolCalls, b.ToolCalls)
		case "lastUsedAt":
			c = a.LastUsedAt.Compare(b.LastUsedAt)
		default:
			c = cmp.Compare(a.PromptTokens, b.PromptTokens)
		}
		if c == 0 {
			c = cmp.Compare(a.PrincipalID, b.PrincipalID)
		}
		if desc {
			return -c
		}
		return c
	}
}

// agentUsageKey is the place of a row in the cursor: every field the order may compare, so that one key serves every sort.
func agentUsageKey(u agent.UsageRow) []string {
	return []string{
		u.PrincipalID, u.Name, u.DisplayName, strconv.FormatInt(u.Turns, 10), strconv.FormatInt(u.PromptTokens, 10),
		strconv.FormatInt(u.CompletionTokens, 10), strconv.FormatInt(u.ToolCalls, 10), strconv.FormatInt(u.LastUsedAt.UnixNano(), 10),
	}
}

// agentUsageAfter reads the row of a cursor's key; false for a key no page wrote.
func agentUsageAfter(key []string) (agent.UsageRow, bool) {
	if len(key) != 8 {
		return agent.UsageRow{}, false
	}
	var n [5]int64
	for i := range n {
		v, err := strconv.ParseInt(key[3+i], 10, 64)
		if err != nil {
			return agent.UsageRow{}, false
		}
		n[i] = v
	}
	return agent.UsageRow{
		PrincipalID: key[0], Name: key[1], DisplayName: key[2], Turns: n[0], PromptTokens: n[1], CompletionTokens: n[2], ToolCalls: n[3],
		LastUsedAt: time.Unix(0, n[4]).UTC(),
	}, true
}

func agentUsageRep(u agent.UsageRow) gen.AgentUsageRow {
	out := gen.AgentUsageRow{
		Kind: gen.AgentUsageRowKind(u.Kind), Turns: u.Turns, PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens,
		ToolCalls: u.ToolCalls, LastUsedAt: u.LastUsedAt,
	}
	if u.Kind != "anonymous" {
		ref, name := u.Kind+":"+u.Name, u.Name
		out.Ref, out.Name = &ref, &name
		if u.DisplayName != "" {
			d := u.DisplayName
			out.DisplayName = &d
		}
	}
	return out
}

func agentDate(day string) openapi_types.Date {
	t, _ := time.Parse(time.DateOnly, day)
	return openapi_types.Date{Time: t}
}
