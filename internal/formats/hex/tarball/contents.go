package tarball

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Readme is the README of contents.tar.gz (Q-HEX-55).
type Readme struct {
	// Name is the file's name as the archive spells it, at its root: README.md, readme.markdown, README.
	Name string
	// Text is the file's bytes, cut at Limits.ReadmeBytes on a character's boundary when it is longer.
	Text []byte
	// Truncated is true when Text was cut.
	Truncated bool
}

// readContents walks contents.tar.gz, the current member of the outer tar, and feeds its compressed bytes to the inner checksum:
// at once when VERSION and metadata.config came before it, as hex_core writes them, else into a buffer that finish hashes after them.
func (rd *reader) readContents() error {
	var w io.Writer = rd.inner
	if rd.seen[MemberVersion] && rd.seen[MemberMetadata] {
		rd.inner.Write(rd.version)
		rd.inner.Write(rd.tb.MetadataConfig)
	} else {
		rd.held = &bytes.Buffer{}
		w = rd.held
	}
	member := &memberReader{r: rd.tr}
	in := untrusted.NewTarGz(rd.ctx, io.TeeReader(member, w), untrusted.Limits{
		Ratio: rd.lim.Ratio, RatioAllowance: rd.lim.RatioAllowance, UncompressedBytes: readmeReads * int64(rd.lim.ReadmeBytes+1),
	}, untrusted.PassBounds(rd.lim.ContentsEntries, rd.lim.ContentsBytes), untrusted.ContainedSymlinks())
	defer in.Close()
	best, names := readmeRanks, int64(0)
	for {
		e, err := in.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return rd.contentsErr(member, in, err, names > maxNames-untrusted.MaxNameBytes)
		}
		if err := rd.contents().entry(e); err != nil {
			return err
		}
		names += int64(len(e.Name))
		if e.Dir || e.Link {
			continue
		}
		rd.tb.Files++
		if rank := readmeRank(e.Name); rank < best {
			best = rank
			if rd.tb.Readme, err = rd.readme(in, e.Name); err != nil {
				return rd.contentsErr(member, in, err, false)
			}
			continue
		}
		if _, err := in.Stream(io.Discard); err != nil {
			return rd.contentsErr(member, in, err, false)
		}
	}
	// The walk read the gzip stream to its end and what may follow it; what is left of the member is hashed too.
	if _, err := io.Copy(w, member); err != nil {
		return rd.outerErr(err)
	}
	return nil
}

// maxNames is untrusted's bound of the names a reader keeps to find a name used twice.
const maxNames = 16 << 20

// memberReader is contents.tar.gz as the outer tar hands it out; it keeps the outer tar's own failure, which the inner reader would
// otherwise answer as a failure of its source.
type memberReader struct {
	r   io.Reader
	err error
}

func (m *memberReader) Read(p []byte) (int, error) {
	n, err := m.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && m.err == nil {
		m.err = err
	}
	return n, err
}

// contentsErr is the error of the walk of contents.tar.gz: what the outer tar or the source failed with as outerErr names it, else the
// archive's own refusal.
func (rd *reader) contentsErr(member *memberReader, in *untrusted.TarReader, err error, names bool) error {
	if rd.src.err != nil {
		return rd.src.err
	}
	if member.err != nil {
		return rd.outerErr(member.err)
	}
	return rd.contents().refusal(in, err, names)
}

// contents is contents.tar.gz as an archive of the client's.
func (rd *reader) contents() archive {
	return archive{
		name: MemberContents, cause: ErrContents, entries: rd.lim.ContentsEntries, bytes: rd.lim.ContentsBytes, ratio: rd.lim.Ratio, allowance: rd.lim.RatioAllowance,
		overEntries: errs.BoundHexContentsEntries, overBytes: errs.BoundHexContentsBytes, overNames: errs.BoundHexContentsNameBytes,
		overRatio: errs.BoundHexContentsRatio,
	}
}

// archive is a tar.gz the client unpacks: its name in a sentence, the cause of its refusals, its bounds and the key of each.
type archive struct {
	name    string
	cause   error
	entries int
	bytes   int64
	ratio   int
	// allowance is what the archive may unpack to beside that ratio.
	allowance int64

	overEntries, overBytes, overNames, overRatio errs.BoundKey
}

