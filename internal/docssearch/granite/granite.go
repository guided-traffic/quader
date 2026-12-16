// Package granite is the docs search's embedding model (R-AGENT-017, Q-AGENT-14): ibm-granite/granite-embedding-97m-multilingual-r2
// at the revision of model.sums, on hugot's pure Go backend. A text's vector is its first token's state (the model's card pools by
// CLS, which hugot's feature extraction pipeline does not), L2-normalised; a query and a document are embedded alike.
//
// The release builds the binary with GOEXPERIMENT=simd, which gives the Go backend its SIMD and assembly kernels (AVX2 and AVX-512 on
// amd64, NEON on arm64), and with the build tag NODOWNLOAD, which leaves hugot's model downloader out: the model's files come with
// the image, and Load checks each against its SHA-256 before it reads any.
//
// Load builds the pipeline from hugot's packages backends and pipelines, not from hugot's Session: the package hugot links the CUDA
// backend, whose loader (purego) makes the binary dynamically linked against the C library, and the image's distroless base has none.
// The Go backend alone keeps quader-docs-search a static binary like every other of the release.
package granite

import (
	"bufio"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	_ "github.com/gomlx/compute/gobackend" // the pure Go backend, registered by its import
	"github.com/knights-analytics/hugot/backends"
	"github.com/knights-analytics/hugot/options"
	"github.com/knights-analytics/hugot/pipelines"
	"github.com/knights-analytics/hugot/util/fileutil"

	"github.com/guided-traffic/quader/internal/docssearch"
)

// Dimensions is the length of the model's vectors.
const Dimensions = 384

// MaxTokens is where a text is cut, as sentence-transformers' max_seq_length of the measurement; no chunk of the manual is longer
// than the largest sequence bucket.
const MaxTokens = 512

// onnxFile is the graph hugot runs, below the model's directory.
const onnxFile = "onnx/model.onnx"

//go:embed model.sums
var sums string

