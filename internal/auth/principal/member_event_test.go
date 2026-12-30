package principal

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/guided-traffic/quader/internal/audit"
)

// TestR_BAS_015_AMembershipEventNamesEachMemberByID: a changed membership in the details of group.members.changed is what the event's
// schema says, the member's ID included, and one without its ID is not.
func TestR_BAS_015_AMembershipEventNamesEachMemberByID(t *testing.T) {
	et, ok := audit.Lookup(audit.EventGroupMembersChanged)
	if !ok {
		t.Fatal("group.members.changed is not registered")
	}
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(et.Schema))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("event.json", doc); err != nil {
		t.Fatal(err)
	}
	schema, err := c.Compile("event.json")
	if err != nil {
		t.Fatal(err)
	}
	validate := func(d map[string]any) error {
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		v, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return schema.Validate(v)
	}
	alice := memberChange{id: "0192f1c4-0000-7000-8000-0000000000c1", name: "alice", kind: KindUser, source: "manual"}
	bot := memberChange{id: "0192f1c4-0000-7000-8000-0000000000c2", name: "sa:ci-bot", kind: KindServiceAccount, add: true, source: "scim"}
	if got := alice.ref(); got != (memberRefJSON{Member: "alice", MemberID: alice.id, Source: "manual"}) {
		t.Errorf("the reference of a change is %+v", got)
	}
	if err := validate(map[string]any{"removed": []memberRefJSON{alice.ref()}, "added": []memberRefJSON{bot.ref()}, "membersExternal": true}); err != nil {
		t.Errorf("the details do not validate: %v", err)
	}
	if err := validate(map[string]any{"removed": []map[string]string{{"member": "alice", "source": "manual"}}}); err == nil {
		t.Error("a member without its ID validates")
	}
}
