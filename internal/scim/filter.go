package scim

import (
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/principal"
)

// The filter grammar Quader supports (R-AUTH-039): one comparison `<attribute> eq "<value>"`, the operator in any case, the
// attribute one of a resource's filterable attributes in any case, the value a JSON string. What identity providers send to find a
// resource before they create it (userName, externalId, displayName) is covered; every other expression is 400 invalidFilter.

// attrSet names a resource's filterable attributes: the spelling of an attribute given in any case, and whether it is one.
type attrSet func(lower string) (string, bool)

// userFilterAttrs are a user's filterable attributes.
func userFilterAttrs(lower string) (string, bool) {
	switch lower {
	case "username":
		return "userName", true
	case "externalid":
		return "externalId", true
	case "id":
		return "id", true
	}
	return "", false
}

// groupFilterAttrs are a group's filterable attributes.
func groupFilterAttrs(lower string) (string, bool) {
	switch lower {
	case "displayname":
		return "displayName", true
	case "externalid":
		return "externalId", true
	case "id":
		return "id", true
	}
	return "", false
}

// valueAttr is the one attribute of a member filter in a path.
func valueAttr(lower string) (string, bool) { return "value", lower == "value" }

// parseFilter reads a filter against the attributes attrs; an empty filter is no filter. ok is false for an expression outside
// the grammar.
func parseFilter(raw string, attrs attrSet) (principal.SCIMFilter, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return principal.SCIMFilter{}, true
	}
	attr, rest, found := strings.Cut(s, " ")
	if !found {
		return principal.SCIMFilter{}, false
	}
	name, known := attrs(strings.ToLower(attr))
	if !known {
		return principal.SCIMFilter{}, false
	}
	op, value, found := strings.Cut(strings.TrimLeft(rest, " "), " ")
	if !found || !strings.EqualFold(op, "eq") {
		return principal.SCIMFilter{}, false
	}
	value = strings.TrimSpace(value)
	var v string
	if len(value) < 2 || value[0] != '"' || json.Unmarshal([]byte(value), &v) != nil {
		return principal.SCIMFilter{}, false
	}
	return principal.SCIMFilter{Attr: name, Value: v}, true
}

// memberPathValue reads the member a value filter of a path names, `members[value eq "<id>"]`, as Okta and others remove one
// member; ok is false for any other path.
func memberPathValue(path string) (string, bool) {
	p := strings.TrimSpace(path)
	head, rest, found := strings.Cut(p, "[")
	if !found || !strings.EqualFold(strings.TrimSpace(head), "members") || !strings.HasSuffix(rest, "]") {
		return "", false
	}
	f, ok := parseFilter(strings.TrimSuffix(rest, "]"), valueAttr)
	if !ok || f.Attr != "value" {
		return "", false
	}
	return f.Value, true
}
