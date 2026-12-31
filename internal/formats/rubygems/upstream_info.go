package rubygems

import (
	"bytes"
	"context"
	"errors"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The one reader of an upstream's info file (R-GEMS-015, Q-ARCH-1588): the lines are counted before the first is looked at, then read one
// at a time, and a caller keeps of a line what it needs and charges it to the replica's memory guard.
//
//	fill ─▶ the version names          a .gem's gate and commit ─▶ one line, the walk ends there
//	info/<name> served ─▶ every line   catalogue, mirror ─▶ version, platform, time

// maxInfoLines is the most lines of an info file a remote reads (Q-ARCH-1588): rubygems.org's longest found, sorbet-static's, has 13,704
// [V-live]. A variable so that a unit test passes it with a few lines.
var maxInfoLines = 100_000

// What a kept line costs beside its text, with the slices and maps its caller makes of it, an estimate from their sizes: a version name of
// the fill, a line of a served file or of the catalogue. chargeStep is how much is charged at a time.
const (
	fillVersionCost = 128
	infoLineCost    = 512
	chargeStep      = 64 << 10
)

// readMeter charges what a caller of the reader keeps; the caller releases it when it is done with what it kept.
func readMeter(ctx context.Context) *workmem.Meter { return workmem.NewMeter(ctx, chargeStep) }

// errFound ends the walk of a caller that has the line it looked for.
var errFound = errors.New("rubygems: the walk of an info file found its line")

// beginsInfo reports whether a document begins as every compact index writes an info file, with the separator line [V-live]; an empty one
// is a file of no line.
func beginsInfo(doc []byte) bool {
	return len(doc) == 0 || bytes.HasPrefix(doc, []byte(index.Separator+"\n"))
}

// walkInfo hands the lines of the info file of the gem name to fn in the file's order, each a part of doc with what Quader reads of it; ok
// is false for a line it cannot read, and an empty one is passed over. A file that does not begin with the separator line, and one of more
// than maxInfoLines, is 502 before fn sees a line; the second is a refusal of Quader's own (remote-curation.md R-CUR-034).
func walkInfo(name string, doc []byte, fn func(raw []byte, l index.InfoLine, ok bool) error) error {
	if len(doc) == 0 {
		return nil
	}
	if !beginsInfo(doc) {
		return notIndex(names.InfoPath(name), "does not begin with a "+index.Separator+" line")
	}
	lines := bytes.TrimSuffix(doc[len(index.Separator)+1:], []byte("\n"))
	err := untrusted.WalkText(lines, "\n", maxInfoLines, func(raw []byte) error {
		if len(raw) == 0 {
			return nil
		}
		if len(raw) > index.MaxLineBytes {
			return fn(raw, index.InfoLine{}, false)
		}
		l, err := index.ParseInfoLine(string(raw))
		return fn(raw, l, err == nil)
	})
	if errors.Is(err, errFound) {
		return nil
	}
	if _, over := errs.BoundIs(err, errs.BoundUpstreamDocumentLines); over {
		return notIndex(names.InfoPath(name), "has more than "+strconv.Itoa(maxInfoLines)+" lines, the most a RubyGems remote reads", errs.WithCause(err))
	}
	return err
}

// findLine is the line of a file in its gem's info file, as written and as read, and ends the walk there; found is false for a file that
// lists none.
func findLine(doc []byte, file listed) (raw string, line index.InfoLine, found bool, err error) {
	raw, line, found, _, err = findFile(doc, file)
	return raw, line, found, err
}

// findFile is findLine that also says whether a line names the file's version, on any platform.
func findFile(doc []byte, file listed) (raw string, line index.InfoLine, found, named bool, err error) {
	err = walkInfo(file.name, doc, func(b []byte, l index.InfoLine, ok bool) error {
		if !ok || l.Version != file.version {
			return nil
		}
		named = true
		if platformOf(l.Platform) != file.platform {
			return nil
		}
		raw, line, found = string(b), l, true
		return errFound
	})
	return raw, line, found, named, err
}

// fullListed is a file's full name as a line lists it.
func fullListed(f names.Full) listed {
	l := listed{name: f.Name, version: f.Version.String(), platform: f.Platform}
	if f.IsRuby() {
		l.platform = gemver.Ruby
	}
	return l
}
