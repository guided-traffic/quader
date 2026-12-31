// Package chartarchive holds what the two formats that hold Helm charts read of a chart (architecture.md Q-ARCH-1195, Q-ARCH-1210),
// in three readers:
//
//	Read (chartarchive.go)           the files at the root of the archive `helm package` writes: the README and values.yaml a
//	                                 chart's page shows (formats/oci.md R-OCI-042), the Chart.yaml and requirements.yaml the Helm
//	                                 format validates (formats/helm.md R-HELM-005)
//	ImagesOf (images.go)             the image list of the annotation artifacthub.io/images (R-HELM-022)
//	ParseProvenance (provenance.go)  the chart's provenance file, the `.prov` (R-HELM-023)
//
//	archive ─▶ untrusted.TarReader (R-ARCH-028) ─▶ the files at the chart's root
//	                                                 ├─ README, values.yaml: each cut at 64 KiB and marked
//	                                                 └─ Chart.yaml (≤ 128 KiB), requirements.yaml (≤ 64 KiB): above the bound the read is refused
//
// Nothing is unpacked to disk and a link entry is never followed (it is skipped; one that points out of the archive refuses the whole
// read). A file `helm package` wrote twice with equal content is one file, and one whose copies differ refuses the read (Q-HELM-46). A
// caller asks for the members it needs; one that asks for Chart.yaml or requirements.yaml gets the walk Helm's loader agrees
// with (strict below). It is a leaf that knows no format: it reads no rows, names no route and writes nothing. It imports the standard
// library, internal/formats/untrusted, the OpenPGP leaf and the YAML module.
package chartarchive

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Member is a file at the chart's root a caller asks for; the members combine.
type Member uint8

// The members.
const (
	// Readme is the chart's README: README.md first, then README.markdown or README.txt, then README.
	Readme Member = 1 << iota
	// Values is the chart's values.yaml.
	Values
	// ChartYAML is the chart's Chart.yaml.
	ChartYAML
	// Requirements is the chart's requirements.yaml. Helm's loader reads it over Chart.yaml whatever the chart's apiVersion (with a
	// warning for v2), so it is returned whenever the archive holds one.
	Requirements
)

// The files of ChartYAML and Requirements.
const (
	chartFile        = "Chart.yaml"
	requirementsFile = "requirements.yaml"
)

// The bounds of the walk.
const (
	// MaxFileBytes bounds the README and values.yaml each: the rest is cut, as an npm or NuGet README is (64 KiB).
	MaxFileBytes = 64 << 10
	// MaxChartYAML and MaxRequirementsYAML bound the two texts the Helm format reads (R-HELM-005): a larger one refuses the read.
	MaxChartYAML        = 128 << 10
	MaxRequirementsYAML = 64 << 10
	// maxEntries and maxDeclared bound the archive the walk passes: a chart is a few hundred files of a few MiB.
	maxEntries  = 10_000
	maxDeclared = 256 << 20
)

// Files are the members read. A text the caller did not ask for, or the archive does not hold, is empty; ChartYAML and
// RequirementsYAML are nil then and never nil when read, even for an empty file.
type Files struct {
	Readme     string
	ReadmeName string
	ReadmeCut  bool
	Values     string
	ValuesCut  bool
	HasValues  bool
	// ChartYAML and RequirementsYAML are the files' bytes, a UTF-8 byte order mark removed as Helm's archive reader removes it.
	ChartYAML        []byte
	RequirementsYAML []byte
	// Err says why the archive was not read to its end, with what was found before it: the untrusted reader's error,
	// untrusted.IsTooLarge for a bound crossed (a Chart.yaml above its bound among them) and untrusted.IsRefused for a structure refused.
	Err error
}

// reserved are the two files the Helm format reads a chart from; the strict walk admits one spelling of each (Q-ARCH-1586), and helmName
// one top directory.
var reserved = untrusted.Reserve("*/"+chartFile, "*/"+requirementsFile)

// Read reads the members want names at the root of the chart archive in r. A file below the root (a subchart's charts/<dep>/README.md,
// a templates/README.md) is not the chart's.
func Read(ctx context.Context, r io.Reader, want Member) Files {
	w := walk{want: want, strict: want&(ChartYAML|Requirements) != 0}
	lim := untrusted.DefaultLimits().Tighten(untrusted.Limits{Entries: maxEntries, StreamBytes: maxDeclared, UncompressedBytes: readBound(want)})
	opts := []untrusted.TarOption{untrusted.ContainedSymlinks(), untrusted.EqualCopies()}
	if w.strict {
		opts = append(opts, untrusted.ReservedNames(reserved))
	}
	tr := untrusted.NewTarGz(ctx, r, lim, opts...)
	defer tr.Close()
	for !w.done() {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil {
			err = w.entry(tr, e)
		}
		if err != nil {
			w.out.Err = err
			break
		}
	}
	return w.out
}

