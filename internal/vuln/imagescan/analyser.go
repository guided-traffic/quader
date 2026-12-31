package imagescan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
)

// writeWatch is how often a run's working directory is measured against Limits.WriteBytes.
var writeWatch = time.Second

// Limits bound one run of the analyser. An image is untrusted input, so each of them is enforced by the scanner and none is left to the
// analyser's good behaviour (docs/security/image-scanning.md).
type Limits struct {
	// Timeout ends one step of the analyser.
	Timeout time.Duration
	// MemoryBytes is the soft limit of the analyser's Go heap, 0 for none.
	MemoryBytes int64
	// FileBytes is the largest file the analyser may write (RLIMIT_FSIZE on Linux), and OutputBytes the largest report it may leave.
	FileBytes, OutputBytes int64
	// WriteBytes is the most the analyser may add to its working directory while it runs, on top of what is there when it starts: the
	// spool margin the scanner holds for it. A run past it is killed within writeWatch. 0 watches nothing.
	WriteBytes int64
	// StderrBytes is how much of the analyser's error output is kept for the log.
	StderrBytes int
}

// Analyser is the two steps of a scan, both run by the scanner (R-VULN-041, R-VULN-048, ADR-229).
type Analyser interface {
	// Version names the analyser; an analysis of another version is done again (Q-VULN-199).
	Version() string
	// Analyse reads the OCI layout at layout and writes the list of what the image contains to sbom. It needs no database.
	Analyse(ctx context.Context, layout, sbom, scratch string, lim Limits) error
	// Detect compares the list at sbom with the database whose directory is database (the analyser's --cache-dir, read-only to it) and
	// writes the report to out.
	Detect(ctx context.Context, sbom, out, scratch, database string, lim Limits) error
}

// The tools an installation chooses between (vulnerabilities.images.scanner.tool, R-VULN-057): one is active, and its name keys the scan rows,
// the stored analyses, the database's source row and the units (CLAUDE.md "Naming").
const (
	ToolTrivy = "trivy"
	ToolGrype = "grype"
)

// ToolOf names the tool of an analyser: an analyser that does not say (a test's fake) is Trivy's.
func ToolOf(a Analyser) string {
	if t, ok := a.(interface{ Tool() string }); ok {
		return t.Tool()
	}
	return ToolTrivy
}

// RoomOf is the room an analysis needs beyond the compressed image and its margin (R-VULN-036): Syft materializes every layer
// uncompressed in its working directory, Trivy reads the layers as streams and needs none.
func RoomOf(a Analyser, c Contents) int64 {
	if r, ok := a.(interface{ WorkRoom(Contents) int64 }); ok {
		return r.WorkRoom(c)
	}
	return 0
}

// DetectFacts is what a detection found out beside its report: the database dates the image's distribution's end of life in the past.
// Trivy states it in its report; Grype's report does not, so its detector answers it (R-VULN-057).
type DetectFacts struct {
	EOL bool
}

// FactsDetector is an analyser whose detection answers facts beside the report.
type FactsDetector interface {
	DetectFacts(ctx context.Context, sbom, out, scratch, database string, lim Limits) (DetectFacts, error)
}

// javaArchives are left out of the analysis: reading them needs a second database, of Java artifacts, which quader does not mirror (H-810).
// Without the option the analyser stops on the first image that holds a JAR, because it refuses to work offline without that database.
const javaArchives = "**/*.jar,**/*.war,**/*.ear,**/*.par"

// Trivy runs the pinned binary in client mode: a process per step, with an empty environment, a working directory of its own and the flags
// that keep it from reaching anything outside the installation (R-VULN-005).
type Trivy struct {
	// Binary is the path of the executable.
	Binary string
	// AnalyserVersion is the version of the binary with the revision of Quader's settings, "0.77.0+settings.1", set once by [NewTrivy].
	AnalyserVersion string
}

