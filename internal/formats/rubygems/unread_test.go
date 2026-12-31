package rubygems

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// A .gem a remote stores without reading it is a version of the name its path gives (R-GEMS-017, Q-GEMS-2010): the unit tests over the
// twin of the data port, each file a few bytes to 4 KB, milliseconds. What the statements do is test/integration/rubygemsremote's.

// unreadBody is a .gem no reader takes.
var unreadBody = []byte("not a gem")

// fillAt takes body through the inspection and the commit of a remote's fill at p, held to the digests the engine verified.
func fillAt(t *testing.T, h *formattest.Host, p string, body []byte, held formats.Digests) formats.ItemRef {
	t.Helper()
	ctx, at := context.Background(), formats.Path{Path: p}
	ins, err := remoteAdapter{f: New()}.InspectFill(ctx, h.FillContext(), at, formattest.Spool(body))
	if err != nil {
		t.Fatalf("inspect %s: %v", p, err)
	}
	res, err := h.FillHeld(ctx, at, mediaGem, body, ins, held)
	if err != nil {
		t.Fatalf("commit %s: %v", p, err)
	}
	return res.Item
}

// TestR_GEMS_017_AGemQuaderDoesNotReadSaysSo: a .gem Quader does not read is stored as it came, as the version its path names, with the
// .gem as its lead; its properties are the reader's code, the path's name and version, and gem.unchecked where no checksum held the fill;
// its row holds the path's facts, the bytes' and the upstream's line where the stored info file lists these bytes, else one of the path's
// facts, and no specification.
func TestR_GEMS_017_AGemQuaderDoesNotReadSaysSo(t *testing.T) {
	sum := sha256.Sum256(unreadBody)
	hexSum := hex.EncodeToString(sum[:])
	held := formats.Digests{SHA256: sum[:]}
	for _, c := range []struct {
		name, part string
		held       formats.Digests
		info, line string
		unchecked  bool
	}{
		{name: "held, with the upstream's line", held: held, info: kitKept + " rack:>= 2|checksum:" + hexSum, line: kitKept + " rack:>= 2|checksum:" + hexSum},
		{name: "held, a line the database refuses", held: held, info: kitKept + " |checksum:" + hexSum + ",note:\xff", line: kitKept + " |checksum:" + hexSum + ",created_at:"},
		{name: "the line of other bytes", info: kitLine(kitKept), line: kitKept + " |checksum:" + hexSum + ",created_at:", unchecked: true},
		{name: "a platform", part: "x86_64-linux", line: kitKept + "-x86_64-linux |checksum:" + hexSum + ",created_at:", unchecked: true},
		{name: "a content address", part: hexSum[:8], line: kitKept + "-" + hexSum[:8] + " |checksum:" + hexSum + ",created_at:", unchecked: true},
	} {
		t.Run("R-GEMS-017 "+c.name, func(t *testing.T) {
			h := remoteHost(kitRemote(kitKept))
			tw := h.FormatData(ID).(*twin)
			if c.info != "" {
				tw.storeDocument(h.Ref().ID, names.InfoPath(kitGem), []byte("---\n"+c.info+"\n"))
			}
			p, platform := gemtest.Path(kitSpec(kitKept)), rows.Ruby
			if c.part != "" {
				p, platform = strings.TrimSuffix(p, ".gem")+"-"+c.part+".gem", c.part
			}
			item := fillAt(t, h, p, unreadBody, c.held)
			want := map[string]string{"gem.unread": errs.CodeRubyGemsInvalidGem, "gem.name": kitGem, "gem.version": kitKept}
			if c.unchecked {
				want[propUnchecked] = "true"
			}
			if got := h.ItemProperties(item.ID); !maps.Equal(got, want) {
				t.Errorf("properties %v, want %v", got, want)
			}
			if _, v, ok := h.VersionRows(kitGem, kitKept); !ok || v.LeadItem != item.ID {
				t.Errorf("version %+v %t, want one led by the item %d", v, ok, item.ID)
			}
			if len(tw.files) != 1 || len(tw.versions) != 1 {
				t.Fatalf("rows %+v, facts written of %+v", tw.files, tw.versions)
			}
			r := tw.files[0]
			if !r.Unread || string(r.Spec) != rows.NoSpec || r.Name != kitGem || r.Version != kitKept || r.Platform != platform || r.SHA256 != sum ||
				r.Size != int64(len(unreadBody)) || r.State != rows.StateLive || !strings.HasPrefix(r.Line, c.line) {
				t.Errorf("row %+v, want the line %q", r, c.line)
			}
		})
	}
}

