package hex

import (
	"bytes"
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/workmem"
)

// room is a ticket of the memory guard with left bytes.
type room struct{ left int64 }

func (r *room) in(ctx context.Context) context.Context { return workmem.With(ctx, r) }

func (r *room) ChargeWork(_ context.Context, n int64) (func(), error) {
	if n > r.left {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.")
	}
	r.left -= n
	return func() { r.left += n }, nil
}

// TestR_HEX_016_AReadChargesWhatItHolds (R-ARCH-005, Q-HEX-170): every reader of an upstream's registry file charges the guard by what
// the file unpacks to, before any signature is checked, gives all of it back but the rows a fill keeps for its commit, and hands on the guard's refusal as it is, never as the
// upstream's failure. Unit, a package of a few KB and a file of 2 KiB that unpacks to 1 MiB, milliseconds.
func TestR_HEX_016_AReadChargesWhatItHolds(t *testing.T) {
	h := remoteHost(t, kitRemote(kitKept, kitRefused))
	settings := `{"upstreamPublicKey":` + jsonText(kitSigner().PublicKeyPEM()) + `}`
	fill := func(ctx context.Context, path string, doc []byte) error {
		rc := formats.RemoteContext{Repo: h.Repo(), Settings: []byte(settings), Data: h.FormatData(ID)}
		_, err := New().Remote().PrepareFill(ctx, rc, formats.Path{Path: path}, "", bytes.NewReader(doc), int64(len(doc)))
		return err
	}
	pkg := upstreamPackage(kitKept, kitRefused)
	files := map[string][]byte{
		PackagePath(kitPackage): kitSigner().File(registry.ResourcePackage, pkg.Marshal()),
		pathNames:               kitSigner().File(registry.ResourceNames, kitNames()),
	}
	bomb := registry.Gzip(make([]byte, 1<<20))
	if len(bomb) > 4<<10 {
		t.Fatalf("the file has %d bytes", len(bomb))
	}
	for path, file := range files {
		var good, zeros formattest.WorkLedger
		if err := fill(good.In(t.Context()), path, file); err != nil || good.Charged < int64(len(file)) || good.Charged >= 1<<20 ||
			(good.Held > 0) != (path == PackagePath(kitPackage)) { // the rows of a package, until the commit
			t.Errorf("%s: %v, charged %d and held %d after a file of %d bytes", path, err, good.Charged, good.Held, len(file))
		}
		if err := fill(zeros.In(t.Context()), path, bomb); err == nil || zeros.Charged < 1<<20 || zeros.Held != 0 {
			t.Errorf("%s: %v, charged %d and held %d after 1 MiB unpacked", path, err, zeros.Charged, zeros.Held)
		}
	}

	up := &lent{settings: settings, docs: files, kept: files}
	full := &formattest.WorkLedger{Refuse: true}
	ctx := full.In(t.Context())
	_, plan := remoteAdapter{}.MirrorPlan(ctx, up, kitPackage)
	_, search := catalogueNames(ctx, up)
	for reader, err := range map[string]error{
		"the fill of a package": fill(ctx, PackagePath(kitPackage), files[PackagePath(kitPackage)]),
		"the fill of names":     fill(ctx, pathNames, files[pathNames]),
		"a mirror's plan":       plan,
		"a mirror's listing":    upstreamNamesOf(ctx, up, func(string) {}),
		"the catalogue":         search,
		"a connection test": probeNames(ctx, SettingsOf(up.Settings()), registry.KeyListFiles{},
			formats.ProbeAnswer{Status: 200, Body: files[pathNames]}).Err,
	} {
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy {
			t.Errorf("%s with the memory taken: %v", reader, err)
		}
	}
	// The refusal that comes while the file is read, after its own bytes were charged, is the guard's too.
	for path := range files {
		if e, ok := errs.As(fill((&room{left: 512 << 10}).in(t.Context()), path, bomb)); !ok || e.Code != errs.CodeServerBusy {
			t.Errorf("%s, a file that unpacks past the room: %v", path, e)
		}
	}
}
