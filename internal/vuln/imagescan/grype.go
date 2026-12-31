package imagescan

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
)

// Grype is the analyser of the unit vuln-scanner-grype (R-VULN-057, ADR-371): the program quader-grype, built from Grype's and Syft's
// libraries and shipped in the release image. An analysis is a process of its own, as Trivy's is; a detection goes to a detector that
// keeps the database open, because Grype hashes the whole database file, about 3.8 GB, each time a process opens it (measured 7 to 13 s,
// R-VULN-046). There is one detector per database directory, started at its first detection, sent one detection at a time, and killed
// with its process group when a detection overruns its time or is cancelled, when its database's directory is gone, and when the
// scanner stops; the next detection starts a new one.
type Grype struct {
	// Binary is the path of quader-grype.
	Binary string
	// AnalyserVersion names what makes an analysis and matches it,
	// "0.124.0+syft.1.58.0.stereoscope.0.4.3.rpmdb.0.2.2.readers.1a2b3c4d.settings.1", read once by [NewGrype] (Q-VULN-396, Q-VULN-16600,
	// Q-VULN-64180).
	AnalyserVersion string
	// Scratch is the directory the detectors' working directories are made in (vulnerabilities.images.scan_dir).
	Scratch string

	mu    sync.Mutex
	procs map[string]*detectorProc
}

var (
	_ Analyser      = (*Grype)(nil)
	_ FactsDetector = (*Grype)(nil)
)

// DetectorDirPrefix names a detector's working directory below scan_dir; a scanner that starts removes what one that stopped left.
const DetectorDirPrefix = "detector-"

// CodeDistributionUnsupported ends a detection whose analysis names a distribution the database holds no record of: none of its packages
// can match, so no finding would prove nothing (R-VULN-057). Terminal, judged under the database in use: the next database is tried.
const CodeDistributionUnsupported = "distribution_unsupported"

// NewGrype checks that the program runs and reads its versions.
func NewGrype(ctx context.Context, binary, scratch string) (*Grype, error) {
	g := &Grype{Binary: binary, Scratch: scratch, procs: map[string]*detectorProc{}}
	out, err := runTool(ctx, binary, os.TempDir(), Limits{Timeout: time.Minute, StderrBytes: 4 << 10}, []string{"version"})
	if err != nil {
		return nil, fmt.Errorf("the analyser %s does not run: %w", binary, err)
	}
	var v grypeVersions
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("the analyser %s reports no versions: %w", binary, err)
	}
	if g.AnalyserVersion, err = v.analyserVersion(); err != nil {
		return nil, fmt.Errorf("the analyser %s: %w", binary, err)
	}
	return g, nil
}

// grypeVersions are the versions `quader-grype version` answers: of Grype, which matches, of Syft, which makes the analysis, of the two
// libraries by which Syft reads layers and an RPM database, the fingerprint of the further ones that unpack or parse an image's files, and
// the revision of Quader's own settings of the analysis.
type grypeVersions struct {
	Grype       string `json:"grype"`
	Syft        string `json:"syft"`
	Stereoscope string `json:"stereoscope"`
	RPMDB       string `json:"rpmdb"`
	Readers     string `json:"readers"`
	Settings    string `json:"settings"`
}

// analyserVersion is the analyser's version of the tool grype (Q-VULN-396, Q-VULN-16600, Q-VULN-64180): Grype's, with the rest as the build metadata of a
// semantic version, so that a new one of any makes a stored analysis outdated. An answer without one of them, or one that does not fit the
// grammar of an analyser version, is refused whole: a cut version could equal another's.
func (g grypeVersions) analyserVersion() (string, error) {
	if g.Grype == "" || g.Syft == "" || g.Stereoscope == "" || g.RPMDB == "" || g.Readers == "" || g.Settings == "" {
		return "", fmt.Errorf("it names Grype %q, Syft %q, stereoscope %q, go-rpmdb %q, the readers %q and the settings %q, and each must have a version",
			g.Grype, g.Syft, g.Stereoscope, g.RPMDB, g.Readers, g.Settings)
	}
	v := g.Grype + "+syft." + g.Syft + ".stereoscope." + g.Stereoscope + ".rpmdb." + g.RPMDB + ".readers." + g.Readers + ".settings." + g.Settings
	if !ValidAnalyserVersion(v) {
		return "", fmt.Errorf("the version %q (%d characters) is no analyser version of at most %d letters, digits and . + _ ~ -", v, len(v), MaxAnalyserVersion)
	}
	return v, nil
}

