package apk

import (
	"bytes"
	"context"
	"crypto"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The merge of a virtual repository's directory (formats/alpine.md R-APK-018, R-APK-019, Q-APK-9, Q-APK-46): the members' index files of
// one directory, in the resolution order, become the virtual repository's files of the same names, signed with its own key. It reads no
// package file and asks nothing: virtual.go hands it the members' parsed files and what each lets in.
//
//	members' files ─▶ winners: per name and version the first member that lists it in any file of the family, among the entries it lets in
//	               ─▶ per file: the winners' entries of that file; Packages.adb only those of the first holder's pkgname-spec,
//	                  APKINDEX.tar.gz only those whose lines Quader writes; a Packages.adb larger than its format holds is refused alone
//	               ─▶ one holder whose every entry reads and won: its file signed again byte for byte; else written anew, the virtual's description

// indexFrame is an index file opened, a v2 APKINDEX.tar.gz or an ADB index: its signatures and what they cover are read, none of its
// entries is. An upstream's is verified (verify) before it is decoded (Q-APK-81).
type indexFrame struct {
	v2 *apkindex.Frame
	v3 *adb.Frame
}

// indexFile is an index file whose entries are decoded.
type indexFile struct {
	v2 *apkindex.Index
	v3 *adb.Index
}

// openIndex opens an upstream's index file within lim; v3 says that it is an ADB index. The memory it holds beside doc is charged with
// charge, nil for nobody. A file whose frame does not read is 502 upstream_error with the reader's reason (Q-APK-42).
func openIndex(doc []byte, v3 bool, lim untrusted.Limits, charge func(int64) error) (*indexFrame, error) {
	f, err := readFrame(doc, v3, lim, charge)
	if err != nil {
		return nil, unreadableIndex(err)
	}
	return f, nil
}

// readFrame is the one reader of an index file's frame; whose failure a file is that does not read, its callers say.
func readFrame(doc []byte, v3 bool, lim untrusted.Limits, charge func(int64) error) (f *indexFrame, err error) {
	f = &indexFrame{}
	if v3 {
		f.v3, err = adb.OpenIndex(bytes.NewReader(doc), lim, charge)
	} else {
		f.v2, err = apkindex.Open(doc, lim)
	}
	return f, err
}

// readOwn opens and decodes an index file Quader built for a local repository, as openIndex and decode do an upstream's, within the
// same sizes, which the uploads into the directory are held to (R-APK-009). Its signatures are not verified, since Quader wrote it. A file that does not read is Quader's failure (ownUnreadable).
func readOwn(doc []byte, v3 bool, charge func(int64) error) (*indexFile, error) {
	if len(doc) > MaxDocumentBytes {
		return nil, ownUnreadable(untrusted.TooLarge(fmt.Sprintf("the file is larger than %d bytes", MaxDocumentBytes)))
	}
	f, err := readFrame(doc, v3, indexLimits, charge)
	if err != nil {
		return nil, ownUnreadable(err)
	}
	out, err := f.entriesWith(charge)
	if err != nil {
		return nil, ownUnreadable(err)
	}
	if s := out.skipped(); s.Count > 0 { // Quader wrote every entry: one it does not read back is no upstream's to leave out
		return nil, ownUnreadable(s.First)
	}
	return out, nil
}

// ownUnreadable is the 500 of an index Quader built and does not read back: no upstream has a part in it. The refusals that say nothing
// about the index stay as they are (saysNothing).
func ownUnreadable(err error) error {
	if saysNothing(err) {
		return err
	}
	return errs.E(errs.Internal, errs.CodeInternal, "An index Quader built for a local apk repository cannot be read back. The fault is Quader's, "+
		"not an upstream's and not the request's. A reindex of the local repository builds its indexes again; if it stays, tell an administrator.",
		errs.WithShownDetail(), errs.WithCause(err))
}

// decode decodes the entries of an upstream's index, which build at most apkfile.MaxDecodedBytes, charged with charge as openIndex charges.
// An entry that does not read is left out (Q-APK-8170); an index of which none reads is 502 upstream_error, and so is a v3 index whose
// pkgname-spec sends apk elsewhere (checkPkgnameSpec): no index is stored, merged or signed without passing here.
func (f *indexFrame) decode(charge func(int64) error) (*indexFile, error) {
	out, err := f.entriesWith(charge)
	if err != nil {
		return nil, unreadableIndex(err)
	}
	if out.v3 != nil {
		if err := checkPkgnameSpec(out.v3.PkgnameSpec); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (f *indexFrame) entriesWith(charge func(int64) error) (*indexFile, error) {
	out := &indexFile{}
	b := apkfile.NewBudget(apkfile.MaxDecodedBytes, charge)
	var err error
	if f.v3 != nil {
		out.v3, err = f.v3.Decode(b)
	} else {
		out.v2, err = f.v2.Decode(b)
	}
	return out, err
}

// entries are the packages the file lists, in its order.
func (f *indexFile) entries() []apkfile.Info {
	if f.v3 != nil {
		return f.v3.Packages
	}
	return f.v2.Packages
}

// skipped counts the entries of the file that do not read, which entries leaves out.
func (f *indexFile) skipped() apkfile.Skipped {
	if f.v3 != nil {
		return f.v3.Skipped
	}
	return f.v2.Skipped
}

// mergePart is one member's part of a directory's merge.
type mergePart struct {
	// files are the member's files of the family, by the family's order; nil for a file it does not have.
	files []*indexFile
	// keep reports whether an entry of the member takes part: the claims, pin rules and patterns, the remote's delivery rules, and for
	// a caller who may not fill a remote what it stored (R-APK-019, R-AUTHZ-008). nil keeps every entry.
	keep func(e apkfile.Info) bool
}

// merged is a directory's merge: the virtual repository's file per name of the family (nil where no member has one), and per name and
// version the part whose package a client fetches.
type merged struct {
	files   [][]byte
	winners map[string]int
	// tooLarge marks the files of the family that would list more than their format holds: such a file is nil and refused by name
	// (mergeTooLarge), while the others and the packages are served (Q-APK-4661).
	tooLarge []bool
	// dropped counts the entries a file leaves out: of an ADB index for a pkgname-spec other than the first holder's, of a v2 index for a
	// line longer than MaxLineBytes, of either one that does not read.
	dropped int
}

// maxMergedV3 is what a merged ADB index holds at most; a test lowers it.
var maxMergedV3 = adb.MaxIndexBytes

// mergeTooLarge is the 409 of the index file of the directory dir that would list more than its format holds.
func mergeTooLarge(dir, file string) error {
	return errs.E(errs.Conflict, errs.CodeAPKDirectoryFull, fmt.Sprintf(
		"The index %s of the directory %s is not served: the packages of all members together would take more than the %d bytes one such file "+
			"holds. The limit is the file format's; no setting raises it. The packages stay served, and so does the directory's "+IndexV2+
			" where it has one. Delete packages the members no longer need, or take a member out of the virtual repository.", file, dir, maxMergedV3),
		errs.WithExtension("directory", dir), errs.WithExtension("list", dirindex.ListV3), errs.WithExtension("limit", int64(maxMergedV3)))
}

// entryKey is a name and version as the winners hold them.
func entryKey(name, version string) string { return name + "\x00" + version }

// mapEntryBytes is what a map takes of an entry whose key and value are at most 24 bytes, its growth included; keyBytes what the text of
// an entryKey takes beside it, the allocator's rounding included.
const mapEntryBytes = 64

func keyBytes(name, version string) int64 { return int64(len(name)+1+len(version)) + 16 }

// mergeDirectory merges the parts' files of the directory dir: family names the files, v2's APKINDEX.tar.gz first when it is one of them
// (indexFamily). description is the virtual repository's (R-APK-007), signers its keys, the primary first. What the merge builds is charged
// to the request of ctx before it is built, a file's copies until the file is written; what it returns, the files and the winners, is
// charged with stays, nil for nobody, which the caller gives back when it is done with them (Q-APK-45341).
func mergeDirectory(ctx context.Context, description, dir string, family []string, parts []mergePart, signers []dirindex.Signer,
	stays func(int64) error,
) (merged, error) {
	work := workmem.NewMeter(ctx, workStep)
	defer work.Release()
	var keys int64 // of the winners' texts
	out := merged{files: make([][]byte, len(family)), winners: map[string]int{}, tooLarge: make([]bool, len(family))}
	kept := make([]map[*apkfile.Info]bool, len(parts))
	for i, p := range parts {
		kept[i] = map[*apkfile.Info]bool{}
		for _, f := range p.files {
			if f == nil {
				continue
			}
			es := f.entries()
			for k := range es {
				e := &es[k]
				if p.keep != nil && !p.keep(*e) {
					continue
				}
				if err := work.Add(mapEntryBytes); err != nil {
					return merged{}, err
				}
				kept[i][e] = true
				if _, won := out.winners[entryKey(e.Name, e.Version)]; !won {
					n := keyBytes(e.Name, e.Version)
					if err := apkfile.Charge(stays, mapEntryBytes+n); err != nil {
						return merged{}, err
					}
					keys += n
					out.winners[entryKey(e.Name, e.Version)] = i
				}
			}
		}
	}
	for j, name := range family {
		w := fileMerge{description: description, dir: dir, v3: name != IndexV2, j: j, parts: parts, kept: kept, winners: out.winners, keys: keys}
		body, dropped, err := w.write(ctx, signers, stays)
		if errors.Is(err, adb.ErrTooLarge) {
			out.tooLarge[j] = true
			continue
		}
		if err != nil {
			return merged{}, err
		}
		out.files[j], out.dropped = body, out.dropped+dropped
	}
	return out, nil
}

// fileMerge is the merge of one file of the family.
type fileMerge struct {
	description, dir string
	v3               bool
	j                int // the file's place in the family
	parts            []mergePart
	kept             []map[*apkfile.Info]bool
	winners          map[string]int
	keys             int64 // what the texts of the winners' keys take
}

// most is the most entries the file can list: no more than its holders' files do, and each winner once.
func (m *fileMerge) most() int {
	n := 0
	for _, p := range m.parts {
		if m.j < len(p.files) && p.files[m.j] != nil {
			n += len(p.files[m.j].entries())
		}
	}
	return min(n, len(m.winners))
}

// write writes the virtual repository's file: nil when no part has it. The file is charged with stays, what is built for it to the request
// of ctx until it is written.
func (m *fileMerge) write(ctx context.Context, signers []dirindex.Signer, stays func(int64) error) ([]byte, int, error) {
	work := workmem.NewMeter(ctx, workStep)
	defer work.Release()
	description, dir, v3, j, parts, kept, winners := m.description, m.dir, m.v3, m.j, m.parts, m.kept, m.winners
	most := m.most()
	if err := work.Add(int64(most)*(apkfile.InfoSize+mapEntryBytes) + m.keys); err != nil {
		return nil, 0, err
	}
	var (
		holders []int
		list    = make([]apkfile.Info, 0, most)
		spec    string
		dropped int
		whole   = true // every entry of the one holder is listed
	)
	seen := make(map[string]bool, most)
	for i, p := range parts {
		if j >= len(p.files) || p.files[j] == nil {
			continue
		}
		f := p.files[j]
		if len(holders) == 0 && v3 {
			spec = f.v3.PkgnameSpec
		}
		holders = append(holders, i)
		if !v3 && f.v2.LongLines { // a list is written on several lines, another long line is left out below
			whole = false
		}
		if n := f.skipped().Count; n > 0 { // the virtual repository's key signs no entry Quader did not read (Q-APK-8170)
			dropped += n
			whole = false
		}
		es := f.entries()
		for k := range es {
			e := &es[k]
			key := entryKey(e.Name, e.Version)
			switch {
			case !kept[i][e] || winners[key] != i || seen[key]:
				whole = false
			case v3 && f.v3.PkgnameSpec != spec:
				// apk fetches every entry of the file by the one pkgname-spec: an entry another member places elsewhere would send it to a
				// path that holds no such package (R-APK-018).
				dropped++
				whole = false
			case !v3 && f.v2.LongLines && hasLongLine(e):
				dropped++ // apk would not read the file past the line: the other members' packages stay installable (Q-APK-4660)
			default:
				seen[key] = true
				list = append(list, *e)
			}
		}
	}
	if len(holders) == 0 {
		return nil, 0, nil
	}
	buf := apkfile.NewBuffer(stays)
	var err error
	switch one := parts[holders[0]].files[j]; {
	case len(holders) == 1 && whole && v3:
		err = one.v3.Resign(buf, v3Signers(signers))
	case len(holders) == 1 && whole:
		err = one.v2.Resign(buf, v2Signers(signers))
	case v3:
		err = adb.WriteIndex(buf, adb.IndexDoc{Description: description, PkgnameSpec: spec, Packages: list, MaxBytes: maxMergedV3, Charge: work.Add}, v3Signers(signers))
	default:
		err = apkindex.Write(buf, description, dirindex.Arch(dir), list, v2Signers(signers), work.Add)
	}
	if err != nil {
		if saysNothing(err) {
			return nil, 0, err
		}
		return nil, 0, errs.E(errs.Internal, errs.CodeInternal, "The merged index of "+dir+" cannot be written.", errs.WithCause(err))
	}
	return buf.Bytes(), dropped, nil
}

// hasLongLine reports whether the v2 entry of e would have a line longer than Quader writes.
func hasLongLine(e *apkfile.Info) bool {
	_, _, ok := apkindex.LongLine(*e)
	return ok
}

func v2Signers(ss []dirindex.Signer) []apkindex.Signer {
	out := make([]apkindex.Signer, len(ss))
	for i, s := range ss {
		out[i] = apkindex.Signer{KeyName: s.KeyName, Key: s.Key}
	}
	return out
}

func v3Signers(ss []dirindex.Signer) []crypto.Signer {
	out := make([]crypto.Signer, len(ss))
	for i, s := range ss {
		out[i] = s.Key
	}
	return out
}

// indexFamily is the index files of a directory one merge decides together, for the index file asked (Q-APK-46): APKINDEX.tar.gz and
// Packages.adb, which list the packages of one directory, so that a package file is one member's whichever of the two a client read;
// any other ADB index (OpenWrt's packages.adb) alone.
func indexFamily(file string) []string {
	if file == IndexV2 || file == IndexV3 {
		return []string{IndexV2, IndexV3}
	}
	return []string{file}
}
