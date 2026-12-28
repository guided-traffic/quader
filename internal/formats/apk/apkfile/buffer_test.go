package apkfile

import (
	"bytes"
	"errors"
	"testing"
)

// TestR_APK_018_ABufferIsChargedBeforeItGrows: every room a buffer takes is charged before it is made, less than four times what it holds
// in all; the charge's error ends it with nothing more written, and one without a charge charges nobody. Unit tier, 10 KB.
func TestR_APK_018_ABufferIsChargedBeforeItGrows(t *testing.T) {
	var charged int64
	b := NewBuffer(func(n int64) error { charged += n; return nil })
	free := NewBuffer(nil)
	var want []byte
	for i := range 100 {
		p := bytes.Repeat([]byte{byte(i)}, 100)
		want = append(want, p...)
		for _, w := range []*Buffer{b, free} {
			if n, err := w.Write(p); n != len(p) || err != nil {
				t.Fatalf("%d, %v", n, err)
			}
		}
		if charged < int64(cap(b.Bytes())) || charged >= int64(4*len(want)) {
			t.Fatalf("%d bytes charged for %d in a room of %d", charged, len(want), cap(b.Bytes()))
		}
	}
	if !bytes.Equal(b.Bytes(), want) || !bytes.Equal(free.Bytes(), want) {
		t.Error("the buffer does not hold what was written")
	}

	full := errors.New("no room")
	b = NewBuffer(func(n int64) error {
		if n > 100 {
			return full
		}
		return nil
	})
	if _, err := b.Write(make([]byte, 100)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if n, err := b.Write([]byte("x")); n != 0 || !errors.Is(err, full) || len(b.Bytes()) != 100 {
			t.Errorf("without room: %d, %v, %d bytes held", n, err, len(b.Bytes()))
		}
	}
}
