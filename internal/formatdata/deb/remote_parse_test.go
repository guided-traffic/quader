package deb

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
)

func paragraph(t *testing.T, text string) control.Paragraph {
	t.Helper()
	p, err := control.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const sha = "0000000000000000000000000000000000000000000000000000000000000001"

func TestBinaryEntryReadsOneRowAndSkipsAParagraphThatBreaksTheRules(t *testing.T) {
	good := "Package: hello\nVersion: 1:2.10-3\nArchitecture: amd64\nFilename: ./pool/main/h/hello/hello_2.10-3_amd64.deb\nSize: 100\nSHA256: " + sha + "\n"
	var b batch
	if n := binaryEntry(paragraph(t, good), &b); n != 1 || b.arg.Paths[0] != "pool/main/h/hello/hello_2.10-3_amd64.deb" || b.arg.Sizes[0] != 100 || b.arg.Versions[0] != "1:2.10-3" {
		t.Fatalf("good = %d %+v", n, b.arg)
	}
	for name, doc := range map[string]string{
		"no SHA256":        strings.Replace(good, "SHA256: "+sha+"\n", "", 1),
		"a short SHA256":   strings.Replace(good, sha, "abcd", 1),
		"a path above":     strings.Replace(good, "./pool", "../pool", 1),
		"a reordered name": strings.Replace(good, "hello_2.10-3_amd64.deb", "hello\u202ebed.exe", 1),
		"an absolute path": strings.Replace(good, "./pool", "/pool", 1),
		"a bad name":       strings.Replace(good, "Package: hello", "Package: Hello", 1),
		"a bad version":    strings.Replace(good, "1:2.10-3", "!", 1),
		"no Filename":      strings.Replace(good, "Filename: ./pool/main/h/hello/hello_2.10-3_amd64.deb\n", "", 1),
		"a negative size":  strings.Replace(good, "Size: 100", "Size: -1", 1),
	} {
		var skipped batch
		if n := binaryEntry(paragraph(t, doc), &skipped); n != 0 || skipped.n != 0 {
			t.Errorf("%s was read", name)
		}
	}
}

// TestR_DEB_023_AParagraphWithANameOrAVersionOverItsBoundIsSkipped: a name and a version have at most 128 characters
// (R-DEB-002); a paragraph over either adds no row, and the paragraphs around it keep theirs.
func TestR_DEB_023_AParagraphWithANameOrAVersionOverItsBoundIsSkipped(t *testing.T) {
	binary := func(name, version string) control.Paragraph {
		return paragraph(t, "Package: "+name+"\nVersion: "+version+"\nArchitecture: amd64\nFilename: pool/p_amd64.deb\nSize: 1\nSHA256: "+sha+"\n")
	}
	source := func(name, version string) control.Paragraph {
		return paragraph(t, "Package: "+name+"\nVersion: "+version+"\nDirectory: pool\nChecksums-Sha256:\n "+sha+" 1 p.dsc\n")
	}
	longest, highest := strings.Repeat("n", 128), strings.Repeat("1", 128)
	for kind, read := range map[string]func(name, version string, b *batch) int{
		"binary": func(name, version string, b *batch) int { return binaryEntry(binary(name, version), b) },
		"source": func(name, version string, b *batch) int { return sourceEntries(source(name, version), b) },
	} {
		var b batch
		read := []int{read("first", "1", &b), read(longest+"n", "1", &b), read("over", highest+"1", &b), read(longest, highest, &b)}
		if !slices.Equal(read, []int{1, 0, 0, 1}) || !slices.Equal(b.arg.Packages, []string{"first", longest}) {
			t.Errorf("%s: entries %v of %d rows, want the first and the last paragraph alone", kind, read, b.n)
		}
	}
}

func TestSourceEntriesReadEveryFileOfAPackageBelowItsDirectory(t *testing.T) {
	doc := "Package: hello\nVersion: 2.10-3\nDirectory: pool/main/h/hello\nChecksums-Sha256:\n " + sha + " 10 hello_2.10-3.dsc\n " +
		sha + " 20 hello_2.10.orig.tar.gz\n " + sha + " 30 ../evil\n"
	var b batch
	if n := sourceEntries(paragraph(t, doc), &b); n != 2 || b.arg.Paths[0] != "pool/main/h/hello/hello_2.10-3.dsc" || b.arg.Architectures[1] != "source" {
		t.Errorf("sources = %d %+v", n, b.arg)
	}
}

func TestDecompressOpensTheFormsOfAnIndexUnderTheBound(t *testing.T) {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write([]byte("Package: a\n"))
	_ = zw.Close()
	r, err := decompress(t.Context(), "main/binary-amd64/Packages.gz", &gz)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(r); string(got) != "Package: a\n" {
		t.Errorf("gz = %q", got)
	}
	if r, err = decompress(t.Context(), "Packages", strings.NewReader("plain")); err != nil {
		t.Fatal(err)
	} else if got, _ := io.ReadAll(r); string(got) != "plain" {
		t.Errorf("plain = %q", got)
	}
	if _, err := decompress(t.Context(), "Packages.gz", strings.NewReader("not gzip")); err == nil {
		t.Error("a file that is no gzip stream was opened")
	}
	if _, err := decompress(t.Context(), "Packages.xz", strings.NewReader("not xz at all, not xz at all")); err == nil {
		t.Error("a file that is no xz stream was opened")
	}
	// A stream that expands beyond the bound fails with TooLarge and not quietly.
	lr := untrusted.Limit(strings.NewReader(strings.Repeat("x", 100)), 10)
	if _, err := io.ReadAll(lr); !untrusted.IsTooLarge(err) {
		t.Errorf("the bounded reader = %v", err)
	}
}

func TestParseDedupKeyCoalescesPerRepositoryDirectoryAndIndex(t *testing.T) {
	a := parseDedupKey(7, "dists/stable", "main/binary-amd64/Packages")
	if a == parseDedupKey(7, "dists/stable", "main/binary-arm64/Packages") || a == parseDedupKey(8, "dists/stable", "main/binary-amd64/Packages") ||
		a == parseDedupKey(7, "dists/testing", "main/binary-amd64/Packages") {
		t.Error("two index paths share a key")
	}
	if spec := parseSpec(ParseArgs{RepoID: 7, Dir: "dists/stable", Path: "p"}); spec.Kind != RemoteParseJobKind || spec.TargetKey != "7" {
		t.Errorf("spec = %+v", spec)
	}
}

// fetchedIndex reads what fetchIndex answers.
func fetchedIndex(up discover.Upstream, rel rows.Release, dir string, ref rows.IndexRef) ([]byte, error) {
	open, err := (&RemoteJobs{}).fetchIndex(context.Background(), up, rel, dir, ref)
	if err != nil {
		return nil, err
	}
	r, err := open(context.Background())
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

// pathUpstream answers the parse's fetches of one index body and records them. Artifact holds the path to the rules of a client's path
// first, as the background fill does before anything else (formathost's fillPath, R-ARCH-005): a path with a "." segment is refused
// there, which the job deb-remote-parse met as a refused background fill (formats/debian.md Q-DEB-162).
type pathUpstream struct {
	body                 []byte
	artifacts, documents []string
	// passes answers Artifact as the background fill of a remote that passes artifacts through does (R-REPO-044, Q-REPO-596).
	passes bool
}

func (u *pathUpstream) Base() *url.URL            { return &url.URL{Scheme: "https", Host: "deb.example"} }
func (u *pathUpstream) Settings() json.RawMessage { return nil }
func (u *pathUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("not used")
}

func (u *pathUpstream) Document(_ context.Context, p, _ string) ([]byte, bool, error) {
	u.documents = append(u.documents, p)
	return u.body, true, nil
}

func (u *pathUpstream) Artifact(_ context.Context, p string, _ int64) ([]byte, bool, error) {
	u.artifacts = append(u.artifacts, p)
	if err := repository.CheckPath(p); err != nil {
		return nil, false, err
	}
	if u.passes {
		return nil, false, errs.E(errs.Unprocessable, errs.CodeNotApplicable, "deb-remote passes artifacts through and stores none")
	}
	return u.body, true, nil
}

// TestR_DEB_023_TheParseReadsAnIndexByItsHashBesideTheFileWithoutADotSegment: a release that says Acquire-By-Hash has its index read by
// hash beside the file, below dists/ and in a flat directory alike, and a file at the top of its directory (a flat directory's, the flat
// root's) adds no "." segment, which the background fill refuses (formats/debian.md Q-DEB-162); without Acquire-By-Hash every index is
// read at its plain path. Unit, microseconds, a few bytes.
func TestR_DEB_023_TheParseReadsAnIndexByItsHashBesideTheFileWithoutADotSegment(t *testing.T) {
	body := []byte("Package: hello\n")
	sum := sha256.Sum256(body)
	hexSum := hex.EncodeToString(sum[:])
	for _, c := range []struct {
		name, dir, file    string
		byHash             bool
		artifact, document string
	}{
		{"a suite by hash", "dists/stable", "main/binary-amd64/Packages.gz", true, "dists/stable/main/binary-amd64/by-hash/SHA256/" + hexSum, ""},
		{"a file at the top of a suite by hash", "dists/stable", "Packages.gz", true, "dists/stable/by-hash/SHA256/" + hexSum, ""},
		{"a suite without by-hash", "dists/stable", "main/binary-amd64/Packages.gz", false, "", "dists/stable/main/binary-amd64/Packages.gz"},
		{"a flat directory by hash", "binary", "Packages.gz", true, "binary/by-hash/SHA256/" + hexSum, ""},
		{"the flat root by hash", "", "Packages.gz", true, "by-hash/SHA256/" + hexSum, ""},
		{"a flat directory without by-hash", "binary", "Packages.gz", false, "", "binary/Packages.gz"},
	} {
		t.Run(c.name, func(t *testing.T) {
			up := &pathUpstream{body: body}
			ref := rows.IndexRef{Path: strings.TrimSuffix(c.file, ".gz"), File: c.file, SHA256: sum}
			got, err := fetchedIndex(up, rows.Release{ByHash: c.byHash}, c.dir, ref)
			if err != nil {
				t.Fatalf("fetchIndex: %v (artifacts %q)", err, up.artifacts)
			}
			if !bytes.Equal(got, body) {
				t.Errorf("body %q", got)
			}
			other := &pathUpstream{body: []byte("Package: other\n")}
			if _, err := (&RemoteJobs{}).fetchIndex(context.Background(), other, rows.Release{ByHash: c.byHash}, c.dir, ref); !errors.Is(err, errOtherIndex) {
				t.Errorf("a file the release does not list: %v", err)
			}
			if want := slices.DeleteFunc([]string{c.artifact}, func(s string) bool { return s == "" }); !slices.Equal(up.artifacts, want) {
				t.Errorf("artifacts %q, want %q", up.artifacts, want)
			}
			if want := slices.DeleteFunc([]string{c.document}, func(s string) bool { return s == "" }); !slices.Equal(up.documents, want) {
				t.Errorf("documents %q, want %q", up.documents, want)
			}
		})
	}
}

// TestR_DEB_023_ARemoteThatPassesArtifactsThroughReadsAnIndexAtItsPlainPath: a by-hash file is an artifact, which the background fill of
// a remote that passes artifacts through refuses with not_applicable; the parse then reads the index at its plain path, a document the
// remote keeps (formats/debian.md Q-DEB-168, R-REPO-044). Unit, microseconds, a few bytes.
func TestR_DEB_023_ARemoteThatPassesArtifactsThroughReadsAnIndexAtItsPlainPath(t *testing.T) {
	body := []byte("Package: hello\n")
	sum := sha256.Sum256(body)
	up := &pathUpstream{body: body, passes: true}
	ref := rows.IndexRef{Path: "main/binary-amd64/Packages", File: "main/binary-amd64/Packages.gz", SHA256: sum}
	got, err := fetchedIndex(up, rows.Release{ByHash: true}, "dists/stable", ref)
	if err != nil {
		t.Fatalf("fetchIndex: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Errorf("body %q", got)
	}
	if want := []string{"dists/stable/main/binary-amd64/by-hash/SHA256/" + hex.EncodeToString(sum[:])}; !slices.Equal(up.artifacts, want) {
		t.Errorf("artifacts %q, want %q", up.artifacts, want)
	}
	if want := []string{"dists/stable/main/binary-amd64/Packages.gz"}; !slices.Equal(up.documents, want) {
		t.Errorf("documents %q, want %q", up.documents, want)
	}
}

// R-ARCH-028 (architecture.md Q-ARCH-219300): a memory guard without room for the decoder of an index leaves the parse to its next run,
// where an index that does not read ends it for good. Microseconds.
func TestR_ARCH_028_AGuardWithoutRoomLeavesAnIndexToTheNextRun(t *testing.T) {
	full := formattest.WorkLedger{Refuse: true}
	r, err := decompress(full.In(t.Context()), "Packages.zst", strings.NewReader("\x28\xb5\x2f\xfd\x00\x50\x01\x00\x00"))
	if err == nil {
		_, err = io.ReadAll(r)
	}
	src := &source{}
	if got := src.fault(t.Context(), err); !untrusted.NoRoom(got) || jobs.IsPermanent(got) {
		t.Errorf("without room: %v", got)
	}
	if got := src.fault(t.Context(), errors.New("damage")); !jobs.IsPermanent(got) {
		t.Errorf("an index that does not read: %v", got)
	}
}
