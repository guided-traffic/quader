package repodata_test

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf16"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

const elsewhere = "https://packages.quader.invalid/"

// gz is the text as a gzip stream.
func gz(t testing.TB, text string) string {
	t.Helper()
	var out strings.Builder
	w := gzip.NewWriter(&out)
	if _, err := io.WriteString(w, text); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// zst is the text as a zstd stream.
func zst(t testing.TB, text string) string {
	t.Helper()
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	return string(enc.EncodeAll([]byte(text), nil))
}

// utf16le is the text in UTF-16, little-endian, behind its byte order mark or without.
func utf16le(text string, mark bool) string {
	var out []byte
	if mark {
		out = append(out, 0xff, 0xfe)
	}
	for _, u := range utf16.Encode([]rune(text)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return string(out)
}

// TestR_RPM_016_AFileThatNamesAnotherServerIsFound: the scan of a metadata file names the server a location or a delta's filename sends
// a client to, however the file writes it, and refuses what a client may read otherwise than it does. Each case is scanned whole and
// byte by byte. Unit, milliseconds, bytes; one of 130 KB, past the scan's buffer.
func TestR_RPM_016_AFileThatNamesAnotherServerIsFound(t *testing.T) {
	const (
		found = elsewhere // the refusal names the server
		other = "refused" // refused for another reason
		pass  = ""
	)
	base := `<location xml:base="` + elsewhere + `" href="a.rpm"/>`
	wide := strings.Repeat("x", 65<<10)
	delta := func(filename string) string {
		return `<prestodelta><newpackage name="a"><delta oldversion="1">` + filename + `<size>1</size></delta></newpackage></prestodelta>`
	}
	for label, c := range map[string]struct {
		location, text, want string
		listed               bool
	}{
		"a base":                          {text: "<m><p>" + base + "</p></m>", want: found},
		"a base in single quotes":         {text: `<m><location href='a.rpm' xml:base = '` + elsewhere + `'></location></m>`, want: found},
		"a base over lines":               {text: "<m><location\n\thref=\"a.rpm\"\r\n xml:base\n=\n\"" + elsewhere + "\"\n/></m>", want: found},
		"an empty base":                   {text: `<m><location xml:base="" href="a.rpm"/></m>`, want: pass},
		"a relative base":                 {text: `<m><location xml:base="sub/" href="a.rpm"/></m>`, want: "sub/"},
		"an address":                      {text: `<m><location href="` + elsewhere + `"/></m>`, want: found},
		"an address by references":        {text: `<m><location href="http&#115;&#x3a;//packages.quader.invalid/"/></m>`, want: found},
		"a prefixed element":              {text: `<c:m xmlns:c="u"><c:location z:base="` + elsewhere + `"/></c:m>`, want: found},
		"behind a '>' in a value":         {text: `<m><location a=">" b='">' xml:base="` + elsewhere + `"/></m>`, want: found},
		"behind a comment":                {text: "<m><!-- > -- <!- -->" + base + "</m>", want: found},
		"behind a CDATA section":          {text: "<m><![CDATA[ ]] > <a ]]>" + base + "</m>", want: found},
		"behind an instruction":           {text: "<?xml version='1.0' encoding='utf-8'?><?p <a> ?><m>" + base + "</m>", want: found},
		"behind a declaration":            {text: `<!DOCTYPE m PUBLIC "-//x>//" 'y">'><m>` + base + "</m>", want: found},
		"behind a byte order mark":        {text: "\xef\xbb\xbf\n<m>" + base + "</m>", want: found},
		"behind long text":                {text: "<m>" + wide + wide + base + "</m>", want: found},
		"behind a long tag":               {text: "<m><a b='" + wide + "'/>" + base + "</m>", want: found},
		"compressed":                      {location: "x-filelists.xml.gz", text: gz(t, "<m>"+base+"</m>"), want: found},
		"no gzip stream under .gz":        {location: "x-updateinfo.xml.gz", text: "<m>" + base + "</m>", want: found},
		"under an unknown extension":      {location: "x-thing", text: "<m>" + base + "</m>", want: found},
		"a delta's filename":              {text: delta("<filename>" + elsewhere + "</filename>"), want: found},
		"a delta's filename in pieces":    {text: delta("<filename>http<!-- -->s:<![CDATA[//packages]]>.quader&#46;invalid/</filename>"), want: found},
		"a delta's base":                  {text: delta(`<filename>a.drpm</filename><location xml:base="` + elsewhere + `"/>`), want: found},
		"a delta's own path":              {text: delta("<filename>drpms/a.drpm</filename>"), want: pass},
		"a filename of no delta":          {text: "<updates><filename>" + elsewhere + "</filename></updates>", want: pass},
		"a path above":                    {text: `<m><location href="../../a/b.rpm"/></m>`, want: pass},
		"an address elsewhere":            {text: `<m><url>` + elsewhere + `</url><reference href="` + elsewhere + `"/></m>`, want: pass},
		"a base in a comment":             {text: "<m><!-- " + base + " --></m>", want: pass},
		"a base in a CDATA section":       {text: "<m><![CDATA[" + base + "]]></m>", want: pass},
		"no XML":                          {location: "x-modules.yaml", text: "---\ndocument: modulemd\nlocation: <" + elsewhere + ">\n", want: pass},
		"nothing":                         {text: "", want: pass},
		"a compression Quader reads not":  {location: "x-prestodelta.xml.lzma", text: "]\x00\x00<m>" + base, want: other},
		"no zchunk file":                  {location: "x-updateinfo.xml.zck", text: "\x00ZCK1<m>" + base, want: other},
		"no XML, as a list":               {text: "name: a", listed: true, want: other},
		"no gzip stream, as a list":       {location: "x-primary.xml.gz", text: "<m/>", listed: true, want: other},
		"a cut gzip stream":               {location: "x-updateinfo.xml.gz", text: gz(t, "<m>"+wide+"</m>")[:60], want: other},
		"no zstd stream":                  {location: "x-updateinfo.xml.zst", text: "<m/>", want: other},
		"more than the bound":             {location: "x-updateinfo.xml.gz", text: gz(t, "<m>"+wide+wide+wide+wide+"</m>"), want: other},
		"UTF-16 behind its mark":          {text: utf16le("<m>"+base+"</m>", true), want: other},
		"UTF-16":                          {text: utf16le("<m>"+base+"</m>", false), want: other},
		"another encoding":                {text: `<?xml version="1.0" encoding="UTF-7"?><m/>`, want: other},
		"an internal subset":              {text: `<!DOCTYPE m [<!ENTITY e "` + elsewhere + `">]><m><location href="&e;"/></m>`, want: other},
		"an entity nothing defines":       {text: `<m><location href="&e;"/></m>`, want: other},
		"a base twice":                    {text: `<m><location xml:base="" z:base="a"/></m>`, want: other},
		"a location past what is kept":    {text: `<m><location a="` + wide + `" xml:base="` + elsewhere + `"/></m>`, want: other},
		"a filename past what is kept":    {text: delta("<filename>" + wide + elsewhere + "</filename>"), want: other},
		"an end inside a tag":             {text: `<m><location href="a`, want: other},
		"an attribute without its quotes": {text: `<m><location xml:base=` + elsewhere + ` href="a"/></m>`, want: other},
	} {
		location := c.location
		if location == "" {
			location = "x.xml"
		}
		for how, r := range map[string]io.Reader{"whole": strings.NewReader(c.text), "byte by byte": iotest.OneByteReader(strings.NewReader(c.text))} {
			err := repodata.CheckAddresses(t.Context(), r, location, repodata.Named{List: c.listed}, 200<<10)
			var foreign *repodata.ForeignAddress
			switch {
			case c.want == pass && err != nil, c.want == other && (err == nil || errors.As(err, &foreign)):
				t.Errorf("%s, %s: %v; want %q", label, how, err, c.want)
			case c.want != pass && c.want != other && (!errors.As(err, &foreign) || foreign.Address != c.want):
				t.Errorf("%s, %s: %v; want the address %s", label, how, err, c.want)
			}
		}
	}
	broken := errors.New("the spool is gone")
	if err := repodata.CheckAddresses(t.Context(), io.MultiReader(strings.NewReader("<m>"), iotest.ErrReader(broken)), "x.xml", repodata.Named{List: true}, 1<<20); !errors.Is(err, broken) {
		t.Errorf("a file that cannot be read: %v; want its reader's error", err)
	}
}

// TestR_RPM_016_CreaterepoFilesPassTheScan: the files createrepo_c wrote without --baseurl pass, the one it wrote with it does not; the
// same of their zchunk forms, whatever repomd.xml names them as. Unit, microseconds, 1 to 4 KB each.
func TestR_RPM_016_CreaterepoFilesPassTheScan(t *testing.T) {
	for name, passes := range map[string]bool{
		"primary.xml": true, "filelists.xml": true, "other.xml": true, "primary-baseurl.xml": false,
		"primary.xml.zck": true, "primary-dict.xml.zck": true, "primary-baseurl.xml.zck": false,
	} {
		for _, listed := range []bool{true, false} {
			err := repodata.CheckAddresses(t.Context(), bytes.NewReader(testdata(t, "createrepo", name)), name, repodata.Named{List: listed}, 1<<20)
			var foreign *repodata.ForeignAddress
			if passes != (err == nil) || !passes && (!errors.As(err, &foreign) || foreign.Address != elsewhere+"el10/") {
				t.Errorf("%s, listed %t: %v", name, listed, err)
			}
		}
	}
}

// TestR_RPM_016_AListIsHeldToTheTextItsRepoMDNames: every form of createrepo_c's primary passes against the checksum of its text, in each
// type repomd.xml may name; a text of one other byte is refused for that, one that names another server for the server. Unit, milliseconds,
// 1 to 4 KB each.
func TestR_RPM_016_AListIsHeldToTheTextItsRepoMDNames(t *testing.T) {
	list := string(testdata(t, "createrepo", "primary.xml"))
	other := strings.Replace(list, "quader-hello", "quader-hellp", 1)
	sums := map[string]string{
		"sha": fmt.Sprintf("%x", sha1.Sum([]byte(list))), "sha1": fmt.Sprintf("%x", sha1.Sum([]byte(list))),
		"sha224": fmt.Sprintf("%x", sha256.Sum224([]byte(list))), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(list))),
		"sha384": fmt.Sprintf("%x", sha512.Sum384([]byte(list))), "sha512": fmt.Sprintf("%x", sha512.Sum512([]byte(list))),
	}
	for typ, sum := range sums {
		named := repodata.Named{List: true, TextType: typ, Text: sum}
		for name, body := range map[string]string{
			"primary.xml": list, "primary.xml.gz": gz(t, list), "primary.xml.zst": zst(t, list),
			"primary.xml.zck":      string(testdata(t, "createrepo", "primary.xml.zck")),
			"primary-dict.xml.zck": string(testdata(t, "createrepo", "primary-dict.xml.zck")),
		} {
			if err := repodata.CheckAddresses(t.Context(), strings.NewReader(body), name, named, 1<<20); err != nil {
				t.Errorf("%s, %s: %v", name, typ, err)
			}
		}
		for name, body := range map[string]string{"primary.xml": other, "primary.xml.gz": gz(t, other), "primary.xml.zst": zst(t, other)} {
			err := repodata.CheckAddresses(t.Context(), strings.NewReader(body), name, named, 1<<20)
			if !errors.Is(err, repodata.ErrInvalid) || !strings.Contains(err.Error(), "its text is not the list its repomd.xml names") {
				t.Errorf("%s of another text, %s: %v", name, typ, err)
			}
		}
		for _, name := range []string{"primary-baseurl.xml", "primary-baseurl.xml.zck"} {
			var foreign *repodata.ForeignAddress
			if err := repodata.CheckAddresses(t.Context(), bytes.NewReader(testdata(t, "createrepo", name)), name, named, 1<<20); !errors.As(err, &foreign) {
				t.Errorf("%s, %s: %v; want the server it names", name, typ, err)
			}
		}
	}
}

