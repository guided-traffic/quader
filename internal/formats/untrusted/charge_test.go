package untrusted_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// R-ARCH-028: what the tar and the zip reader keep of an archive's entries is charged to the request before they hand an entry out, and
// given back at the end of a tar, by Close of a zip and at the first error of both; a guard without room ends the read with its own
// refusal, which is none of the file. Milliseconds; archives of 2,000 empty entries, up to 450 KB.
func TestR_ARCH_028_AReaderChargesWhatItKeepsOfTheEntries(t *testing.T) {
	const entries, nameLen = 2000, 100
	name := func(i int) string { return fmt.Sprintf("%0*d", nameLen, i) }
	packed := tarGz(t, func(tw *tar.Writer) {
		for i := range entries {
			file(t, tw, name(i), "")
		}
	})
	linked := tarGz(t, func(tw *tar.Writer) {
		for i := range entries {
			if err := tw.WriteHeader(&tar.Header{Name: name(i), Typeflag: tar.TypeSymlink, Linkname: "to"}); err != nil {
				t.Fatal(err)
			}
		}
	})
	var specs []entrySpec
	for i := range entries {
		specs = append(specs, entrySpec{name: name(i)})
	}
	zipped := zipOf(t, specs...)
	twice := zipOf(t, append(specs, specs[0])...)

	walkTar := func(data []byte, opts ...untrusted.TarOption) func(context.Context, *formattest.WorkLedger) (int64, error) {
		return func(ctx context.Context, l *formattest.WorkLedger) (atLast int64, err error) {
			tr := untrusted.NewTarGz(ctx, bytes.NewReader(data), untrusted.Limits{}, opts...)
			for {
				if _, err := tr.Next(); errors.Is(err, io.EOF) {
					return atLast, nil
				} else if err != nil {
					return atLast, err
				}
				atLast = l.Held
			}
		}
	}
	openZip := func(data []byte) func(context.Context, *formattest.WorkLedger) (int64, error) {
		return func(ctx context.Context, l *formattest.WorkLedger) (int64, error) {
			z, err := untrusted.NewZip(ctx, bytes.NewReader(data), int64(len(data)), untrusted.Limits{})
			if err != nil {
				return 0, err
			}
			held := l.Held
			z.Close()
			z.Close()
			return held, nil
		}
	}
	for _, c := range []struct {
		name   string
		read   func(context.Context, *formattest.WorkLedger) (int64, error)
		broken bool
	}{
		{name: "a tar", read: walkTar(packed)},
		{name: "a tar of links", read: walkTar(linked, untrusted.ContainedSymlinks())},
		{name: "a tar whose files are compared", read: walkTar(packed, untrusted.EqualCopies())},
		{name: "a tar with hard links", read: walkTar(packed, untrusted.HardLinks())},
		{name: "a tar cut short", read: walkTar(packed[:len(packed)*9/10]), broken: true},
		{name: "a zip", read: openZip(zipped)},
		{name: "a zip with a name used twice", read: openZip(twice), broken: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := &formattest.WorkLedger{}
			held, err := c.read(l.In(t.Context()), l)
			if c.broken != (err != nil) {
				t.Fatalf("err = %v", err)
			}
			const least = entries * nameLen
			if !c.broken && held < least || l.Charged < least*8/10 {
				t.Errorf("%d bytes held at the last entry and %d charged in all, want at least the names, %d", held, l.Charged, least)
			}
			if l.Held != 0 {
				t.Errorf("%d bytes are held after the read", l.Held)
			}
			full := &formattest.WorkLedger{Refuse: true}
			if _, err := c.read(full.In(t.Context()), full); untrusted.IsRefused(err) || errs.KindOf(err) != errs.Unavailable {
				t.Errorf("without room the read ended with %v, want the guard's refusal", err)
			}
		})
	}
}

// waits is a guard whose room comes after d.
type waits struct{ d time.Duration }

func (w waits) ChargeWork(ctx context.Context, _ int64) (func(), error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(w.d):
		return func() {}, nil
	}
}