// TestR_GEMS_017_AnUnreadGemOfAnotherSpellingIsAVersionOfItsOwnName: a remote holds each name as its upstream writes it (R-GEMS-003), so of
// two .gem files whose names differ in case alone each has its version, its properties and its row, whichever is stored first and whether
// Quader read it, and the removal of one takes nothing of the other. In process, two files of at most 4 KB, milliseconds.
func TestR_GEMS_017_AnUnreadGemOfAnotherSpellingIsAVersionOfItsOwnName(t *testing.T) {
	const other = "KitCore"
	read, unread := gemtest.Path(kitSpec(kitKept)), "gems/"+other+"-"+kitKept+".gem"
	for _, first := range []string{read, unread} {
		t.Run("R-GEMS-017 "+first+" first", func(t *testing.T) {
			h := remoteHost(kitRemote(kitKept))
			tw := h.FormatData(ID).(*twin)
			bodies := map[string][]byte{read: gemtest.Gem(kitSpec(kitKept)), unread: unreadBody}
			items := map[string]formats.ItemRef{first: fillAt(t, h, first, bodies[first], formats.Digests{})}
			for p, body := range bodies {
				if p != first {
					items[p] = fillAt(t, h, p, body, formats.Digests{})
				}
			}
			for name, p := range map[string]string{kitGem: read, other: unread} {
				if _, v, ok := h.VersionRows(name, kitKept); !ok || v.LeadItem != items[p].ID {
					t.Errorf("%s: version %+v %t, want one led by the item %d", name, v, ok, items[p].ID)
				}
				if got := h.ItemProperties(items[p].ID); got[propName] != name || got[propVersion] != kitKept || (got[propUnread] != "") != (p == unread) {
					t.Errorf("%s: properties %v", name, got)
				}
				if i := rowOf(tw, name); i < 0 || tw.files[i].Unread != (p == unread) || !strings.HasPrefix(tw.files[i].Line, kitKept+" |checksum:") {
					t.Errorf("%s: no row of its own with its line: %+v", name, tw.files)
				}
			}
			if len(tw.files) != 2 {
				t.Fatalf("the rows %+v, want one of each file", tw.files)
			}

			if err := h.Remove(context.Background(), nil, "delete", first); err != nil {
				t.Fatal(err)
			}
			for name, p := range map[string]string{kitGem: read, other: unread} {
				_, _, ok := h.VersionRows(name, kitKept)
				if live := tw.files[rowOf(tw, name)].State == rows.StateLive; ok != (p != first) || live != (p != first) {
					t.Errorf("%s after the removal of %s: a version %t, its row live %t", name, first, ok, live)
				}
			}
		})
	}
}

// rowOf is the place of the only row of a gem's spelling, -1 for none.
func rowOf(tw *twin, name string) int {
	return slices.IndexFunc(tw.files, func(f rows.File) bool { return f.Name == name })
}

// TestR_GEMS_016_NoDocumentListsAnUnreadGem: of two .gem files the upstream no longer lists, info holds the line of the one Quader read
// alone; a gem all of whose files are unread has no info. The built versions (R-GEMS-020) keeps the MD5 of the upstream's info while the
// files held beside it are unread, because that info is served as it is, and not once a file Quader read is held.
func TestR_GEMS_016_NoDocumentListsAnUnreadGem(t *testing.T) {
	for _, read := range []bool{false, true} {
		up := kitRemote(kitRefused)
		o := hostOptions()
		o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
		o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "elsewhere", Effect: rc.Block}}}
		h := formattest.NewHost(New(), o)
		tw := h.FormatData(ID).(*twin)
		tw.buildsFor(h)
		tw.storeDocument(h.Ref().ID, pathVersions, up.Docs[pathVersions])
		fillAt(t, h, gemtest.Path(kitSpec("3.0.0")), unreadBody, formats.Digests{})
		fillAt(t, h, "gems/alone-1.0.0.gem", unreadBody, formats.Digests{})
		if read {
			fillAt(t, h, gemtest.Path(kitSpec("2.0.0")), gemtest.Gem(kitSpec("2.0.0")), formats.Digests{})
		}

		upstream := string(kitInfo(kitRefused))
		if got := string(served(t, h, names.InfoPath(kitGem))); strings.Contains(got, "\n3.0.0 ") || strings.Contains(got, "\n2.0.0 ") != read || !read && got != upstream {
			t.Errorf("a file read %t: info %q, want the upstream's and the line of 2.0.0 where it is held", read, got)
		}
		sum := index.MD5([]byte(upstream))
		if read {
			sum = zeroMD5
		}
		if got := string(served(t, h, pathVersions)); !strings.HasSuffix(got, "\n---\n"+kitGem+" "+kitRefused+" "+sum+"\n") {
			t.Errorf("a file read %t: versions %q, want the MD5 %s", read, got, sum)
		}
		if r, err := send(h, http.MethodGet, names.InfoPath("alone"), nil); err != nil || r.Code != http.StatusNotFound {
			t.Errorf("info of the gem Quader read no file of: %v %v", r, err)
		}
	}
}

