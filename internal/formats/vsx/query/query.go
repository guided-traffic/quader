// Package query reads the body of the gallery's query, POST <gallery>/extensionquery (formats/vsx.md R-VSX-007), within its bounds
// (Q-VSX-9, Q-VSX-36): {"filters": [{"criteria": [{"filterType", "value"}], "pageNumber", "pageSize", "sortBy", "sortOrder"}],
// "assetTypes", "flags"}. It parses; what a query answers is the format's.
//
// The numbers of the filter types, the sort keys and the flags are the ones VS Code's gallery client sends when the gallery names no
// manifest of its own (the defaults of src/vs/platform/extensionManagement/common/extensionGalleryManifestService.ts, the body built
// by queryRawGalleryExtensions of extensionGalleryService.ts, VS Code at tag 1.151.1, commit 5333c1dd6782), which Open VSX's adapter
// reads (adapter/ExtensionQueryParam.java of eclipse/openvsx at tag v1.5.0, commit a2dd0d02439d). An unknown filter type is kept and
// narrows nothing, as Open VSX's adapter ignores it (Q-VSX-37); every filter is kept, though the editors send one.
//
// It is a leaf: it imports errs and the standard library only.
package query

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// The bounds of a query (Q-VSX-9, Q-VSX-36). 64 KiB hold about 1,020 criteria of a gallery UUID, so an editor's update check of up to
// about a thousand installed extensions, one criterion and one row of the page each, is taken whole.
const (
	MaxBody     = 64 << 10 // bytes of the body
	MaxFilters  = 10       // filters in a query
	MaxCriteria = 1024     // criteria in a filter
	MaxPageSize = 1024     // the page size of a filter
	MaxValue    = 511      // characters of a criterion's value: the longest extension ID Open VSX accepts
)

// DefaultPageSize is the page size of a filter that names none or 0, Open VSX's VSCodeAPI.DEFAULT_PAGE_SIZE.
const DefaultPageSize = 20

// FilterType is a criterion's filterType.
type FilterType int

// The filter types the editors send.
const (
	Tag              FilterType = 1
	ExtensionID      FilterType = 4
	Category         FilterType = 5
	ExtensionName    FilterType = 7
	Target           FilterType = 8
	Featured         FilterType = 9
	SearchText       FilterType = 10
	ExcludeWithFlags FilterType = 12
)

// Known reports one of the filter types above.
func (t FilterType) Known() bool { return t.name() != "" }

// String is VS Code's name of the type, or its number for an unknown one.
func (t FilterType) String() string {
	if n := t.name(); n != "" {
		return n
	}
	return fmt.Sprintf("FilterType(%d)", int(t))
}

func (t FilterType) name() string {
	switch t {
	case Tag:
		return "Tag"
	case ExtensionID:
		return "ExtensionId"
	case Category:
		return "Category"
	case ExtensionName:
		return "ExtensionName"
	case Target:
		return "Target"
	case Featured:
		return "Featured"
	case SearchText:
		return "SearchText"
	case ExcludeWithFlags:
		return "ExcludeWithFlags"
	}
	return ""
}

// Flags is the query's flags, a bit set.
type Flags uint32

// The flags, VS Code's numbers. An editor's install asks 950 (IncludeLatestVersionOnly, IncludeStatistics, IncludeAssetUri,
// ExcludeNonValidated, IncludeVersionProperties, IncludeCategoryAndTags, IncludeFiles), a pinned install 439 (IncludeVersions in place
// of IncludeLatestVersionOnly).
const (
	IncludeVersions                             Flags = 0x1
	IncludeFiles                                Flags = 0x2
	IncludeCategoryAndTags                      Flags = 0x4
	IncludeSharedAccounts                       Flags = 0x8
	IncludeVersionProperties                    Flags = 0x10
	ExcludeNonValidated                         Flags = 0x20
	IncludeInstallationTargets                  Flags = 0x40
	IncludeAssetURI                             Flags = 0x80
	IncludeStatistics                           Flags = 0x100
	IncludeLatestVersionOnly                    Flags = 0x200
	Unpublished                                 Flags = 0x1000
	IncludeNameConflictInfo                     Flags = 0x8000
	IncludeLatestPrereleaseAndStableVersionOnly Flags = 0x10000
)

// Has reports every bit of x set in f.
func (f Flags) Has(x Flags) bool { return f&x == x }

// SortBy is a filter's sort key, VS Code's numbers; another number is kept as sent.
type SortBy int

