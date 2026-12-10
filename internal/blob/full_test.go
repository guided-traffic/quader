package blob_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
)

// R-STOR-036: a store that refuses a write because it is full answers the upload with 507 quota_exceeded, which names the connection
// and the store's code; the refusal is an answer, so the circuit stays closed (with a threshold of one failure), reads of that
// connection go on, and the write does not fall over to the next connection.
func TestR_STOR_036_AFullStoreAnswers507AndKeepsItsCircuitClosed(t *testing.T) {
	x := newTwo(t, nil)
	stored := content(1024, 7)
	d, err := x.upload(t, stored)
	if err != nil {
		t.Fatal(err)
	}
	x.a.SetFault(func(op, key string) error {
		if op == "put" {
			return &object.StoreError{Op: "PutObject", Key: key, Code: "XMinioStorageFull", Status: 507, Kind: object.KindFull}
		}
		return nil
	})
	_, err = x.upload(t, content(1024, 8))
	var e *errs.Error
	if !errors.As(err, &e) || e.Status() != 507 || e.Code != errs.CodeQuotaExceeded || e.RetryAfter != 0 {
		t.Fatalf("the upload to a full store: %v", err)
	}
	if e.Extensions["scope"] != "object-store" || e.Extensions["connection"] != "primary" || e.Extensions["storeCode"] != "XMinioStorageFull" {
		t.Fatalf("the members %v", e.Extensions)
	}
	if x.ga.Open() {
		t.Fatal("a full store opened the circuit")
	}
	if n := x.b.Count("put"); n != 0 {
		t.Fatalf("the write fell over to the second connection (%d puts)", n)
	}
	if got, err := x.read(d, int64(len(stored))); err != nil || !bytes.Equal(got, stored) {
		t.Fatalf("a read of the full connection: %v", err)
	}
	if code := blob.FailureCode(&object.StoreError{Status: 403, Code: "QuotaExceeded", Kind: object.KindFull}); code != blob.CodeStoreFull {
		t.Fatalf("FailureCode of a full store: %q", code)
	}
}
