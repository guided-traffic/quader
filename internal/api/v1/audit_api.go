package v1

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
)

// The audit operations of R-OPS-017: query, read one event and export. The
// store reads PostgreSQL in short keyset pages and holds no transaction between
// them; the permission is audit:read, declared in the document and enforced by
// the authorization step before any handler here runs. Every read leaves an
// event: the export audit.exported, a list or one event audit.read once per
// principal and query in a window (recordRead).

// auditFilters are the filter parameters shared by the query and the export.
func auditFilters() []string {
	return []string{"action", "category", "outcome", "actor", "token", "address", "repository", "resourceType", "resourceId", "traceId"}
}

// exportBatch is the number of events one export query reads.
const exportBatch = 1000

func (s *Server) auditStore() (*audit.Store, error) {
	if s.o.AuditStore == nil {
		return nil, unavailable("The audit trail")
	}
	return s.o.AuditStore, nil
}

type auditActorView struct {
	Type       string  `json:"type"`
	ID         *string `json:"id"`
	Name       *string `json:"name"`
	TokenID    *string `json:"tokenId"`
	AuthMethod *string `json:"authMethod"`
	// CI is the pipeline run of a CI token's event (Q-AUTHZ-447), absent for every other actor.
	CI *audit.CIJob `json:"ci,omitempty"`
}

type auditSourceView struct {
	IP        *string `json:"ip"`
	UserAgent *string `json:"userAgent"`
}

type auditResourceView struct {
	Type *string `json:"type"`
	ID   *string `json:"id"`
	Name *string `json:"name"`
}

// auditEventView is the representation of R-OPS-017: every member is present,
// "no value" is null.
type auditEventView struct {
	ID         string            `json:"id"`
	OccurredAt time.Time         `json:"occurredAt"`
	Action     string            `json:"action"`
	Category   string            `json:"category"`
	Outcome    string            `json:"outcome"`
	Actor      auditActorView    `json:"actor"`
	Source     auditSourceView   `json:"source"`
	TraceID    *string           `json:"traceId"`
	Replica    *string           `json:"replica"`
	Endpoint   *string           `json:"endpoint"`
	Resource   auditResourceView `json:"resource"`
	Repository *string           `json:"repository"`
	Path       *string           `json:"path"`
	Reason     *string           `json:"reason"`
	Details    json.RawMessage   `json:"details"`
}

