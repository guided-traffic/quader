package rpm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
)

// The connection test's own stage of an RPM remote, after the stage Signature (R-RPM-018, Q-RPM-99680): a remote refuses a primary that
// names another server for its packages (Q-RPM-212), so the test reads the one repomd.xml names, as the remote's fetch examines it, and
// holds nothing of it.
//
//	repomd.xml names no primary Quader reads (the SQLite form alone) ─▶ passed, checkedAgainst no_list_read
//	GET <root>/repodata/<primary> ─▶ scanned while it arrives
//	    past probeListBytes, or still arriving as its time ends     ─▶ passed, checkedAgainst not_checked
//	    names another server                                        ─▶ rpm_package_list_elsewhere, the address
//	    another answer than 2xx, or a file a remote refuses         ─▶ rpm_package_list_unreadable

// StagePackageList is the format's own stage of the test.
const StagePackageList = "packageList"

// The codes of the stage.
const (
	probeListElsewhere  = "rpm_package_list_elsewhere"
	probeListUnreadable = "rpm_package_list_unreadable"
)

// The facts of the stage.
const (
	factSize           = "size"
	factCheckedAgainst = "checkedAgainst"

	valueNotChecked = "not_checked"  // checkedAgainst of a list larger than the stage reads
	valueNoListRead = "no_list_read" // checkedAgainst of a repomd.xml that names no primary in a form Quader reads
)

// probeListBytes bounds what the stage reads of a primary as it is served, the bound of a package file in a CRAN remote's test.
const probeListBytes = 64 << 20

var (
	errProbeListBound = errors.New("rpm: the package list is larger than the test reads")
	// errProbeListDone ends the fetch of a list the scan is done with.
	errProbeListDone = errors.New("rpm: the scan of the package list is done")
)

var _ formats.ProbeStager = remoteAdapter{}

// ProbeStages implements [formats.ProbeStager].
func (remoteAdapter) ProbeStages() []string { return []string{StagePackageList} }

// ProbeStageBytes implements [formats.ProbeStager]: the repomd.xml the stage Signature read.
func (remoteAdapter) ProbeStageBytes() int64 { return probeRepoMDBytes }

// ProbeStage implements [formats.ProbeStager].
func (remoteAdapter) ProbeStage(ctx context.Context, _ string, r formats.ProbeRun) formats.ProbeVerdict {
	return probePackageList(ctx, r, probeListBytes)
}

// probePackageList reads the primary the probe's repomd.xml names, at most max bytes of it.
func probePackageList(ctx context.Context, r formats.ProbeRun, max int64) formats.ProbeVerdict {
	md, err := readRepoMD(r.Answer.Body)
	if err != nil {
		return formats.ProbeVerdict{Code: probeRepoMDUnreadable, Message: "GET " + r.Answer.Address + " answered a document that " + refusedFor(err)}
	}
	root, ok := probedRoot(r)
	if !ok {
		return formats.ProbeVerdict{Code: probeRepoMDUnreadable, Message: r.Answer.Address + " is no " + RepoMD + " below the upstream URL."}
	}
	lists := md.Lists(repodata.Primary)
	if len(lists) == 0 {
		return formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factCheckedAgainst, Value: valueNoListRead}}}
	}
	location := lists[0].Location
	a, n, scanned, err := scanList(ctx, r, root, location, md.Named(location), max)
	late := n > 0 && errors.Is(err, context.DeadlineExceeded) // the time of the request ended
	switch {
	case a.Status != 0 && (a.Status < http.StatusOK || a.Status >= http.StatusMultipleChoices):
		return formats.ProbeVerdict{Code: probeListUnreadable, Message: a.Address + " answered " + strconv.Itoa(a.Status) +
			" for the package list " + RepoMD + " names."}
	case late || errors.Is(err, errProbeListBound):
		return formats.ProbeVerdict{Facts: []formats.ProbeFact{
			{Name: factSize, Value: "> " + strconv.FormatInt(n, 10)}, {Name: factCheckedAgainst, Value: valueNotChecked},
		}}
	case err != nil:
		return formats.ProbeVerdict{Err: err}
	case scanned != nil:
		return listRefused(a, scanned)
	}
	return formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factSize, Value: strconv.FormatInt(n, 10)}}}
}

// listRefused is the verdict on a list the remote would not pass on (passedOn).
func listRefused(a formats.ProbeAnswer, err error) formats.ProbeVerdict {
	if e, ok := errs.As(err); ok && e.Kind == errs.Unavailable { // the memory guard's refusal says nothing of the list
		return formats.ProbeVerdict{Err: err}
	}
	code := probeListUnreadable
	if foreign := (*repodata.ForeignAddress)(nil); errors.As(err, &foreign) {
		code = probeListElsewhere
	}
	return formats.ProbeVerdict{Code: code, Message: a.Address + " " + refusedFor(err)}
}

// probedRoot is the folder of the repomd.xml the test asked, relative to the upstream URL and ending in "/"; "" where that is the root.
func probedRoot(r formats.ProbeRun) (string, bool) {
	up, err := url.Parse(r.Upstream)
	if err != nil {
		return "", false
	}
	base, err1 := url.Parse(observability.ScrubURLPath(up)) // as Answer.Address is written
	asked, err2 := url.Parse(r.Answer.Address)
	if err1 != nil || err2 != nil {
		return "", false
	}
	rel, below := strings.CutPrefix(asked.Path, strings.TrimSuffix(base.Path, "/")+"/")
	root, ok := strings.CutSuffix(rel, DirRepodata+"/"+RepoMD)
	return root, below && ok
}

// scanList fetches the list and scans it while it arrives, as checkAddresses does: n is the bytes that came, at most max; scanned is what
// the scan says of the list; err is the failure of the request or of the transfer, errProbeListBound among them.
func scanList(ctx context.Context, r formats.ProbeRun, root, location string, named repodata.Named, max int64) (a formats.ProbeAnswer, n int64, scanned, err error) {
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	panics.Go(observability.LoggerFrom(ctx), "the scan of an RPM upstream's package list", func() {
		scanned = repodata.CheckAddresses(ctx, untrusted.WithContext(ctx, pr), location, named, repodata.DefaultLimits().Bytes)
		if scanned == nil {
			_, _ = io.Copy(io.Discard, pr) //nolint:errcheck // what stands behind the list's last frame, so that the fetch ends as it would
		}
	}, func(panicked error) {
		_ = pr.CloseWithError(errProbeListDone)
		done <- panicked
	})
	body := &boundedList{w: pw, max: max}
	a, err = r.Fetch(ctx, root+location, body)
	_ = pw.CloseWithError(err)
	if panicked := <-done; panicked != nil {
		return a, body.n, nil, errs.Wrap(panicked, "rpm: the scan of a package list")
	}
	if errors.Is(err, errProbeListDone) {
		err = nil
	}
	return a, body.n, scanned, err
}

// boundedList passes a list on to w and ends the transfer past max bytes.
type boundedList struct {
	w      io.Writer
	n, max int64
}

func (b *boundedList) Write(p []byte) (int, error) {
	if b.n+int64(len(p)) > b.max {
		b.n = b.max
		return 0, errProbeListBound
	}
	b.n += int64(len(p))
	return b.w.Write(p)
}
