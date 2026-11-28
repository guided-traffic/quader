package iface_test

import (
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
		if want := `"sharedState":{"state":"` + string(state) + `","replicas":3}`; !strings.Contains(string(b), want) {
			t.Errorf("the status %s lacks %s", b, want)
		}
		var back iface.ReplicaStatus
		if err := iface.DecodeStrict(strings.NewReader(string(b)), &back); err != nil || back.SharedState != st.SharedState || back.Validate() != nil {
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
