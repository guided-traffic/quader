package rubygems

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// R-GEMS-005: a gem whose entries take more than one piece is written in several lines, each with the gem's MD5, so that no line is longer than
// a remote reads of one; its lines in order are its versions.
func TestR_GEMS_005_ALocalsVersionsLineIsReadByARemote(t *testing.T) {
	set(t, &linePieceBytes, 32)
	set(t, &upstreamLineBytes, 64)
	g := gemFiles{fold: "big", name: "big", md5: upMD5, whole: true}
	for i := range 40 {
		g.files = append(g.files, rows.Listed{Name: "big", Fold: "big", Version: fmt.Sprintf("1.%d.0", i)})
	}
	doc, err := versionsDoc(time.Unix(0, 0), []gemFiles{g}, nil)
	if err != nil {
		t.Fatal(err)
	}
	in := newUpstreamLines(bytes.NewReader(bytes.TrimPrefix(doc, []byte(index.VersionsHeader(time.Unix(0, 0))))))
	var read []index.Entry
	for {
		line, whole, err := in.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || !whole {
			t.Fatalf("a line of the gem %s is passed over: %v", lineName(line), err)
		}
		l, err := index.ParseVersionsLine(string(line))
		if err != nil || l.Name != "big" || l.MD5 != upMD5 {
			t.Fatalf("the line %q: %+v, %v", line, l, err)
		}
		read = append(read, l.Versions...)
	}
	if got, want := index.JoinEntries(read), numbered(0, 40); got != want {
		t.Errorf("the lines list %s, want %s", got, want)
	}
}