var _ Analyser = (*Trivy)(nil)

// quietFlags keep a run from contacting the publisher: no version check, no telemetry, no update of a database.
func quietFlags() []string {
	return []string{"--no-progress", "--quiet", "--skip-version-check", "--disable-telemetry", "--skip-db-update", "--skip-java-db-update", "--offline-scan"}
}

// trivyAnalysisRevision is the revision of the settings an analysis is made with ([analyseArgs]). It is raised by one with every change of
// them after which an image could yield another package list; every stored image is then analysed again at its next detection
// (Q-VULN-64180). TestR_VULN_043_AnotherAnalysisOfTrivyHasAnotherRevision asks for it.
const trivyAnalysisRevision = 1

// NewTrivy checks that the binary runs and reads its version.
func NewTrivy(ctx context.Context, binary string) (*Trivy, error) {
	t := &Trivy{Binary: binary}
	out, err := t.run(ctx, os.TempDir(), Limits{Timeout: time.Minute, StderrBytes: 4 << 10}, []string{"--version", "--format", "json"})
	if err != nil {
		return nil, fmt.Errorf("the analyser %s does not run: %w", binary, err)
	}
	v := versionOf(out)
	if v == "" {
		return nil, fmt.Errorf("the analyser %s reports no version", binary)
	}
	t.AnalyserVersion = v + "+settings." + strconv.Itoa(trivyAnalysisRevision)
	return t, nil
}

// versionOf reads the Version member of `trivy --version --format json` without decoding the rest.
func versionOf(out []byte) string {
	const key = `"Version":"`
	s := string(bytes.ReplaceAll(out, []byte(" "), nil))
	i := strings.Index(s, key)
	if i < 0 {
		return ""
	}
	s = s[i+len(key):]
	j := strings.IndexByte(s, '"')
	if j <= 0 || j > 32 {
		return ""
	}
	return s[:j]
}

// Version implements [Analyser].
func (t *Trivy) Version() string { return t.AnalyserVersion }

// Analyse implements [Analyser].
func (t *Trivy) Analyse(ctx context.Context, layout, sbom, scratch string, lim Limits) error {
	if _, err := t.run(ctx, scratch, lim, analyseArgs(layout, sbom, scratch, lim.Timeout)); err != nil {
		return err
	}
	return checkOutput(sbom, lim.OutputBytes)
}

// analyseArgs are the arguments of an analysis; a change of them is a new [trivyAnalysisRevision].
func analyseArgs(layout, sbom, scratch string, timeout time.Duration) []string {
	return append([]string{
		"image", "--input", layout, "--format", "cyclonedx", "--output", sbom, "--cache-dir", filepath.Join(scratch, "cache"),
		"--timeout", timeoutArg(timeout), "--skip-files", javaArchives,
	}, quietFlags()...)
}

// Detect implements [Analyser]. The list goes in, the database is the directory its loader wrote, and no layer is touched.
func (t *Trivy) Detect(ctx context.Context, sbom, out, scratch, database string, lim Limits) error {
	args := []string{"sbom", sbom, "--format", "json", "--output", out, "--scanners", "vuln", "--cache-dir", database, "--timeout", timeoutArg(lim.Timeout)}
	args = append(args, quietFlags()...)
	if _, err := t.run(ctx, scratch, lim, args); err != nil {
		return err
	}
	return checkOutput(out, lim.OutputBytes)
}

func timeoutArg(d time.Duration) string { return d.Round(time.Second).String() }

func checkOutput(path string, limit int64) error {
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("the analyser wrote no output: %w", err)
	}
	if limit > 0 && st.Size() > limit {
		return &ScanError{Code: CodeReportTooLarge, Detail: fmt.Sprintf("the analyser's output is %d bytes, the limit is %d", st.Size(), limit)}
	}
	return nil
}

