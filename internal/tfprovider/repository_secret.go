package tfprovider

import (
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The write-only secrets of a repository (R-TFP-008, Q-TFP-7). A secret member's value, or the values of a list of named values by
// name, is a write-only argument: Terraform hands it to the provider with the configuration and keeps it out of the plan and the
// state, so the provider decides at every write whether to send it.

// credentialDestinations are the members whose change makes the server refuse to keep a stored secret (Q-REPO-503, 422
// secret_value_required): the upstream URL, the further hosts, the credentials on redirects, Ansible's token endpoint, the SSH hosts
// a remote pins (Q-REPO-740, Q-TF-120) and the lists of what a source key may read (Q-TF-22300). A change of any of them sends the value
// again.
func credentialDestinations() []string {
	return []string{
		"/remote/url", "/remote/extraHosts", "/remote/forwardAuthOnRedirect", "/remote/sources/ssh/knownHosts", "/ansible/authUrl",
		"/remote/sources/ssh/allowedRepositories", "/remote/sources/s3/allowedBuckets", "/remote/sources/gcs/allowedBuckets",
	}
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

// namedToSend is the list a write sends of a list of named values whose write-only map the configuration gives, and whether it sends
// one (R-TFP-008, Q-TFP-44). The map's names are the sensitive elements: a value goes on create, when the version changes, when what
// receives it changes and for a name the server holds no value of; otherwise {"set": true} keeps the stored one, and the list is sent
// only when it differs from the state's. Without the map, the merge patch's list (patchOf) keeps every stored value.
func namedToSend(fs []field, s secretMember, cfg, plan, state map[string]attr.Value, create bool) ([]any, bool) {
	wo, ok := cfg[s.woName()].(types.Map)
	if !ok || wo.IsNull() || wo.IsUnknown() {
		return nil, false
	}
	values := stringMap(wo)
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	before := attrsAt(state, s.parents)
	stored := map[string]bool{}
	for _, n := range namesOf(before[s.f.name+suffixSet]) {
		stored[n] = true
	}
	resend := create || !valueOr(plan[s.woVersionName()]).Equal(valueOr(state[s.woVersionName()])) || destinationChanged(fs, plan, state)
	send := map[string]string{}
	for n, v := range values {
		if resend || !stored[n] {
			send[n] = v
		}
	}
	after := attrsAt(plan, s.parents)
	vals := map[string]attr.Value{s.f.name + suffixSet: setOf(names)}
	for _, n := range []string{s.f.name, s.f.name + suffixSecretRef} {
		// A list or a map the plan does not know is none on a create and the state's on an update.
		switch v := after[n]; {
		case v != nil && !v.IsUnknown():
			vals[n] = v
		case !create:
			vals[n] = before[n]
		}
	}
	doc, _ := namedDocument(s.f, vals, send)
	if !create && len(send) == 0 {
		if was, _ := namedDocument(s.f, before, nil); reflect.DeepEqual(doc, was) {
			return nil, false
		}
	}
	return doc, true
}

// plannedSealed is the plan of a list of named values' <member>_set (R-TFP-008): the names of the write-only map where the
// configuration gives it, so a value removed in the screen plans it again; without the map, the stored names that the plan names
// neither as plain nor by reference. Unknown where the plan does not tell.
func plannedSealed(s secretMember, cfg, plan, state map[string]attr.Value) types.Set {
	switch wo := cfg[s.woName()]; {
	case wo != nil && wo.IsUnknown():
		return types.SetUnknown(types.StringType)
	case wo != nil && !wo.IsNull():
		names := []string{}
		for n := range stringMap(wo) {
			names = append(names, n)
		}
		return setOf(names)
	}
	stored := namesOf(attrsAt(state, s.parents)[s.f.name+suffixSet])
	if len(stored) == 0 {
		return setOf(nil)
	}
	after := attrsAt(plan, s.parents)
	taken, ok := namedPlainNames(s.f, after[s.f.name])
	refs := after[s.f.name+suffixSecretRef]
	if !ok || (refs != nil && refs.IsUnknown()) {
		return types.SetUnknown(types.StringType)
	}
	for n := range stringMap(refs) {
		taken[strings.ToLower(n)] = true
	}
	var keep []string
	for _, n := range stored {
		if !taken[strings.ToLower(n)] {
			keep = append(keep, n)
		}
	}
	return setOf(keep)
}

// attrsAt are the attributes of the object at the path of attribute names; empty where an object on the way is null or unknown.
func attrsAt(vals map[string]attr.Value, parents []string) map[string]attr.Value {
	for _, p := range parents {
		vals = objectAttrs(vals[p])
	}
	return vals
}
