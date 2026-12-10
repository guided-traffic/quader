package tfprovider

import (
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The write-only secrets of a repository (R-TFP-008, Q-TFP-7). A secret member's value is a write-only argument: Terraform hands it
// to the provider with the configuration and keeps it out of the plan and the state, so the provider decides at every write
// whether to send it.

// credentialDestinations are the members whose change makes the server refuse to keep a stored secret (Q-REPO-503, 422
// secret_value_required): the upstream URL, the hosts that receive the credentials, the credentials on redirects and Ansible's token
// endpoint. A change of any of them sends the value again.
func credentialDestinations() []string {
	return []string{"/remote/url", "/remote/extraHosts", "/remote/forwardAuthOnRedirect", "/ansible/authUrl"}
}

// secretWrite is what decides whether an update sends a secret's write-only value.
type secretWrite struct {
	given              bool // the configuration gives the write-only value
	versionChanged     bool // its version trigger changed
	destinationChanged bool // a member of credentialDestinations changed
	stored             bool // the state's read says a sealed value is stored
}

// send is the rule of R-TFP-008: a value the configuration gives is sent when its version changes, when the upstream that receives
// it changes and when the server holds none (it was removed in the screen); otherwise the stored value stays and nothing of it is
// sent. A create sends every value it is given.
func (w secretWrite) send() bool {
	return w.given && (w.versionChanged || w.destinationChanged || !w.stored)
}

// secretToSend is the value an update sends for the secret, and whether it sends one.
func secretToSend(fs []field, s secretMember, cfg, plan, state map[string]attr.Value) (string, bool) {
	wo, _ := cfg[s.woName()].(types.String)
	stored, _ := attrAt(state, s.parents, s.f.name+suffixSet).(types.Bool)
	w := secretWrite{
		given:              known(wo),
		versionChanged:     !valueOr(plan[s.woVersionName()]).Equal(valueOr(state[s.woVersionName()])),
		destinationChanged: destinationChanged(fs, plan, state),
		stored:             stored.ValueBool(),
	}
	if !w.send() {
		return "", false
	}
	return wo.ValueString(), true
}

// valueOr is the value, or a null string for none.
func valueOr(v attr.Value) attr.Value {
	if v == nil {
		return types.StringNull()
	}
	return v
}

// destinationChanged reports whether a member of credentialDestinations differs between the state's document and the plan's. A
// planned value not yet known counts as changed: sending a value once more costs nothing, keeping one the server refuses fails.
func destinationChanged(fs []field, plan, state map[string]attr.Value) bool {
	p, s := documentOf(fs, plan), documentOf(fs, state)
	for _, ptr := range credentialDestinations() {
		if !reflect.DeepEqual(at(p, ptr), at(s, ptr)) {
			return true
		}
	}
	return false
}

// at is the value at the JSON pointer of a document, nil where there is none.
func at(doc map[string]any, pointer string) any {
	var cur any = doc
	for _, seg := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[seg]
	}
	return cur
}