// The shapes of model.sums' repository, revision and licence (an SPDX identifier).
var (
	pinRepository = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	pinRevision   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	pinLicense    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+-]*$`)
)

// File is a file of the model with its SHA-256.
type File struct {
	Path   string
	SHA256 string
}

// Pin is the model's repository, revision, licence and files, as model.sums names them.
type Pin struct {
	Repository string
	Revision   string
	// License is the licence's SPDX identifier.
	License string
	Files   []File
}

// Pinned is the release's model.
func Pinned() Pin {
	p, err := parseSums(sums)
	if err != nil {
		panic(err)
	}
	return p
}

// Model is the identity the index records.
func (p Pin) Model() docssearch.Model {
	return docssearch.Model{Name: p.Repository + "@" + p.Revision, Dimensions: Dimensions}
}

func parseSums(text string) (Pin, error) {
	var p Pin
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, " ")
		value = strings.TrimSpace(value)
		switch {
		case !ok || value == "":
			return Pin{}, fmt.Errorf("granite: model.sums: the line %q is no pin", line)
		case key == "repository":
			p.Repository = value
		case key == "revision":
			p.Revision = value
		case key == "license":
			p.License = value
		case len(key) == 64:
			if filepath.IsAbs(value) || strings.Contains(value, "..") {
				return Pin{}, fmt.Errorf("granite: model.sums: %q is no path below the model's directory", value)
			}
			p.Files = append(p.Files, File{Path: value, SHA256: key})
		default:
			return Pin{}, fmt.Errorf("granite: model.sums: the line %q is no pin", line)
		}
	}
	if !pinRepository.MatchString(p.Repository) || !pinRevision.MatchString(p.Revision) || !pinLicense.MatchString(p.License) ||
		len(p.Files) == 0 {
		return Pin{}, errors.New("granite: model.sums names no repository <owner>/<name>, revision of 40 hex digits, licence and files")
	}
	return p, nil
}

// Verify checks every file of the pin in dir against its SHA-256 and names each that is missing or differs. The files are opened
// below dir only (os.Root), whatever a path or a link in dir says.
func (p Pin) Verify(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("granite: the model's directory: %w", err)
	}
	defer func() { _ = root.Close() }()
	var problems []error
	for _, f := range p.Files {
		got, err := sha256File(root, f.Path)
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf("granite: %s: %w", f.Path, err))
		case got != f.SHA256:
			problems = append(problems, fmt.Errorf("granite: %s has the SHA-256 %s, the pin %s", f.Path, got, f.SHA256))
		}
	}
	return errors.Join(problems...)
}

func sha256File(root *os.Root, name string) (string, error) {
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Embedder runs the model. It is not safe for concurrent use; docssearch.Index serialises its queries.
type Embedder struct {
	model    docssearch.Model
	opts     *options.Options
	backend  *backends.Model
	pipeline *pipelines.FeatureExtractionPipeline
	cancel   context.CancelFunc
}

// Load verifies the pinned files in dir and loads the model on the Go backend, as hugot.NewGoSession and hugot.NewPipeline would.
func Load(ctx context.Context, dir string) (*Embedder, error) {
	pin := Pinned()
	if err := pin.Verify(dir); err != nil {
		return nil, err
	}
	opts := options.Defaults()
	opts.Backend = options.BackendGo
	for _, o := range []options.WithOption{
		// The shapes the Go backend compiles a graph for.
		options.WithGoMLXSequenceBuckets([]int{32, 64, 128, 256, MaxTokens}),
		options.WithGoMLXBatchBuckets([]int{1, 8}),
	} {
		if err := o(opts); err != nil {
			return nil, fmt.Errorf("granite: the Go backend: %w", err)
		}
	}
	ctx, cancel := context.WithCancel(fileutil.WithFileSystem(ctx, opts.FileSystem))
	model, err := backends.LoadModel(ctx, dir, onnxFile, opts, false)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("granite: the model: %w", err)
	}
	// The graph does not build with dynamic axes (an attention mask's broadcast), and hugot would find that out at the first call and
	// print it to stdout before it retries with concrete shapes. The executor runs with concrete, padded shapes from the start.
	if g := model.GoMLXModel; g != nil && g.DynamicAxesEnabled {
		g.DynamicAxesEnabled = false
		g.PaddingEnabled = true
		if err := g.ResetExec(); err != nil {
			cancel()
			return nil, errors.Join(fmt.Errorf("granite: the executor: %w", err), model.Close())
		}
	}
	pl, err := pipelines.NewFeatureExtractionPipeline(ctx, backends.PipelineConfig[*pipelines.FeatureExtractionPipeline]{
		ModelPath:    dir,
		Name:         "granite",
		OnnxFilename: onnxFile,
	}, model)
	if err != nil {
		cancel()
		return nil, errors.Join(fmt.Errorf("granite: the pipeline: %w", err), model.Close())
	}
	pl.Model.Tokenizer.MaxAllowedTokens = MaxTokens
	return &Embedder{model: pin.Model(), opts: opts, backend: model, pipeline: pl, cancel: cancel}, nil
}

// Model is the pinned model.
func (e *Embedder) Model() docssearch.Model { return e.model }

// Embed returns each text's first token's state, L2-normalised.
func (e *Embedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	raw, err := e.pipeline.RunRaw(ctx, texts)
	if err != nil {
		return nil, err
	}
	if raw.HiddenStates == nil || len(raw.HiddenStates) != len(texts) {
		return nil, fmt.Errorf("granite: the output %s is no sequence of token states per text (%s)", raw.OutputName, raw.Dimensions.String())
	}
	out := make([][]float32, len(texts))
	for i, states := range raw.HiddenStates {
		if len(states) == 0 || len(states[0]) != Dimensions {
			return nil, fmt.Errorf("granite: the output of text %d is no %d-dimensional state", i, Dimensions)
		}
		out[i] = docssearch.Normalize(states[0])
	}
	return out, nil
}

// Close releases the model and the backend.
func (e *Embedder) Close() error {
	err := e.backend.Close()
	if e.opts.BackendOptions != nil {
		err = errors.Join(err, e.opts.BackendOptions.Destroy())
	}
	e.cancel()
	return err
}

// cardQueries, cardDocs and cardScores are the similarity example of the model's card ("Usage with Sentence Transformers"), with
// the scores the card prints.
var (
	cardQueries = [...]string{
		"What is the tallest mountain in Japan?",
		"Wer hat das Lied Achy Breaky Heart geschrieben?",
		"ドイツの首都はどこですか？",
	}
	cardDocs = [...]string{
		"富士山は、静岡県と山梨県にまたがる活火山で、標高3776.12 mで日本最高峰の独立峰である。",
		"Achy Breaky Heart is a country song written by Don Von Tress. Originally titled Don't Tell My Heart and performed by The Marcy Brothers in 1991.",
		"Berlin ist die Hauptstadt und ein Land der Bundesrepublik Deutschland. Die Stadt ist mit rund 3,7 Millionen Einwohnern die bevölkerungsreichste Kommune Deutschlands.",
	}
	cardScores = [3][3]float32{{0.8869, 0.6658, 0.7213}, {0.6792, 0.9577, 0.6420}, {0.7534, 0.6771, 0.9112}}
)

// CardTolerance is how far a similarity of the card's example may lie from the card's: the card prints four decimals, and the
// measurement of Q-AGENT-14 met each to 0.0000.
const CardTolerance = 0.002

// CheckCard embeds the card's example and compares its nine similarities with the card's: the check that the graph, the tokenizer
// and the pooling give the model's vectors on this machine. It answers the largest difference.
func CheckCard(ctx context.Context, e docssearch.Embedder) (float32, error) {
	q, err := e.Embed(ctx, cardQueries[:])
	if err != nil {
		return 0, fmt.Errorf("granite: the card's queries: %w", err)
	}
	d, err := e.Embed(ctx, cardDocs[:])
	if err != nil {
		return 0, fmt.Errorf("granite: the card's documents: %w", err)
	}
	var worst float32
	for i := range q {
		for j := range d {
			var s float32
			for k := range q[i] {
				s += q[i][k] * d[j][k]
			}
			worst = max(worst, abs(s-cardScores[i][j]))
		}
	}
	if worst > CardTolerance {
		return worst, fmt.Errorf("granite: a similarity of the card's example lies %.4f from the card's, more than %.3f: the model does not run as its card says", worst, CardTolerance)
	}
	return worst, nil
}

func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}
