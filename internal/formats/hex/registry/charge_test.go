package registry

import (
	"errors"
	"testing"
	"time"
)

// charged is a Limits.Charge with room bytes: it adds up what it is asked for and, past its room, refuses that and every later call.
type charged struct {
	sum, room int64
	refused   error
}

var errNoRoom = errors.New("no room")

func (c *charged) add(n int64) error {
	if c.refused == nil && c.sum+n > c.room {
		c.refused = errNoRoom
	}
	if c.refused == nil {
		c.sum += n
	}
	return c.refused
}

// TestR_HEX_016_AReadIsChargedBeforeItIsHeld (Q-HEX-170): what a file unpacks to is charged before the buffer grows to it, within twice its
// size, and a refusal ends the read as itself, never as a bad signature. A decode that answers a whole message charges every field and the
// texts it copies; one that hands entries on charges none. Unit, a file of 2 KiB that unpacks to 1 MiB, a package of 1,000 releases of
// 45 bytes, milliseconds.
func TestR_HEX_016_AReadIsChargedBeforeItIsHeld(t *testing.T) {
	const size = 1 << 20
	bomb := Gzip(make([]byte, size))
	read := func(room int64) (*charged, []byte, error) {
		c := &charged{room: room}
		out, err := gunzip(bomb, Limits{Bytes: size, Charge: c.add})
		return c, out, err
	}
	if c, out, err := read(4 * size); err != nil || len(out) != size || c.sum < size || c.sum > 2*size {
		t.Errorf("unpacked %d bytes, charged %d: %v", len(out), c.sum, err)
	}
	if c, out, err := read(64 << 10); !errors.Is(err, errNoRoom) || out != nil || c.sum > 64<<10 {
		t.Errorf("without room: %d bytes, charged %d: %v", len(out), c.sum, err)
	}
	none := Limits{Bytes: size, Values: 10, Charge: (&charged{}).add}
	if _, err := OpenRSA(bomb, nil, none); !errors.Is(err, errNoRoom) {
		t.Errorf("OpenRSA without room: %v", err)
	}
	if _, err := (&KeyLists{}).Open(bomb, ResourcePackage, none, time.Now()); !errors.Is(err, errNoRoom) {
		t.Errorf("Open without room: %v", err)
	}

	const releases, fields = 1000, 3*1000 + 2
	pkg := Package{Name: "p", Repository: "hexpm"}
	names := Names{Repository: "hexpm"}
	for range releases {
		pkg.Releases = append(pkg.Releases, Release{Version: "1.0.0", InnerChecksum: make([]byte, 32)})
		names.Packages = append(names.Packages, NamesPackage{Name: "p"})
	}
	b := pkg.Marshal()
	lim := DefaultLimits()
	whole := &charged{room: size}
	lim.Charge = whole.add
	if _, err := DecodePackage(b, lim); err != nil || whole.sum != fields*fieldCost+releases*5+6 {
		t.Errorf("a package of %d fields charged %d: %v", fields, whole.sum, err)
	}
	few := &charged{room: 64 << 10}
	lim.Charge = few.add
	if got, err := DecodePackage(b, lim); !errors.Is(err, errNoRoom) || got != nil {
		t.Errorf("a package without room: %v", err)
	}
	walked := &charged{room: size}
	lim.Charge = walked.add
	if _, err := EachName(names.Marshal(), lim, func(*NamesPackage) {}); err != nil || walked.sum != 0 {
		t.Errorf("a walk charged %d: %v", walked.sum, err)
	}
}
