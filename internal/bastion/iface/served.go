package iface

import (
	"fmt"
	"regexp"
	"time"
)

// The downloads a Bastion served from its cache, counted per content (R-BAS-140, Q-BAS-561): what moves the download statistics of the
// main installation's items, for every format and whatever audit.record_downloads says, so that the cleanup condition "not downloaded
// for N days" (storage.md R-STOR-038) sees the content a Bastion's callers use.
const (
	// ServedEvery is how often a replica cuts its count into a report: the condition reads days, and a minute keeps the main
	// installation at one statement a minute per replica and bounds what a crash of the replica loses.
	ServedEvery = time.Minute
	// ServedOverdue is how long after a registration's last report the main installation stops judging the download condition in the
	// repositories it distributes: fifteen reports missed. The Bastion's reported check servedDownloads fails at the same age.
	ServedOverdue = 15 * time.Minute
	// MaxServedRows bounds the rows of one report; a replica sends a larger count in as many reports as it needs.
	MaxServedRows = 10_000
	// MaxServedCount bounds the count of one row and the loss of one report, as a usage row's count (R-LIM-045): a replica's count
	// stops there, and a report above it is refused.
	MaxServedCount = 1 << 32
)

// ServedReport is one part of a replica's count of the downloads it served from its cache (R-BAS-140). The times are the replica's
// clock, and only their distance to SentAt counts: the main installation places Last and LostLast that long before it received the
// report, so a replica whose clock is off moves no time.
type ServedReport struct {
	// ID is the UUID the replica gives a report with rows or a loss when it cuts it, unchanged by every resend and by its spool line; the
	// main installation takes an ID once. A report with neither, which only says that the replica reported, carries none.
	ID string `json:"id,omitempty"`
	// SentAt is the replica's clock when it sent the report, set again at every send.
	SentAt time.Time   `json:"sentAt"`
	Rows   []ServedRow `json:"rows"`
	// Lost counts the downloads the replica served but could not count or report (a full count, a report the main installation
	// refused), and one for a replica that ended without its drain, whose count nobody knows (Q-BAS-30160); LostLast is the latest of
	// them, for an ended replica the time it was found.
	Lost     int64      `json:"lost,omitempty"`
	LostLast *time.Time `json:"lostLast,omitempty"`
}

// ServedRow is the count of one content of one repository: the downloads of it the replica served from its cache since its last
// report, and the last of them.
type ServedRow struct {
	// Repository is the qualified name "<projectKey>/<repoKey>" the downloads were addressed to, a virtual repository's too.
	Repository string    `json:"repository"`
	SHA256     string    `json:"sha256"`
	Count      int64     `json:"count"`
	Last       time.Time `json:"last"`
}

var (
	servedSHA  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	servedUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// Validate checks the contract of a report: a time of sending, at most MaxServedRows rows, each with a repository, a digest, a count of
// 1 to MaxServedCount and a time, no content twice, a loss with its time, and a lowercase UUID as the ID of a report with rows or a
// loss.
func (s ServedReport) Validate() error {
	if s.SentAt.IsZero() {
		return fmt.Errorf("bastion served: no sentAt")
	}
	if len(s.Rows) > MaxServedRows {
		return fmt.Errorf("bastion served: %d rows, at most %d", len(s.Rows), MaxServedRows)
	}
	if s.Lost < 0 || s.Lost > MaxServedCount || (s.Lost > 0) != (s.LostLast != nil) {
		return fmt.Errorf("bastion served: a loss of %d needs its time, and only a loss has one", s.Lost)
	}
	if (len(s.Rows) > 0 || s.Lost > 0 || s.ID != "") && !servedUUID.MatchString(s.ID) {
		return fmt.Errorf("bastion served: a report with rows or a loss needs a lowercase UUID as its id")
	}
	type key struct{ repo, sha string }
	seen := make(map[key]bool, len(s.Rows))
	for i, r := range s.Rows {
		switch {
		case r.Repository == "" || len(r.Repository) > 1024:
			return fmt.Errorf("bastion served: row %d has no repository", i)
		case !servedSHA.MatchString(r.SHA256):
			return fmt.Errorf("bastion served: row %d has no SHA-256", i)
		case r.Count < 1 || r.Count > MaxServedCount:
			return fmt.Errorf("bastion served: row %d counts %d, 1 to %d", i, r.Count, int64(MaxServedCount))
		case r.Last.IsZero():
			return fmt.Errorf("bastion served: row %d has no time", i)
		}
		k := key{r.Repository, r.SHA256}
		if seen[k] {
			return fmt.Errorf("bastion served: row %d names its content a second time", i)
		}
		seen[k] = true
	}
	return nil
}

// Before is how long before SentAt a time of the report lies, never less than zero: what the main installation subtracts from its own
// time of receipt.
func (s ServedReport) Before(t time.Time) time.Duration {
	return max(s.SentAt.Sub(t), 0)
}
