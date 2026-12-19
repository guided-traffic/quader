package odata

import (
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

// CodeQueryUnsupported is the code of every query this package does not read (R-NUGET-042, Q-NUGET-220): a 400 whose message
// names the part.
const CodeQueryUnsupported = errs.CodeNuGetV2QueryUnsupported

// The pages of an answer (R-NUGET-042, Q-NUGET-221): a $top is honoured up to MaxTop; without one an answer holds DefaultPage
// entries and a next link when more follow.
const (
	MaxTop      = 6000
	DefaultPage = 100
)

// Function is the resource a query is sent to (R-NUGET-040).
type Function uint8

// The resources that read a query.
const (
	// FindPackagesByID is FindPackagesById(): the versions of one ID, named by the parameter id.
	FindPackagesByID Function = iota + 1
	// Search is Search(): a search by searchTerm.
	Search
	// Packages is Packages(): the list.
	Packages
	// PackageByKey is Packages(Id='<id>',Version='<version>'): one version.
	PackageByKey
)

var functionNames = [...]string{FindPackagesByID: "FindPackagesById", Search: "Search", Packages: "Packages", PackageByKey: "Packages"}

// String is the name of the resource as a feed's title and a next link spell it.
func (f Function) String() string { return functionNames[f] }

// Order is a $orderby the parser reads.
type Order uint8

// The orders. OrderNone leaves the order to the resource: an ID's versions newest first, a search by relevance (R-NUGET-042).
const (
	OrderNone Order = iota
	OrderID
	OrderIDDesc
	OrderVersion
	OrderVersionDesc
)

var orderTexts = [...]string{OrderID: "Id", OrderIDDesc: "Id desc", OrderVersion: "NormalizedVersion", OrderVersionDesc: "NormalizedVersion desc"}

// Compare orders two rows by the order asked, then by ID and version, so that a page boundary loses and repeats no entry
// (R-NUGET-042). OrderNone compares by ID and version alone; a resource with an order of its own sorts before it pages.
func (o Order) Compare(a, b *Row) int {
	byID := func() int { return strings.Compare(fold(PropID, a.ID), fold(PropID, b.ID)) }
	byVersion := func() int { return version.Compare(a.Version, b.Version) }
	var c int
	switch o {
	case OrderIDDesc:
		c = -byID()
	case OrderVersion:
		c = byVersion()
	case OrderVersionDesc:
		c = -byVersion()
	}
	if c == 0 {
		c = byID()
	}
	if c == 0 {
		c = byVersion()
	}
	return c
}

// Query is a v2 request's query as the parser read it (R-NUGET-042).
type Query struct {
	Function Function
	// Filter is the $filter, nil when the request names none.
	Filter  *Filter
	OrderBy Order
	// Skip is $skip, 0 when absent. Top is $top when HasTop; without it an answer holds DefaultPage entries.
	Skip, Top int
	HasTop    bool
	// InlineCount is $inlinecount=allpages: the answer carries the total as m:count.
	InlineCount bool
	// ID is the parameter id of FindPackagesById(), its quotes taken off.
	ID string
	// SearchTerm is the parameter searchTerm of Search(), its quotes taken off; Words and Tags are its words, a word tag:<t>
	// naming a tag equal to <t>.
	SearchTerm  string
	Words, Tags []string
	// TargetFramework is read and ignored (Q-NUGET-220); it is kept to write the query anew.
	TargetFramework string
	// IncludePrerelease is includePrerelease of Search(), false when absent.
	IncludePrerelease bool
	// SemVer2 is semVerLevel 2.0.0 or above: SemVer 2.0.0 versions are visible (R-NUGET-004).
	SemVer2 bool
}

// Limit is the most entries the answer holds: $top, or DefaultPage without one.
func (q Query) Limit() int {
	if q.HasTop {
		return q.Top
	}
	return DefaultPage
}

// Pages reports whether the answer writes a next link when more entries follow: only without $top, since a client that names
// the number pages by $skip itself (Q-NUGET-221).
func (q Query) Pages() bool { return !q.HasTop }

// params are the parameters fn reads; $select is read and ignored by all of them (Q-NUGET-220).
func params(fn Function) []string {
	list := []string{"$filter", "$orderby", "$skip", "$top", "$inlinecount", "$select", "semVerLevel"}
	switch fn {
	case FindPackagesByID:
		return append(list, "id")
	case Search:
		return append(list, "searchTerm", "targetFramework", "includePrerelease")
	case Packages:
		return list
	case PackageByKey:
		return []string{"$select"}
	}
	return nil
}

// ParseQuery reads the query of a request to fn (R-NUGET-042). Every parameter, option, function, property or operator a client
// of R-NUGET-052 does not send, a parameter given twice, a $top above MaxTop and a $filter beyond its bounds answer 400
// nuget_v2_query_unsupported naming the part.
func ParseQuery(fn Function, rawQuery string) (Query, error) {
	q := Query{Function: fn}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return q, unsupported("the query is not a URL query: " + clip(err.Error()))
	}
	// The keys in order, so that a query with several faults is always refused for the same one.
	for _, key := range slices.Sorted(maps.Keys(values)) {
		vs := values[key]
		if !allowed(fn, key) {
			if strings.HasPrefix(key, "$") {
				return q, unsupported("the option " + clip(key) + " is not read")
			}
			return q, unsupported("the parameter " + clip(key) + " is not read by " + fn.String())
		}
		if len(vs) > 1 {
			return q, unsupported("the parameter " + clip(key) + " is given more than once")
		}
		if err := q.set(key, vs[0]); err != nil {
			return q, err
		}
	}
	if fn == FindPackagesByID && !values.Has("id") {
		return q, unsupported("FindPackagesById names no id")
	}
	return q, nil
}