// entry refuses a name the client's extraction refuses: hex_erl_tar strips a leading "/" and refuses a path that leaves the directory
// it unpacks into (make_safe_path/2 and filelib:safe_relative_path/2). A link is held to its directory by untrusted.ContainedSymlinks,
// as safe_link_name/2 holds it.
func (a archive) entry(e untrusted.Entry) error {
	name := path.Clean(strings.TrimLeft(e.Name, "/"))
	if name == ".." || strings.HasPrefix(name, "../") || strings.ContainsRune(e.Name, 0) {
		return refuse(a.cause, fmt.Sprintf("The entry %q of %s leaves the directory the client unpacks into.", short(e.Name), a.name))
	}
	return nil
}

// refusal is the error of the archive's walk: a bound marked (the time, the entries, the unpacked bytes, the names when names is true, else
// the ratio), any other refusal with the archive's cause.
func (a archive) refusal(in *untrusted.TarReader, err error, names bool) error {
	if untrusted.IsTimeUp(err) {
		return timeUp(a.name, err)
	}
	e, ok := errs.As(err)
	if !ok {
		return err
	}
	if e.Kind == errs.TooLarge {
		switch {
		case in.Entries() > a.entries:
			return bound(fmt.Sprintf("%s holds more than %d entries.", a.name, a.entries), a.overEntries, int64(a.entries),
				int64(in.Entries()), err)
		case in.Declared() > a.bytes:
			return bound(fmt.Sprintf("%s unpacks to more than %d bytes.", a.name, a.bytes), a.overBytes, a.bytes, in.Declared(), err)
		case names:
			return bound(fmt.Sprintf("The names of %s's entries are more than %d bytes.", a.name, maxNames), a.overNames, maxNames,
				maxNames+1, err)
		}
		// Every other bound of the walk is the ratio: of the stream so far, of an entry read into memory, of the zeros after the end.
		return bound(fmt.Sprintf("%s unpacks to more than %d times its packed bytes and %s, or one file in it to more than that many times its own.",
			a.name, a.ratio, errs.SizeText(a.allowance)), a.overRatio, int64(a.ratio), int64(a.ratio)+1, err)
	}
	if e.Kind == errs.Unprocessable {
		return refuse(fmt.Errorf("%w: %w", a.cause, err), a.name+" is not one the client unpacks: "+e.Detail)
	}
	return err
}

// The README's names in the order they are preferred (Q-HEX-55): a file at the root whose name is README, case aside, alone or with
// an extension. readmeRanks is the rank of every other name.
const (
	readmeRanks = 5
	readmeReads = readmeRanks // a better README is read at most once per rank
)

func readmeRank(name string) int {
	name = strings.TrimPrefix(name, "./")
	if strings.Contains(name, "/") {
		return readmeRanks
	}
	lower := strings.ToLower(name)
	base, ext, _ := strings.Cut(lower, ".")
	if base != "readme" {
		return readmeRanks
	}
	switch {
	case lower == "readme.md":
		return 0
	case lower == "readme.markdown":
		return 1
	case lower == "readme":
		return 2
	case lower == "readme.txt":
		return 3
	case ext != "":
		return 4
	}
	return readmeRanks
}

// readme reads the current entry as the README: at most ReadmeBytes, cut back to a character's boundary when it is longer.
func (rd *reader) readme(in *untrusted.TarReader, name string) (*Readme, error) {
	text, err := io.ReadAll(io.LimitReader(in, int64(rd.lim.ReadmeBytes)+1))
	if err != nil {
		return nil, err
	}
	r := &Readme{Name: name, Text: text}
	if len(text) > rd.lim.ReadmeBytes {
		cut := rd.lim.ReadmeBytes
		for i := 0; i < utf8.UTFMax && cut > 0 && !utf8.RuneStart(text[cut]); i++ {
			cut--
		}
		r.Text, r.Truncated = text[:cut], true
	}
	return r, nil
}
