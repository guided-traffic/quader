package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/blob/offline"
	"github.com/guided-traffic/quader/internal/importer"
)

func TestR_ARCH_001_ACommandWritesNoTerminalControl(t *testing.T) {
	for _, c := range []struct {
		writes []string
		want   string
	}{
		{[]string{"plain\ttext\nGrüße, 世界\n"}, "plain\ttext\nGrüße, 世界\n"},
		{[]string{"a\x1b[2Kb\rc\x00\x7f"}, `a\u001b[2Kb\u000dc\u0000\u007f`},
		{[]string{"a\xc2", "\x9bb"}, `a\u009bb`},
		{[]string{"\xe4\xb8", "\x96"}, "世"},
		{[]string{"a\u202eb\u2066c\u2069"}, `a\u202eb\u2066c\u2069`},
		{[]string{"a\x9bb"}, `a\x9bb`},
		{[]string{"a\xe4\xb8"}, `a\xe4\xb8`}, // never completed: written by the flush
	} {
		var out bytes.Buffer
		w := &safeWriter{w: &out}
		for _, p := range c.writes {
			if n, err := w.Write([]byte(p)); n != len(p) || err != nil {
				t.Fatalf("Write(%q) = %d, %v", p, n, err)
			}
		}
		w.flush()
		if out.String() != c.want {
			t.Errorf("%q is written as %q, want %q", c.writes, out.String(), c.want)
		}
	}
}

func TestR_ARCH_001_AJSONDocumentKeepsItsValues(t *testing.T) {
	want := map[string]string{"name": "a\u009b2K\u007f\u202eb\x1b\nü"}
	var out bytes.Buffer
	w := &safeWriter{w: &out}
	if err := json.NewEncoder(w).Encode(want); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got["name"] != want["name"] || strings.ContainsAny(out.String(), "\u009b\u007f\u202e") {
		t.Fatalf("%q decodes to %q, %v", out.String(), got["name"], err)
	}
}

func TestR_ARCH_001_TheStreamsOfTheCommandsHoldNoTerminalControl(t *testing.T) {
	// The configuration's error names the path it was given, for a command of each kind.
	for _, cmd := range [][]string{{"admin", "config", "validate"}, {"backup", "list"}, {"migrate", "status"}} {
		var out, errb bytes.Buffer
		// The command's own streams: the flag package repeats an unknown flag there. migrate keeps the streams as they are.
		if code := run(append(cmd, "--\x1b[2K"), streams{stdout: &out, stderr: &errb}); code != 2 || cmd[0] != "migrate" && strings.Contains(errb.String(), "\x1b") {
			t.Errorf("%v: exit %d, %q", cmd, code, errb.String())
		}
		errb.Reset()
		if code := run(append(cmd, "--config", "/nowhere/\x1b[2K\u009b"), streams{stdout: &out, stderr: &errb}); code == 0 {
			t.Errorf("%v: exit 0", cmd)
		}
		if strings.ContainsAny(errb.String(), "\x1b\u009b") || !strings.Contains(errb.String(), "quader: ") || !strings.Contains(errb.String(), "[2K") {
			t.Errorf("%v: %q", cmd, errb.String())
		}
	}
}

// oneLine fails unless print writes one line without a control character and without what the hostile name wanted to be a line.
func oneLine(t *testing.T, what string, print func(io.Writer) error) {
	t.Helper()
	var out bytes.Buffer
	if err := print(&out); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if line, ok := strings.CutSuffix(out.String(), "\n"); !ok || strings.ContainsAny(line, "\n\x1b") {
		t.Errorf("%s writes %q", what, out.String())
	}
}

func TestR_BAK_019_AForeignNameForgesNoLineOfTheOutput(t *testing.T) {
	const name = "pool/\x1b[2K\nok forged"
	oneLine(t, "backup verify", func(w io.Writer) error {
		return writeFinding(w, backup.Finding{Kind: backup.FindingNotAuthenticated, Object: name, Detail: name})
	})
	oneLine(t, "backup list, refused", func(w io.Writer) error {
		return writeListing(w, backup.Listing{BackupID: "20261028T020000Z-7f3a", Refused: name})
	})
	oneLine(t, "backup list", func(w io.Writer) error {
		return writeListing(w, backup.Listing{BackupID: "20261028T020000Z-7f3a", Complete: true, QuaderVersion: name, Incarnation: name, KeyIDs: []string{name}})
	})
	oneLine(t, "storage offline", func(w io.Writer) error {
		return writeResult(w, offline.Result{Name: name, Status: offline.StatusNameMismatch, Detail: name})
	})
	oneLine(t, "storage offline pull", func(w io.Writer) error { return writePulled(w, name, 7) })
}

func TestR_IMP_006_TheReportShowsAForeignVersionOnItsOwnLine(t *testing.T) {
	const v = "1.0\x1b[2K\nimported a@1.0"
	rep := &importer.Report{Packages: []importer.PackageResult{{
		Name: "a", Error: v, NotKept: []string{v}, Notes: []string{v},
		Versions: []importer.VersionResult{{Version: v, Outcome: importer.OutcomeConflict, Code: "version_exists", Detail: "other " + v}},
	}}, Aborted: v}
	var out bytes.Buffer
	if err := writeReport(streams{stdout: &out}, rep, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\n") != 6 || strings.Contains(out.String(), "\x1b") || !strings.Contains(out.String(), `conflict a@"1.0\x1b[2K\nimported a@1.0": version_exists`) {
		t.Errorf("the summary is\n%s", out.String())
	}
}

func TestR_ARCH_001_AFailedWriteIsReported(t *testing.T) {
	r, w := io.Pipe()
	_ = r.CloseWithError(errors.New("closed"))
	if _, err := (&safeWriter{w: w}).Write([]byte("x")); err == nil {
		t.Error("the error of the terminal is lost")
	}
}