// The sort keys.
const (
	NoneOrRelevance SortBy = 0
	LastUpdatedDate SortBy = 1
	Title           SortBy = 2
	PublisherName   SortBy = 3
	InstallCount    SortBy = 4
	AverageRating   SortBy = 6
	PublishedDate   SortBy = 10
	WeightedRating  SortBy = 12
)

// SortOrder is a filter's sort order, VS Code's numbers; another number is kept as sent.
type SortOrder int

// The sort orders.
const (
	DefaultOrder SortOrder = 0
	Ascending    SortOrder = 1
	Descending   SortOrder = 2
)

// Criterion is one criterion of a filter. HasValue is false for a criterion sent without a value, as VS Code sends Featured.
type Criterion struct {
	Type     FilterType
	Value    string
	HasValue bool
}

// Filter is one filter: its criteria in the order sent, the page (from 1) and its size, the sort.
type Filter struct {
	Criteria   []Criterion
	PageNumber int
	PageSize   int
	SortBy     SortBy
	SortOrder  SortOrder
}

// Values are the values of the criteria of type t that carry one, in the order sent.
func (f Filter) Values(t FilterType) []string {
	var vs []string
	for _, c := range f.Criteria {
		if c.Type == t && c.HasValue {
			vs = append(vs, c.Value)
		}
	}
	return vs
}

// Value is the value of the first criterion of type t that carries one, as Open VSX's adapter reads a search text, a category or a
// target.
func (f Filter) Value(t FilterType) (string, bool) {
	for _, c := range f.Criteria {
		if c.Type == t && c.HasValue {
			return c.Value, true
		}
	}
	return "", false
}

// Has reports a criterion of type t, with or without a value.
func (f Filter) Has(t FilterType) bool {
	for _, c := range f.Criteria {
		if c.Type == t {
			return true
		}
	}
	return false
}

// Lookup reports a filter that names extensions, by ExtensionId or ExtensionName (Q-VSX-10); any other filter is a search.
func (f Filter) Lookup() bool { return f.Has(ExtensionID) || f.Has(ExtensionName) }

// Query is a parsed query.
type Query struct {
	Filters    []Filter
	AssetTypes []string
	Flags      Flags
}

// Read reads a query from a request's body: at most [MaxBody] bytes, else 413 vsx_query_too_large, then [Parse].
func Read(r io.Reader) (Query, error) {
	body, err := io.ReadAll(io.LimitReader(r, MaxBody+1))
	if err != nil {
		return Query{}, fmt.Errorf("reading the extension query: %w", err)
	}
	return Parse(body)
}

type rawQuery struct {
	Filters    []rawFilter `json:"filters"`
	AssetTypes []string    `json:"assetTypes"`
	Flags      *int64      `json:"flags"`
}

type rawFilter struct {
	Criteria   []rawCriterion `json:"criteria"`
	PageNumber *int64         `json:"pageNumber"`
	PageSize   *int64         `json:"pageSize"`
	SortBy     *int64         `json:"sortBy"`
	SortOrder  *int64         `json:"sortOrder"`
}

type rawCriterion struct {
	FilterType *int64  `json:"filterType"`
	Value      *string `json:"value"`
}

// Parse reads body as a query. A body past [MaxBody], or a query past [MaxFilters], [MaxCriteria], [MaxPageSize] or [MaxValue], is
// 413 vsx_query_too_large naming the bound; a body that is no JSON object of the gallery's shape is 400 vsx_invalid_query naming what
// is wrong: a number where a text belongs or the reverse, a criterion without filterType, a negative or fractional number. A member
// the shape does not name is ignored. An absent or zero pageNumber is the first page and an absent or zero pageSize is
// [DefaultPageSize], as Open VSX's adapter takes them (Q-VSX-37).
func Parse(body []byte) (Query, error) {
	if len(body) > MaxBody {
		return Query{}, tooLarge(fmt.Sprintf("the body is larger than %d bytes", MaxBody))
	}
	if t := bytes.TrimLeft(body, " \t\r\n"); len(t) == 0 || t[0] != '{' {
		return Query{}, invalid("the body is not a JSON object")
	}
	var raw rawQuery
	if err := json.Unmarshal(body, &raw); err != nil {
		return Query{}, invalid(jsonProblem(err))
	}
	if len(raw.Filters) > MaxFilters {
		return Query{}, tooLarge(fmt.Sprintf("it has %d filters, more than %d", len(raw.Filters), MaxFilters))
	}
	q := Query{AssetTypes: raw.AssetTypes}
	flags, err := nonNegative(raw.Flags, "flags", math.MaxUint32)
	if err != nil {
		return Query{}, err
	}
	q.Flags = Flags(flags) //nolint:gosec // bounded to 32 bits by nonNegative
	for i, rf := range raw.Filters {
		f, err := filter(rf, i+1)
		if err != nil {
			return Query{}, err
		}
		q.Filters = append(q.Filters, f)
	}
	return q, nil
}

