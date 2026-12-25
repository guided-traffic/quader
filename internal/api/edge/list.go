package edge

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// The query side of cursor pagination, filtering and sorting (R-API-010,
// R-API-011), shared by the management API's list endpoints and the directory
// index of /files/: ParseList reads the request, ListQuery.EncodeCursor builds
// the cursor of the next page. The page envelope and its Link header are in
// internal/api/v1.
//
// The cursor is self-contained: it holds the sort-key values of the last item
// and a fingerprint of the list, its filters and the sort order, nothing else,
// so the next page may come from any replica and no result set or cursor state
// lives in a process (R-API-051, INV-18). It is sealed (cursor.go): a list
// gives EncodeCursor the last row it read, whether or not the caller is shown
// that row.

// ListSpec declares what one list endpoint accepts (R-API-011).
type ListSpec struct {
	// Filters are the filter parameters, by their full name: "format" (equality,
	// repeatable), "q", "namePrefix", "createdFrom", "createdTo". A parameter
	// not listed answers 400 malformed_request naming it.
	Filters []string
	// Sorts are the values of sort the list takes, "field" and "-field" each on
	// its own, as the enum of the API description lists them (Q-ARCH-1549). The
	// first is the default unless DefaultSort names another. Every order ends
	// with the item's unique identifier as the tie-breaker, which the store
	// appends (R-API-010). A list without one refuses the parameter.
	Sorts []string
	// DefaultSort is one of Sorts; empty means Sorts[0].
	DefaultSort string
	// Total allows includeTotal=true (only for lists whose content does not
	// depend on the caller's permissions).
	Total bool
}

// ListQuery is a parsed list request.
type ListQuery struct {
	// Limit is the page size, between 1 and api.page_size_max.
	Limit int
	// Filter maps each filter parameter that was sent to its values, in the
	// order sent. A parameter that was not sent is absent.
	Filter map[string][]string
	// Sort is the sort field and Desc its direction.
	Sort string
	Desc bool
	// After holds the sort-key values of the last item of the previous page,
	// from the cursor, in the order the page function produced them; nil on the
	// first page. The store compares (sort field, id) > After (or < for Desc).
	After []string
	// IncludeTotal is includeTotal=true on a list that allows it.
	IncludeTotal bool

	fingerprint string
	seal        *cursorSeal
}

// FetchLimit is the number of rows the store query must fetch: one more than
// the page, to learn whether a next page exists.
func (q ListQuery) FetchLimit() int { return q.Limit + 1 }

