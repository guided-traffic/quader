package formattest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// CheckReread is check 39 (storage.md Q-STOR-8750): a file a remote stored and marked unread is read again by the job remote-reread. One the
// format's reader takes by now loses the mark, and the repository ends as after a first fetch of the same bytes: the same items, versions,
// attributes, properties, facts of the package page and rows of the format. One it refuses still keeps what it had and gets the stamp,
// and a second run with the same stamp does nothing. It is run for every format that declares Descriptor.MarksUnread; a format that
// writes the mark without the declaration fails at the write. In process, a few hundred bytes, milliseconds.
const CheckReread Check = 39

// RereadFixture is the file of check 39, required of a format that declares Descriptor.MarksUnread.
type RereadFixture struct {
	// Path is the canonical path of the file in a remote repository.
	Path string
	// Taken are bytes the format's reader takes at Path. Unread are bytes it stores there and marks. The check stores Taken with what the
	// reader said of Unread: what an older release, whose reader refused Taken, left behind.
	Taken, Unread []byte
	// Seed stores what the fill reads beside the file (the upstream's listing or index); nil stores nothing.
	Seed func(h *Host) error
	// Rows are the format's own rows of the file as its twin holds them, which encoding/json writes; times are left out of the comparison.
	Rows func(h *Host) any
}

// rereadStamp is what the kit's reader leaves at a file it refuses.
const rereadStamp = "v1.0.0 kit"

// reread is check 39.
func (r *run) reread() {
	fx := r.fx.Reread
	switch {
	case !r.d.MarksUnread && fx != nil:
		r.failf("%s: the fixture has Reread and the format does not declare Descriptor.MarksUnread", CheckReread)
		return
	case !r.d.MarksUnread:
		r.res.Skipped = "the format's remotes mark no file unread"
		return
	case fx == nil || fx.Rows == nil:
		r.failf("%s: the format declares Descriptor.MarksUnread and its fixture has no Reread with the format's rows", CheckReread)
		return
	}
	for _, held := range []bool{true, false} {
		name := "a file nothing held to a digest"
		if held {
			name = "a file held to a digest"
		}
		if err := r.rereadTaken(fx, held); err != nil {
			r.failf("%s: %s: %v", CheckReread, name, err)
		}
	}
	if err := r.rereadRefused(fx); err != nil {
		r.failf("%s: a file the reader refuses still: %v", CheckReread, err)
	}
	r.fillCharges(fx)
}

// fillCharges reads the file an upload takes as a fill does: what the reading charges to the memory guard is given back with its end, and a
// guard without room ends it, so that the file is fetched again instead of being stored with a mark (R-ARCH-028).
func (r *run) fillCharges(fx *RereadFixture) {
	h := r.hostWith(formats.Remote, nil)
	if fx.Seed != nil {
		if err := fx.Seed(h); err != nil {
			r.failf("%s: the seed: %v", CheckReread, err)
			return
		}
	}
	read := func(ctx context.Context) error {
		_, err := h.inspectFill(ctx, formats.Path{Path: fx.Path}, fx.Taken, false)
		return err
	}
	var l WorkLedger
	if err := read(l.In(context.Background())); err != nil || l.Held != 0 && r.fx.Held == "" {
		r.failf("%s: a fill of Taken ended with %v and left %d bytes charged to the memory guard", CheckReread, err, l.Held)
	}
	r.withoutRoom(CheckReread.String()+": a fill of Taken", l.Asked, read)
}

// rereadHost is a remote with the fixture's file stored as fill says: the bytes, and the bytes whose inspection they are stored with.
func (r *run) rereadHost(fx *RereadFixture, body, read []byte, held bool) (*Host, error) {
	at := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	h := r.hostWith(formats.Remote, func(o *HostOptions) { o.Now = func() time.Time { return at } })
	if fx.Seed != nil {
		if err := fx.Seed(h); err != nil {
			return nil, fmt.Errorf("the seed: %w", err)
		}
	}
	ctx, p := context.Background(), formats.Path{Path: fx.Path}
	ins, err := h.inspectFill(ctx, p, read, false)
	if err != nil {
		return nil, fmt.Errorf("the first read: %w", err)
	}
	var verified formats.Digests
	if held {
		verified = formats.Digests{SHA256: digests(body).SHA256}
	}
	_, err = h.FillHeld(ctx, p, "application/octet-stream", body, ins, verified)
	return h, err
}

