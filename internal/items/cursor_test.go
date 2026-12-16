package items

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// ringKeys stands for the key ring's derived keys: an active key and an older one the ring still holds.
type ringKeys struct {
	active string
	keys   map[string][]byte
}

func (r ringKeys) Active() (string, []byte)     { return r.active, r.keys[r.active] }
func (r ringKeys) Key(id string) ([]byte, bool) { k, ok := r.keys[id]; return k, ok }

// R-STOR-017: a hidden position opens only where it was sealed: the same repository, the same folder, a key the ring holds. A
// client that writes the id of another item into a cursor, or moves a cursor to another folder or repository, is refused, so a forged
// cursor tells nothing about where a hidden item sorts (Q-STOR-62).
func TestR_STOR_017_AHiddenPositionOpensOnlyWhereItWasSealed(t *testing.T) {
	old := ringKeys{active: "k1", keys: map[string][]byte{"k1": []byte(strings.Repeat("a", 32))}}
	ring := ringKeys{active: "k2", keys: map[string][]byte{"k1": old.keys["k1"], "k2": []byte(strings.Repeat("b", 32))}}
	cur := sealPosition(ring, 7, "tools/", 4711)
	pos, ok := strings.CutPrefix(cur, hiddenPosition)
	if !ok {
		t.Fatalf("cursor %q lacks the mark", cur)
	}
	if id, ok := openPosition(ring, 7, "tools/", pos); !ok || id != 4711 {
		t.Fatalf("the sealed position opens as %d, %v", id, ok)
	}
	if id, ok := openPosition(ring, 7, "tools/", strings.TrimPrefix(sealPosition(old, 7, "tools/", 12), hiddenPosition)); !ok || id != 12 {
		t.Fatalf("a position sealed by a key the ring still holds opens as %d, %v", id, ok)
	}
	forged := strings.Replace(pos, "4711.", "4712.", 1)
	for name, c := range map[string]struct {
		rid    int64
		prefix string
		pos    string
		keys   CursorKeys
	}{
		"another item's id":        {7, "tools/", forged, ring},
		"another folder":           {7, "docs/", pos, ring},
		"another repository":       {8, "tools/", pos, ring},
		"a key that left the ring": {7, "tools/", pos, old},
		"a bare id":                {7, "tools/", "4711", ring},
		"no seal":                  {7, "tools/", "4711.k2.", ring},
		"a seal that is no base64": {7, "tools/", "4711.k2.***", ring},
		"an id that is no number":  {7, "tools/", "x.k2." + strings.SplitN(pos, ".", 3)[2], ring},
	} {
		if _, ok := openPosition(c.keys, c.rid, c.prefix, c.pos); ok {
			t.Errorf("%s opens", name)
		}
	}
}

// R-STOR-017: the store refuses a forged hidden position with 400 invalid_cursor before it reads anything.
func TestR_STOR_017_AForgedHiddenPositionIsAnInvalidCursor(t *testing.T) {
	s := &Store{cursors: newProcessKeys()}
	for _, c := range []string{hiddenPosition + "4711", hiddenPosition + strconv.Itoa(4711) + ".process.AAAAAAAAAAAAAAAAAAAAAA"} {
		_, err := s.cursorPath(context.Background(), 7, "tools/", c)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeInvalidCursor {
			t.Errorf("cursor %q: %v, want invalid_cursor", c, err)
		}
	}
}
