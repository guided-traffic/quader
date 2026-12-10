package claims

import (
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/qname"
)

// ScopeItem is one item of the `scope` request parameter of the exchange (R-CI-007, Q-CI-2):
// `<action>` or `<action>:<repository selector>`. An item without selector stands for `@any`.
type ScopeItem struct {
	Action   Action
	Selector string
}

// String is the item in the request grammar.
func (i ScopeItem) String() string {
	if i.Selector == "" {
		return string(i.Action)
	}
	return string(i.Action) + ":" + i.Selector
}

// selector is the item's selector, "@any" for an item without one.
func (i ScopeItem) selector() string {
	if i.Selector == "" {
		return "@any"
	}
	return i.Selector
}

// MaxScopeItems is the number of distinct items a request may carry (the grant limit of R-AUTH-024).
const MaxScopeItems = 50

func scopeMalformed(detail string) *Error { return refuse(reason.ScopeMalformed, "", detail) }

// ParseScope parses the space-delimited scope string: items are case-sensitive and split at the first
// ":"; duplicates are dropped; an unknown action, `manage`, an empty item or more than MaxScopeItems
// items is an *Error with reason scope_malformed. The selector is not resolved here: the exchange
// checks that a key selector names an existing repository (scope_malformed).
//
// The empty string is no scope (nil items). An item holds only the characters of an OAuth scope
// token (RFC 6749 §3.3: printable ASCII without `"` and `\`), and its selector the syntax of
// R-AUTHZ-004 as every instance context writes it (`<project>/<key>`, `<project>/<key pattern>`, a class,
// a format filter on a pattern or class; a bare key is scope_malformed).
func ParseScope(s string) ([]ScopeItem, error) {
	items, _, err := parseScope(s, false)
	return items, err
}

// ScopeAdmin is the scope item of an exchange that asks for the provisioning tier (ci-federation.md R-CI-040, Q-CI-121): with
// it a provisioning choice that matches contributes to the token, without it no provisioning choice is looked at. It takes no
// selector: what the choice administers is the choice's, never the request's.
const ScopeAdmin = "admin"

// ParseRequestScope is [ParseScope] of the exchange's and the dry run's scope parameter, which may also carry the item admin
// once or more (admin reports it); `admin:<anything>` is scope_malformed.
func ParseRequestScope(s string) (items []ScopeItem, admin bool, err error) {
	return parseScope(s, true)
}

func parseScope(s string, withAdmin bool) (out []ScopeItem, admin bool, err error) {
	if s == "" {
		return nil, false, nil
	}
	seen := map[string]bool{}
	for i, raw := range strings.Split(s, " ") {
		if withAdmin && raw == ScopeAdmin {
			admin = true
			continue
		}
		if withAdmin && strings.HasPrefix(raw, ScopeAdmin+":") {
			return nil, false, scopeMalformed("scope item " + strconv.Itoa(i+1) + " gives admin a selector; admin stands alone, and the provisioning choice names what it administers")
		}
		item, err := parseScopeItem(raw, i)
		if err != nil {
			return nil, false, err
		}
		if seen[raw] {
			continue
		}
		seen[raw] = true
		out = append(out, item)
		if len(out) > MaxScopeItems {
			return nil, false, scopeMalformed("the scope holds more than " + strconv.Itoa(MaxScopeItems) + " distinct items")
		}
	}
	return out, admin, nil
}

func parseScopeItem(raw string, i int) (ScopeItem, error) {
	at := "scope item " + strconv.Itoa(i+1)
	if raw == "" {
		return ScopeItem{}, scopeMalformed(at + " is empty (items are separated by one space)")
	}
	for j := 0; j < len(raw); j++ {
		if c := raw[j]; c < 0x21 || c > 0x7e || c == '"' || c == '\\' {
			return ScopeItem{}, scopeMalformed(at + " holds a character that is not allowed in an OAuth scope")
		}
	}
	action, selector, hasSelector := strings.Cut(raw, ":")
	a := Action(action)
	if !a.Valid() {
		return ScopeItem{}, scopeMalformed(at + " names the action " + strconv.Quote(action) + "; a CI token holds read, annotate, deploy, overwrite or delete, never manage")
	}
	if hasSelector {
		if _, err := parseSelector(selector, qname.Context{}); err != nil {
			return ScopeItem{}, scopeMalformed(at + " has an invalid repository selector: " + err.Error())
		}
	}
	return ScopeItem{Action: a, Selector: selector}, nil
}

// Narrow intersects the rendered grants with the requested items (R-CI-007 step 8): the result holds
// only the actions the items admit, an item that admits no action any grant holds is an *Error with
// reason scope_not_granted, and no partial token is issued. Policy and group grants are not known to
// this package, so their actions are asked through held: held(action, selector) reports whether the
// matched grants at exchange time hold the action on the selector. The returned Rendered keeps
// Policies and Groups and the narrowed inline grants; the stored token scope is built from the items
// by the exchange (`{"inherit": false, "repositories": [...]}`).
//
// An inline grant holds an item when it has the item's action on a selector that covers the item's
// as far as the text tells (the same selector, `@any`, a key pattern matching the item's key);
// everything the text cannot decide (a class or a format filter against a key) is held's to answer,
// with the repository index. An inline grant keeps, per selector, the actions of the items whose
// selector may overlap it; the stored scope is the exact ceiling at use time (R-AUTHZ-013). No items is
// no narrowing.
func Narrow(r Rendered, items []ScopeItem, held func(Action, string) bool) (Rendered, error) {
	if len(items) == 0 {
		return r, nil
	}
	for _, it := range items {
		if !inlineHolds(r.Inline, it) && (held == nil || !held(it.Action, it.selector())) {
			return Rendered{}, notGranted(it)
		}
	}
	return Rendered{Policies: r.Policies, Groups: r.Groups, Inline: narrowInline(r.Inline, items)}, nil
}