// TestR_GEMS_024_TheFileQuaderReadDescribesItsVersion: the page of a version whose only file is unread names that file and no fact; a
// file Quader read beside it describes the version, also where the unread one is the pure-Ruby file.
func TestR_GEMS_024_TheFileQuaderReadDescribesItsVersion(t *testing.T) {
	h := remoteHost(kitRemote(kitKept))
	tw := h.FormatData(ID).(*twin)
	describe := func() (formats.ViewData, map[string]json.RawMessage) {
		t.Helper()
		var vs []formats.ViewVersion
		for id := range tw.versions {
			vs = append(vs, formats.ViewVersion{ID: formats.VersionID(id)})
		}
		out, err := viewAdapter{}.Describe(context.Background(), h, vs, formats.ViewSummary|formats.ViewDetails, nil)
		if err != nil || len(out) != 1 {
			t.Fatalf("%v %v", out, err)
		}
		for _, d := range out {
			doc, _ := json.Marshal(d.Metadata)
			var md map[string]json.RawMessage
			if err := json.Unmarshal(doc, &md); err != nil {
				t.Fatal(err)
			}
			return d, md
		}
		return formats.ViewData{}, nil
	}
	sum := sha256.Sum256(unreadBody)
	fillAt(t, h, gemtest.Path(kitSpec(kitKept)), unreadBody, formats.Digests{})
	d, md := describe()
	file := `{"platform":"ruby","size":9,"sha256":"` + hex.EncodeToString(sum[:]) + `"}`
	if d.Description != "" || md["gem"] != nil || string(md["dependencies"]) != "[]" || string(md["platforms"]) != "["+file+"]" {
		t.Errorf("the unread file alone: %+v %s", d, md)
	}
	read := gemtest.Spec{Name: kitGem, Version: kitKept, Platform: "x86_64-linux", Summary: "Core of the kit", Deps: []gemtest.Dep{{Name: "rack", Req: []string{"~> 3.0"}}}}
	fillAt(t, h, gemtest.Path(read), gemtest.Gem(read), formats.Digests{})
	d, md = describe()
	if d.Description != read.Summary || md["gem"] == nil || strings.Count(string(md["platforms"]), `"platform":`) != 2 ||
		string(md["dependencies"]) != `[{"name":"rack","requirement":"~\u003e 3.0","type":"runtime"}]` {
		t.Errorf("with a file Quader read beside it: %+v %s", d, md)
	}
}

// TestR_GEMS_013_AnUnreadGemGoesByItsRow: the removal of an unread .gem takes its version and leaves its row as the file's tombstone, and
// the next fill, of a .gem Quader reads, makes the row a read one.
func TestR_GEMS_013_AnUnreadGemGoesByItsRow(t *testing.T) {
	h := remoteHost(kitRemote(kitKept))
	tw := h.FormatData(ID).(*twin)
	p := gemtest.Path(kitSpec(kitKept))
	fillAt(t, h, p, unreadBody, formats.Digests{})
	if err := h.Remove(context.Background(), nil, "delete", p); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := h.VersionRows(kitGem, kitKept); ok || len(tw.files) != 1 || tw.files[0].State != rows.StateDeleted {
		t.Fatalf("after the removal: a version %t, the rows %+v", ok, tw.files)
	}
	fillAt(t, h, p, gemtest.Gem(kitSpec(kitKept)), formats.Digests{})
	if _, _, ok := h.VersionRows(kitGem, kitKept); !ok || len(tw.files) != 1 || tw.files[0].Unread || slices.Equal(tw.files[0].Spec, []byte(rows.NoSpec)) {
		t.Errorf("after the next fill: a version %t, the rows %+v", ok, tw.files)
	}
}

// TestR_ARCH_019_AGemsLineIsTheOneStoredAtItsCommit: a .gem whose info file was replaced between its inspection and its commit is recorded
// with its line of the new one. In process, one .gem, milliseconds.
func TestR_ARCH_019_AGemsLineIsTheOneStoredAtItsCommit(t *testing.T) {
	h := remoteHost(kitRemote(kitKept))
	tw := h.FormatData(ID).(*twin)
	tw.storeDocument(h.Ref().ID, names.InfoPath(kitGem), kitInfo(kitKept))
	line := kitLine(kitKept) + ",ruby:>= 3.0"
	at := formats.Path{Path: gemtest.Path(kitSpec(kitKept))}
	formattest.FillAcrossAReplacement(t, h, at, mediaGem, gemtest.Gem(kitSpec(kitKept)), nil, func() {
		tw.storeDocument(h.Ref().ID, names.InfoPath(kitGem), []byte("---\n"+line+"\n"))
	})
	if len(tw.files) != 1 || tw.files[0].Line != line {
		t.Errorf("the rows %+v, want one with the line %q", tw.files, line)
	}
}