func (r *run) rereadTaken(fx *RereadFixture, held bool) error {
	fresh, err := r.rereadHost(fx, fx.Taken, fx.Taken, held)
	if err != nil {
		return fmt.Errorf("a first fetch of Taken: %w", err)
	}
	if code := fresh.unread(fx.Path); code != "" {
		return fmt.Errorf("the reader marks Taken with %s", code)
	}
	h, err := r.rereadHost(fx, fx.Taken, fx.Unread, held)
	if err != nil {
		return fmt.Errorf("a first fetch of Unread: %w", err)
	}
	if h.unread(fx.Path) == "" {
		return errors.New("the reader does not mark Unread")
	}
	if taken, err := h.Reread(context.Background(), fx.Path, rereadStamp); err != nil || !taken {
		return fmt.Errorf("the second read did not take the file: %w", err)
	}
	if got, want := r.rereadEnd(fx, h), r.rereadEnd(fx, fresh); got != want {
		return fmt.Errorf("the repository does not end as after a first fetch of the same bytes:\n%s", lineDiff(got, want))
	}
	return nil
}

func (r *run) rereadRefused(fx *RereadFixture) error {
	// Held to no digest: the index of the seed names that of Taken, and a hook that compares the two refuses Unread as another file.
	h, err := r.rereadHost(fx, fx.Unread, fx.Unread, false)
	if err != nil {
		return err
	}
	mark, stamp := h.unread(fx.Path), r.d.PropertyPrefix+formats.PropertyUnreadBy
	before := r.rereadEnd(fx, h)
	for i, want := range []error{formats.ErrStillUnread, nil} {
		taken, err := h.Reread(context.Background(), fx.Path, rereadStamp)
		if taken || !errors.Is(err, want) {
			return fmt.Errorf("run %d took the file: %t, %w", i+1, taken, err)
		}
		props := h.propertiesAt(fx.Path)
		if props[stamp] != rereadStamp || h.unread(fx.Path) != mark {
			return fmt.Errorf("after run %d the properties are %v, want the mark %s and the stamp %s", i+1, props, mark, rereadStamp)
		}
		h.unstamp(fx.Path, stamp)
		if after := r.rereadEnd(fx, h); after != before {
			return fmt.Errorf("run %d changed more than the stamp:\n%s", i+1, lineDiff(after, before))
		}
		h.stamp(fx.Path, stamp, rereadStamp)
	}
	return nil
}

// fillPastTime is a fill of check 39's file whose reading does not end within the reader's own time (R-ARCH-028, Q-STOR-2210): the file is
// stored with the mark that says so, or refused at the bound read_seconds where the format's remote refuses what its reader does. It is
// neither a file the reader took nor a damaged one. The time passes in a bubble, so the check costs milliseconds.
func fillPastTime(t *testing.T, f formats.Format, fx Fixture) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		var res Result
		r := &run{f: f, fx: fx, d: f.Descriptor(), res: &res}
		h := r.hostWith(formats.Remote, nil)
		if fx.Reread.Seed != nil {
			if err := fx.Reread.Seed(h); err != nil {
				t.Fatalf("the seed: %v", err)
			}
		}
		ctx, p := t.Context(), formats.Path{Path: fx.Reread.Path}
		ins, err := formats.CapabilitiesOf(f).Remote.Fill.InspectFill(ctx, h.FillContext(), p, slowSpool{storedSpool{fx.Reread.Taken}})
		if err != nil {
			if b, _ := errs.BoundOf(err); b.Key != errs.BoundReadSeconds {
				t.Errorf("the fill failed with %v, want the bound %s", err, errs.BoundReadSeconds)
			}
			return
		}
		if _, err := h.Fill(ctx, p, "application/octet-stream", fx.Reread.Taken, ins); err != nil {
			t.Fatalf("the commit: %v", err)
		}
		if got := h.unread(fx.Reread.Path); got != errs.CodeReadTimedOut {
			t.Errorf("the stored file is marked %q, want %q", got, errs.CodeReadTimedOut)
		}
	})
}

