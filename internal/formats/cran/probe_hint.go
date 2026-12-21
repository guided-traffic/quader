package cran

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // G501: CRAN's index names a file by its MD5 sum, which the test holds the file to as R does
	"crypto/sha256"
	"errors"
	"hash"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The connection test of a remote (R-CRAN-019, Q-CRAN-24, Q-CRAN-76): the test asks the source index, src/contrib/PACKAGES.gz, and
// src/contrib/PACKAGES where that answers 404 (the probe path and its fallback, as the remote reads them, Q-CRAN-18). The stage Format
// reads at most 64 KiB of the answer for the hint; the format's own stages then read the whole index and one package file:
//
//	Format  a web page with 2xx, 404 or 410            ─▶ HintWebPage
//	        404 or 410 of both index files             ─▶ HintNoIndex
//	index   the whole index (≤ 64 MiB, as the remote)  ─▶ its entries counted, the first named; not an index R reads ─▶ ReasonIndexUnreadable
//	file    the first entry's file, GET through the     ─▶ the host a redirect serves it from named; 404 or 410 ─▶ ReasonFileAbsent;
//	        test's client, hashed as it streams            other bytes than its SHA256, else its MD5sum, names ─▶ ReasonFileMismatch;
//	        (≤ 64 MiB)                                     a larger file passes, its sum not checked
//
// A refusal is the stage Credential's. A hint and a stage's code fail the stage, and the screen says them in its language by the code
// (connection-test-words.ts).
const (
	HintWebPage = "cran_web_page"
	HintNoIndex = "cran_no_index"
)

// The codes of the format's own stages.
const (
	ReasonIndexUnreadable = "cran_index_unreadable"
	ReasonFileAbsent      = "cran_file_absent"
	ReasonFileMismatch    = "cran_file_mismatch"
)

// The format's own stages of the test.
const (
	StageIndex = "index"
	StageFile  = "file"
)

// The facts of the format's own stages.
const (
	factPackages       = "packages"
	factFirstPackage   = "firstPackage"
	factLeftOut        = "leftOut"
	factFileHost       = "fileHost"
	factSize           = "size"
	factCheckedAgainst = "checkedAgainst"
	factPackageFile    = "packageFile"

	// valueNotChecked is checkedAgainst of a file larger than the stage reads.
	valueNotChecked = "not_checked"
)

var (
	_ formats.ProbeHinter = remoteAdapter{}
	_ formats.ProbeStager = remoteAdapter{}
)

// ProbeHint reads the answer to the upstream test's probe of a CRAN remote: the source index, or PACKAGES after a 404 of PACKAGES.gz.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	success := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	root := rootOf(a.Address)
	switch {
	case (success || absent) && a.WebPage():
		return formats.ProbeHint{Code: HintWebPage, Message: a.Address + " answered with a web page, not as an R package repository. " +
			"Use the address R takes in repos, the one with src/contrib below it, such as https://cloud.r-project.org/."}, true
	case absent:
		return formats.ProbeHint{Code: HintNoIndex, Message: root + " has no " + dirSources + "/" + FilePackagesGz + " or " + dirSources +
			"/" + FilePackages + ". Use the repository's root, the address R takes in repos, not a directory below it."}, true
	}
	return formats.ProbeHint{}, false
}

// rootOf is the address a probe's address of the source index was asked below: the repository's root.
func rootOf(address string) string {
	for _, f := range []string{FilePackagesGz, FilePackages} {
		if root, ok := strings.CutSuffix(address, dirSources+"/"+f); ok {
			return root
		}
	}
	return address
}

// ProbeStages implements [formats.ProbeStager]: the index, then one package file.
func (remoteAdapter) ProbeStages() []string { return []string{StageIndex, StageFile} }

// ProbeStageBytes implements [formats.ProbeStager]: the index as the remote reads it.
func (remoteAdapter) ProbeStageBytes() int64 { return MaxDocumentBytes }

// probeFileBytes bounds what the stage file reads of a file: a larger one is served, and its sum is left to the remote's fetch, which
// holds every file to it (R-CRAN-017). A Bioconductor experiment package may be gigabytes.
const probeFileBytes = 64 << 20

// probeFileBound names the bound of probeFileBytes in its refusal's mark.
const probeFileBound = "bytes of the tested file"

// errProbeFileBound is the stage file's end of a read past probeFileBytes.
var errProbeFileBound = errors.New("the file is larger than the test reads")

// probeFile is the file the stage index hands the stage file: the first entry's, below the root, with its sums.
type probeFile struct {
	rel         string
	sha256, md5 []byte
}

// ProbeStage implements [formats.ProbeStager].
func (remoteAdapter) ProbeStage(ctx context.Context, name string, r formats.ProbeRun) formats.ProbeVerdict {
	switch name {
	case StageIndex:
		return probeIndex(ctx, r.Answer)
	case StageFile:
		f, _ := r.Carry.(*probeFile)
		return probePackageFile(ctx, r, f)
	}
	return formats.ProbeVerdict{Code: ReasonIndexUnreadable, Message: "The CRAN format has no stage " + name + "."}
}

