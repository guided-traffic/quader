//go:build chart

package chart_test

import (
	"reflect"
	"testing"
)

// TestR_BAS_042_TheChartPassesTheTracePeersAndNamesNone: config.tracing.trusted_peers reaches the configuration file as given, and the
// chart names no peer by itself, a declared Bastion's networks included (Q-BAS-126250).
func TestR_BAS_042_TheChartPassesTheTracePeersAndNamesNone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		sets []string
		want any
	}{
		{"by default", nil, nil},
		{"with a declared Bastion", []string{"bastions.declared[0].name=dmz", "bastions.declared[0].egress[0]=198.51.100.16/28", "bastions.declared[0].token.existingSecret=dmz"}, nil},
		{"as given", []string{"config.tracing.trusted_peers[0]=198.51.100.16/28"}, []any{"198.51.100.16/28"}},
	} {
		_, docs := render(t, required(), c.sets...)
		if got := at(configOf(t, docs), "tracing", "trusted_peers"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: tracing.trusted_peers = %v, want %v", c.name, got, c.want)
		}
	}
}