// Version implements [Analyser].
func (g *Grype) Version() string { return g.AnalyserVersion }

// Tool names the tool (ToolOf).
func (g *Grype) Tool() string { return ToolGrype }

// WorkRoom is the room of the layers Syft materializes uncompressed while it analyses (RoomOf).
func (g *Grype) WorkRoom(c Contents) int64 { return c.Uncompressed }

// Analyse implements [Analyser]: Syft's CycloneDX analysis of the layout, in a process of its own.
func (g *Grype) Analyse(ctx context.Context, layout, sbom, scratch string, lim Limits) error {
	if _, err := runTool(ctx, g.Binary, scratch, lim, []string{"analyse", "--layout", layout, "--out", sbom}); err != nil {
		return err
	}
	return checkOutput(sbom, lim.OutputBytes)
}

// Detect implements [Analyser].
func (g *Grype) Detect(ctx context.Context, sbom, out, scratch, database string, lim Limits) error {
	_, err := g.DetectFacts(ctx, sbom, out, scratch, database, lim)
	return err
}

// DetectFacts sends the detection to the database's detector, with the distribution the analysis names (DistroHint).
func (g *Grype) DetectFacts(ctx context.Context, sbom, out, _, database string, lim Limits) (DetectFacts, error) {
	hint, err := DistroHintFile(sbom)
	if err != nil {
		return DetectFacts{}, &ScanError{Code: CodeAnalyserFailed, Detail: "the analysis does not read: " + err.Error(), RefusedAnalysis: true}
	}
	p, err := g.detector(ctx, database, lim)
	if err != nil {
		return DetectFacts{}, err
	}
	ans, err := p.ask(ctx, detectorRequest{SBOM: sbom, Out: out, Distro: hint}, lim.Timeout)
	if err != nil {
		g.drop(database, p)
		return DetectFacts{}, err
	}
	switch {
	case ans.Error != "":
		return DetectFacts{}, &ScanError{Code: CodeAnalyserFailed, Detail: cut(ans.Error, 512), RefusedAnalysis: true}
	case ans.DistroCovered != nil && !*ans.DistroCovered:
		return DetectFacts{}, &ScanError{
			Code: CodeDistributionUnsupported, Terminal: true,
			Detail: "the database holds no record of the image's distribution " + hint + ": none of its packages could match",
		}
	}
	if err := checkOutput(out, lim.OutputBytes); err != nil {
		return DetectFacts{}, err
	}
	return DetectFacts{EOL: ans.DistroEOL}, nil
}

// PIDs are the process IDs of the running detectors: the scanner's reaper spares them (Q-ARCH-530).
func (g *Grype) PIDs() []int {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]int, 0, len(g.procs))
	for _, p := range g.procs {
		out = append(out, p.cmd.Process.Pid)
	}
	return out
}

// Close kills every detector.
func (g *Grype) Close() {
	g.mu.Lock()
	procs := g.procs
	g.procs = map[string]*detectorProc{}
	g.mu.Unlock()
	for _, p := range procs {
		p.kill()
	}
}

// detector returns the database's detector, starting it when none runs, and kills the detectors of databases whose directory is gone.
func (g *Grype) detector(ctx context.Context, database string, lim Limits) (*detectorProc, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.procs == nil {
		g.procs = map[string]*detectorProc{}
	}
	for dir, p := range g.procs {
		if _, err := os.Stat(dir); err != nil || p.dead() {
			p.kill()
			delete(g.procs, dir)
		}
	}
	if p := g.procs[database]; p != nil {
		return p, nil
	}
	p, err := startDetector(ctx, g.Binary, g.Scratch, database, lim)
	if err != nil {
		return nil, err
	}
	g.procs[database] = p
	return p, nil
}

