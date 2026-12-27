package adb

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // G505: a hash a package may name for its file; the identity over the list is a SHA-256
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"fmt"
	"hash"
	"io"
)

// dataHeader is what a DATA block's payload begins with: the place of its file's directory in the package's paths and the file's in the
// directory's files, 32 bits each and counted from 1. The file's content follows.
const dataHeader = 8

// fileList walks the files a package's ADB block lists and holds the DATA blocks to them (formats/alpine.md R-APK-004, Q-APK-22660): each
// block is the content of the next file that has one, of the size and the hash the list names, and no such file is left without. A file
// has none when it is empty or has a target (a link, a device, a pipe). The package's identity covers the list, so what passes is what the
// identity stands for. It reads the ADB block in place and keeps no list of its own, whatever number of files the block names.
type fileList struct {
	d     doc // the payload alone: a walk builds nothing
	dirs  slotList
	files slotList // of the directory dir
	// dir and file are the places of the file the next DATA block is for; past dirs there is none.
	dir, file int
	size      int64
	hash      []byte
	// visits is how many more directories and files the walk looks at: the block may name one of them many times.
	visits int
}

// newFileList walks the file list of a package's ADB block up to its first file with content.
func newFileList(adb []byte) (*fileList, error) {
	l := &fileList{d: doc{p: adb}, visits: len(adb) + 4096}
	root, err := l.d.list(binary.LittleEndian.Uint32(adb[4:8]), "object")
	if err != nil {
		return nil, malformed(err.Error())
	}
	if v := root.at(pkgPaths); v != 0 {
		if l.dirs, err = l.d.list(v, "array"); err != nil {
			return nil, badList(err)
		}
	}
	return l, l.next()
}

// next moves to the next file with content.
func (l *fileList) next() error {
	for {
		found, err := l.nextInDir()
		if err != nil {
			return badList(err)
		}
		if found {
			return nil
		}
		l.dir, l.file, l.files = l.dir+1, 0, nil
		if l.dir > l.dirs.len() {
			return nil
		}
		if err := l.openDir(); err != nil {
			return badList(err)
		}
	}
}

// badList is the refusal of a package whose file list does not read.
func badList(err error) error { return malformed("its file list does not read: " + err.Error()) }

// openDir reads the files of the directory l.dir.
func (l *fileList) openDir() error {
	if err := l.visit(); err != nil {
		return err
	}
	dir, err := l.d.list(l.dirs.at(l.dir), "object")
	if err != nil {
		return err
	}
	if v := dir.at(dirFiles); v != 0 {
		l.files, err = l.d.list(v, "array")
	}
	return err
}

// nextInDir moves to the next file with content of the directory l.dir; false when it has no more.
func (l *fileList) nextInDir() (bool, error) {
	for l.file < l.files.len() {
		l.file++
		if err := l.visit(); err != nil {
			return false, err
		}
		file, err := l.d.list(l.files.at(l.file), "object")
		if err != nil {
			return false, err
		}
		if l.size, err = l.d.integer(file.at(fileSize)); err != nil {
			return false, err
		}
		if l.size == 0 || file.at(fileTarget) != 0 {
			continue
		}
		start, end, err := l.d.span(file.at(fileHash))
		l.hash = l.d.p[start:end]
		return err == nil, err
	}
	return false, nil
}

func (l *fileList) visit() error {
	if l.visits--; l.visits < 0 {
		return errTooOften
	}
	return nil
}

// done reports that no file is left that has content.
func (l *fileList) done() bool { return l.dir > l.dirs.len() }

// take reads the payload of a DATA block from src and holds it to the file it must be for.
func (l *fileList) take(src io.Reader, payload int64) error {
	var h [dataHeader]byte
	if payload < dataHeader {
		return malformed("a data block is shorter than its header")
	}
	if _, err := io.ReadFull(src, h[:]); err != nil {
		return shortRead(err, "a block overruns the file")
	}
	dir, file := binary.LittleEndian.Uint32(h[:4]), binary.LittleEndian.Uint32(h[4:])
	if l.done() || int64(dir) != int64(l.dir) || int64(file) != int64(l.file) {
		return malformed("a data block is not that of the next file the package lists")
	}
	if payload-dataHeader != l.size {
		return malformed(fmt.Sprintf("the data of its file %s are %d bytes, its file list names %d", l.name(), payload-dataHeader, l.size))
	}
	sum := hashOf(len(l.hash))
	if sum == nil {
		return malformed(fmt.Sprintf("its file list names no SHA-1, SHA-256 or SHA-512 for its file %s", l.name()))
	}
	if _, err := io.CopyN(sum, src, l.size); err != nil {
		return shortRead(err, "a block overruns the file")
	}
	if !bytes.Equal(sum.Sum(nil), l.hash) {
		return malformed(fmt.Sprintf("the data of its file %s do not have the hash its file list names", l.name()))
	}
	return l.next()
}

// whole refuses a package that ended before every file with content had its DATA block; a file that is no package has no list.
func (l *fileList) whole() error {
	if l == nil || l.done() {
		return nil
	}
	return malformed(fmt.Sprintf("it holds no data of its file %s", l.name()))
}

// name is the path of the file the next DATA block is for, quoted and cut.
func (l *fileList) name() string {
	blob := func(list slotList, at, field int) string {
		obj, err := l.d.list(list.at(at), "object")
		if err != nil {
			return ""
		}
		start, end, err := l.d.span(obj.at(field))
		if err != nil {
			return ""
		}
		return string(l.d.p[start:min(end, start+256)])
	}
	name := blob(l.files, l.file, fileName)
	if dir := blob(l.dirs, l.dir, dirName); dir != "" {
		name = dir + "/" + name
	}
	return fmt.Sprintf("%.256q", name)
}

// hashOf is the hash whose sums are n bytes long, by which a file list names its kind; nil for none of these.
func hashOf(n int) hash.Hash {
	switch n {
	case sha1.Size:
		return sha1.New() //nolint:gosec // G401: as at the import
	case sha256.Size:
		return sha256.New()
	case sha512.Size:
		return sha512.New()
	}
	return nil
}
