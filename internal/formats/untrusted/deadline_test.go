package untrusted_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// slowSource sleeps for wait before each read from the byte at on: the clock of the synctest bubble moves nowhere else.
type slowSource struct {
	*bytes.Reader
	at   int64
	wait time.Duration
	err  error
}

func (s *slowSource) Read(p []byte) (int, error) {
	if s.Size()-int64(s.Len()) >= s.at {
		time.Sleep(s.wait)
	}
	return s.Reader.Read(p)
}

func (s *slowSource) ReadAt(p []byte, off int64) (int, error) {
	if off >= s.at {
		time.Sleep(s.wait)
		if s.err != nil {
			return 0, s.err
		}
	}
	return s.Reader.ReadAt(p, off)
}

// R-ARCH-028: a reader whose own time is up answers a bound crossed that names the seconds, wherever in a tar or a zip it was; a request
// that ended, or a shorter time of the caller's, answers the end of the context and no refusal; what a reader found before its time was up
// stays what it found. The clock is the bubble's. Milliseconds; archives of a few hundred bytes to 300 KiB.
func TestR_ARCH_028_AReaderWhoseTimeIsUpSaysSo(t *testing.T) {
	noise := make([]byte, 300<<10) // stored whole, so an entry takes several reads of the source
	for i := range noise {
		noise[i] = byte(i * i >> 7)
	}
	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	if err := errors.Join(tw.WriteHeader(&tar.Header{Name: "a", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(noise))}),
		func() error { _, err := tw.Write(noise); return err }(), tw.Close()); err != nil {
		t.Fatal(err)
	}
	archive := zipOf(t, entrySpec{name: "a", body: noise})
	directory := int64(bytes.LastIndex(archive, []byte("PK\x01\x02")))

	readTar := func(ctx context.Context, src *slowSource) error {
		tr := untrusted.NewTarGz(ctx, src, untrusted.Limits{}, untrusted.Uncompressed())
		for {
			if _, err := tr.Next(); errors.Is(err, io.EOF) {
				return nil
			} else if err != nil {
				return err
			}
			if _, err := tr.Stream(io.Discard); err != nil {
				return err
			}
		}
	}
	zipWith := func(read func(z *untrusted.ZipReader, e untrusted.ZipEntry) error) func(context.Context, *slowSource) error {
		return func(ctx context.Context, src *slowSource) error {
			z, err := untrusted.NewZip(ctx, src, src.Size(), untrusted.Limits{})
			if err != nil {
				return err
			}
			src.at = 0 // the content of the entry
			return read(z, z.Entries()[0])
		}
	}
	readEntry := zipWith(func(z *untrusted.ZipReader, e untrusted.ZipEntry) error { _, err := z.ReadEntry(e, 0); return err })
	stream := zipWith(func(z *untrusted.ZipReader, e untrusted.ZipEntry) error {
		_, err := z.StreamEntry(e, 0, io.Discard)
		return err
	})
	open := zipWith(func(z *untrusted.ZipReader, e untrusted.ZipEntry) error {
		rc, err := z.OpenEntry(e, 0)
		if err != nil {
			return err
		}
		defer func() { _ = rc.Close() }()
		_, err = io.Copy(io.Discard, rc)
		return err
	})
	const never = 1 << 40
	broken := errors.New("connection reset")
	for _, c := range []struct {
		name string
		read func(context.Context, *slowSource) error
		data []byte
		at   int64
	}{
		{"a tar at its start", readTar, plain.Bytes(), 0},
		{"a tar in an entry", readTar, plain.Bytes(), 1024},
		{"a zip at its end record", readEntry, archive, directory + 1},
		{"a zip in its central directory", readEntry, archive, directory},
		{"a zip's entry read", readEntry, archive, never},
		{"a zip's entry streamed", stream, archive, never},
		{"a zip's entry opened", open, archive, never},
	} {
		past := untrusted.DefaultLimits().Deadline + time.Second
		run := func(t *testing.T, name string, wait time.Duration, with func(ctx context.Context) (context.Context, context.CancelFunc), check func(t *testing.T, err error)) {
			t.Run(c.name+", "+name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					outer, end := with(t.Context())
					defer end()
					ctx, cancel := untrusted.Limits{}.Context(outer)
					defer cancel()
					check(t, c.read(ctx, &slowSource{Reader: bytes.NewReader(c.data), at: c.at, wait: wait}))
				})
			})
		}
		run(t, "its time is up", past, context.WithCancel, func(t *testing.T, err error) {
			b, _ := errs.BoundOf(err)
			if e, ok := errs.As(err); !ok || e.Kind != errs.TooLarge || e.Detail != "reading it did not end within 30 s" ||
				b.Key != errs.BoundReadSeconds || b.Limit != 30 || b.Value != 30 || errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("%v with the bound %+v", err, b)
			}
			if code, ok := untrusted.UnreadCode(fmt.Errorf("wrapped: %w", err)); !ok || code != errs.CodeReadTimedOut {
				t.Errorf("the mark is %q, %t", code, ok)
			}
		})
		passes := func(want error) func(t *testing.T, err error) {
			return func(t *testing.T, err error) {
				if _, refusal := errs.As(err); refusal || !errors.Is(err, want) {
					t.Errorf("%v, want %v and no refusal", err, want)
				}
			}
		}
		run(t, "the caller's time is shorter", past, func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, time.Second)
		}, passes(context.DeadlineExceeded))
		run(t, "the request ended", 0, func(ctx context.Context) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(ctx)
			cancel()
			return ctx, cancel
		}, passes(context.Canceled))
	}
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := untrusted.Limits{}.Context(t.Context())
		defer cancel()
		damaged := bytes.Clone(archive)
		damaged[directory] = 'x'
		if err := readEntry(ctx, &slowSource{Reader: bytes.NewReader(damaged), at: directory, wait: time.Minute}); !untrusted.IsRefused(err) {
			t.Errorf("a damaged zip whose damage the last read showed: %v", err)
		}
		ctx, cancel = untrusted.Limits{}.Context(t.Context())
		defer cancel()
		if err := readEntry(ctx, &slowSource{Reader: bytes.NewReader(archive), at: directory, wait: time.Minute, err: broken}); !errors.Is(err, broken) {
			t.Errorf("a store that failed after the time: %v", err)
		}
	})
}
