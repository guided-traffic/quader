package maven

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_MVN_009_ABuildIsDueOnceSupersededAndUnusedForTheWindow: the sweep's decision over the live files of one snapshot version. A build
// is superseded from the first storing of a build above it (a higher number, then stamp), whatever order the builds arrived in; it is
// due when that moment and its last use (the latest storing or download of its files) both lie before the window's start. The newest
// build is never due, a version of one build has none superseded, and the due builds come oldest first with all their paths. Unit of the
// pure decision, microseconds; no data beyond the rows.
func TestR_MVN_009_ABuildIsDueOnceSupersededAndUnusedForTheWindow(t *testing.T) {
	day := 24 * time.Hour
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	at := func(d float64) time.Time { return t0.Add(time.Duration(d * float64(day))) }
	file := func(path string, n int, stored float64, downloaded ...float64) sweepFile {
		f := sweepFile{Path: path, Number: n, Time: at(float64(n)).Truncate(time.Second), StoredAt: at(stored)}
		if len(downloaded) > 0 {
			f.Downloaded = at(downloaded[0])
		}
		return f
	}
	files := []sweepFile{
		file("b1.pom", 1, 0), file("b1.jar", 1, 0),
		file("b2.pom", 2, 1), file("b2.jar", 2, 1, 9), // downloaded on day 9
		file("b3.pom", 3, 2), file("b3.jar", 3, 2),
		file("b4.pom", 4, 8), // the newest, stored on day 8: build 3 is superseded from day 8
	}
	for _, c := range []struct {
		name       string
		before     float64
		superseded int
		due        []string
	}{
		{"the moment build 1 is superseded", 1, 3, nil},
		{"build 1 superseded on day 1, build 3 only on day 8", 5, 3, []string{"b1.jar", "b1.pom"}},
		{"build 2 was downloaded on day 9", 8.5, 3, []string{"b1.jar", "b1.pom", "b3.jar", "b3.pom"}},
		{"long after", 100, 3, []string{"b1.jar", "b1.pom", "b2.jar", "b2.pom", "b3.jar", "b3.pom"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			superseded, due := dueBuilds(slices.Clone(files), at(c.before))
			var got []string
			for i, b := range due {
				if i > 0 && b.Number < due[i-1].Number {
					t.Errorf("the due builds are not oldest first: %+v", due)
				}
				got = append(got, b.Paths...)
			}
			slices.Sort(got)
			if superseded != c.superseded || !slices.Equal(got, c.due) {
				t.Errorf("superseded %d, due %v; want %d, %v", superseded, got, c.superseded, c.due)
			}
		})
	}

	t.Run("a build above stored before it supersedes it from its own storing", func(t *testing.T) {
		// Build 5 arrives on day 3, build 4 (a lower number) on day 6: build 4 is superseded from day 6, when it was stored.
		late := []sweepFile{file("b4.pom", 4, 6), file("b5.pom", 5, 3)}
		if _, due := dueBuilds(late, at(5.5)); len(due) != 0 {
			t.Errorf("build 4 is due before it was stored: %+v", due)
		}
		if _, due := dueBuilds(late, at(6.5)); len(due) != 1 || due[0].Number != 4 {
			t.Errorf("build 4 after its storing: %+v", due)
		}
	})
	t.Run("one stamp number with two times is two builds", func(t *testing.T) {
		a := sweepFile{Path: "a.pom", Number: 7, Time: at(1), StoredAt: at(1)}
		b := sweepFile{Path: "b.pom", Number: 7, Time: at(2), StoredAt: at(2)}
		if superseded, due := dueBuilds([]sweepFile{b, a}, at(10)); superseded != 1 || len(due) != 1 || due[0].Paths[0] != "a.pom" {
			t.Errorf("superseded %d, due %+v; want a.pom", superseded, due)
		}
	})
	t.Run("a version of one build", func(t *testing.T) {
		if superseded, due := dueBuilds([]sweepFile{file("b1.pom", 1, 0), file("b1.jar", 1, 0)}, at(100)); superseded != 0 || len(due) != 0 {
			t.Errorf("superseded %d, due %+v", superseded, due)
		}
	})
}

// TestR_MVN_009_TheWindowIsTheRepositorysDaysOrTheFieldsDefault: a repository's days are its window; a document that sets none, or a
// value the schema would refuse, takes the field's 7 days. Unit, microseconds.
func TestR_MVN_009_TheWindowIsTheRepositorysDaysOrTheFieldsDefault(t *testing.T) {
	for days, want := range map[int]int{1: 1, 30: 30, rows.MaxSnapshotBuildRetentionDays: rows.MaxSnapshotBuildRetentionDays, 0: 7, -1: 7, 3651: 7} {
		if got := Window(days); got != time.Duration(want)*24*time.Hour {
			t.Errorf("Window(%d) = %s, want %d days", days, got, want)
		}
	}
	if SweepJobKind != "maven-sweep" || SweepSchedule != "30 * * * *" {
		t.Errorf("the task is %s at %q", SweepJobKind, SweepSchedule)
	}
	if spec := SweepJobSpec(nil); spec.Queue != "maintenance" || spec.MaxAttempts != 3 {
		t.Errorf("the kind %+v", spec)
	}
}

// TestR_MVN_009_AChangedRetentionIsNotTheRuns: a removal goes on only where the repository still sweeps with the window the run chose it by;
// no value and the field's default are one window. Unit, microseconds.
func TestR_MVN_009_AChangedRetentionIsNotTheRuns(t *testing.T) {
	for name, c := range map[string]struct {
		stored []int32
		want   bool
	}{
		"the same": {[]int32{7}, true}, "none set, the default": {[]int32{0}, true}, "longer": {[]int32{30}, false}, "shorter": {[]int32{1}, false},
		"switched off, or the repository gone": {nil, false},
	} {
		if got := sameWindow(c.stored, Window(7)); got != c.want {
			t.Errorf("%s: %t, want %t", name, got, c.want)
		}
	}
}

// TestR_MVN_009_ARepositoryABastionLeftUnreportedIsHeld: a Bastion that distributes the repository and is overdue with its reports, or lost
// a download it served since the window's start, holds the repository with a reason that names it; a Bastion that reported in time and lost
// nothing holds nothing. Unit, microseconds.
func TestR_MVN_009_ARepositoryABastionLeftUnreportedIsHeld(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	start := now.Add(-24 * time.Hour)
	if why := heldReason([]q.BastionServedUnknownRow{{Bastion: "edge", ReportedUs: now.Add(-time.Minute).UnixMicro()}}, now, start); why != "" {
		t.Errorf("a Bastion in time holds: %q", why)
	}
	overdue := []q.BastionServedUnknownRow{{Bastion: "edge", ReportedUs: now.Add(-48 * time.Hour).UnixMicro()}}
	if why := heldReason(overdue, now, start); !strings.HasPrefix(why, "Earlier snapshot builds not removed") || !strings.Contains(why, "edge") {
		t.Errorf("an overdue Bastion: %q", why)
	}
	lost := []q.BastionServedUnknownRow{{Bastion: "far", ReportedUs: now.Add(-time.Minute).UnixMicro(), LostUs: now.Add(-time.Hour).UnixMicro()}}
	if why := heldReason(lost, now, start); !strings.Contains(why, "far") || !strings.Contains(why, "lost its count of downloads") {
		t.Errorf("a lost download: %q", why)
	}
}