func (g *Grype) drop(database string, p *detectorProc) {
	p.kill()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.procs[database] == p {
		delete(g.procs, database)
	}
}

// detectorRequest and detectorAnswer are the lines of quader-grype detect.
type detectorRequest struct {
	SBOM   string `json:"sbom"`
	Out    string `json:"out"`
	Distro string `json:"distro,omitempty"`
}

type detectorAnswer struct {
	Ready         bool   `json:"ready"`
	OK            bool   `json:"ok"`
	DistroCovered *bool  `json:"distroCovered"`
	DistroEOL     bool   `json:"distroEol"`
	Error         string `json:"error"`
}

// maxAnswerBytes bounds one line of the detector.
const maxAnswerBytes = 64 << 10

type detectorProc struct {
	cmd   *exec.Cmd
	work  string
	stdin io.WriteCloser
	lines chan []byte
	done  chan struct{}
	// mu holds the detector for one detection at a time.
	mu       sync.Mutex
	killOnce sync.Once
}

// startDetector starts quader-grype detect for the database's directory with an empty environment, a working directory of its own and a
// process group of its own, and waits for its first line, which says whether the database opened.
func startDetector(ctx context.Context, binary, scratch, database string, lim Limits) (*detectorProc, error) {
	if err := os.MkdirAll(scratch, 0o700); err != nil { //nolint:gosec // the scanner's own scratch directory, from its configuration
		return nil, err
	}
	work, err := os.MkdirTemp(scratch, DetectorDirPrefix)
	if err != nil {
		return nil, err
	}
	// The detector outlives the detection that starts it: kill stops it with its process group, never the caller's context.
	//nolint:gosec,noctx // the binary comes from the configuration and the database's directory from the scanner, not from a caller.
	cmd := exec.Command(binary, "detect", "--db", database)
	cmd.Dir = work
	cmd.Env = []string{"HOME=" + work, "TMPDIR=" + work, "PATH="}
	if lim.MemoryBytes > 0 {
		cmd.Env = append(cmd.Env, "GOMEMLIMIT="+strconv.FormatInt(lim.MemoryBytes, 10))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = os.RemoveAll(work) //nolint:gosec // the directory MkdirTemp made above
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = os.RemoveAll(work) //nolint:gosec // the directory MkdirTemp made above
		return nil, err
	}
	stderr := &boundedBuffer{limit: 4 << 10}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(work) //nolint:gosec // the directory MkdirTemp made above
		return nil, &ScanError{Code: CodeAnalyserFailed, Detail: err.Error()}
	}
	p := &detectorProc{cmd: cmd, work: work, stdin: stdin, lines: make(chan []byte, 1), done: make(chan struct{})}
	if err := limitFileSize(cmd.Process.Pid, lim.FileBytes); err != nil {
		p.kill()
		return nil, &ScanError{Code: CodeAnalyserFailed, Detail: "the detector's file size limit could not be set: " + err.Error()}
	}
	p.watch(observability.LoggerFrom(ctx), stdout)
	ans, err := p.next(ctx, lim.Timeout)
	switch {
	case err != nil:
		p.kill()
		return nil, err
	case !ans.Ready:
		p.kill()
		return nil, &ScanError{Code: CodeAnalyserFailed, Detail: "the detector did not open the database: " + cut(ans.Error+" "+stderr.Text(), 512)}
	}
	return p, nil
}

// watch reads the started detector's output and waits for its end. The closed lines read as the detector's end; a detector whose reader
// panicked is stopped, for nobody reads its answers any more.
func (p *detectorProc) watch(log *slog.Logger, stdout io.Reader) {
	panics.Go(log, "the reader of a detector", func() { p.read(stdout) }, func(err error) {
		close(p.lines)
		if err != nil {
			p.kill()
		}
	})
	panics.Go(log, "the wait for a detector", func() { _ = p.cmd.Wait() }, func(error) { close(p.done) })
}

