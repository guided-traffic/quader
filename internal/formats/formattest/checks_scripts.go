package formattest

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// CheckScripts is check 40 (api-and-ui.md R-UI-221), for a format whose package files carry scripts (formats.ScriptCarrier): a stored
// package file yields exactly the scripts the fixture names, as the host keeps them, each text one that internal/formats/scripttext
// makes, and the file is the one the API answers for its version, under its label. A format that reads its package files in a job hands
// the job's reader; until it ran the file is pending, or read with the names of its scripts alone. A format without the interface is skipped. In process, one package file of a few
// kilobytes, milliseconds.
const CheckScripts Check = 40

// ScriptsFixture is the package file of check 40, required of a format that implements formats.ScriptCarrier.
type ScriptsFixture struct {
	// Seed stores the package file of Package and Version, whose label is Label, as a client publishes it.
	Seed func(h *Host) error
	// Package, Version and Label are what the format names the file by.
	Package, Version, Label string
	// Read is the reader of the job that reads the stored files of the format; nil for a format whose hook hands the scripts to
	// PackageWriter.SetScripts as it stores the file.
	Read func(ctx context.Context, file []byte, pkg string) (scripts []scripttext.Script, read bool, err error)
	// Want are the scripts of the file in the format's order.
	Want []scripttext.Script
}

// scriptRow is what the Host keeps of the scripts of an item: those of the content sha256 names.
type scriptRow struct {
	sha256  string
	read    bool
	scripts []scripttext.Script
}

// SetScripts implements [formats.PackageWriter] over the maps, by the rules of the production writer (scripttext.Kept).
func (w *writer) SetScripts(_ context.Context, it formats.ItemRef, read bool, scripts []scripttext.Script) error {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	rec, ok := w.h.byID[it.ID]
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "formattest: the scripts of an item that does not exist")
	}
	kept, fits := scripttext.Kept(scripts)
	row := scriptRow{sha256: string(rec.digests.SHA256), read: read && fits}
	if row.read {
		row.scripts = kept
	}
	old, had := w.h.scripts[it.ID]
	w.h.scripts[it.ID] = row
	w.tx.undo = append(w.tx.undo, func() {
		if had {
			w.h.scripts[it.ID] = old
		} else {
			delete(w.h.scripts, it.ID)
		}
	})
	return nil
}

// scriptsOf is the state of the reading of an item's scripts and the scripts; the caller holds mu.
func (h *Host) scriptsOf(rec *itemRec) (state string, scripts []scripttext.Script) {
	row, ok := h.scripts[rec.ref.ID]
	switch {
	case !ok || row.sha256 != string(rec.digests.SHA256):
		return scripttext.Pending, nil
	case !row.read:
		return scripttext.Unread, nil
	}
	return scripttext.Read, row.scripts
}

// ItemScripts are the state of the reading of an item's scripts and the scripts, as the host's rows have them: what the in-memory twin of a
// format's data port answers its names and files from.
func (h *Host) ItemScripts(itemID int64) (state string, scripts []scripttext.Script) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.byID[itemID]
	if !ok {
		return scripttext.Pending, nil
	}
	return h.scriptsOf(rec)
}

// VersionScriptNames are the names of the scripts of a version's live files, each once in order (scripttext.Names); known is false until
// every one of them is read. It is what the in-memory twin of a format answers in place of internal/packages/scripts.Names.
func (h *Host) VersionScriptNames(v formats.VersionID, order []string) (names []string, known bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var files [][]string
	for _, rec := range h.items {
		if rec.version != v || rec.removed {
			continue
		}
		state, scripts := h.scriptsOf(rec)
		if state != scripttext.Read {
			return nil, false
		}
		var of []string
		for _, s := range scripts {
			of = append(of, s.Name)
		}
		files = append(files, of)
	}
	return scripttext.Names(order, files...), len(files) > 0
}