// readBound is what the walk reads into memory in total: four cut files (three README spellings and the values), and the two texts
// at their bounds where they are asked for.
func readBound(want Member) int64 {
	n := int64(4 * MaxFileBytes)
	if want&ChartYAML != 0 {
		n += MaxChartYAML
	}
	if want&Requirements != 0 {
		n += MaxRequirementsYAML
	}
	return n
}

// walk is one pass over an archive.
//
// strict is the walk of a caller that indexes what it reads: every entry but a directory must be a name Helm's loader
// (pkg/chart/loader/archive) reads as the walk does, one top directory dropped and a clean rest, so that no file Helm would load
// (a second Chart.yaml under another top directory, a requirements.yaml spelled web/./requirements.yaml) is passed over; no other
// spelling of the two is admitted; and the walk goes to the archive's end, since Helm reads every entry.
type walk struct {
	want   Member
	strict bool
	root   string
	rank   int
	out    Files
}

func (w *walk) done() bool {
	return !w.strict && (w.want&Readme == 0 || w.rank == 3) && (w.want&Values == 0 || w.out.HasValues)
}

// entry reads e when it is a member asked for at the chart's root.
func (w *walk) entry(tr *untrusted.TarReader, e untrusted.Entry) error {
	name := e.Name
	if w.strict && !e.Dir {
		if err := w.helmName(name); err != nil {
			return err
		}
	} else {
		name = strings.TrimPrefix(name, "./")
	}
	dir, base, ok := strings.Cut(name, "/")
	if !ok || e.Dir || e.Link || base == "" || strings.Contains(base, "/") {
		return nil
	}
	// Every file of a chart is below one directory, the chart's name; a second top directory is no root of it.
	if w.root == "" {
		w.root = dir
	} else if dir != w.root {
		return nil
	}
	switch {
	case base == chartFile && w.want&ChartYAML != 0:
		data, err := tr.ReadEntry(MaxChartYAML)
		w.out.ChartYAML = withoutBOM(data)
		return err
	case base == requirementsFile && w.want&Requirements != 0:
		data, err := tr.ReadEntry(MaxRequirementsYAML)
		w.out.RequirementsYAML = withoutBOM(data)
		return err
	case base == "values.yaml" && w.want&Values != 0 && !w.out.HasValues:
		text, cut, err := readCapped(tr)
		w.out.Values, w.out.ValuesCut, w.out.HasValues = text, cut, err == nil
		return err
	case w.want&Readme != 0 && readmeRank(base) > w.rank:
		text, cut, err := readCapped(tr)
		if err == nil {
			w.out.Readme, w.out.ReadmeName, w.out.ReadmeCut, w.rank = text, base, cut, readmeRank(base)
		}
		return err
	}
	return nil
}

// helmName refuses a name the strict walk and Helm's loader would read differently: Helm drops the first segment, whatever it is,
// cleans the rest and refuses an absolute or a parent path; a backslash is a separator to it.
func (w *walk) helmName(name string) error {
	top, rest, ok := strings.Cut(name, "/")
	switch {
	case !ok || rest == "" || strings.ContainsRune(name, '\\') || rest != path.Clean(rest) || path.IsAbs(rest) || strings.HasPrefix(rest, ".."):
		return untrusted.Refused(fmt.Sprintf("entry %.200q is no clean path below the chart's directory", name))
	case w.root == "":
		w.root = top
	case top != w.root:
		return untrusted.Refused(fmt.Sprintf("entry %.200q is below a second top directory beside %.200q", name, w.root))
	}
	return nil
}

// readmeRank orders the names of a README at the chart's root as Helm's `helm show readme` finds them: README.md first, then the other
// spellings; 0 is no README.
func readmeRank(base string) int {
	switch strings.ToLower(base) {
	case "readme.md":
		return 3
	case "readme.markdown", "readme.txt":
		return 2
	case "readme":
		return 1
	}
	return 0
}

// readCapped reads the current entry up to MaxFileBytes; cut says there was more. A NUL, which no text holds, ends the text there.
func readCapped(tr *untrusted.TarReader) (string, bool, error) {
	data, err := io.ReadAll(io.LimitReader(tr, MaxFileBytes+1))
	if err != nil {
		return "", false, err
	}
	cut := len(data) > MaxFileBytes
	if cut {
		data = data[:MaxFileBytes]
	}
	text := strings.ToValidUTF8(string(data), "�")
	if i := strings.IndexByte(text, 0); i >= 0 {
		text, cut = text[:i], true
	}
	return text, cut, nil
}

// utf8BOM is the byte order mark Helm's archive reader removes from every file.
const utf8BOM = "\xEF\xBB\xBF"

// withoutBOM removes a leading byte order mark; nil stays nil, so that an unread member stays absent.
func withoutBOM(data []byte) []byte {
	if data == nil {
		return nil
	}
	return bytes.TrimPrefix(data, []byte(utf8BOM))
}