// read passes each line of the detector to lines, and ends with the detector's output.
func (p *detectorProc) read(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4<<10), maxAnswerBytes)
	for sc.Scan() {
		line := append([]byte(nil), sc.Bytes()...)
		select {
		case p.lines <- line:
		case <-p.done:
			return
		}
	}
}

// next waits for the detector's next line within timeout (0 for none) and the context.
func (p *detectorProc) next(ctx context.Context, timeout time.Duration) (detectorAnswer, error) {
	var tc <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		tc = t.C
	}
	select {
	case line, ok := <-p.lines:
		if !ok {
			return detectorAnswer{}, &ScanError{Code: CodeAnalyserFailed, Detail: "the detector ended"}
		}
		var a detectorAnswer
		if err := json.Unmarshal(line, &a); err != nil {
			return detectorAnswer{}, &ScanError{Code: CodeAnalyserFailed, Detail: "the detector's answer is no JSON line"}
		}
		return a, nil
	case <-tc:
		return detectorAnswer{}, &ScanError{Code: CodeTimeout, Detail: "the detector did not answer within its time limit"}
	case <-ctx.Done():
		return detectorAnswer{}, context.Cause(ctx)
	}
}

// ask sends one detection and waits for its answer. A detection that overruns or is cancelled leaves the detector in the middle of it,
// so the caller kills it.
func (p *detectorProc) ask(ctx context.Context, req detectorRequest, timeout time.Duration) (detectorAnswer, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	line, err := json.Marshal(req)
	if err != nil {
		return detectorAnswer{}, err
	}
	if _, err := p.stdin.Write(append(line, '\n')); err != nil {
		return detectorAnswer{}, &ScanError{Code: CodeAnalyserFailed, Detail: "the detector does not read: " + err.Error()}
	}
	a, err := p.next(ctx, timeout)
	if err != nil {
		return a, err
	}
	if !a.OK && a.Error == "" {
		return a, &ScanError{Code: CodeAnalyserFailed, Detail: "the detector's answer says nothing"}
	}
	return a, nil
}

func (p *detectorProc) dead() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// kill ends the detector's process group and removes its working directory.
func (p *detectorProc) kill() {
	p.killOnce.Do(func() {
		_ = p.stdin.Close()
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-p.done:
		case <-time.After(5 * time.Second):
		}
		_ = os.RemoveAll(p.work) //nolint:gosec // the detector's own directory, made by MkdirTemp
	})
}

// distroPart is the grammar a distribution's name and version must have to be passed to the detector.
var (
	distroName    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	distroVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~-]{0,63}$`)
)

// DistroHint reads the distribution an analysis names, "<name>:<version>", from its operating-system component (in metadata.component or
// among the top-level components; Syft and Trivy both write one), or "" when it names none. Grype is always given it: on a document whose
// package URLs carry no distribution (Trivy's) it matches nothing without it, and exits as if the image were clean (R-VULN-057).
func DistroHint(r io.Reader, limit int64) (string, error) {
	type component struct {
		Type    string `json:"type"`
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	var doc struct {
		Metadata struct {
			Component *component `json:"component"`
		} `json:"metadata"`
		Components []component `json:"components"`
	}
	dec := json.NewDecoder(io.LimitReader(r, limit+1))
	if err := dec.Decode(&doc); err != nil {
		return "", err
	}
	all := doc.Components
	if doc.Metadata.Component != nil {
		all = append([]component{*doc.Metadata.Component}, all...)
	}
	for _, c := range all {
		if c.Type == "operating-system" && distroName.MatchString(c.Name) && distroVersion.MatchString(c.Version) {
			return c.Name + ":" + c.Version, nil
		}
	}
	return "", nil
}

// DistroHintFile is DistroHint of a stored analysis on the disk, within MaxReportBytes.
func DistroHintFile(path string) (string, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return DistroHint(f, MaxReportBytes)
}
