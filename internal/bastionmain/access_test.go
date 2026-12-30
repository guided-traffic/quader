package bastionmain

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

// TestR_BAS_012_EveryKeyOfAnEndpointIsClassified: every key of an endpoint's configuration block is in the list of [EndpointAccess], with
// what a change of it means for the answers a Bastion keeps. A new key fails here until it is added to the list and, when it can refuse
// a caller, to the record. The values outside the block that can refuse one are named beside it, the key ring among them.
func TestR_BAS_012_EveryKeyOfAnEndpointIsClassified(t *testing.T) {
	recorded := []string{"exposure", "cache_fill", "surface", "auth.token_types", "auth.bound_tokens_only", "auth.anonymous"}
	unrecorded := []string{
		"listen", "base_url", "ui_base_url", "trusted_proxies", "pool", "max_in_flight", "tls", "auth.client_certificates",
		"host_roots", "hosts", "wildcard_host", "rate_limit_class", "replica_header",
	}
	var keys []string
	walk := func(typ reflect.Type, prefix string) {
		for i := range typ.NumField() {
			name, _, _ := strings.Cut(typ.Field(i).Tag.Get("yaml"), ",")
			if name != "auth" {
				keys = append(keys, prefix+name)
			}
		}
	}
	walk(reflect.TypeFor[config.Endpoint](), "")
	walk(reflect.TypeFor[config.EndpointAuth](), "auth.")
	for _, k := range keys {
		if slices.Contains(recorded, k) == slices.Contains(unrecorded, k) {
			t.Errorf("the key %s of an endpoint is not classified: can a narrower value refuse a caller a Bastion would still answer?", k)
		}
	}
	if len(keys) != len(recorded)+len(unrecorded) {
		t.Errorf("the endpoint has the keys %v, the list names others", keys)
	}
	// Outside the block: auth.clients.basic.enabled, oci.token_lifetime and the key ring.
	outside := []string{"basic", "registryTokenSeconds", "registryKeys"}
	var members []string
	for i := range reflect.TypeFor[EndpointAccess]().NumField() {
		members = append(members, reflect.TypeFor[EndpointAccess]().Field(i).Tag.Get("json"))
	}
	if len(members) != len(recorded)+len(outside) || slices.ContainsFunc(outside, func(m string) bool { return !slices.Contains(members, m) }) {
		t.Errorf("the record has the members %v, the list names %v and %v", members, recorded, outside)
	}
}

// TestR_BAS_012_AnUnsetKeyIsTheDefaultWrittenOut: an installation that writes the defaults out records the same values as one that does
// not, whatever the order of the token types and of the ring's keys, and the defaults are the widest values.
func TestR_BAS_012_AnUnsetKeyIsTheDefaultWrittenOut(t *testing.T) {
	yes, no := true, false
	written := config.Server{Endpoints: map[string]config.Endpoint{config.DefaultEndpoint: {
		Exposure: "all", CacheFill: &yes,
		Auth: config.EndpointAuth{TokenTypes: []string{"olk", "lnk", "cit", "sat", "pat"}, BoundTokensOnly: &no, Anonymous: &yes},
	}}}
	widest := widestAccess([]string{"3f0c9a51d27be864", "a1b2c3d4e5f60718"})
	got := EndpointAccessOf(written.ResolveEndpoints()[0], true, config.OCI{TokenLifetime: 3600e9}, []string{"a1b2c3d4e5f60718", "3f0c9a51d27be864"})
	if !got.equal(widest) {
		t.Errorf("the defaults written out are %+v, unset %+v", got, widest)
	}
	back, ok := parseEndpointAccess(mustJSON(got))
	if !ok || !back.equal(got) {
		t.Errorf("%+v reads back as %+v, %v", got, back, ok)
	}
	if _, ok := parseEndpointAccess([]byte(`{"exposure":"all"}`)); ok {
		t.Error("values that miss a member read")
	}
}
