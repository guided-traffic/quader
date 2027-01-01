package deb

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// releaseText is a Release of a suite that is valid until until, without the field where until is the zero time.
func releaseText(suite string, until time.Time) []byte {
	text := "Origin: test\nSuite: " + suite + "\nDate: " + release.Format(time.Now().Add(-48*time.Hour)) + "\n"
	if !until.IsZero() {
		text += "Valid-Until: " + release.Format(until) + "\n"
	}
	return []byte(text + "SHA256:\n " + strings.Repeat("ab", 32) + " 12 Packages\n")
}

// A release that is stored and that no key verified is checked again after a change of the keys as it is when it is fetched (R-DEB-020): a
// flat repository's has no suite to compare, a suite's must name its suite, and the Valid-Until counts unless the remote takes such
// releases. One that verifies and is refused is logged as a warning with its reason, and is no failure of a signature. An InRelease and the
// pair Release and Release.gpg are judged alike.
func TestR_DEB_020_AStoredReleaseIsCheckedAgainAsItIsWhenItIsFetched(t *testing.T) {
	signer := openpgptest.SignerOf(t, "upstream", "upstream@example.com", time.Now().Add(-72*time.Hour), 0)
	past, ahead := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	for _, c := range []struct {
		name, dir, suite string
		until            time.Time
		accept           bool
		reason           string
	}{
		{"a flat folder", "binary", "anything", ahead, false, ""},
		{"the flat root", "", "anything", ahead, false, ""},
		{"a flat folder past its date", "binary", "anything", past, false, release.ReasonValidUntilPassed},
		{"a suite", "dists/stable/updates", "stable/updates", time.Time{}, false, ""},
		{"another suite", "dists/stable", "testing", ahead, false, release.ReasonAnotherSuite},
		{"a suite past its date", "dists/stable", "stable", past, false, release.ReasonValidUntilPassed},
		{"a suite past its date of an archive", "dists/stable", "stable", past, true, ""},
	} {
		for _, doc := range []string{rows.DocInRelease, rows.DocRelease} {
			t.Run(c.name+"/"+doc, func(t *testing.T) {
				st, err := New(Options{DB: noDatabase{}, Recorder: audit.Nop{}})
				if err != nil {
					t.Fatal(err)
				}
				var failed []counted
				st.BindSignatureCounter(func(repo, reason string) { failed = append(failed, counted{repo, reason}) })
				var log strings.Builder
				j := &RemoteJobs{Store: st, Log: slog.New(slog.NewTextHandler(&log, nil))}
				info := repoInfo{
					ID: 7, Class: "remote", Format: "deb", Project: "p", Key: "debian",
					Keys: rows.UpstreamKeys{Armored: signer.Public}, AcceptExpiredReleases: c.accept,
				}
				certs, err := info.certs()
				if err != nil {
					t.Fatal(err)
				}

				text := releaseText(c.suite, c.until)
				var rec rows.ReleaseRecord
				var reason string
				if doc == rows.DocInRelease {
					rec, reason = j.judgeInRelease(context.Background(), info, c.dir, signer.Clear(t, text, time.Now()), certs)
				} else {
					rec, reason = j.judgePair(context.Background(), info, c.dir, text, signer.Detached(t, text, time.Now()), certs)
				}
				if reason != c.reason || len(failed) != 0 {
					t.Fatalf("refused for %q (failed signatures %v), want %q: %s", reason, failed, c.reason, log.String())
				}
				if c.reason == "" {
					if rec.RepoID != info.ID || rec.Dir != c.dir || rec.Document != doc || rec.VerifiedBy != certs[0].Fingerprint || log.Len() != 0 {
						t.Errorf("recorded %+v, logged %q", rec, log.String())
					}
					return
				}
				for _, want := range []string{"level=WARN", "repository=p/debian", "dir=" + c.dir, "reason=" + c.reason} {
					if !slices.Contains(strings.Fields(log.String()), want) {
						t.Errorf("the log lacks %s: %s", want, log.String())
					}
				}
			})
		}
	}
}
