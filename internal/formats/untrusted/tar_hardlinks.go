package untrusted

import (
	"archive/tar"
	"fmt"
	"path"
	"strings"
)

// HardLinks admits a hard link to an earlier regular file of the archive as a second name of that file (Q-ARCH-10800): the entry is
// handed out with [Entry.Hard] and the file as its [Entry.Target], and has no content of its own, since the file's has passed. It is the
// rule of a format whose own tool writes such links (Python's tarfile, for a file with two paths) and whose client makes one file of the
// two. A link to a hard link is one to its file. A link to anything else stays refused: to no entry before it, to a folder or a symbolic
// link, to a name that is not in its clean form or leads through a symbolic link of the archive; and so does one that declares content,
// which one reader skips and another takes for headers.
//
// With [ReservedNames] a file that is one with a reserved member has one spelling under each of its names: a client that writes another
// spelling to the same place writes the member too.
func HardLinks() TarOption {
	return func(t *TarReader) { t.hard = &hardLinks{files: map[string]string{}, charge: t.work.Add} }
}

// hardLinks are the regular files of an archive with the hard links to them. A nil one is the reader without the option.
type hardLinks struct {
	files  map[string]string // the cleaned name of a file or of a hard link, the file's cleaned name
	places *filePlaces       // from the first hard link on, with ReservedNames
	charge func(int64) error // charges places to the reader's work memory; the reader charges files with the names
}

// target is the file h, a hard link, is another name of.
func (l *hardLinks) target(h *tar.Header, linked *archiveLinks) (string, error) {
	if l == nil {
		return "", Refused(fmt.Sprintf("entry %q is a hard link", shorten(h.Name)))
	}
	if h.Size != 0 {
		return "", Refused(fmt.Sprintf("entry %q is a hard link that declares content", shorten(h.Name)))
	}
	to := strings.TrimPrefix(h.Linkname, "./")
	file, ok := l.files[to]
	if !ok || path.Clean(to) != to {
		return "", Refused(fmt.Sprintf("entry %q is a hard link to %q, which is no earlier file of the archive", shorten(h.Name), shorten(h.Linkname)))
	}
	for _, n := range readings(to) {
		if link, _ := linked.walk(n); link != "" {
			return "", throughLink(fmt.Sprintf("entry %q is a hard link to %q, which leads through the link %q", shorten(h.Name), shorten(h.Linkname),
				shorten(link)))
		}
	}
	return file, nil
}

// admit records a regular file, or with hard a hard link to file, by its cleaned name. It returns the bytes it keeps beside that name.
func (l *hardLinks) admit(key, file string, hard bool, r *reservedSeen) (kept int64, err error) {
	if l == nil {
		return 0, nil
	}
	l.files[key] = file
	switch {
	case r == nil || l.places == nil && !hard:
		return 0, nil
	case l.places != nil:
		return l.places.add(key, file, r)
	}
	l.places = &filePlaces{at: map[string]string{}, reserved: map[string]string{}, twice: map[string]bool{}, charge: l.charge}
	for key, file := range l.files {
		more, ferr := l.places.add(key, file, r)
		if kept += more; ferr != nil {
			err = ferr
		}
	}
	return kept, err
}

// filePlaces tells where clients put the files of an archive, for the files that are one with a member the format reserves.
type filePlaces struct {
	at       map[string]string // the folded name of a file or a hard link, the file
	reserved map[string]string // a file, the reserved name it has
	twice    map[string]bool   // a file one of whose names has another spelling in the archive
	charge   func(int64) error
}

func (p *filePlaces) add(key, file string, r *reservedSeen) (kept int64, err error) {
	place := foldName(strings.Split(strings.ReplaceAll(key, `\`, "/"), "/"))
	if err := p.charge(tarPlaceBytes + int64(len(place))); err != nil {
		return 0, err
	}
	other, taken := p.at[place]
	if taken {
		p.twice[other], p.twice[file] = true, true
	} else {
		other = file
		if place == key {
			place = key // one string for both
		} else {
			place, kept = strings.Clone(place), int64(len(place))
		}
	}
	p.at[place] = file
	if r.has(key) {
		p.reserved[file] = key
	}
	for _, f := range [...]string{file, other} {
		if name, ok := p.reserved[f]; ok && p.twice[f] {
			return kept, Refused(fmt.Sprintf("a file that is one with %q by a hard link has another spelling in the archive", shorten(name)))
		}
	}
	return kept, nil
}