// probeIndex reads the whole source index as the remote reads it (R-CRAN-015): its entries counted, the first named and its file
// carried to the stage file.
func probeIndex(ctx context.Context, a formats.ProbeAnswer) formats.ProbeVerdict {
	gz := strings.HasSuffix(a.Address, ".gz")
	release, err := workmem.Charge(ctx, readIndexCost(int64(len(a.Body)), gz))
	if err != nil {
		return formats.ProbeVerdict{Code: ReasonIndexUnreadable, Message: "The index of " + a.Address + " is not read now: " + err.Error()}
	}
	defer release()
	x, err := readUpstreamIndex(ctx, bytes.NewReader(a.Body), gz, contribDir{kind: dirSource})
	if err != nil {
		detail := "it is not an index R reads"
		if e, ok := errs.As(err); ok && e.Detail != "" {
			detail = strings.TrimSuffix(e.Detail, ".")
		}
		return formats.ProbeVerdict{Code: ReasonIndexUnreadable, Message: a.Address + " is not the index a CRAN remote reads: " + detail + "."}
	}
	facts := []formats.ProbeFact{{Name: factPackages, Value: strconv.Itoa(len(x.entries))}}
	if n := x.dropped + x.unread; n > 0 {
		facts = append(facts, formats.ProbeFact{Name: factLeftOut, Value: strconv.Itoa(n)})
	}
	v := formats.ProbeVerdict{Facts: facts}
	for _, e := range x.entries {
		if e.file != "" {
			v.Facts = append(v.Facts, formats.ProbeFact{Name: factFirstPackage, Value: e.name + " " + e.version})
			v.Carry = &probeFile{rel: e.rel, sha256: e.sha256, md5: e.md5}
			break
		}
	}
	return v
}

// probePackageFile fetches the file of the first entry through the test's client and holds it to its entry's SHA256, else its MD5sum,
// as the remote holds every file (R-CRAN-017, Q-CRAN-20); it names the host a redirect serves it from. An index without an entry has no
// file to fetch: the stage passes and says so.
func probePackageFile(ctx context.Context, r formats.ProbeRun, f *probeFile) formats.ProbeVerdict {
	if f == nil {
		return formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factPackageFile, Value: "none"}}}
	}
	var h hash.Hash
	kind := "none"
	switch {
	case f.sha256 != nil:
		h, kind = sha256.New(), fieldSHA256
	case f.md5 != nil:
		h, kind = md5.New(), fieldMD5 //nolint:gosec // see the import
	}
	body := &countingHash{h: h, max: probeFileBytes}
	a, err := r.Fetch(ctx, f.rel, body)
	facts := []formats.ProbeFact{{Name: factPackageFile, Value: f.rel}}
	if host := servedFrom(a); host != "" {
		facts = append(facts, formats.ProbeFact{Name: factFileHost, Value: host})
	}
	if errors.Is(err, errProbeFileBound) {
		// Quader's own bound on the file the test reads (countingHash's refusal carries errs.WithBound, R-CUR-034); the stage passes:
		// the file is served, its sum is the remote fetch's to hold.
		return formats.ProbeVerdict{Facts: append(facts, formats.ProbeFact{Name: factSize, Value: "> " + strconv.Itoa(probeFileBytes)},
			formats.ProbeFact{Name: factCheckedAgainst, Value: valueNotChecked})}
	}
	if err != nil {
		return formats.ProbeVerdict{Facts: facts, Err: err}
	}
	switch {
	case a.Status == http.StatusNotFound || a.Status == http.StatusGone:
		return formats.ProbeVerdict{Facts: facts, Code: ReasonFileAbsent, Message: a.Address + " answered " + strconv.Itoa(a.Status) +
			": the index lists a file the repository does not serve, so every install of it fails."}
	case a.Status < http.StatusOK || a.Status >= http.StatusMultipleChoices:
		return formats.ProbeVerdict{Facts: facts, Code: ReasonFileAbsent, Message: a.Address + " answered " + strconv.Itoa(a.Status) +
			" for a file the index lists."}
	}
	facts = append(facts, formats.ProbeFact{Name: factSize, Value: strconv.FormatInt(body.n, 10)},
		formats.ProbeFact{Name: factCheckedAgainst, Value: kind})
	want := f.sha256
	if want == nil {
		want = f.md5
	}
	if h != nil && !bytes.Equal(h.Sum(nil), want) {
		return formats.ProbeVerdict{Facts: facts, Code: ReasonFileMismatch, Message: a.Address + " is not the file the index names: its " +
			kind + " differs, so the remote refuses it (R-CRAN-017)."}
	}
	return formats.ProbeVerdict{Facts: facts}
}

// servedFrom is the host a redirect served the answer from, "" where it came from the host asked.
func servedFrom(a formats.ProbeAnswer) string {
	if a.Reached == "" {
		return ""
	}
	asked, err1 := url.Parse(a.Address)
	reached, err2 := url.Parse(a.Reached)
	if err1 != nil || err2 != nil || strings.EqualFold(asked.Host, reached.Host) {
		return ""
	}
	return strings.ToLower(reached.Hostname())
}

// countingHash counts the bytes written to it and hashes them where it has a hash; past max bytes it ends the read with Quader's
// refusal, marked with the bound (errs.WithBound) and caused by errProbeFileBound.
type countingHash struct {
	h   hash.Hash
	n   int64
	max int64
}

func (c *countingHash) Write(b []byte) (int, error) {
	c.n += int64(len(b))
	if c.max > 0 && c.n > c.max {
		return 0, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The file is larger than "+strconv.FormatInt(c.max, 10)+
			" bytes, the most the connection test reads.", errs.WithBound(probeFileBound, c.max, c.n), errs.WithCause(errProbeFileBound))
	}
	if c.h != nil {
		return c.h.Write(b)
	}
	return len(b), nil
}