// R-ARCH-028: a wait for room below the time of a read ends with the room or with the request, never with the read's own time. The clock
// is the bubble's.
func TestR_ARCH_028_AWaitForRoomOutlivesTheTimeOfTheRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limit := untrusted.DefaultLimits().Deadline
		ctx, cancel := untrusted.Limits{}.Context(workmem.With(t.Context(), waits{limit + time.Second}))
		defer cancel()
		if release, err := workmem.Charge(ctx, 1); err != nil {
			t.Errorf("room that came after the time of the read: %v", err)
		} else {
			release()
		}

		request, end := context.WithTimeout(workmem.With(t.Context(), waits{time.Hour}), limit+time.Second)
		defer end()
		ctx, cancel = untrusted.Limits{}.Context(request)
		defer cancel()
		tr := untrusted.NewTarGz(ctx, bytes.NewReader(tarGz(t, func(tw *tar.Writer) { file(t, tw, strings.Repeat("a", 10), "") })), untrusted.Limits{})
		if _, err := tr.Next(); !errors.Is(err, context.DeadlineExceeded) || untrusted.IsTimeUp(err) {
			t.Errorf("a request that ended while its read waited for room: %v, want the end of the request", err)
		}
	})
}

// R-ARCH-028: room that comes after the time of the read is over is no refusal of the file. The reader answers the guard's 503, which marks
// nothing; a read that waited for no room, and one that failed for a reason of its own, answer what they did. The clock is the bubble's;
// archives of three empty entries.
func TestR_ARCH_028_ALateRoomIsNoRefusalOfTheFile(t *testing.T) {
	limit := untrusted.DefaultLimits().Deadline
	packed := tarGz(t, func(tw *tar.Writer) {
		for _, name := range []string{"a", "b", "c"} {
			file(t, tw, name, "")
		}
	})
	zipped := zipOf(t, entrySpec{name: "a"}, entrySpec{name: "b"}, entrySpec{name: "c"})
	reads := map[string]func(ctx context.Context) error{
		"a tar": func(ctx context.Context) error {
			tr := untrusted.NewTarGz(ctx, bytes.NewReader(packed), untrusted.Limits{})
			defer tr.Close()
			for {
				if _, err := tr.Next(); err != nil {
					return err
				}
			}
		},
		"a zip": func(ctx context.Context) error {
			z, err := untrusted.NewZip(ctx, bytes.NewReader(zipped), int64(len(zipped)), untrusted.Limits{})
			if err == nil {
				z.Close()
			}
			return err
		},
		"a stream": func(ctx context.Context) error {
			release, err := workmem.Charge(ctx, 1)
			if err != nil {
				return err
			}
			defer release()
			_, err = io.ReadAll(untrusted.WithContext(ctx, strings.NewReader("x")))
			return untrusted.EndedBy(ctx, err)
		},
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := untrusted.Limits{}.Context(workmem.With(t.Context(), waits{limit + time.Second}))
				defer cancel()
				err := read(ctx)
				if e, ok := errs.As(err); !ok || !untrusted.NoRoom(err) || e.Code != errs.CodeServerBusy || e.RetryAfter == 0 {
					t.Errorf("a read whose room came late ended with %v, want the guard's refusal", err)
				}
				if code, marks := untrusted.UnreadCode(err); marks {
					t.Errorf("a read whose room came late marks the file with %s", code)
				}
				if !untrusted.NoRoom(untrusted.Interrupted(ctx)) {
					t.Errorf("a format that maps the error is told %v", untrusted.Interrupted(ctx))
				}
				if own := untrusted.Refused("damaged"); untrusted.EndedBy(ctx, own) != nil {
					t.Error("the end of the time replaced a refusal of the reader's own")
				}

				// A wait before the read began is none of the read's.
				request := workmem.With(t.Context(), waits{time.Second})
				if release, err := workmem.Charge(request, 1); err != nil {
					t.Fatal(err)
				} else {
					release()
				}
				ctx, cancel = untrusted.Limits{}.Context(request)
				defer cancel()
				time.Sleep(limit + time.Second)
				if err := untrusted.Ended(ctx); !untrusted.IsTimeUp(err) {
					t.Errorf("a read that did not wait ended with %v, want the bound of its time", err)
				}
			})
		})
	}
}
