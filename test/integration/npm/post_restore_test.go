//go:build integration

package npm

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// history is one package of the restore test: the steps before and after the restore point, and what a client sees at the end. P<n>
// publishes 1.<n>.0 (P<n>:<tag> under a tag, P<n>+ with a provenance bundle), D<n> deletes its tarball, B<n> its bundle, R restores the
// first deletion that is still in the trash can, T<n> puts latest on it (T<n>:<tag> another tag), X:<tag> removes a tag, W<n> deprecates
// the version, C<n> clears that. source is what a client sees at the end, restored what it sees after the restore, "" for the same.
type history struct{ name, before, after, source, restored string }

// TestR_NPM_047_APostRestoreShowsEveryVersionAsTheSourceDid: `quader admin post-restore` replays the journal into the database of a
// restore point, and every package shows there what it shows at the source: the versions its document lists and whose tarball is served,
// its deprecations, its dist-tags and its bundles; a deleted number stays taken. A version deleted after the backup is gone, one restored from the trash is
// back, also where the backup held it in the trash, a number the backup never held stays taken, and what the backup holds inside the
// replay margin is not repeated (R-HA-054, Q-NPM-134, Q-ARCH-1524). A tag and a deprecation are as the last act on them left them; only a
// tag on a version published after the backup is not, because that version is lost with it (H-51). The restore point is a copy of the
// installation's database, the command the binary, the view a replica's on the copy. One installation, 37 tarballs of a few hundred bytes.
func TestR_NPM_047_APostRestoreShowsEveryVersionAsTheSourceDid(t *testing.T) {
	e := newEnv(t)
	r := e.st.Start(t, testenv.ReplicaOptions{Name: "web-a", Role: "all", Env: []string{
		"QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	packages := []history{
		{"deleted", "P1 P2 P3:beta", "D2 D3", "1.1.0 latest=1.1.0", ""},
		{"restored", "P1 P2", "D2 R", "1.1.0 1.2.0 latest=1.1.0", ""},
		{"back-from-trash", "P1 P2 D2", "R", "1.1.0 1.2.0 latest=1.1.0", ""},
		{"back-from-nothing", "P1 D1", "R", "1.1.0 latest=1.1.0", ""},
		{"never-in-the-backup", "", "P1 D1", "", ""}, // the document is 404
		{"bundle", "P1+ P2", "B1", "1.1.0 1.2.0 latest=1.2.0", ""},
		{"before-the-backup", "P1 P2 D2 R T2", "", "1.1.0 1.2.0 latest=1.2.0", ""},

		{"tagged", "P1 P2", "T1", "1.1.0 1.2.0 latest=1.1.0", ""},
		{"tag-removed", "P1 P2:beta", "X:beta", "1.1.0 1.2.0 latest=1.1.0", ""},
		{"tag-removed-and-set", "P1 P2:beta", "X:beta T1:beta", "1.1.0 1.2.0 latest=1.1.0 beta=1.1.0", ""},
		{"tagged-before-the-backup", "P1 P2 T1 P3", "", "1.1.0 1.2.0 1.3.0 latest=1.3.0", ""},
		{"tagged-after-a-lost-version", "P1 P2", "P3 T1", "1.1.0 1.2.0 1.3.0 latest=1.1.0", "1.1.0 1.2.0 latest=1.1.0"},
		{"tag-on-a-lost-version", "P1 P2", "P3:beta T3", "1.1.0 1.2.0 1.3.0 latest=1.3.0 beta=1.3.0", "1.1.0 1.2.0 latest=1.2.0"},
		{"tagged-and-deleted", "P1 P2 P3:beta", "T3 D3", "1.1.0 1.2.0 latest=1.2.0", ""},
		{"tagged-after-a-return", "P1 P2 D2", "R T2", "1.1.0 1.2.0 latest=1.2.0", ""},

		{"deprecated", "P1 P2", "W1", "1.1.0(deprecated) 1.2.0 latest=1.2.0", ""},
		{"deprecation-cleared", "P1 W1", "C1", "1.1.0 latest=1.1.0", ""},
		{"deprecated-before-the-backup", "P1 W1 C1", "", "1.1.0 latest=1.1.0", ""},
	}
	source, restored := make([]string, len(packages)), make([]string, len(packages))
	for i, p := range packages {
		source[i] = strings.TrimSpace(p.name + ": " + p.source)
		if restored[i] = source[i]; p.restored != "" {
			restored[i] = p.name + ": " + p.restored
		}
		e.history(r, p.name, p.before)
	}
	database, at := e.st.RestorePoint(t)
	for _, p := range packages {
		e.history(r, p.name, p.after)
	}
	if got := e.shown(r, packages); !slices.Equal(got, source) {
		t.Fatalf("the source shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(source, "\n"))
	}
	for deadline := time.Now().Add(30 * time.Second); e.st.Number(`SELECT count(*) FROM revocation_outbox`) != 0; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the journal was not shipped within 30 s")
		}
	}
	if err := r.Stop(); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(testenv.QuaderBinary(t), "admin", "post-restore", "--restored-to", at.Format(time.RFC3339)) //nolint:gosec // G204: the binary of this tree
	cmd.Env = testenv.ChildEnv(append(e.st.Environ(), "QUADER_DATABASE_NAME="+database, "QUADER_POD_NAME=post-restore")...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("quader admin post-restore: %v\n%s", err, out)
	}
	// The latest a restore from the trash can gives a package is no act of its own: the replay of the restore gives it again. The lines
	// that are JSON are the log, which names the replay's own events.
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(line, "{") && strings.Contains(line, "npm.dist_tag.set") && strings.Contains(line, "back-from-nothing") {
			t.Errorf("the tag a restore gave is journaled: %s", line)
		}
	}
	r = e.replica("web-restored", "QUADER_DATABASE_NAME="+database)
	if got := e.shown(r, packages); !slices.Equal(got, restored) {
		t.Errorf("the restored installation shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(restored, "\n"))
	}
	for _, p := range []pkg{{Name: "never-in-the-backup", Version: "1.1.0"}, {Name: "deleted", Version: "1.2.0"}, {Name: "deleted", Version: "1.3.0"}} {
		if a := e.publish(r, "npm-local", e.tokA, p); a.Status != 409 || code(t, a) != "npm_version_unpublished" {
			t.Errorf("publishing the taken number %s@%s: %d %s", p.Name, p.Version, a.Status, a.Body)
		}
	}
}

func tarballPath(name, version string) string { return name + "/-/" + name + "-" + version + ".tgz" }

// history runs the steps of one package against the replica.
func (e *env) history(r *testenv.Replica, name, steps string) {
	e.t.Helper()
	deprecation := "/api/v1/projects/it/repositories/npm-local/packages/" + name + "/deprecation"
	for _, s := range strings.Fields(steps) {
		number, tag, _ := strings.Cut(s[1:], ":")
		number, bundle := strings.CutSuffix(number, "+")
		version := "1." + number + ".0"
		var a testenv.Answer
		switch s[0] {
		case 'P':
			p := pkg{Name: name, Version: version, Tag: tag}
			if bundle {
				p.Sigstore = []byte(`{"mediaType":"application/vnd.dev.sigstore.bundle+json;version=0.3"}`)
			}
			a = e.publish(r, "npm-local", e.tokA, p)
		case 'D':
			a = e.st.Do(r, "DELETE", "/files/it/npm-local/"+tarballPath(name, version), e.tokA, nil)
		case 'B':
			a = e.st.Do(r, "DELETE", "/files/it/npm-local/"+strings.TrimSuffix(tarballPath(name, version), "tgz")+"sigstore", e.tokA, nil)
		case 'R':
			op := e.st.Text(`SELECT trash_operation::text FROM items WHERE path LIKE $1 AND trashed_at IS NOT NULL ORDER BY trashed_at, id LIMIT 1`, name+"/-/%")
			a = e.st.Do(r, "POST", "/api/v1/trash-can/restorations", e.tokA, map[string]any{"operationId": op})
		case 'T':
			if tag == "" {
				tag = "latest"
			}
			a = e.send(r, "PUT", "npm-local", "-/package/"+name+"/dist-tags/"+tag, e.tokA, []byte(`"`+version+`"`), "Content-Type", "application/json")
		case 'X':
			a = e.send(r, "DELETE", "npm-local", "-/package/"+name+"/dist-tags/"+tag, e.tokA, nil)
		case 'W':
			a = e.st.Do(r, "PUT", deprecation, e.tokA, map[string]any{"version": version, "message": "do not use"})
		case 'C':
			a = e.st.Do(r, "DELETE", deprecation+"?version="+version, e.tokA, nil)
		}
		if a.Status/100 != 2 {
			e.t.Fatalf("%s: %s of %q: %d %s", name, s, steps, a.Status, a.Body)
		}
	}
}

// shown is what a client of the replica sees of each package: the versions of its document with what of their files differs from being
// served, their deprecation, and the dist-tags.
func (e *env) shown(r *testenv.Replica, packages []history) []string {
	e.t.Helper()
	out := make([]string, len(packages))
	for i, p := range packages {
		var doc struct {
			Versions map[string]struct {
				Deprecated string `json:"deprecated"`
				Dist       struct {
					Attestations json.RawMessage `json:"attestations"`
				} `json:"dist"`
			} `json:"versions"`
			DistTags map[string]string `json:"dist-tags"`
		}
		if a := e.get(r, "npm-local", p.name, e.tokC); a.Status == 200 {
			if err := json.Unmarshal(a.Body, &doc); err != nil {
				e.t.Fatal(err)
			}
		}
		line := []string{p.name + ":"}
		for _, version := range []string{"1.1.0", "1.2.0", "1.3.0"} {
			v, listed := doc.Versions[version]
			served := e.get(r, "npm-local", tarballPath(p.name, version), e.tokC).Status == 200
			switch {
			case listed && served && v.Deprecated == "do not use":
				line = append(line, version+"(deprecated)")
			case listed && served && v.Deprecated == "":
				line = append(line, version)
			case listed || served:
				line = append(line, fmt.Sprintf("%s(listed=%t served=%t deprecated=%q)", version, listed, served, v.Deprecated))
			}
			if a := e.get(r, "npm-local", strings.TrimSuffix(tarballPath(p.name, version), "tgz")+"sigstore", e.tokC); a.Status == 200 || v.Dist.Attestations != nil {
				line = append(line, "bundle")
			}
		}
		for _, tag := range []string{"latest", "beta"} {
			if v := doc.DistTags[tag]; v != "" {
				line = append(line, tag+"="+v)
			}
		}
		out[i] = strings.Join(line, " ")
	}
	return out
}