func nz(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toAuditEvent(e audit.Entry) auditEventView {
	details := e.Details
	if len(bytes.TrimSpace(details)) == 0 {
		details = json.RawMessage(`{}`)
	}
	return auditEventView{
		ID: e.ID, OccurredAt: e.OccurredAt.UTC(), Action: e.Action, Category: e.Category, Outcome: string(e.Outcome),
		Actor:    auditActorView{Type: e.Actor.Kind, ID: nz(e.Actor.ID), Name: nz(e.Actor.Name), TokenID: nz(e.Actor.TokenID), AuthMethod: nz(e.Actor.AuthMethod), CI: e.Actor.CI},
		Source:   auditSourceView{IP: nz(e.Source.ClientAddr), UserAgent: nz(e.Source.UserAgent)},
		TraceID:  nz(e.Source.TraceID),
		Replica:  nz(e.Replica),
		Endpoint: nz(e.Endpoint),
		Resource: auditResourceView{Type: nz(e.Resource.Kind), ID: nz(e.Resource.ID), Name: nz(e.Resource.Name)},
		// Repository, Path and Reason are columns of their own.
		Repository: nz(e.Repository), Path: nz(e.Path), Reason: nz(e.Reason),
		Details: details,
	}
}

// onceEach returns the single value of every named query parameter, or 400 when a parameter that takes one value is repeated or its
// value is not what a list's filter may hold ([edge.CheckFilter]): the export and the timeline read the log's filters without ParseList.
func onceEach(vals url.Values, names ...string) (map[string]string, error) {
	out := map[string]string{}
	for _, n := range names {
		v := vals[n]
		if len(v) > 1 {
			return nil, edge.RepeatedParam(n)
		}
		if len(v) == 1 {
			if err := edge.CheckFilter(n, v[0]); err != nil {
				return nil, err
			}
			out[n] = v[0]
		}
	}
	return out, nil
}

// auditFilter builds the store filter from the parsed query parameters and
// validates the closed sets.
func auditFilter(p map[string]string) (audit.Filter, error) {
	f := audit.Filter{
		Action: p["action"], Category: p["category"], Outcome: audit.Outcome(p["outcome"]), Actor: p["actor"], Token: p["token"],
		Address: p["address"], Repository: p["repository"], ResourceType: p["resourceType"], ResourceID: p["resourceId"],
		TraceID: p["traceId"],
	}
	if f.Category != "" {
		known := false
		for _, c := range audit.Categories() {
			known = known || string(c) == f.Category
		}
		if !known {
			return f, refusedParam(errs.NotOneOf("category", audit.Categories()...))
		}
	}
	switch f.Outcome {
	case "", audit.Success, audit.Failure, audit.Denied, audit.Warning:
	default:
		return f, refusedParam(errs.NotOneOf("outcome", audit.Success, audit.Failure, audit.Denied, audit.Warning))
	}
	if err := audit.CheckSearch(f); err != nil {
		return f, err
	}
	for _, t := range []struct {
		name string
		dst  *time.Time
	}{{"from", &f.From}, {"to", &f.To}} {
		v, ok := p[t.name]
		if !ok {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			return f, errs.E(errs.Invalid, errs.CodeInvalidAuditRange, "The query parameter \""+t.name+"\" must be an RFC 3339 time.")
		}
		*t.dst = at.UTC()
	}
	return f, nil
}

// ListAuditEvents implements GET /api/v1/audit/events (R-OPS-017): newest
// first over (occurredAt, id). The page size follows the audit limits, not the
// general ones: default 100, at most 1000.
func (s *Server) ListAuditEvents(w http.ResponseWriter, r *http.Request, _ gen.ListAuditEventsParams) {
	store, err := s.auditStore()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	cfg := s.o.API.Config
	cfg.PageSizeDefault, cfg.PageSizeMax = audit.DefaultLimit, audit.MaxLimit
	lq, err := ParseList(r, ListSpec{Filters: append([]string{"from", "to"}, auditFilters()...)}, cfg)
	var params map[string]string
	if err == nil {
		params, err = onceEach(r.URL.Query(), append([]string{"from", "to"}, auditFilters()...)...)
	}
	var filter audit.Filter
	if err == nil {
		filter, err = auditFilter(params)
	}
	var after *audit.Cursor
	if err == nil && lq.After != nil {
		after, err = auditCursor(lq.After)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	res, err := store.Query(r.Context(), filter, audit.Page{Limit: lq.Limit, After: after})
	if err == nil {
		err = s.recordRead(r, listRead(audit.ReadEvents, filter, params))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page := Page[auditEventView]{Items: make([]auditEventView, 0, len(res.Items))}
	for _, e := range res.Items {
		page.Items = append(page.Items, toAuditEvent(e))
	}
	if res.Next != nil {
		c := lq.EncodeCursor([]string{res.Next.OccurredAt.UTC().Format(time.RFC3339Nano), res.Next.ID})
		page.NextCursor = &c
	}
	WritePage(w, r, page)
}

// auditCursor reads the keyset position out of a cursor's key.
func auditCursor(key []string) (*audit.Cursor, error) {
	if len(key) != 2 {
		return nil, invalidCursor()
	}
	at, err := time.Parse(time.RFC3339Nano, key[0])
	if err != nil {
		return nil, invalidCursor()
	}
	return &audit.Cursor{OccurredAt: at, ID: key[1]}, nil
}

// GetAuditEvent implements GET /api/v1/audit/events/{id}.
func (s *Server) GetAuditEvent(w http.ResponseWriter, r *http.Request, id string) {
	store, err := s.auditStore()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	e, err := store.Get(r.Context(), id)
	if err == nil {
		err = s.recordRead(r, audit.Read{Kind: audit.ReadEvent, ID: e.ID})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, toAuditEvent(e))
}

// ExportAuditEvents implements GET /api/v1/audit/events/export (R-OPS-017).
//
// The event audit.exported is written in a transaction of its own before the
// first byte, so an export that cannot be recorded does not run. The events are
// then read in keyset batches, oldest first; every batch is one short query on a
// main-pool connection that is back in the pool before the batch is written to
// the client, so a slow reader holds no connection and no transaction and
// partition maintenance never waits behind an export (R-OPS-015). The answer is
// chunked: an export that is cut, by a drain or a failing batch, ends without
// the terminating chunk, which the client sees as incomplete.
func (s *Server) ExportAuditEvents(w http.ResponseWriter, r *http.Request, _ gen.ExportAuditEventsParams) {
	store, err := s.auditStore()
	if err == nil && s.o.API.Store == nil {
		err = unavailable("The audit trail")
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if r.URL.Query().Has("row") {
		s.exportRow(w, r, store)
		return
	}
	names := append([]string{"from", "to", "format"}, auditFilters()...)
	if err := onlyParams(r.URL.Query(), names); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	params, err := onceEach(r.URL.Query(), names...)
	var filter audit.Filter
	if err == nil {
		filter, err = auditFilter(params)
	}
	if err == nil {
		err = audit.CheckExportRange(filter.From, filter.To)
	}
	format := "jsonl"
	if err == nil && params["format"] != "" {
		if format = params["format"]; format != "jsonl" && format != "csv" {
			err = refusedParam(errs.NotOneOf("format", "jsonl", "csv"))
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	details := map[string]any{
		"from": filter.From.UTC().Format(time.RFC3339Nano), "to": filter.To.UTC().Format(time.RFC3339Nano),
		"filters": usedFilters(params), "format": format,
	}
	if err := s.recordExport(r, details); err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "audit.export"))
		return
	}
	streamExport(w, r, format, "audit-"+filter.From.UTC().Format("20060102T150405Z"), func(after *audit.Cursor) ([]audit.Entry, *audit.Cursor, error) {
		res, err := store.Query(r.Context(), filter, audit.Page{Limit: exportBatch, After: after, Oldest: true})
		return res.Items, res.Next, err
	})
}

// exportRow is the export of one row of several events (R-OPS-017, R-OPS-055): row names the row's first event, and every event its
// list reads (GET /api/v1/audit/rows/{id}/events) is streamed oldest first, without a range or another filter. A row that does not
// exist answers 404 before audit.exported is written.
func (s *Server) exportRow(w http.ResponseWriter, r *http.Request, store *audit.Store) {
	names := []string{"row", "format"}
	err := onlyParams(r.URL.Query(), append([]string{"row", "from", "to", "format"}, auditFilters()...))
	if err == nil && onlyParams(r.URL.Query(), names) != nil {
		err = refusedParam(errs.InvalidValue("row", errs.ReasonExactlyOne, "names one row's events; give it, or a range and filters"))
	}
	var params map[string]string
	if err == nil {
		params, err = onceEach(r.URL.Query(), names...)
	}
	format := "jsonl"
	if err == nil && params["format"] != "" {
		if format = params["format"]; format != "jsonl" && format != "csv" {
			err = refusedParam(errs.NotOneOf("format", "jsonl", "csv"))
		}
	}
	row := strings.ToLower(params["row"])
	if err == nil {
		// The row exists: its first page is read before the export is recorded.
		_, err = store.GroupItems(r.Context(), row, audit.Page{Limit: 1})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if err := s.recordExport(r, map[string]any{"row": row, "format": format}); err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "audit.export"))
		return
	}
	streamExport(w, r, format, "audit-row-"+row, func(after *audit.Cursor) ([]audit.Entry, *audit.Cursor, error) {
		res, err := store.GroupItems(r.Context(), row, audit.Page{Limit: exportBatch, After: after})
		return res.Items, res.Next, err
	})
}

// streamExport writes the export's response: the headers, then batch after batch in the format, flushed after each. A batch that
// fails after the first byte cuts the response, so a client never takes a cut export for a whole one.
func streamExport(w http.ResponseWriter, r *http.Request, format, name string, batch func(after *audit.Cursor) ([]audit.Entry, *audit.Cursor, error)) {
	var enc exportEncoder = jsonlEncoder{}
	ctype := "application/x-ndjson"
	if format == "csv" {
		enc, ctype = &csvEncoder{}, "text/csv"
	}
	w.Header().Set("Content-Type", ctype+"; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, name, format))
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	var buf bytes.Buffer
	var after *audit.Cursor
	for first := true; ; first = false {
		items, next, err := batch(after)
		if err != nil {
			httpserver.Logger(r.Context()).Error("audit export: a batch failed, the export is cut", "error", err)
			panic(http.ErrAbortHandler)
		}
		buf.Reset()
		if first {
			enc.header(&buf)
		}
		for _, e := range items {
			if err := enc.event(&buf, toAuditEvent(e)); err != nil {
				httpserver.Logger(r.Context()).Error("audit export: an event could not be encoded, the export is cut", "error", err)
				panic(http.ErrAbortHandler)
			}
		}
		if buf.Len() > 0 {
			if _, err := w.Write(buf.Bytes()); err != nil {
				return // the client went away
			}
			_ = rc.Flush()
		}
		if next == nil {
			return
		}
		after = next
	}
}

// onlyParams refuses a query parameter the operation does not declare.
func onlyParams(vals url.Values, allowed []string) error {
	names := make([]string, 0, len(vals))
	for k := range vals {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if !slices.Contains(allowed, k) {
			return unreadParam(k, errs.ReasonUnknownMember, "is not known to this endpoint")
		}
	}
	return nil
}

// usedFilters are the filters of the log an export names.
func usedFilters(params map[string]string) map[string]string {
	filters := map[string]string{}
	for _, n := range auditFilters() {
		if v := params[n]; v != "" {
			filters[n] = v
		}
	}
	return filters
}

// recordExport writes audit.exported with the export's details (its range and filters, or the row) in a transaction of its own and
// returns when it committed.
func (s *Server) recordExport(r *http.Request, d map[string]any) error {
	details, err := json.Marshal(d)
	if err != nil {
		return err
	}
	ev := audit.Event{
		Type: audit.AuditExported, Actor: ActorFrom(httpcaller.PrincipalFrom(r.Context())), Outcome: audit.Success,
		Source: auditSource(r), Details: details,
	}
	return s.o.API.Store.InTx(r.Context(), func(tx meta.Tx) error {
		return s.recorder().RecordTx(r.Context(), tx, ev)
	})
}

// listRead is the read of a list for its audit.read: the range and the filters as the caller gave them.
func listRead(kind string, f audit.Filter, params map[string]string) audit.Read {
	rd := audit.Read{Kind: kind, Filters: usedFilters(params)}
	if params["from"] != "" {
		rd.From = f.From
	}
	if params["to"] != "" {
		rd.To = f.To
	}
	return rd
}

// recordRead writes audit.read for a read of the trail that answered, before the answer is sent (R-OPS-017, Q-OPS-474): once per
// principal and query in audit.ReadWindow, across the replicas, so a screen that reads again by itself writes nothing new. The
// window and the event are one transaction; a read that cannot be recorded is not answered.
func (s *Server) recordRead(r *http.Request, rd audit.Read) error {
	if s.o.API.Store == nil {
		return unavailable("The audit trail")
	}
	actor := ActorFrom(httpcaller.PrincipalFrom(r.Context()))
	ev := audit.Event{Type: audit.AuditRead, Actor: actor, Outcome: audit.Success, Source: auditSource(r), Details: rd.Details()}
	err := s.o.API.Store.InTx(r.Context(), func(tx meta.Tx) error {
		claimed, err := audit.ClaimRead(r.Context(), tx, actor, rd)
		if err != nil || !claimed {
			return err
		}
		return s.recorder().RecordTx(r.Context(), tx, ev)
	})
	if err != nil {
		return errs.Wrap(err, "audit.read")
	}
	return nil
}

// exportEncoder writes the events of an export in one format.
type exportEncoder interface {
	header(*bytes.Buffer)
	event(*bytes.Buffer, auditEventView) error
}

type jsonlEncoder struct{}

func (jsonlEncoder) header(*bytes.Buffer) {}

func (jsonlEncoder) event(b *bytes.Buffer, e auditEventView) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	b.Write(line)
	b.WriteByte('\n')
	return nil
}

// csvColumns are the columns of the CSV export, in order.
func csvColumns() []string {
	return []string{
		"id", "occurredAt", "action", "category", "outcome", "actorType", "actorId", "actorName", "tokenId", "authMethod",
		"sourceIp", "userAgent", "traceId", "replica", "endpoint", "resourceType", "resourceId", "resourceName", "repository", "path", "reason",
		"actorCi", "details",
	}
}

type csvEncoder struct{}

func (*csvEncoder) header(b *bytes.Buffer) {
	w := csv.NewWriter(b)
	_ = w.Write(csvColumns())
	w.Flush()
}

func (*csvEncoder) event(b *bytes.Buffer, e auditEventView) error {
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return csvSafe(*p)
	}
	// The job of a CI token's event (Q-AUTHZ-447) as its JSON text, empty for every other actor.
	var job string
	if e.Actor.CI != nil {
		raw, err := json.Marshal(e.Actor.CI)
		if err != nil {
			return err
		}
		job = csvSafe(string(raw))
	}
	w := csv.NewWriter(b)
	err := w.Write([]string{
		e.ID, e.OccurredAt.Format(time.RFC3339Nano), csvSafe(e.Action), e.Category, e.Outcome,
		csvSafe(e.Actor.Type), s(e.Actor.ID), s(e.Actor.Name), s(e.Actor.TokenID), s(e.Actor.AuthMethod),
		s(e.Source.IP), s(e.Source.UserAgent), s(e.TraceID), s(e.Replica), s(e.Endpoint),
		s(e.Resource.Type), s(e.Resource.ID), s(e.Resource.Name), s(e.Repository), s(e.Path), s(e.Reason), job, csvSafe(string(e.Details)),
	})
	w.Flush()
	if err != nil {
		return err
	}
	return w.Error()
}

// csvSafe defuses a cell a spreadsheet would read as a formula: a value that
// starts with =, +, - or @ (also after a tab, a carriage return or a line feed)
// gets a leading apostrophe. The values come from clients (user agent, path), so an exported
// file is not a vector against whoever opens it.
func csvSafe(v string) string {
	if v == "" {
		return v
	}
	if strings.ContainsRune("=+-@\t\r\n", rune(v[0])) {
		return "'" + v
	}
	return v
}
