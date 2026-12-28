package tfprovider

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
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
	versionChanged     bool // the planned version is not the one the stored value has
	destinationChanged bool // a member of credentialDestinations changed
	stored             bool // the state's read says a sealed value is stored
}

// send is the rule of R-TFP-008: a value the configuration gives is sent when its version is not the stored one (it was raised, or
// another writer replaced the value), when the upstream that receives it changes and when the server holds none (it was removed in
// the screen); otherwise the stored value stays and nothing of it is sent. A create sends every value it is given.
func (w secretWrite) send() bool {
	return w.given && (w.versionChanged || w.destinationChanged || !w.stored)
}

// The version of a write-only value (Q-TFP-7780): a number the provider sends beside the value, the server stores and the read shows.
// The state holds the stored one, so a value another writer replaced, whose version is another or none, differs from the plan's.

// maxSecretVersion is the largest version the server stores: the largest integer every JSON reader holds exactly.
const maxSecretVersion = 1<<53 - 1

// sealedJSON is a sealed value as a write sends it, with the planned version.
func sealedJSON(value string, version attr.Value) map[string]any {
	out := map[string]any{"value": value}
	if v, ok := version.(types.Int64); ok && !v.IsNull() && !v.IsUnknown() {
		out["version"] = v.ValueInt64()
	}
	return out
}

// givesValue reports whether the configuration gives the secret's write-only argument a value: a string, or a map with a name in it.
func givesValue(wo attr.Value) bool {
	if wo == nil || wo.IsNull() {
		return false
	}
	if m, ok := wo.(types.Map); ok && !m.IsUnknown() {
		return len(m.Elements()) > 0
	}
	return true
}

// plannedVersion is the planned version of the secret: the configured one; 0 for a value given without one; none beside a reference;
// else what the state holds, because without a value nothing is sent that could change it.
func plannedVersion(s secretMember, cfg, state map[string]attr.Value) attr.Value {
	if v, ok := cfg[s.woVersionName()].(types.Int64); ok && !v.IsNull() {
		return v
	}
	wo := cfg[s.woName()]
	if givesValue(wo) {
		if wo.IsUnknown() {
			return types.Int64Unknown()
		}
		return types.Int64Value(0)
	}
	if ref, ok := attrAt(cfg, s.parents, s.f.name+suffixSecretRef).(types.String); ok && !ref.IsNull() {
		return types.Int64Null()
	}
	if v, ok := state[s.woVersionName()].(types.Int64); ok {
		return v
	}
	return types.Int64Null()
}

// storedVersion is the version of the stored value a document shows. A list of named values without a stored one keeps the prior.
func storedVersion(fs []field, s secretMember, doc map[string]any, prior attr.Value) attr.Value {
	raw := at(doc, s.pointer(fs))
	if s.f.kind != kindNamedValues {
		return secretVersion(raw)
	}
	if v, sealed := namedVersion(s.f, raw); sealed {
		return v
	}
	return priorOr(prior, types.Int64Type)
}

// validateVersion refuses the version of a value the configuration does not give: nothing would be sent, and the plan would show the
// version as a change for ever once another writer replaced the value.
func validateVersion(s secretMember, cfg map[string]attr.Value, diags *diag.Diagnostics) {
	v, wo := cfg[s.woVersionName()], cfg[s.woName()]
	if v == nil || v.IsNull() || v.IsUnknown() || (wo != nil && !wo.IsNull()) {
		return
	}
	diags.AddAttributeError(path.Root(s.woVersionName()), "A version without a value",
		fmt.Sprintf("%s is the version of %s, which is not given; give the value, or leave the version out to keep the stored value.",
			s.woVersionName(), s.woName()))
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
// one (R-TFP-008, Q-TFP-44). The map's names are the sensitive elements: a value goes on create, when the version is not the stored
// one, when what receives it changes and for a name the server holds no value of; otherwise {"set": true} keeps the stored one, and the
// list is sent only when it differs from the state's. Without the map, the merge patch's list (patchOf) keeps every stored value.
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
	send := map[string]map[string]any{}
	for n, v := range values {
		if resend || !stored[n] {
			send[n] = sealedJSON(v, plan[s.woVersionName()])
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