func allowed(fn Function, key string) bool { return slices.Contains(params(fn), key) }

func (q *Query) set(key, v string) error {
	var err error
	switch key {
	case "$filter":
		q.Filter, err = ParseFilter(v)
	case "$orderby":
		q.OrderBy, err = parseOrder(v)
	case "$skip":
		q.Skip, err = parseCount(key, v, math.MaxInt32)
	case "$top":
		q.Top, err = parseCount(key, v, MaxTop)
		q.HasTop = true
	case "$inlinecount":
		switch v {
		case "allpages":
			q.InlineCount = true
		case "none":
		default:
			err = unsupported("$inlinecount " + clip(v) + " is not read")
		}
	case "id":
		q.ID, err = unquoteParam(key, v)
	case "searchTerm":
		if q.SearchTerm, err = unquoteParam(key, v); err == nil {
			q.Words, q.Tags = searchWords(q.SearchTerm)
		}
	case "targetFramework":
		q.TargetFramework, err = unquoteParam(key, v)
	case "includePrerelease":
		q.IncludePrerelease, err = parseBool(key, v)
	case "semVerLevel":
		q.SemVer2, err = parseSemVerLevel(v)
	}
	// $select is read and ignored.
	return err
}

func parseOrder(v string) (Order, error) {
	s := strings.Join(strings.Fields(v), " ")
	switch s {
	case "":
		return OrderNone, nil
	case "Id", "Id asc":
		return OrderID, nil
	case "Id desc":
		return OrderIDDesc, nil
	case "NormalizedVersion", "NormalizedVersion asc":
		return OrderVersion, nil
	case "NormalizedVersion desc":
		return OrderVersionDesc, nil
	}
	return OrderNone, unsupported("$orderby " + clip(v) + " is not read")
}

func parseCount(key, v string, most int) (int, error) {
	n, err := strconv.Atoi(v)
	switch {
	case err != nil || n < 0:
		return 0, unsupported(key + " " + clip(v) + " is no count")
	case n > most:
		return 0, unsupported(key + " " + clip(v) + " is above " + strconv.Itoa(most))
	}
	return n, nil
}

func parseBool(key, v string) (bool, error) {
	switch strings.ToLower(v) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, unsupported(key + " " + clip(v) + " is no boolean")
}

// semVer2 is the semVerLevel from which SemVer 2.0.0 versions are visible.
var semVer2 = version.MustParse("2.0.0")

func parseSemVerLevel(v string) (bool, error) {
	lv, err := version.Parse(v)
	if err != nil {
		return false, unsupported("semVerLevel " + clip(v) + " is no version")
	}
	return version.Compare(lv, semVer2) >= 0, nil
}

// searchWords splits a searchTerm into its words; a word tag:<t> names the tag <t>.
func searchWords(s string) (words, tags []string) {
	for _, w := range strings.Fields(s) {
		if len(w) > len("tag:") && strings.EqualFold(w[:len("tag:")], "tag:") {
			tags = append(tags, w[len("tag:"):])
			continue
		}
		words = append(words, w)
	}
	return words, tags
}