// VersionScripts answers the scripts of a version's package file as the API does (formats.PickScriptFile): of the file at path, or the
// first by its label. ok is false where the version has no such file.
func (h *Host) VersionScripts(ctx context.Context, pkg, version, path string) (file formats.ScriptFile, scripts []scripttext.Script, ok bool, err error) {
	c := formats.CapabilitiesOf(h.f).Scripts
	if c == nil {
		return file, nil, false, nil
	}
	h.mu.Lock()
	var id formats.VersionID
	var files []formats.ScriptFile
	for _, rec := range h.items {
		v := h.vers[rec.version]
		if v == nil || rec.removed || v.deleted || v.trashed || v.version != version || h.pkgByID[v.pkg].name != pkg {
			continue
		}
		id = rec.version
		state, _ := h.scriptsOf(rec)
		files = append(files, formats.ScriptFile{ItemID: rec.ref.ID, Path: rec.ref.Path, State: state})
	}
	h.mu.Unlock()
	labels, err := c.ScriptFiles(ctx, h, formats.ViewVersion{ID: id, Repo: h.ref, Package: pkg, Version: version})
	if err != nil {
		return file, nil, false, err
	}
	if file, _, ok = formats.PickScriptFile(files, labels, path); !ok {
		return file, nil, false, nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_, scripts = h.scriptsOf(h.byID[file.ItemID])
	return file, scripts, true, nil
}

// scriptsCheck is check 40.
func (r *run) scriptsCheck() {
	fx := r.fx.Scripts
	switch carrier := formats.CapabilitiesOf(r.f).Scripts != nil; {
	case !carrier && fx != nil:
		r.failf("%s: the fixture has Scripts and the format does not implement formats.ScriptCarrier", CheckScripts)
		return
	case !carrier:
		r.res.Skipped = "the format's package files carry no scripts"
		return
	case fx == nil || fx.Seed == nil || len(fx.Want) == 0:
		r.failf("%s: the format implements formats.ScriptCarrier and its fixture has no Scripts with a package file and the scripts it carries", CheckScripts)
		return
	}
	if err := r.scriptsKept(fx); err != nil {
		r.failf("%s: %v", CheckScripts, err)
	}
}

func (r *run) scriptsKept(fx *ScriptsFixture) error {
	ctx := context.Background()
	h := r.hostWith(formats.Local, nil)
	if err := fx.Seed(h); err != nil {
		return fmt.Errorf("the seed: %w", err)
	}
	file, before, ok, err := h.VersionScripts(ctx, fx.Package, fx.Version, "")
	if err != nil || !ok || file.Label != fx.Label {
		return fmt.Errorf("the package file of %s %s is answered as %+v (%t, %w), want the label %q", fx.Package, fx.Version, file, ok, err, fx.Label)
	}
	if fx.Read != nil {
		if !waits(file.State, before) {
			return fmt.Errorf("the scripts are %s as %+v before the job read the file, want them pending", file.State, before)
		}
		if err := h.readScripts(ctx, fx, file); err != nil {
			return err
		}
	}
	file, got, ok, err := h.VersionScripts(ctx, fx.Package, fx.Version, file.Path)
	if err != nil || !ok || file.State != scripttext.Read {
		return fmt.Errorf("the scripts of %s are %q (%t, %w), want them read", file.Path, file.State, ok, err)
	}
	if !slices.Equal(got, fx.Want) {
		return fmt.Errorf("the file yields the scripts %+v, want %+v", got, fx.Want)
	}
	for _, s := range got {
		if s.Kind != scripttext.Text {
			continue
		}
		again, err := scripttext.Of(s.Name, true, s.Size, strings.NewReader(s.Text))
		if err != nil || again.Text != s.Text || again.Lines != s.Lines || again.Bidi != 0 || again.Controls != 0 {
			return fmt.Errorf("the text of %s is not one internal/formats/scripttext makes", s.Name)
		}
	}
	return nil
}

// waits reports whether a job has yet to read the file: nothing is known of its scripts, or the name of each and no text.
func waits(state string, scripts []scripttext.Script) bool {
	named := len(scripts) > 0 && !slices.ContainsFunc(scripts, func(s scripttext.Script) bool { return s.Kind != scripttext.Awaited })
	return state == scripttext.Pending || state == scripttext.Read && named
}

// readScripts stores what the fixture's reader reads of the file, as the format's job does.
func (h *Host) readScripts(ctx context.Context, fx *ScriptsFixture, file formats.ScriptFile) error {
	h.mu.Lock()
	rec := h.byID[file.ItemID]
	h.mu.Unlock()
	scripts, read, err := fx.Read(ctx, bytes.Clone(rec.data), fx.Package)
	if err != nil {
		return fmt.Errorf("the reader: %w", err)
	}
	return h.transact(ctx, nil, func(_ formats.Tx, w formats.PackageWriter) error { return w.SetScripts(ctx, rec.ref, read, scripts) })
}