// lateRoom reads the first crafted input as an upload, and check 39's file as a fill, on a replica whose every charge waits past the reader's
// own time (R-ARCH-028, Q-ARCH-169330): the read ends as it does with room, or with the memory guard's refusal, and never as a file that
// was not read in time. The time passes in a bubble; a format that charges nothing passes.
func lateRoom(t *testing.T, f formats.Format, fx Fixture) {
	t.Helper()
	judge := func(what string, err error) {
		b, _ := errs.BoundOf(err)
		if code, _ := untrusted.UnreadCode(err); b.Key == errs.BoundReadSeconds || code == errs.CodeReadTimedOut {
			t.Errorf("%s whose room came late blames the file: %v", what, err)
		}
	}
	if len(fx.Inspect) > 0 {
		c := fx.Inspect[0]
		synctest.Test(t, func(t *testing.T) {
			clean, err := repository.CleanPath(c.Path)
			if err != nil {
				t.Fatal(err)
			}
			in := formats.InspectInput{Path: clean, MediaType: c.MediaType, Body: inputSpool{c.Input}, Limits: untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)}
			_, err = f.Inspect(workmem.With(t.Context(), &lateLedger{}), in)
			judge("Inspect", err)
		})
	}
	if fx.Reread == nil || !f.Descriptor().MarksUnread {
		return
	}
	synctest.Test(t, func(t *testing.T) {
		var res Result
		h := (&run{f: f, fx: fx, d: f.Descriptor(), res: &res}).hostWith(formats.Remote, nil)
		if fx.Reread.Seed != nil {
			if err := fx.Reread.Seed(h); err != nil {
				t.Fatalf("the seed: %v", err)
			}
		}
		ctx, p := workmem.With(t.Context(), &lateLedger{}), formats.Path{Path: fx.Reread.Path}
		ins, err := h.inspectFill(ctx, p, fx.Reread.Taken, false)
		if err != nil {
			judge("a fill", err)
			if !untrusted.NoRoom(err) {
				t.Errorf("a fill whose room came late ended with %v, want the memory guard's refusal", err)
			}
			return
		}
		if _, err := h.Fill(t.Context(), p, "application/octet-stream", fx.Reread.Taken, ins); err != nil {
			t.Fatalf("the commit: %v", err)
		}
		if got := h.unread(fx.Reread.Path); got != "" {
			t.Errorf("the stored file is marked %q", got)
		}
	})
}

// lateLedger is a [WorkLedger] whose every charge gets its room after the time a reader has for a file.
type lateLedger struct{ WorkLedger }

func (l *lateLedger) ChargeWork(ctx context.Context, n int64) (func(), error) {
	time.Sleep(untrusted.DefaultLimits().Deadline + time.Second)
	return l.WorkLedger.ChargeWork(ctx, n)
}

// slowSpool is a spool each of whose reads takes longer than a reader has for the whole file.
type slowSpool struct{ storedSpool }

func (s slowSpool) Open() (io.ReadCloser, error) {
	return struct {
		slowReader
		io.Closer
	}{slowReader{bytes.NewReader(s.data)}, io.NopCloser(nil)}, nil
}

func (s slowSpool) ReaderAt() (io.ReaderAt, error) { return slowReader{bytes.NewReader(s.data)}, nil }

type slowReader struct{ r *bytes.Reader }

func (s slowReader) Read(p []byte) (int, error) {
	time.Sleep(untrusted.DefaultLimits().Deadline + time.Second)
	return s.r.Read(p)
}

func (s slowReader) ReadAt(p []byte, off int64) (int, error) {
	time.Sleep(untrusted.DefaultLimits().Deadline + time.Second)
	return s.r.ReadAt(p, off)
}

// rereadEnd is where a Host stands: the generic rows, the facts of the package page and the format's rows.
func (r *run) rereadEnd(fx *RereadFixture, h *Host) string {
	rows, err := json.MarshalIndent(fx.Rows(h), "", " ")
	return (&twice{h: h}).state() + r.pageFacts(h) + fmt.Sprintf("\nrows %s %v", timeless(rows), err)
}

// inspectsFill reports whether the format inspects a fill at p.
func (h *Host) inspectsFill(p formats.Path) bool {
	fi := formats.CapabilitiesOf(h.f).Remote.Fill
	return fi != nil && fi.InspectsFill(p)
}