// run starts one process of the analyser. The environment is empty but for what it needs, so nothing of the scanner reaches it; the
// process group is killed with the context, and the memory limit, the working directory, HOME and TMPDIR are its own.
func (t *Trivy) run(ctx context.Context, scratch string, lim Limits, args []string) ([]byte, error) {
	return runTool(ctx, t.Binary, scratch, lim, args)
}

// runTool starts one process of an analyser and waits for it. The environment is empty but for what it needs, so nothing of the scanner
// reaches it; the process group is killed with the context, and the memory limit, the working directory, HOME and TMPDIR are its own.
func runTool(ctx context.Context, binary, scratch string, lim Limits, args []string) ([]byte, error) {
	if lim.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, lim.Timeout+30*time.Second)
		defer cancel()
	}
	//nolint:gosec // the binary comes from the configuration and the arguments are built above, not from user input.
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = scratch
	cmd.Env = []string{"HOME=" + scratch, "TMPDIR=" + scratch, "PATH="}
	if lim.MemoryBytes > 0 {
		cmd.Env = append(cmd.Env, "GOMEMLIMIT="+strconv.FormatInt(lim.MemoryBytes, 10))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	var stdout bytes.Buffer
	stderr := &boundedBuffer{limit: max(lim.StderrBytes, 1024)}
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	base := int64(0)
	if lim.WriteBytes > 0 {
		base = DirBytes(scratch)
	}
	if err := cmd.Start(); err != nil {
		return nil, &ScanError{Code: CodeAnalyserFailed, Detail: err.Error()}
	}
	if err := limitFileSize(cmd.Process.Pid, lim.FileBytes); err != nil {
		_ = cmd.Cancel()
		_ = cmd.Wait()
		return nil, &ScanError{Code: CodeAnalyserFailed, Detail: "the analyser's file size limit could not be set: " + err.Error()}
	}
	var over, unwatched atomic.Bool
	stop, watched := make(chan struct{}), make(chan struct{})
	if lim.WriteBytes <= 0 {
		close(watched)
	} else {
		panics.Go(observability.LoggerFrom(ctx), "the watch of an analyser's writes", func() {
			watchWrites(scratch, base+lim.WriteBytes, stop, func() { over.Store(true); _ = cmd.Cancel() })
		}, func(p error) {
			defer close(watched)
			if p != nil { // nothing measures its writes any more
				unwatched.Store(true)
				_ = cmd.Cancel()
			}
		})
	}
	err := cmd.Wait()
	close(stop)
	<-watched
	if over.Load() {
		return nil, &ScanError{Code: CodeAnalyserFailed, Detail: fmt.Sprintf("the analyser wrote more than %d bytes to its working directory", lim.WriteBytes)}
	}
	if unwatched.Load() {
		return nil, &ScanError{Code: CodeAnalyserFailed, Detail: "the analyser was stopped: the watch of its working directory failed"}
	}
	if err != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, &ScanError{Code: CodeTimeout, Detail: "the analyser did not finish within its time limit", Terminal: false}
			}
			return nil, context.Cause(ctx)
		}
		return nil, &ScanError{Code: CodeAnalyserFailed, Detail: fmt.Sprintf("%s: %s", err, stderr.Text())}
	}
	return stdout.Bytes(), nil
}

// watchWrites measures dir every writeWatch until stop is closed, and calls kill once it holds more than limit bytes.
func watchWrites(dir string, limit int64, stop <-chan struct{}, kill func()) {
	t := time.NewTicker(writeWatch)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if DirBytes(dir) > limit {
				kill()
				return
			}
		}
	}
}

// boundedBuffer keeps the end of what is written to it, the part that names the error.
type boundedBuffer struct {
	limit int
	buf   []byte
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - b.limit; over > 0 {
		b.buf = b.buf[over:]
	}
	return len(p), nil
}

// Text is the kept output on one line.
func (b *boundedBuffer) Text() string {
	return strings.Join(strings.Fields(string(b.buf)), " ")
}
