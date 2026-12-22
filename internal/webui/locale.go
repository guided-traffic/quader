package webui

import (
	"slices"
	"sort"
	"strconv"
	"strings"
)

// negotiate picks the locale for an Accept-Language header value out of the served locales. A
// tag matches a locale exactly (case-insensitive) or through its primary subtag, so "de-DE"
// selects "de". It returns "" when no listed tag matches.
func negotiate(header string, locales []string) string {
	type entry struct {
		tag string
		q   float64
	}
	var entries []entry
	for _, part := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" || tag == "*" {
			continue
		}
		q := 1.0
		if v, ok := strings.CutPrefix(strings.ReplaceAll(strings.TrimSpace(params), " ", ""), "q="); ok {
			parsed, err := strconv.ParseFloat(v, 64)
			if err != nil {
				continue
			}
			q = parsed
		}
		if q <= 0 {
			continue
		}
		entries = append(entries, entry{tag, q})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].q > entries[j].q })

	for _, e := range entries {
		for _, l := range locales {
			if strings.EqualFold(l, e.tag) {
				return l
			}
		}
		primary, _, _ := strings.Cut(e.tag, "-")
		for _, l := range locales {
			if strings.EqualFold(l, primary) {
				return l
			}
		}
	}
	return ""
}

// Choose answers the locale of a request whose address names none (R-UI-001, R-BAS-117), out of the served locales: the first language
// of its Accept-Language header that is served, else the first of defaults that is: the installation's, then the factory's. It is ""
// when none is served. Every page written in a visitor's language asks it, so that they all agree.
func Choose(header string, locales []string, defaults ...string) string {
	if l := negotiate(header, locales); l != "" {
		return l
	}
	for _, d := range defaults {
		if slices.Contains(locales, d) {
			return d
		}
	}
	return ""
}
