package maven

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_MVN_010_AJAROfManyEntriesHasItsFactsRead: the Java line of a main JAR of 10,001 empty entries and one class is read within the
// bounds a deploy and a fill read one in (Q-MVN-27750). Unit, one JAR of about 1 MiB built here, milliseconds.
func TestR_MVN_010_AJAROfManyEntriesHasItsFactsRead(t *testing.T) {
	data := jarOfEntries(t, 10_001)
	t.Logf("the JAR is %d bytes", len(data))
	j, err := readJAR(t.Context(), formattest.Spool(data), 0, New().limits())
	if err != nil || j == nil || j.java != "21" {
		t.Errorf("the facts of a JAR of 10,002 entries: %+v, %v; want Java 21", j, err)
	}
}

// jarOfEntries is a JAR of n empty entries and one class of Java 21.
func jarOfEntries(t *testing.T, n int) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name string, content []byte) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err == nil {
			_, err = w.Write(content)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := range n {
		write(fmt.Sprintf("r/%d", i), nil)
	}
	write("a/A.class", []byte{0xCA, 0xFE, 0xBA, 0xBE, 0, 0, 0, 65})
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// slowSpool is a spool each of whose reads takes a time.
type slowSpool struct {
	formats.Spooled
	each time.Duration
}

func (s slowSpool) ReaderAt() (io.ReaderAt, error) {
	ra, err := s.Spooled.ReaderAt()
	return slowReaderAt{ra, s.each}, err
}

type slowReaderAt struct {
	io.ReaderAt
	each time.Duration
}

func (r slowReaderAt) ReadAt(p []byte, off int64) (int, error) {
	time.Sleep(r.each)
	return r.ReaderAt.ReadAt(p, off)
}

// TestR_MVN_010_AJARsReadHasATimeOfItsOwn: a main JAR whose facts are not read within the reader's deadline names nothing and is stored
// (Q-MVN-27750), also where the time ends at a read of an entry; a request that ends first ends the fill. Unit, one JAR of under 1 KiB
// under a clock of the test's own.
func TestR_MVN_010_AJARsReadHasATimeOfItsOwn(t *testing.T) {
	data := jarOfEntries(t, 3)
	lim := New().limits()
	for _, c := range []struct {
		name string
		each time.Duration
		java string
	}{
		{"in time", lim.Deadline / 1000, "21"},
		{"the time ends at the last of its 18 reads", lim.Deadline * 2 / 35, ""},
		{"the first read takes the time", lim.Deadline + time.Second, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				j, err := readJAR(t.Context(), slowSpool{formattest.Spool(data), c.each}, 0, lim)
				if err != nil || (j == nil) != (c.java == "") || j != nil && j.java != c.java {
					t.Errorf("the facts: %+v, %v; want Java %q", j, err, c.java)
				}
				if took := time.Since(start); took > lim.Deadline+c.each {
					t.Errorf("the read took %s, its time is %s", took, lim.Deadline)
				}
			})
		})
	}
	t.Run("the request ends first", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			fill := New().Remote().(formats.FillInspector)
			p := formats.Path{Path: "org/acme/lib/1.0/lib-1.0.jar"}
			if _, err := fill.InspectFill(ctx, formats.RemoteContext{}, p, slowSpool{formattest.Spool(data), 2 * time.Second}); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("the fill ends with %v, want the request's end", err)
			}
		})
	})
}