// First returns the value of a filter that is sent at most once, or "".
func (q ListQuery) First(name string) string {
	if v := q.Filter[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// SearchTextMax is the most characters a search text holds, the filters q and keyword of every list (R-API-011, Q-API-640): the database
// matches it as a pattern several times as long, and compiling one of tens of thousands of characters took it seconds.
const SearchTextMax = 256

// CheckFilter holds the values of one filter to the rules of every list (R-API-011, Q-API-640): each is UTF-8 without a NUL, which the
// database takes in no text, else 400 malformed_request ([UnreadParam]); a search text, by the name q or keyword, holds at most
// [SearchTextMax] characters, else 422 validation_failed ([RefusedParam]). No other filter is bounded here: paths and lists of names are
// longer. [ParseList] applies it to every declared filter; an operation that reads a filter without ParseList calls it, after its own
// bound where that is smaller, so that the refusal names the smaller one.
func CheckFilter(name string, values ...string) error {
	for _, v := range values {
		if !utf8.ValidString(v) || strings.IndexByte(v, 0) >= 0 {
			return UnreadParam(name, errs.ReasonPlainText, "must be valid UTF-8 without a NUL character")
		}
		if (name == "q" || name == "keyword") && utf8.RuneCountInString(v) > SearchTextMax {
			return RefusedParam(errs.AtMost(name, SearchTextMax, errs.UnitCharacters))
		}
	}
	return nil
}

// ParseList reads limit, cursor, the declared filters, sort and includeTotal.
// An unknown parameter and a value of another type answer 400
// malformed_request ([UnreadParam]), a sort the list does not take and a limit below 1
// 422 validation_failed ([RefusedParam]), a filter's value as [CheckFilter] says, and
// a cursor that does not open or was issued by another list, for other filters or another
// sort 400 invalid_cursor. A limit above api.page_size_max is clamped to it (Q-API-16).
func ParseList(r *http.Request, spec ListSpec, p Paging) (ListQuery, error) {
	if p.seal == nil {
		return ListQuery{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "The lists are not available on this replica.")
	}
	vals, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return ListQuery{}, errs.E(errs.Invalid, errs.CodeInvalid, "The query string is malformed.", errs.WithCause(err))
	}
	allowed := map[string]bool{"limit": true, "cursor": true, "sort": len(spec.Sorts) > 0, "includeTotal": spec.Total}
	for _, f := range spec.Filters {
		allowed[f] = true
	}
	names := make([]string, 0, len(vals))
	for k := range vals {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if !allowed[k] {
			return ListQuery{}, UnreadParam(k, errs.ReasonUnknownMember, "is not known to this endpoint")
		}
	}
	q := ListQuery{Limit: p.def, Filter: map[string][]string{}, seal: p.seal}
	if v := vals.Get("limit"); v != "" || vals.Has("limit") {
		n, err := strconv.Atoi(v)
		if err != nil {
			return ListQuery{}, UnreadParam("limit", errs.ReasonNumber, "must be an integer of 1 or more")
		}
		if n < 1 {
			return ListQuery{}, RefusedParam(errs.AtLeast("limit", 1, errs.UnitNumber))
		}
		q.Limit = min(n, p.max)
	}
	if err := q.parseSort(vals.Get("sort"), spec); err != nil {
		return ListQuery{}, err
	}
	for _, f := range spec.Filters {
		if vs, ok := vals[f]; ok {
			if err := CheckFilter(f, vs...); err != nil {
				return ListQuery{}, err
			}
			q.Filter[f] = vs
		}
	}
	if v := vals.Get("includeTotal"); v != "" {
		switch v {
		case "true":
			q.IncludeTotal = true
		case "false":
		default:
			return ListQuery{}, UnreadParam("includeTotal", errs.ReasonType, "must be true or false")
		}
	}
	q.fingerprint = fingerprint(r, q)
	if c := vals.Get("cursor"); vals.Has("cursor") {
		after, err := q.decodeCursor(c)
		if err != nil {
			return ListQuery{}, err
		}
		q.After = after
	}
	return q, nil
}

// UnreadParam is the 400 malformed_request of a query parameter that cannot be read (R-API-009, Q-ARCH-1518): one the operation does
// not declare, or a value of another type than its own (a boolean, a number, a time, a UUID).
// why completes the sentence "The parameter "x" …".
func UnreadParam(name string, reason errs.Reason, why string) error {
	return errs.E(errs.Invalid, errs.CodeInvalid, "The parameter "+strconv.Quote(name)+" "+why+".", errs.WithBadRequest(),
		errs.WithFields(errs.InvalidValue(name, reason, why)))
}

// RepeatedParam is the 400 malformed_request of a query parameter that is given more than once and takes one value.
func RepeatedParam(name string) error {
	const why = "is given once"
	return errs.E(errs.Invalid, errs.CodeInvalid, "The parameter "+strconv.Quote(name)+" "+why+".", errs.WithBadRequest(),
		errs.WithFields(errs.Duplicate(name, why)))
}

// RefusedParam is the 422 validation_failed of a parameter whose value was read and is refused (R-API-009, Q-ARCH-1518): the entry's
// pointer is the parameter's name, and its detail completes the sentence "The parameter "x" …".
func RefusedParam(f errs.FieldError) error {
	return errs.E(errs.Invalid, errs.CodeValidation, "The parameter "+strconv.Quote(f.Pointer)+" "+f.Detail+".", errs.WithFields(f))
}

func (q *ListQuery) parseSort(raw string, spec ListSpec) error {
	if len(spec.Sorts) == 0 {
		return nil
	}
	s := raw
	if s == "" {
		s = spec.DefaultSort
	}
	if s == "" {
		s = spec.Sorts[0]
	}
	q.Sort, q.Desc = strings.TrimPrefix(s, "-"), strings.HasPrefix(s, "-")
	if slices.Contains(spec.Sorts, s) {
		return nil
	}
	return RefusedParam(errs.NotOneOf("sort", spec.Sorts...))
}

// fingerprint is a SHA-256 over a canonical form of the list, the filters the
// request uses and the sort order, so a release that adds an optional filter
// does not change the fingerprint of a request that does not use it
// (R-API-010). The list is the path of the matched route pattern without its
// method: the HEAD of /files/ has a route of its own and reads the GET's cursor.
// The values of one filter are sorted: OR within a field has no order.
func fingerprint(r *http.Request, q ListQuery) string {
	names := make([]string, 0, len(q.Filter))
	for k := range q.Filter {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("list " + strconv.Quote(r.Pattern[strings.IndexByte(r.Pattern, ' ')+1:]) + "\n")
	for _, k := range names {
		vs := append([]string(nil), q.Filter[k]...)
		sort.Strings(vs)
		b.WriteString(strconv.Quote(k))
		for _, v := range vs {
			b.WriteByte('=')
			b.WriteString(strconv.Quote(v))
		}
		b.WriteByte('\n')
	}
	dir := "+"
	if q.Desc {
		dir = "-"
	}
	b.WriteString("sort " + dir + strconv.Quote(q.Sort))
	sum := sha256.Sum256([]byte(b.String()))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

// cursorBody is the JSON inside a cursor's seal.
type cursorBody struct {
	Key         []string `json:"k"`
	Fingerprint string   `json:"f"`
}

// EncodeCursor builds the opaque cursor of the last item of a page: its sort-key values and the fingerprint, sealed. The
// cursor has one format and no version field (R-API-010, Q-ARCH-341).
func (q ListQuery) EncodeCursor(key []string) string {
	b, _ := json.Marshal(cursorBody{Key: key, Fingerprint: q.fingerprint})
	return q.seal.seal(b)
}

// InvalidCursor is the 400 of a cursor that does not belong to the request.
func InvalidCursor() error {
	return errs.E(errs.Invalid, errs.CodeInvalidCursor,
		"The cursor is not valid for this request. Start the traversal again without a cursor.")
}

// decodeCursor reads a cursor this installation sealed for this list; every other text (a cursor that does not open, whose
// key left the ring, or of another list, filter or sort) is the 400 invalid_cursor.
func (q ListQuery) decodeCursor(c string) ([]string, error) {
	raw, ok := q.seal.open(c)
	if !ok {
		return nil, InvalidCursor()
	}
	var body cursorBody
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil || dec.More() || body.Fingerprint != q.fingerprint || len(body.Key) == 0 {
		return nil, InvalidCursor()
	}
	return body.Key, nil
}
