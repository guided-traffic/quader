package blob_test

import (
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/config"
)

// panicOn makes the operation op on key panic, on every key when key is empty.
func panicOn(op, key string) func(string, string) error {
	return func(o, k string) error {
		if o == op && (key == "" || k == key) {
			panic("a defect of " + op)
		}
		return nil
	}
}

// R-ARCH-028, R-STOR-022: a panic in the delete of one copy has no known outcome: it is neither done nor taken back, so its row stays for
// a later run, and the other deletes go on. A panic outside one delete ends its connection as failed; the others go on. Unit tier, under
// 0.01 s, no data.
func TestR_ARCH_028_APanicInADeleteOfTheCollectionHasNoKnownOutcome(t *testing.T) {
	two := func(t *testing.T, batch bool) (*blobtest.Store, *blob.Connections) {
		first := blobtest.New()
		conns, err := blob.NewConnections(
			blob.NewConnection(config.StorageConnection{ID: "default", Bucket: "b1", BatchDelete: &batch}, first),
			blob.NewConnection(config.StorageConnection{ID: "secondary", Bucket: "b2"}, blobtest.New()))
		if err != nil {
			t.Fatal(err)
		}
		return first, conns
	}
	t.Run("one delete", func(t *testing.T) {
		first, conns := two(t, false)
		first.SetFault(panicOn("delete", "k1"))
		got, err := blob.DeleteCopies(t.Context(), conns, "k1", "k2")
		if err != nil || got != (blob.Deletes{Done: 3, Unknown: 1}) {
			t.Fatalf("%+v, %v; want three deletes done and one unknown", got, err)
		}
	})
	t.Run("the deletes of one connection", func(t *testing.T) {
		first, conns := two(t, true)
		first.SetFault(panicOn("delete_many", ""))
		got, err := blob.DeleteCopies(t.Context(), conns, "k1", "k2")
		if err == nil || got.Done != 2 {
			t.Fatalf("%+v, %v; want the other connection's two deletes done and the run failed", got, err)
		}
	})
	t.Run("one delete of a released copy", func(t *testing.T) {
		first, conns := two(t, false)
		first.SetFault(panicOn("delete", "k1"))
		conn, _ := conns.Get("default")
		if done, back := blob.SendReleased(t.Context(), conn, "k1", "k2"); done != 1 || back != 0 {
			t.Fatalf("%d done, %d taken back; want 1 and 0", done, back)
		}
	})
}
