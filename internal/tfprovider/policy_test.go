package tfprovider

import (
	"strings"
	"testing"
)

const mappingPrincipal = "ci:gitlab/web/release"

// policyWith is policyJSON with one entry more.
func policyWith(principal, actions string) string {
	return strings.Replace(policyJSON, `"actions":["read"]}]`, `"actions":["read"]},{"principal":"`+principal+`","actions":[`+actions+`]}]`, 1)
}

// TestR_TFP_009_AMappingsEntryIsTheMappings: the entry a CI mapping's save writes into the policy it lists stands in mapping_entries, plans
// no change and stays when the entries are written. An entry that gives a mapping more is a change, whose apply leaves what the mapping
// wrote; an entry of anyone else that the code does not name is one that goes; and an entry the code names is the code's.
func TestR_TFP_009_AMappingsEntryIsTheMappings(t *testing.T) {
	const patch = `PATCH /api/v1/projects/web/policies/publishers {"entries":[`
	group := func(actions string) string { return `{"principal":"group:web","actions":[` + actions + `]}` }
	mapping := func(actions string) string {
		return `{"principal":"` + mappingPrincipal + `","actions":[` + actions + `]}`
	}
	named := func(actions ...any) map[string]any {
		c := policyConfig("read")
		c["entries"] = append(c["entries"].([]any), map[string]any{"principal": mappingPrincipal, "actions": actions})
		return c
	}
	bound := policyWith(mappingPrincipal, `"read"`)
	wider := policyWith(mappingPrincipal, `"deploy","read"`)
	for _, c := range []struct {
		what, stored string
		// before is the configuration applied before the plan, nil for an imported policy.
		before, config map[string]any
		next, want     string // the write and what the server holds after it; "" for none
		held           string // mapping_entries afterwards
	}{
		{"the mapping's entry", bound, nil, policyConfig("read"), "", "", mappingPrincipal},
		{
			"the code's entries change", bound, nil, policyConfig("write"),
			strings.Replace(bound, `"group:web","actions":["read"]`, `"group:web","actions":["annotate","deploy","read"]`, 1),
			patch + mapping(`"read"`) + `,` + group(`"write"`) + `]}`, mappingPrincipal,
		},
		{"an entry that gives the mapping more", wider, nil, policyConfig("read"), bound, patch + mapping(`"read"`) + `,` + group(`"read"`) + `]}`, mappingPrincipal},
		{"an entry of anyone else", policyWith("user:bob", `"read"`), nil, policyConfig("read"), policyJSON, patch + group(`"read"`) + `]}`, ""},
		{"an entry the code names", wider, nil, named("read", "deploy"), "", "", ""},
		{"an entry the code names with read, stored with more", wider, nil, named("read"), bound, patch + mapping(`"read"`) + `,` + group(`"read"`) + `]}`, ""},
		{"an entry with read the code no longer names", wider, named("read"), policyConfig("read"), policyJSON, patch + group(`"read"`) + `]}`, ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			next := []string{c.next}
			if c.before != nil {
				next = []string{bound, c.next}
			}
			o := newObject(t, &object{doc: c.stored, next: next})
			r := newRun(t, o, "quader_project_policy")
			r.adopt("web/publishers")
			if c.before != nil {
				if s := r.apply(r.plan(c.before)); s != "" {
					t.Fatal(s)
				}
				r.settled(c.before)
			}
			o.writes()
			p := r.plan(c.config)
			if p.changes != (c.want != "") {
				t.Fatalf("the plan changes %v, want %v", p.changes, c.want != "")
			}
			if p.changes {
				if s := r.apply(p); s != "" {
					t.Fatal(s)
				}
				if got, _ := o.writes(); len(got) != 1 || got[0] != c.want {
					t.Errorf("the apply sent %q, want %q", got, c.want)
				}
			}
			r.settled(c.config)
			if got := attribute(t, r.state, "mapping_entries"); !strings.Contains(got, c.held) || c.held == "" && strings.Contains(got, "ci:") {
				t.Errorf("mapping_entries is %s, want %q", got, c.held)
			}
		})
	}
}