// Encode writes the query anew from what was read, in one order, each value escaped: the text a next link carries and an
// upstream is sent (R-NUGET-042, the security notes). A part that is read and ignored ($select) is left out, and so is a value
// that says what its absence says, but for Search()'s targetFramework. ParseQuery reads the text back to the same query.
func (q Query) Encode() string {
	var b strings.Builder
	add := func(key, value string) {
		if b.Len() > 0 {
			b.WriteByte('&')
		}
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(escape(value))
	}
	if q.Filter != nil {
		add("$filter", q.Filter.String())
	}
	if q.OrderBy != OrderNone {
		add("$orderby", orderTexts[q.OrderBy])
	}
	if q.Function == FindPackagesByID {
		add("id", quote(q.ID))
	}
	if q.SearchTerm != "" {
		add("searchTerm", quote(q.SearchTerm))
	}
	if q.TargetFramework != "" || q.Function == Search {
		// Search() is always asked with its targetFramework, '' when none: a NuGet.Server-based feed (Chocolatey's) breaks off the
		// answer where it writes the next link of a search that names none [V-live].
		add("targetFramework", quote(q.TargetFramework))
	}
	if q.IncludePrerelease {
		add("includePrerelease", "true")
	}
	if q.SemVer2 {
		add("semVerLevel", "2.0.0")
	}
	if q.InlineCount {
		add("$inlinecount", "allpages")
	}
	if q.Skip > 0 {
		add("$skip", strconv.Itoa(q.Skip))
	}
	if q.HasTop {
		add("$top", strconv.Itoa(q.Top))
	}
	return b.String()
}

// NextLink is the address of the page after the one that holds the entries from q.Skip on: feed is <v2feed> (absolute, without
// a trailing slash), and the query is q's, written anew with $skip at next (R-NUGET-042). An upstream's link never is one.
func NextLink(feed string, q Query, next int) string {
	q.Skip = next
	return feed + "/" + q.Function.String() + "()?" + q.Encode()
}

// ParseKey reads the key segment of one version, Packages(Id='<id>',Version='<version>') (R-NUGET-040), and returns its ID and
// version as written. ok is false for any other segment.
func ParseKey(segment string) (pkgID, ver string, ok bool) {
	rest, found := strings.CutPrefix(segment, "Packages(")
	if !found || !strings.HasSuffix(rest, ")") {
		return "", "", false
	}
	rest = rest[:len(rest)-1]
	pkgID, rest, ok = keyPart(rest, "Id=")
	if !ok {
		return "", "", false
	}
	rest, found = strings.CutPrefix(strings.TrimLeft(rest, " "), ",")
	if !found {
		return "", "", false
	}
	ver, rest, ok = keyPart(strings.TrimLeft(rest, " "), "Version=")
	if !ok || rest != "" {
		return "", "", false
	}
	return pkgID, ver, true
}

func keyPart(s, name string) (value, rest string, ok bool) {
	s, found := strings.CutPrefix(s, name)
	if !found {
		return "", "", false
	}
	value, end, ok := unquoteAt(s, 0)
	if !ok {
		return "", "", false
	}
	return value, s[end:], true
}

// quote writes s as an OData string literal: in single quotes, a quote doubled.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// unquoteAt reads the string literal that starts at s[i] (a quote): its value and the index after its closing quote.
func unquoteAt(s string, i int) (string, int, bool) {
	if i >= len(s) || s[i] != '\'' {
		return "", i, false
	}
	var b strings.Builder
	for j := i + 1; j < len(s); j++ {
		if s[j] != '\'' {
			b.WriteByte(s[j])
			continue
		}
		if j+1 < len(s) && s[j+1] == '\'' {
			b.WriteByte('\'')
			j++
			continue
		}
		return b.String(), j + 1, true
	}
	return "", i, false
}

// unquoteParam reads a parameter whose value is one string literal.
func unquoteParam(key, v string) (string, error) {
	s, end, ok := unquoteAt(v, 0)
	if !ok || end != len(v) {
		return "", unsupported(key + " " + clip(v) + " is no quoted text")
	}
	return s, nil
}

// escape escapes a query value; a space is %20, which every client and server reads alike.
func escape(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

func unsupported(detail string) *errs.Error {
	return errs.E(errs.Invalid, CodeQueryUnsupported, detail)
}

// clip quotes a part of a client's text for a message, at most 64 bytes of it.
func clip(s string) string {
	const most = 64
	if len(s) > most {
		s = s[:most] + "…"
	}
	return strconv.Quote(s)
}

func itoa(i int) string { return strconv.Itoa(i) }
