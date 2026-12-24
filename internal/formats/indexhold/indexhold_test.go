package indexhold_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
)

// holdPort is a data port whose unit "stable" of repository 7 is withheld; it counts what it is asked.
type holdPort struct {
	reason string
	asked  int
}

func (p *holdPort) IndexHold(_ context.Context, repoID int64, unit string) (bool, string, error) {
	p.asked++
	if repoID != 7 || unit != "stable" {
		return false, "", nil
	}
	return true, p.reason, nil
}

// holdHost is a host that hands out the port and nothing else.
type holdHost struct {
	formats.Host
	port any
}

func (h holdHost) FormatData(formats.ID) any { return h.port }

// TestR_REPO_081_AWithheldIndexAnswers503AndSaysWhy: an index that a restore's replay withholds answers 503 (Q-ARCH-1534). The facts the
// item lookup read with the item let a served unit through without a statement of the check's own; facts of another unit or none ask the
// port. An item looked up while its index was withheld is refused also when a build has published since: it is the index of before.
// While no build failed the client is told to come back; a repository without a signing key says that a person has to give it one
// and names a minute (H-622); any other failure points to the index state. In memory, no data.
func TestR_REPO_081_AWithheldIndexAnswers503AndSaysWhy(t *testing.T) {
	if indexhold.Key("stable").Zero() {
		t.Fatal("the key of a unit reads nothing")
	}
	facts := func(unit string, held bool) formats.ServeFacts {
		return formats.ServeFacts{Key: indexhold.Key(unit), Tombstoned: held}
	}
	for _, c := range []struct {
		name, unit, reason string
		facts              formats.ServeFacts
		asked              int
		refused            bool
		retry              time.Duration
		says               string
	}{
		{"served, by the facts", "stable", "", facts("stable", false), 0, false, 0, ""},
		{"withheld, by the facts", "stable", "", facts("stable", true), 1, true, 5 * time.Second, "try again in a moment"},
		{"withheld, by the port", "stable", "", formats.ServeFacts{}, 1, true, 5 * time.Second, "The index of stable is being built again after a restore"},
		{"built again between the lookup and the check", "testing", "", facts("testing", true), 1, true, 5 * time.Second, "try again in a moment"},
		{"served, by the port", "testing", "", formats.ServeFacts{}, 1, false, 0, ""},
		{"the facts of another unit", "testing", "", facts("stable", true), 1, false, 0, ""},
		{"no signing key", "stable", indexjob.ReasonNoSigningKey, facts("stable", true), 1, true, time.Minute, "no usable signing key"},
		{"a member waits", "stable", indexjob.ReasonMemberWithheld + ": platform/deb-local", facts("stable", true), 1, true, 5 * time.Second, "waits for the index of a member"},
		{"another failure", "stable", "build_error", facts("stable", true), 1, true, 5 * time.Second, "index state of the repository says why"},
	} {
		t.Run(c.name, func(t *testing.T) {
			port := &holdPort{reason: c.reason}
			it := formats.ItemRef{Repo: formats.RepoRef{ID: 7}, Facts: c.facts}
			err := indexhold.Check(context.Background(), holdHost{port: port}, "deb", it, c.unit)
			if port.asked != c.asked {
				t.Errorf("the port was asked %d times, want %d", port.asked, c.asked)
			}
			if !c.refused {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			var e *errs.Error
			if !errors.As(err, &e) || e.Status() != 503 || e.Code != errs.CodeUnavailable || e.RetryAfter != c.retry || !strings.Contains(e.Error(), c.says) {
				t.Fatalf("answer %v (%+v), want 503 after %s that says %q", err, e, c.retry, c.says)
			}
		})
	}
	t.Run("a port without holds", func(t *testing.T) {
		err := indexhold.Check(context.Background(), holdHost{port: struct{}{}}, "deb", formats.ItemRef{}, "stable")
		if errs.KindOf(err) != errs.Internal {
			t.Fatalf("answer %v, want an internal error", err)
		}
	})
}
