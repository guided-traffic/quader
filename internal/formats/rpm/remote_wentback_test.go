package rpm

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

// indexOf is a repomd.xml of a revision with one data element for each timestamp, "" for an element without one.
func indexOf(revision string, stamps ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><repomd xmlns="http://linux.duke.edu/metadata/repo"><revision>` + revision + `</revision>`)
	for i, at := range stamps {
		typ := []string{"primary", "filelists", "other"}[i]
		b.WriteString(`<data type="` + typ + `"><checksum type="sha256">` + strings.Repeat("ab", 32) + `</checksum><location href="repodata/` +
			typ + `.xml.gz"/>`)
		if at != "" {
			b.WriteString(`<timestamp>` + at + `</timestamp>`)
		}
		b.WriteString(`</data>`)
	}
	return b.String() + `</repomd>`
}

// TestR_RPM_017_AnUpstreamThatWentBackIsNamed: a root whose upstream serves older metadata than it did takes them and says since when and
// from which time, until the newest state is reached again or the snapshot is dropped, as another address and the cache cleanup drop it;
// a repomd.xml that names no time, or one more than a day after its fetch, changes nothing, a refused one neither. Milliseconds;
// repomd.xml of a few hundred bytes.
func TestR_RPM_017_AnUpstreamThatWentBackIsNamed(t *testing.T) {
	const (
		oldest, older, newest, newer = "1767000000", "1767100000", "1767200000", "1767300000"
		drop, forged                 = "drop", "forged"
	)
	at := func(s string) time.Time {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return time.Unix(n, 0).UTC()
	}
	first := indexOf(newest)
	fromNow := func(d time.Duration) string { return strconv.FormatInt(time.Now().Add(d).Unix(), 10) }
	today, soon, ahead := fromNow(-time.Hour), fromNow(23*time.Hour), fromNow(25*time.Hour)
	for name, c := range map[string]struct {
		steps []string // the repomd.xml of each period, drop for a dropped snapshot; one that begins with forged has another key's signature
		// since is the step whose store the warning dates from, -1 for none; from the time it names.
		since int
		from  string
	}{
		"the newest is served":                            {[]string{indexOf(older), first}, -1, ""},
		"an older one":                                    {[]string{first, indexOf(older)}, 1, newest},
		"the newest again":                                {[]string{first, indexOf(older), first}, -1, ""},
		"a newer one":                                     {[]string{first, indexOf(older), indexOf(newer)}, -1, ""},
		"a third, older still":                            {[]string{first, indexOf(older), indexOf(oldest)}, 1, newest},
		"a third, less old":                               {[]string{first, indexOf(oldest), indexOf(older)}, 1, newest},
		"the same time, other bytes":                      {[]string{first, indexOf(newest, "")}, -1, ""},
		"a dropped snapshot":                              {[]string{first, drop, indexOf(older)}, -1, ""},
		"named revisions, times of the files":             {[]string{indexOf("10-stream", older, newest), indexOf("10-stream", oldest, older)}, 1, newest},
		"a named revision, a file without a time":         {[]string{first, indexOf("10-stream", older, "")}, -1, ""},
		"one without a time after the upstream fell":      {[]string{first, indexOf(older), indexOf("10-stream")}, 1, newest},
		"a refused one in between":                        {[]string{first, forged + indexOf(oldest), indexOf(older)}, 2, newest},
		"a refused older one alone":                       {[]string{first, forged + indexOf(older)}, -1, ""},
		"a time that has not come, then today's":          {[]string{indexOf(ahead), indexOf(today)}, -1, ""},
		"a time that has not come, today's, an older one": {[]string{indexOf(ahead), indexOf(today), indexOf(older)}, 2, today},
		"a time within the day after, then today's":       {[]string{indexOf(soon), indexOf(today)}, 1, soon},
	} {
		for _, member := range []json.RawMessage{nil, keyMember(upstreamKey())} {
			if member == nil && strings.Contains(strings.Join(c.steps, ""), forged) {
				continue
			}
			keys, err := keysOf(member)
			if err != nil {
				t.Fatal(err)
			}
			tw := newTwin()
			tw.remote.roots = map[string]rows.RemoteRoot{}
			var stored []time.Time
			for i, step := range c.steps {
				before := time.Now()
				stored = append(stored, before)
				if step == drop {
					if err := tw.DropRemoteTree(context.Background(), nil, 1); err != nil {
						t.Fatal(err)
					}
					continue
				}
				doc, signer := strings.TrimPrefix(step, forged), upstreamKey()
				if doc != step {
					signer = otherKey()
				}
				pair := fetchedPair{repoMD: []byte(doc), repoMDSum: sha256.Sum256([]byte(doc)), fetchedAt: before}
				if pair.sig, err = signer.signer()(pair.repoMD); err != nil {
					t.Fatal(err)
				}
				pair.sigSum = sha256.Sum256(pair.sig)
				snap, _, err := takeSnapshot(context.Background(), tw, 1, remoteUpstream, remoteRoot, keys,
					func(context.Context) (fetchedPair, error) { return pair, nil })
				if err != nil || (string(snap.RepoMD) == doc) != (doc == step) {
					t.Fatalf("%s, step %d: %v; an older pair is served, a forged one is not", name, i, err)
				}
			}
			got := tw.wentBack(1, remoteRoot)
			if c.since < 0 {
				if got.Set() {
					t.Errorf("%s (keys %v): went back %+v; want no word of it", name, member != nil, got)
				}
				continue
			}
			end := time.Now()
			if c.since+1 < len(stored) {
				end = stored[c.since+1]
			}
			if got.Since.Before(stored[c.since]) || got.Since.After(end) || !got.Newest.Equal(at(c.from)) {
				t.Errorf("%s (keys %v): went back %+v; want since step %d and from %s", name, member != nil, got, c.since, at(c.from))
			}
		}
	}
}

// TestR_RPM_017_TheTimeOfAnIndex: the time of a repomd.xml is its revision's, or the newest its files name where the revision is a name and
// every file names one. Two roots real tools wrote, a few KB of the repository's fixtures; milliseconds.
func TestR_RPM_017_TheTimeOfAnIndex(t *testing.T) {
	for file, revision := range map[string]string{
		"testdata/createrepo/repomd.xml":     "1767225600",
		"keys/testdata/leap-15.6-repomd.xml": "1718899356",
	} {
		doc, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		md, err := readRepoMD(doc)
		if err != nil {
			t.Fatal(err)
		}
		if at, ok := IndexTime(md); !ok || strconv.FormatInt(at.Unix(), 10) != revision {
			t.Errorf("%s: %s, %v; want the revision's time %s", file, at, ok, revision)
		}
		var newest int64
		for _, d := range md.Data {
			newest = max(newest, d.Timestamp)
		}
		md.Revision = "10-stream"
		if at, ok := IndexTime(md); !ok || at.Unix() != newest {
			t.Errorf("%s with a named revision: %s, %v; want its files' newest time %d", file, at, ok, newest)
		}
		md.Data[len(md.Data)-1].Timestamp = 0
		if at, ok := IndexTime(md); ok {
			t.Errorf("%s with a named revision and a file without a time: %s; want none", file, at)
		}
	}
	if at, ok := IndexTime(&repodata.UpstreamRepoMD{Revision: "10-stream"}); ok {
		t.Errorf("a named revision without files: %s; want no time", at)
	}
}