func notGranted(it ScopeItem) *Error {
	return refuse(reason.ScopeNotGranted, "", "the scope item "+strconv.Quote(it.String())+" admits no action the matched grants hold")
}

// NarrowFrozen is Narrow over every contributing mapping of a bundle (R-CI-009 unites one match per
// tier): an item is granted when the inline grants of any mapping hold it, or held does; then each mapping's inline grants are narrowed as Narrow narrows them.
func NarrowFrozen(f Frozen, items []ScopeItem, held func(Action, string) bool) (Frozen, error) {
	if len(items) == 0 {
		return f, nil
	}
	for _, it := range items {
		granted := false
		for _, m := range f.Contributions {
			granted = granted || inlineHolds(m.Inline, it)
		}
		if !granted && (held == nil || !held(it.Action, it.selector())) {
			return Frozen{}, notGranted(it)
		}
	}
	out := f
	out.Contributions = make([]FrozenMapping, len(f.Contributions))
	for i, m := range f.Contributions {
		m.Inline = narrowInline(m.Inline, items)
		out.Contributions[i] = m
	}
	return out, nil
}

func inlineHolds(grants []InlineGrant, it ScopeItem) bool {
	for _, g := range grants {
		if !slices.Contains(g.Actions, it.Action) {
			continue
		}
		for _, s := range g.Repositories {
			if covers(s, it.selector()) {
				return true
			}
		}
	}
	return false
}

// narrowInline keeps, for each grant and each of its selectors, the grant's actions that an item
// with a possibly overlapping selector names. Selectors left with the same actions stay one grant;
// a selector left with none is dropped, and so is a grant left with no selector.
func narrowInline(grants []InlineGrant, items []ScopeItem) []InlineGrant {
	var out []InlineGrant
	for _, g := range grants {
		var groups [][]Action
		var sels [][]string
		for _, s := range g.Repositories {
			var kept []Action
			for _, a := range g.Actions {
				if !slices.Contains(kept, a) && slices.ContainsFunc(items, func(it ScopeItem) bool {
					return it.Action == a && !disjoint(s, it.selector())
				}) {
					kept = append(kept, a)
				}
			}
			if len(kept) == 0 {
				continue
			}
			i := slices.IndexFunc(groups, func(k []Action) bool { return slices.Equal(k, kept) })
			if i < 0 {
				groups, sels = append(groups, kept), append(sels, nil)
				i = len(groups) - 1
			}
			sels[i] = append(sels[i], s)
		}
		for i, kept := range groups {
			c := g.clone()
			c.Repositories, c.Actions = sels[i], kept
			out = append(out, c)
		}
	}
	return out
}

// FormatScope renders the `scope` member of the exchange response (R-CI-007): one item per action and
// repository selector of the effective grants after narrowing, selectors as written in the
// grants, in a stable order. Package and path patterns are not shown.
//
// The items are those of the inline grants, grant by grant, selector by selector, in the grant's
// action order, each once. Policy and group grants are not known here: the exchange puts their items
// in front, as the example of R-CI-007 shows.
func FormatScope(r Rendered) string {
	return strings.Join(scopeItems(nil, r.Inline), " ")
}

// InlineScope is FormatScope over every contributing mapping of a bundle, in the order of the contributions.
func (f Frozen) InlineScope() string {
	var items []string
	for _, m := range f.Contributions {
		items = scopeItems(items, m.Inline)
	}
	return strings.Join(items, " ")
}

func scopeItems(items []string, grants []InlineGrant) []string {
	for _, g := range grants {
		for _, s := range g.Repositories {
			for _, a := range g.Actions {
				item := string(a) + ":" + s
				if !slices.Contains(items, item) {
					items = append(items, item)
				}
			}
		}
	}
	return items
}

// Freeze builds the contribution of one matched mapping to a token (Q-CI-17): the mapping's identity as m gives it
// (reference, ID, tier, project, grant version and the IDs of the groups it lists, R-CI-013) and its rendered inline
// grants. A project tier lists no groups (Q-CI-26). The
// kinds of R-CI-024 that the exchange resolved pass as m carries them: the triggering user, the service accounts, the claim
// groups and their read cap (Q-CI-106); Frozen.Check holds their tiers.
func Freeze(m FrozenMapping, r Rendered) FrozenMapping {
	project := m.Project
	inline := make([]InlineGrant, 0, len(r.Inline))
	for _, g := range r.Inline {
		c := g.clone()
		if project != nil {
			// A project mapping writes bare keys; the token carries instance selectors, which the
			// engine and the scope items of the exchange read in one context (R-CI-007, Q-AUTHZ-216).
			for i, s := range c.Repositories {
				c.Repositories[i] = instanceForm(project.Key, s)
			}
		}
		inline = append(inline, c)
	}
	out := FrozenMapping{
		Ref: m.Ref, ID: m.ID, Tier: m.Tier, Project: project, GrantVersion: m.GrantVersion, Inline: inline,
		TriggeringUser: m.TriggeringUser, ServiceAccounts: slices.Clone(m.ServiceAccounts), ClaimGroups: slices.Clone(m.ClaimGroups),
		DerivedReadOnly: m.DerivedReadOnly, Writer: m.Writer, WriterWasExternal: m.WriterWasExternal, Provisioning: m.Provisioning,
	}
	if project == nil {
		out.Groups = slices.Clone(m.Groups)
	}
	return out
}
