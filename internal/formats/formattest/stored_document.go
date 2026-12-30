package formattest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The kit's double of a stored document's blob. No object-store call runs inside a transaction (architecture.md R-ARCH-019,
// Q-ARCH-150040): the Host marks the context it hands to the hooks of a transaction, and a format's in-memory data port answers its
// reads of stored documents through [StoredDocument], which fails with that context. So a hook that reads a document, instead of
// comparing the digest of the one its inspection read, fails every check that fills a file of the format, or copies one.

// inTxKey marks the context of a hook that runs in a transaction of the Host.
type inTxKey struct{}

// inTx is ctx as a hook gets it while its transaction is open.
func inTx(ctx context.Context) context.Context { return context.WithValue(ctx, inTxKey{}, true) }

// StoredDocument answers a data port's read of the stored document doc, nil for none, as the port of the platform does: a copy of it with
// its digest, found false for none and for one above limit.
func StoredDocument(ctx context.Context, doc []byte, limit int64) (body []byte, sum [32]byte, found bool, err error) {
	if ctx.Value(inTxKey{}) != nil {
		return nil, sum, false, errs.E(errs.Internal, errs.CodeInternal,
			"formattest: a stored document is read in a transaction; read it in InspectFill or VersionClosure and compare its digest")
	}
	sum = StoredDigest(doc)
	if doc == nil || int64(len(doc)) > limit {
		return nil, sum, false, nil
	}
	return bytes.Clone(doc), sum, true, nil
}

// inspectOnce runs a format's inspection of a fill. One that read a stored document for the commit reads none for a file the remote
// passes through (formats.RemoteContext.PassesThrough), of which nothing is committed: it runs again for one, and a document it read then
// is the error.
func inspectOnce(rc formats.RemoteContext, again bool, inspect func(formats.RemoteContext) (*formats.Inspection, error)) (*formats.Inspection, error) {
	rc.Reread = again
	ins, err := inspect(rc)
	if err != nil || ins == nil || again || !readsDocument(reflect.ValueOf(ins.Payload)) {
		return ins, err
	}
	rc.PassesThrough = true
	passed, err := inspect(rc)
	if err != nil {
		return nil, fmt.Errorf("formattest: the inspection of a file passed through: %w", err)
	}
	if passed != nil && readsDocument(reflect.ValueOf(passed.Payload)) {
		return nil, errs.E(errs.Internal, errs.CodeInternal,
			"formattest: the inspection of a file that is passed through reads a stored document for a commit that never comes")
	}
	return ins, nil
}

// readsDocument says that an inspection's payload holds a [formats.DocumentRead] that is not zero.
func readsDocument(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		return !v.IsNil() && readsDocument(v.Elem())
	case reflect.Slice:
		for i := range v.Len() {
			if readsDocument(v.Index(i)) {
				return true
			}
		}
	case reflect.Struct:
		if t := v.Type(); t.PkgPath() == reflect.TypeFor[formats.DocumentRead[int]]().PkgPath() && strings.HasPrefix(t.Name(), "DocumentRead[") {
			return !v.IsZero()
		}
		for i := range v.NumField() {
			if readsDocument(v.Field(i)) {
				return true
			}
		}
	}
	return false
}

// StoredDigest is the digest of the stored document doc as its row holds it, zero for none.
func StoredDigest(doc []byte) [32]byte {
	if doc == nil {
		return [32]byte{}
	}
	return sha256.Sum256(doc)
}

// HeldDigest is StoredDigest for a port whose method holds the document's row until the transaction ends. A fill of the document takes that
// row and then the package's, so a hook that has locked its package already could wait on such a fill in a circle, and is refused.
func HeldDigest(tx formats.Tx, doc []byte) ([32]byte, error) {
	if mt, ok := tx.(*memTx); ok && mt.locked {
		return [32]byte{}, errs.E(errs.Internal, errs.CodeInternal, "formattest: a stored document's row is held before the package's is locked, not after")
	}
	return StoredDigest(doc), nil
}

// FillAcrossAReplacement fills the file at p of a remote Host while replace replaces a document of the upstream's that the file's
// inspection read: the commit is given up as errs.DocumentChanged and stores nothing, and the one after another inspection stores the
// file, with what the new document says of it for the caller to check. inspectWith is the format's inspection, nil for the one the engine
// runs.
func FillAcrossAReplacement(t testing.TB, h *Host, p formats.Path, mediaType string, data []byte, inspectWith func(formats.RemoteContext) (*formats.Inspection, error), replace func()) formats.Committed {
	t.Helper()
	inspect := func() (*formats.Inspection, error) { return h.inspectFill(t.Context(), p, data, false) }
	if inspectWith != nil {
		inspect = func() (*formats.Inspection, error) { return inspectOnce(h.FillContext(), false, inspectWith) }
	}
	ins, err := inspect()
	if err != nil {
		t.Fatalf("the inspection of %s: %v", p.Path, err)
	}
	h.OnNextWrite(replace)
	if _, err := h.FillHeld(t.Context(), p, mediaType, data, ins, formats.Digests{}); !errs.IsDocumentChanged(err) {
		t.Fatalf("the commit of %s after a replaced document: %v, want it given up", p.Path, err)
	}
	if _, held := h.LiveItems("")[p.Path]; held {
		t.Fatalf("the commit given up stored %s", p.Path)
	}
	if ins, err = inspect(); err != nil {
		t.Fatalf("another inspection of %s: %v", p.Path, err)
	}
	out, err := h.FillHeld(t.Context(), p, mediaType, data, ins, formats.Digests{})
	if err != nil {
		t.Fatalf("the commit of %s after another inspection: %v", p.Path, err)
	}
	return out
}