// FuzzR_RPM_016_CheckAddresses: where the parse of primary reads packages, the scan of the same bytes has found no address they are
// taken from: a file the scan passes has no package whose location the parse refuses for its base.
func FuzzR_RPM_016_CheckAddresses(f *testing.F) {
	f.Add([]byte(primaryOf(pkg("a", ""))))
	f.Add([]byte(primaryOf(strings.Replace(pkg("a", ""), "<location ", `<location xml:base="`+elsewhere+`" `, 1))))
	f.Add([]byte("<!DOCTYPE a><a b='>'><!-- --><![CDATA[]]><?x ?></a>"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		if repodata.CheckAddresses(t.Context(), bytes.NewReader(doc), "x.xml", repodata.Named{}, 1<<20) != nil {
			return
		}
		_, err := repodata.ReadPrimary(bytes.NewReader(doc), repodata.DefaultLimits(), nil, func(repodata.PackageRow) error { return nil })
		if foreign := (*repodata.ForeignAddress)(nil); errors.As(err, &foreign) {
			t.Fatalf("the scan passed a file whose package names %s", foreign.Address)
		}
	})
}

// R-ARCH-028 (architecture.md Q-ARCH-219300): a memory guard without room for the decoder of a list, or of a stored entry, says nothing of
// it: every read ends with the guard's refusal and not with a refusal of the file. Milliseconds; a few hundred bytes.
func TestR_ARCH_028_AGuardWithoutRoomIsNoRefusalOfAList(t *testing.T) {
	full, room := formattest.WorkLedger{Refuse: true}, formattest.WorkLedger{}
	ctx, entry := full.In(t.Context()), frames(t)[0]
	if _, err := repodata.Describe(room.In(t.Context()), entry.Primary, entry.Other, 1); err != nil || room.Charged == 0 || room.Held != 0 {
		t.Errorf("a stored entry with room: %d bytes charged, %d held after it, %v", room.Charged, room.Held, err)
	}
	list := zst(t, `<metadata packages="0"></metadata>`)
	for name, read := range map[string]func() error{
		"the scan of a list": func() error {
			return repodata.CheckAddresses(ctx, strings.NewReader(list), "repodata/primary.xml.zst", repodata.Named{}, 1<<20)
		},
		"the rows of a list": func() error {
			r, err := repodata.Decompress(ctx, strings.NewReader(list), "repodata/primary.xml.zst", 1<<20)
			if err != nil {
				return err
			}
			_, err = repodata.ReadPrimary(r, repodata.DefaultLimits(), nil, func(repodata.PackageRow) error { return nil })
			return err
		},
		"a stored entry's summary": func() error { _, err := repodata.Summary(ctx, entry.Primary); return err },
		"a stored entry":           func() error { _, err := repodata.Describe(ctx, entry.Primary, entry.Other, 1); return err },
		"a stored entry's move":    func() error { _, _, err := repodata.RelocatePrimary(ctx, entry.Primary, "a/x.rpm"); return err },
	} {
		if err := read(); !untrusted.NoRoom(err) {
			t.Errorf("%s: %v, want the guard's refusal", name, err)
		}
	}
}