// inspectFill hands data to the format's FillInspector as the remote engine does.
func (h *Host) inspectFill(ctx context.Context, p formats.Path, data []byte, again bool) (*formats.Inspection, error) {
	fi := formats.CapabilitiesOf(h.f).Remote.Fill
	if !h.inspectsFill(p) {
		return nil, fmt.Errorf("formattest: the format inspects no fill at %s", p.Path)
	}
	return inspectOnce(h.FillContext(), again, func(rc formats.RemoteContext) (*formats.Inspection, error) {
		return fi.InspectFill(ctx, rc, p, storedSpool{data})
	})
}

// FillContext is what the engine hands an adapter that fetches for the Host's remote repository.
func (h *Host) FillContext() formats.RemoteContext {
	base := "https://upstream.kit.test/"
	if rs, ok := h.Repo().Remote(); ok && rs.URL != "" {
		base = rs.URL
	}
	bu, _ := url.Parse(base) // nil for a base that is no URL, as a repository without one has it
	return formats.RemoteContext{Repo: h.Repo(), Upstream: bu, Settings: h.settings(), Data: h.opts.Data}
}

// Reread reads the live file at the canonical path p again as the job remote-reread does (storage.md Q-STOR-8750), for a file that is
// marked unread and does not carry the stamp: taken says that it lost the mark. A file the reader refuses still gets the stamp and answers
// formats.ErrStillUnread; any other refusal is returned with the stamp written as well.
func (h *Host) Reread(ctx context.Context, p, stamp string) (taken bool, err error) {
	prefix := h.f.Descriptor().PropertyPrefix
	h.mu.Lock()
	rec, ok := h.items[p]
	if !ok || rec.removed || h.props[rec.ref.ID][prefix+formats.PropertyUnread] == "" || h.props[rec.ref.ID][prefix+formats.PropertyUnreadBy] == stamp {
		h.mu.Unlock()
		return false, nil
	}
	was := rec.version
	unchecked := h.props[rec.ref.ID][prefix+"unchecked"] != ""
	h.mu.Unlock()
	path := formats.Path{Path: p}
	ins, err := h.inspectFill(ctx, path, rec.data, true)
	if err == nil {
		err = h.transact(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			ev := formats.CommitEvent{
				Repo: h.ref, Item: rec.ref, Path: path, Size: int64(len(rec.data)), Digests: rec.digests, Inspection: ins, Packages: w, Data: h.opts.Data,
			}
			if !unchecked {
				ev.Verified = rec.digests
			}
			_, err := formats.CommitReread(inTx(ctx), tx, h.f, ev, was, func(context.Context) (string, formats.VersionID, error) {
				h.mu.Lock()
				defer h.mu.Unlock()
				return h.props[rec.ref.ID][prefix+formats.PropertyUnread], rec.version, nil
			})
			return err
		})
	}
	if err != nil {
		h.stamp(p, prefix+formats.PropertyUnreadBy, stamp)
		return false, err
	}
	return true, nil
}

func (h *Host) stamp(p, key, value string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.props[h.items[p].ref.ID][key] = value
}

func (h *Host) unstamp(p, key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.props[h.items[p].ref.ID], key)
}

// propertiesAt are the properties of the file at p; none for a path that holds none.
func (h *Host) propertiesAt(p string) map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rec, ok := h.items[p]; ok {
		return maps0(h.props[rec.ref.ID])
	}
	return nil
}

func (h *Host) unread(p string) string {
	return h.propertiesAt(p)[h.f.Descriptor().PropertyPrefix+formats.PropertyUnread]
}

// marksUndeclared refuses the mark of a format that does not declare that it writes it: the job would never read its files again.
func marksUndeclared(d formats.Descriptor, props map[string]string) error {
	for k := range props {
		if !d.MarksUnread && strings.TrimPrefix(k, d.PropertyPrefix) == formats.PropertyUnread {
			return errs.E(errs.Internal, errs.CodeInternal, "formattest: the format writes the property "+k+" and does not declare Descriptor.MarksUnread (kit check 39)")
		}
	}
	return nil
}

// storedSpool is a stored file as a reader of a fill sees it.
type storedSpool struct{ data []byte }

func (s storedSpool) Digests() formats.Digests       { return digests(s.data) }
func (s storedSpool) Size() int64                    { return int64(len(s.data)) }
func (s storedSpool) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(s.data)), nil }
func (s storedSpool) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(s.data), nil }
