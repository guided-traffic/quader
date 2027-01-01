package deb

import (
	"context"
	"crypto/sha256"

	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// reasonUnreadable is the reason of a stored release whose signature verifies and whose text is no Release.
const reasonUnreadable = "unreadable"

// judgeInRelease judges a stored InRelease against the keys and settings the remote has now, as its fetch did against those of then
// (R-DEB-020), and returns the row that records it verified. A refusal has a reason, and is counted or logged here.
func (j *RemoteJobs) judgeInRelease(ctx context.Context, info repoInfo, dir string, body []byte, certs []openpgp.Certificate) (rec rows.ReleaseRecord, reason string) {
	rel, signer, err := release.Signed(body, certs, j.now())
	if reason := j.refused(ctx, info, dir, rel, err); reason != "" {
		return rows.ReleaseRecord{}, reason
	}
	return rel.Record(info.ID, dir, rows.DocInRelease, sha256.Sum256(body), signer, info.upstream()), ""
}

// judgePair is judgeInRelease of a stored Release and its Release.gpg.
func (j *RemoteJobs) judgePair(ctx context.Context, info repoInfo, dir string, doc, sig []byte, certs []openpgp.Certificate) (rec rows.ReleaseRecord, reason string) {
	var rel *release.Release
	signer, err := openpgp.VerifyDetached(doc, sig, certs, j.now(), openpgp.Limits{})
	if err == nil {
		rel, err = release.Parse(doc)
	}
	if reason := j.refused(ctx, info, dir, rel, err); reason != "" {
		return rows.ReleaseRecord{}, reason
	}
	return rel.Record(info.ID, dir, rows.DocRelease, sha256.Sum256(doc), signer, info.upstream()), ""
}

// refused is why a release that was read as rel, or failed with err, is not taken for the directory: "" where it is. A signature that does
// not verify is counted and is a security event (signatureFailed); a release that verifies and is another suite's or past its Valid-Until is a
// warning.
func (j *RemoteJobs) refused(ctx context.Context, info repoInfo, dir string, rel *release.Release, err error) string {
	if reason := openpgp.Reason(err); reason != "" {
		j.signatureFailed(ctx, info, dir, reason)
		return reason
	}
	reason := reasonUnreadable
	if err == nil {
		suite := release.SuiteOf(dir)
		if err = rel.CheckSuite(suite); err != nil {
			reason = release.ReasonAnotherSuite
		} else if err = rel.CheckValidUntil(suite, j.now(), info.AcceptExpiredReleases); err != nil {
			reason = release.ReasonValidUntilPassed
		}
	}
	if err == nil {
		return ""
	}
	j.log().Warn("a stored release of a remote is not taken for its directory", "repository", info.Project+"/"+info.Key, "dir", dir,
		"reason", reason, "error", err)
	return reason
}
