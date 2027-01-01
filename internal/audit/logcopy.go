package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/observability"
)

const (
	// escapeGrowth is the most a byte of a text grows in a line of the log (\u00XX).
	escapeGrowth = 6
	// lineReserve is the room of what the logger adds to a line beside the replica: the stream, the role, the source, the numbers of a
	// part, and a word its scrubber hides at the edge of a cut text.
	lineReserve = 1 << 10
)

// logCopy writes the event to the log stream as a log: audit record with the
// fields of the table row (R-OPS-015, INV-16). The replica and role fields come
// from the logger. The database copy is authoritative; this copy follows the
// commit and is the only one of an event that could not be stored.
//
// No line is longer than audit.log_line_max_bytes. An event that needs more is written as several records, one after the other: each has
// every field of the event and a part of its details, numbered by details_part and details_parts ([splitDetails]). The bound is that of
// a JSON record (log.format: json). What log.request.redact_query_params names beyond its default is hidden after the split and can make
// a line longer.
func (w *Writer) logCopy(r row) {
	limit := int(w.o.Config.LogLineMaxBytes)
	if escapeGrowth*(ownBytes(r)+len(r.Details))+lineReserve <= limit {
		w.writeCopy(r, r.Details)
		return
	}
	own := ownLine(r)
	if own > limit/2 {
		// Only a text full of characters a line escapes gets here: the event's fields leave the details their room.
		r = withTexts(r, clipEscaped)
		own = ownLine(r)
	}
	parts := splitDetails(r.Details, limit-own-lineReserve)
	if len(parts) == 1 {
		w.writeCopy(r, parts[0])
		return
	}
	for i, p := range parts {
		w.writeCopy(r, p, slog.Int("details_part", i+1), slog.Int("details_parts", len(parts)))
	}
}

func (w *Writer) writeCopy(r row, details json.RawMessage, more ...slog.Attr) {
	attrs := append(ownAttrs(r), slog.Any("details", observability.ScrubbedJSON(details)))
	w.log.LogAttrs(context.Background(), slog.LevelInfo, "audit", append(attrs, more...)...)
}

// ownAttrs are the fields of the event beside its details.
func ownAttrs(r row) []slog.Attr {
	actor := anys("type", r.ActorType, "id", r.ActorID, "name", r.ActorName, "token_id", r.TokenID, "auth_method", r.AuthMethod)
	if r.ActorCI != nil {
		// The job of a CI token's event (Q-AUTHZ-447), as the database copy holds it.
		actor = append(actor, slog.Any("ci", r.ActorCI))
	}
	attrs := []slog.Attr{
		slog.String("id", r.ID),
		slog.String("occurred_at", r.At),
		slog.String("action", r.Action),
		slog.String("category", r.Category),
		slog.String("outcome", r.Outcome),
		slog.Group("actor", actor...),
		slog.Group("source", anys("ip", r.SourceIP, "user_agent", r.UserAgent)...),
		slog.Group("resource", anys("type", r.ResourceType, "id", r.ResourceID, "name", r.ResourceName)...),
	}
	return append(attrs, attrs2("trace_id", r.TraceID, "endpoint", r.Endpoint, "repository", r.Repository,
		"project", r.Project, "path", r.Path, "reason", r.Reason)...)
}

// ownLine is the length of the event's line without details, every text scrubbed as the logger scrubs it.
func ownLine(r row) int {
	r = withTexts(r, func(s string, _ int) string { return observability.Scrub(s) })
	var n counter
	h := slog.NewJSONHandler(&n, nil)
	rec := slog.Record{Level: slog.LevelInfo, Message: "audit"}
	rec.AddAttrs(slog.String("replica", r.Replica), slog.Any("details", json.RawMessage("{}")))
	rec.AddAttrs(ownAttrs(r)...)
	_ = h.Handle(context.Background(), rec) // the counter takes every line
	return int(n)
}

// counter counts the bytes written to it.
type counter int

func (c *counter) Write(p []byte) (int, error) { *c += counter(len(p)); return len(p), nil }

// ownBytes is the length of the texts [withTexts] passes, as the row holds them.
func ownBytes(r row) int {
	n := len(r.Replica)
	withTexts(r, func(s string, _ int) string { n += len(s); return s })
	return n
}

// withTexts passes every free text of the event's own fields through f, with the bytes its column holds at most.
func withTexts(r row, f func(s string, n int) string) row {
	for _, p := range []*string{
		&r.ActorType, &r.ActorName, &r.AuthMethod, &r.ResourceType, &r.ResourceID, &r.ResourceName, &r.TraceID, &r.Endpoint,
		&r.Repository, &r.Project, &r.Reason,
	} {
		*p = f(*p, maxText)
	}
	r.UserAgent, r.Path = f(r.UserAgent, maxLongTxt), f(r.Path, maxLongTxt)
	if r.ActorCI != nil {
		j := *r.ActorCI
		for _, p := range []*string{&j.Issuer, &j.RepositoryID, &j.RepositoryPath, &j.Ref, &j.Environment, &j.PipelineID, &j.JobID, &j.TriggeredBy} {
			*p = f(*p, maxText)
		}
		r.ActorCI = &j
	}
	return r
}

// clipEscaped scrubs s as the logger does and cuts it so that it takes at most n bytes of a line.
func clipEscaped(s string, n int) string {
	s = observability.Scrub(s)
	for i, c := range s {
		switch {
		case c == '"' || c == '\\' || c == '\n' || c == '\r' || c == '\t':
			n -= 2
		case c < ' ' || c == '\u2028' || c == '\u2029' || c == utf8.RuneError:
			n -= escapeGrowth
		default:
			n -= utf8.RuneLen(c)
		}
		if n < 0 {
			return s[:i]
		}
	}
	return s
}

// attrs2 turns key/value pairs into attributes and leaves out the empty values.
func attrs2(kv ...string) []slog.Attr {
	out := make([]slog.Attr, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			out = append(out, slog.String(kv[i], kv[i+1]))
		}
	}
	return out
}

// anys is attrs2 for slog.Group, which takes its members as any.
func anys(kv ...string) []any {
	as := attrs2(kv...)
	out := make([]any, len(as))
	for i, a := range as {
		out[i] = a
	}
	return out
}