func filter(rf rawFilter, n int) (Filter, error) {
	if len(rf.Criteria) > MaxCriteria {
		return Filter{}, tooLarge(fmt.Sprintf("filter %d has %d criteria, more than %d", n, len(rf.Criteria), MaxCriteria))
	}
	f := Filter{Criteria: make([]Criterion, 0, len(rf.Criteria))}
	for j, rc := range rf.Criteria {
		if rc.FilterType == nil {
			return Filter{}, invalid(fmt.Sprintf("criterion %d of filter %d has no filterType", j+1, n))
		}
		if *rc.FilterType < math.MinInt32 || *rc.FilterType > math.MaxInt32 {
			return Filter{}, invalid(fmt.Sprintf("criterion %d of filter %d has a filterType beyond 32 bits", j+1, n))
		}
		c := Criterion{Type: FilterType(*rc.FilterType)}
		if rc.Value != nil {
			if utf8.RuneCountInString(*rc.Value) > MaxValue {
				return Filter{}, tooLarge(fmt.Sprintf("the value of criterion %d of filter %d is longer than %d characters", j+1, n, MaxValue))
			}
			c.Value, c.HasValue = *rc.Value, true
		}
		f.Criteria = append(f.Criteria, c)
	}
	page, err := nonNegative(rf.PageNumber, "pageNumber", math.MaxInt32)
	if err != nil {
		return Filter{}, err
	}
	size, err := nonNegative(rf.PageSize, "pageSize", math.MaxInt32)
	if err != nil {
		return Filter{}, err
	}
	if size > MaxPageSize {
		return Filter{}, tooLarge(fmt.Sprintf("filter %d asks a page of %d, more than %d", n, size, MaxPageSize))
	}
	f.PageNumber, f.PageSize = int(max(page, 1)), int(size) //nolint:gosec // both bounded to 31 bits by nonNegative
	if size == 0 {
		f.PageSize = DefaultPageSize
	}
	sortBy, err := nonNegative(rf.SortBy, "sortBy", math.MaxInt32)
	if err != nil {
		return Filter{}, err
	}
	sortOrder, err := nonNegative(rf.SortOrder, "sortOrder", math.MaxInt32)
	if err != nil {
		return Filter{}, err
	}
	f.SortBy, f.SortOrder = SortBy(sortBy), SortOrder(sortOrder) //nolint:gosec // both bounded to 31 bits by nonNegative
	return f, nil
}

// nonNegative is a member's number, 0 when it is absent or null, refused when it is negative or above limit.
func nonNegative(v *int64, member string, limit int64) (int64, error) {
	switch {
	case v == nil:
		return 0, nil
	case *v < 0:
		return 0, invalid(fmt.Sprintf("%s is negative", member))
	case *v > limit:
		return 0, invalid(fmt.Sprintf("%s is larger than %d", member, limit))
	}
	return *v, nil
}

// jsonProblem says what encoding/json found wrong, without the value it found.
func jsonProblem(err error) string {
	var typeErr *json.UnmarshalTypeError
	var syntaxErr *json.SyntaxError
	switch {
	case errors.As(err, &typeErr):
		return fmt.Sprintf("the member %s is not a %s", typeErr.Field, typeName(typeErr))
	case errors.As(err, &syntaxErr):
		return fmt.Sprintf("the body is no JSON (at byte %d)", syntaxErr.Offset)
	}
	return "the body is no JSON of the gallery's shape"
}

func typeName(e *json.UnmarshalTypeError) string {
	switch e.Type.Kind().String() {
	case "int64":
		return "whole number"
	case "string":
		return "text"
	case "slice":
		return "list"
	case "struct":
		return "object"
	}
	return e.Type.String()
}

func invalid(why string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeVSXInvalidQuery, "The extension query is refused: "+why+".")
}

func tooLarge(why string) *errs.Error {
	return errs.E(errs.TooLarge, errs.CodeVSXQueryTooLarge, "The extension query is too large: "+why+".")
}
