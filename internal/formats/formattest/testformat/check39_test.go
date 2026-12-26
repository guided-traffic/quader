package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_STOR_019_KitCheck39: a remote that marks a file it does not read passes check 39 when its hook ends a second read as a first fetch
// ends, and fails it when the hook leaves the version's facts, names another version, or the format does not declare the mark; a format
// that declares it needs the fixture, and one that marks nothing is skipped. Unit, in process, files of 200 bytes, milliseconds.
func TestR_STOR_019_KitCheck39(t *testing.T) {
	const path = "left-pad/-/left-pad-1.0.0.tgz"
	with := sharedFixture()
	with.Reread = &formattest.RereadFixture{
		Path: path, Taken: testformat.Tarball("left-pad", "1.0.0"), Unread: testformat.UnreadBody(),
		Rows: func(*formattest.Host) any { return nil },
	}
	check := func(fx formattest.Fixture, opts ...testformat.Option) formattest.Result {
		return formattest.EvaluateChecks(testformat.With(opts...), fx, formattest.CheckReread).Result(formattest.CheckReread)
	}
	if res := check(sharedFixture()); len(res.Failures) != 0 || !strings.Contains(res.Skipped, "mark no file unread") {
		t.Errorf("a format that marks nothing: %+v, want it skipped", res)
	}
	if res := check(with, testformat.MarksUnread); !res.Passed() || res.Skipped != "" {
		t.Errorf("a format whose second read ends as a fetch: %+v, want it judged and passed", res)
	}
	for _, c := range []struct {
		name string
		fx   formattest.Fixture
		opts []testformat.Option
		want string
	}{
		{"no fixture", sharedFixture(), []testformat.Option{testformat.MarksUnread}, "its fixture has no Reread"},
		{"a fixture without the declaration", with, nil, "does not declare Descriptor.MarksUnread"},
		{"the facts stay", with, []testformat.Option{testformat.MarksUnread, testformat.Option(testformat.RereadKeepsFacts)}, "does not end as after a first fetch"},
		{"another version", with, []testformat.Option{testformat.MarksUnread, testformat.Option(testformat.RereadDropsVersion)}, "upstream_package_mismatch"},
	} {
		if got := strings.Join(check(c.fx, c.opts...).Failures, "\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want a failure that says %q", c.name, got, c.want)
		}
	}
	f, at := testformat.With(testformat.MarksUnread, testformat.Option(testformat.MarkUndeclared)), formats.Path{Path: path}
	o := sharedFixture().Host()
	o.Class, o.RemoteURL = formats.Remote, "https://registry.upstream.test"
	ins, err := f.Remote().(formats.FillInspector).InspectFill(t.Context(), formats.RemoteContext{}, at, formattest.Spool(testformat.UnreadBody()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := formattest.NewHost(f, o).Fill(t.Context(), at, "application/octet-stream", testformat.UnreadBody(), ins); err == nil || !strings.Contains(err.Error(), "does not declare Descriptor.MarksUnread") {
		t.Errorf("a mark without the declaration: %v, want the write refused", err)
	}
}
