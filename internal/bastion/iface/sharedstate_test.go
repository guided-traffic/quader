package iface_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_137_TheStatusSaysHowTheReplicaCountsItsLimits: each word of the status's sharedState travels and reads back with the
// Bastion's replicas; a status that names its replica with an unknown or empty word, or with no replica to divide by, is refused,
// and a batch without a replica's state carries none. A few hundred bytes.
func TestR_BAS_137_TheStatusSaysHowTheReplicaCountsItsLimits(t *testing.T) {
	for _, state := range iface.SharingStates() {
		st := iface.ReplicaStatus{Replica: "bastion-0", SharedState: iface.SharedState{State: state, Replicas: 3}}
		b, err := iface.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		if want := `"sharedState":{"state":"` + string(state) + `","replicas":3,"minReplicas":null,"blocked":null,"limited":null}`; !strings.Contains(string(b), want) {
			t.Errorf("the status %s lacks %s", b, want)
		}
		var back iface.ReplicaStatus
		if err := iface.DecodeStrict(strings.NewReader(string(b)), &back); err != nil || !reflect.DeepEqual(back.SharedState, st.SharedState) || back.Validate() != nil {
			t.Errorf("%s: read back %+v (%v, %v)", state, back.SharedState, err, back.Validate())
		}
	}
	for name, s := range map[string]iface.SharedState{
		"an unknown word": {State: "local", Replicas: 1},
		"no word":         {Replicas: 1},
		"no replica":      {State: iface.SharingShared},
	} {
		if (iface.ReplicaStatus{Replica: "bastion-0", SharedState: s}).Validate() == nil {
			t.Errorf("a status with %s is accepted", name)
		}
	}
	if err := (iface.ReplicaStatus{}).Validate(); err != nil {
		t.Errorf("a batch without a replica's state is refused: %v", err)
	}
}

// TestR_BAS_137_TheSharedCountsAreANumberOrNotCounted: what the replicas hold together is a number or null while they share it, 0
// included, and refused beside every other word; so are a negative count, a minimum above the replicas and a share of nothing. Bytes.
func TestR_BAS_137_TheSharedCountsAreANumberOrNotCounted(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	m := func(v int) *int { return &v }
	status := func(s iface.SharedState) iface.ReplicaStatus {
		return iface.ReplicaStatus{Replica: "bastion-0", SharedState: s}
	}
	for name, s := range map[string]iface.SharedState{
		"both counted":             {State: iface.SharingShared, Replicas: 2, MinReplicas: m(2), Blocked: n(3), Limited: n(0)},
		"one of them not counted":  {State: iface.SharingShared, Replicas: 2, Limited: n(1)},
		"none counted":             {State: iface.SharingShared, Replicas: 2},
		"alone, with a minimum":    {State: iface.SharingUnavailable, Replicas: 8, MinReplicas: m(2)},
		"alone, without a minimum": {State: iface.SharingPerReplica, Replicas: 1},
	} {
		b, err := iface.Marshal(status(s))
		if err != nil {
			t.Fatal(err)
		}
		var back iface.ReplicaStatus
		if err := iface.DecodeStrict(strings.NewReader(string(b)), &back); err != nil || back.Validate() != nil || !reflect.DeepEqual(back.SharedState, s) {
			t.Errorf("%s: read back %+v (%v, %v)", name, back.SharedState, err, back.Validate())
		}
	}
	for name, st := range map[string]iface.ReplicaStatus{
		"blocked beside unavailable":    status(iface.SharedState{State: iface.SharingUnavailable, Replicas: 2, Blocked: n(0)}),
		"limited beside per_replica":    status(iface.SharedState{State: iface.SharingPerReplica, Replicas: 2, Limited: n(4)}),
		"a negative count":              status(iface.SharedState{State: iface.SharingShared, Replicas: 2, Blocked: n(-1)}),
		"a minimum above the replicas":  status(iface.SharedState{State: iface.SharingShared, Replicas: 2, MinReplicas: m(3)}),
		"a minimum of 0":                status(iface.SharedState{State: iface.SharingShared, Replicas: 2, MinReplicas: m(0)}),
		"a negative revision":           {Configuration: iface.ConfigurationInForce{Revision: -1}},
		"a share of 0 bytes per second": {Throughput: iface.ThroughputStatus{ShareBytesPerSecond: n(0)}},
	} {
		if st.Validate() == nil {
			t.Errorf("a status with %s is accepted", name)
		}
	}
}
