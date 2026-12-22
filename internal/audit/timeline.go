package audit

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The strip above the audit log (api-and-ui.md R-UI-037, operations-and-observability.md R-OPS-017): how many events the log's filters
// choose in each cell of its range, from one aggregate of the database, so that a reader sees whether a user, a token or a network was
// busy all along or in one burst.

// MaxTimelineCells bounds the cells of one strip; the cell ladder never needs more for a range the API takes.
const MaxTimelineCells = 52

// MaxTimelineRange is the longest range a strip covers, the export's.
const MaxTimelineRange = MaxExportRange

// timelineCells are the lengths a cell may have, shortest first: the strip takes the shortest that cuts its range into at most
// MaxTimelineCells. For the horizons of the screen they are the storage page's cells (R-UI-265): 24 h in 24 hours, 7 days in 28 cells
// of six hours, 30 days in 30 days, 90 days in 30 cells of three days, 52 weeks in 52 weeks.
var timelineCells = []time.Duration{
	time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour,
	30 * 24 * time.Hour,
}

// TimelineCell is one cell of the strip: its start and the number of events in [Start, Start+cell).
type TimelineCell struct {
	Start  time.Time
	Events int64
}

// Timeline is the strip of a range: its cells oldest first, every cell present, the last ending at To. The first cell may start
// before From when the range is not a whole number of cells; it counts from From.
type Timeline struct {
	From, To time.Time
	Cell     time.Duration
	Cells    []TimelineCell
}

// CellFor is the length of the cells of a range: the shortest of the ladder that cuts it into at most MaxTimelineCells.
func CellFor(span time.Duration) time.Duration {
	for _, c := range timelineCells {
		if cellsOf(span, c) <= MaxTimelineCells {
			return c
		}
	}
	return timelineCells[len(timelineCells)-1]
}

// cellsOf is the number of cells of length c a span needs, at least one.
func cellsOf(span, c time.Duration) int {
	n := int((span + c - 1) / c)
	return max(n, 1)
}

// Timeline counts the events of the filter per cell (R-UI-037). Both bounds are needed: a zero To is now, a zero From is To minus
// [DefaultWindow]; the range is at most [MaxTimelineRange]. The cells end at To and are counted back from it, aligned to no calendar,
// as the storage page's are (Q-STOR-527).
func (s *Store) Timeline(ctx context.Context, f Filter) (Timeline, error) {
	if f.To.IsZero() {
		f.To = s.now()
	}
	if f.From.IsZero() {
		f.From = f.To.Add(-DefaultWindow)
	}
	if !f.To.After(f.From) {
		return Timeline{}, errs.E(errs.Invalid, errs.CodeInvalidAuditRange, "to must be after from")
	}
	if f.To.Sub(f.From) > MaxTimelineRange {
		return Timeline{}, errs.E(errs.Invalid, errs.CodeInvalidAuditRange, "the strip covers at most 400 days")
	}
	a, err := s.args(f, Page{})
	if err != nil {
		return Timeline{}, err
	}
	to := f.To.UTC()
	cell := CellFor(to.Sub(f.From))
	n := cellsOf(to.Sub(f.From), cell)
	out := Timeline{From: f.From.UTC(), To: to, Cell: cell, Cells: make([]TimelineCell, n)}
	first := to.Add(-time.Duration(n) * cell)
	for i := range out.Cells {
		out.Cells[i].Start = first.Add(time.Duration(i) * cell)
	}
	var rows []q.CountAuditEventsRow
	err = s.db.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).CountAuditEvents(ctx, q.CountAuditEventsParams{
			CellSeconds: int32(cell / time.Second), ToAt: a.to, FromAt: a.from, //nolint:gosec // at most 30 days in seconds
			Action: a.exact, ActionPrefix: a.prefix, Category: f.Category, Outcome: string(f.Outcome),
			ActorID: a.actorID, ActorName: a.actorName, TokenID: a.tokenID, Address: a.address,
			Repository: f.Repository, ResourceType: f.ResourceType, ResourceID: f.ResourceID, TraceID: f.TraceID,
		})
		return err
	})
	if err != nil {
		return Timeline{}, fmt.Errorf("audit timeline: %w", err)
	}
	for _, r := range rows {
		i := int(r.CellStart.Time.Sub(first) / cell)
		if i >= 0 && i < n {
			out.Cells[i].Events += r.Events
		}
	}
	return out, nil
}

// CheckSearch checks the filter's token and address before a read starts, so that an export refuses a malformed one before its first
// byte (R-OPS-017): a 400 naming the parameter.
func CheckSearch(f Filter) error {
	_, _, err := tokenAndAddress(f)
	return err
}

// tokenAndAddress checks the filter's token and address and returns them as statement arguments: the token's ID in lower case (the
// nil UUID for none) and the address as a network, an address alone as a network of its full length ("" for none). A token that is no
// UUID and an address that is neither an address nor a network in CIDR notation are 400 naming their parameter.
func tokenAndAddress(f Filter) (token, address string, err error) {
	token = nilUUID
	if f.Token != "" {
		if token = uuidOrEmpty(f.Token); token == "" {
			return "", "", fieldError(errs.InvalidValue("token", errs.ReasonUUID, "must be a token's ID, a UUID"))
		}
	}
	if f.Address != "" {
		net, ok := ParseAddress(f.Address)
		if !ok {
			return "", "", fieldError(errs.InvalidValue("address", errs.ReasonNetwork, "must be an IPv4 or IPv6 address or a network in CIDR notation, such as 10.40.0.0/24"))
		}
		address = net.String()
	}
	return token, address, nil
}

// ParseAddress reads an address filter: an IPv4 or IPv6 address (a network of its full length) or a network in CIDR notation, whose
// host bits are cleared (10.40.0.12/24 is 10.40.0.0/24). An IPv4 address written as IPv6 (::ffff:10.40.0.12) is the IPv4 address, as
// the client's address is stored. A zone (fe80::1%eth0) is refused: a stored address has none.
func ParseAddress(v string) (netip.Prefix, bool) {
	v = strings.TrimSpace(v)
	if strings.Contains(v, "/") {
		p, err := netip.ParsePrefix(v)
		if err != nil {
			return netip.Prefix{}, false
		}
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		return p.Masked(), true
	}
	a, err := netip.ParseAddr(v)
	if err != nil || a.Zone() != "" {
		return netip.Prefix{}, false
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), true
}

// fieldError is the 400 of one query parameter, the parameter its pointer.
func fieldError(f errs.FieldError) error {
	return errs.E(errs.Invalid, errs.CodeInvalid, "The query parameter \""+f.Pointer+"\" "+f.Detail+".", errs.WithBadRequest(),
		errs.WithFields(f))
}
