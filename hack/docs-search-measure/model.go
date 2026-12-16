package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"

	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/options"
	"github.com/knights-analytics/hugot/pipelines"
)

// pooling is how a model turns its token states into one vector, as its sentence-transformers configuration (1_Pooling) says.
type pooling int

const (
	poolCLS  pooling = iota // granite: the first token's state
	poolLast                // Qwen3: the last real token's state (the tokenizer appends <|endoftext|>)
)

// modelSpec names a model's directory under the models root and how its vectors are made.
type modelSpec struct {
	name        string
	dir         string
	onnx        string
	pool        pooling
	queryPrefix string // prepended to a query, never to a document
}

// qwen3QueryPrefix is the query prompt of Qwen3-Embedding's config_sentence_transformers.json (the model card's
// get_detailed_instruct with the web search task).
const qwen3QueryPrefix = "Instruct: Given a web search query, retrieve relevant passages that answer the query\nQuery:"

var models = map[string]modelSpec{
	"granite": {name: "granite", dir: "granite", onnx: "onnx/model.onnx", pool: poolCLS},
	"qwen3":   {name: "qwen3", dir: "qwen3-st", onnx: "model.onnx", pool: poolLast, queryPrefix: qwen3QueryPrefix},
}

// embedder runs one model on hugot's pure Go backend.
type embedder struct {
	spec     modelSpec
	session  *hugot.Session
	pipeline *pipelines.FeatureExtractionPipeline
}

// sequenceBuckets bound the shapes the Go backend compiles a graph for; a chunk is at most maxTokens long.
var (
	sequenceBuckets = []int{32, 64, 128, 256, 512}
	batchBuckets    = []int{1, 8}
)

const maxTokens = 512

func newEmbedder(ctx context.Context, root, name string) (*embedder, error) {
	spec, ok := models[name]
	if !ok {
		return nil, fmt.Errorf("unknown model %q", name)
	}
	session, err := hugot.NewGoSession(ctx,
		options.WithGoMLXSequenceBuckets(sequenceBuckets),
		options.WithGoMLXBatchBuckets(batchBuckets))
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}
	p, err := session.NewPipeline(hugot.FeatureExtractionConfig{
		ModelPath:    filepath.Join(root, spec.dir),
		Name:         spec.name,
		OnnxFilename: spec.onnx,
	})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("pipeline %s: %w", name, err), session.Destroy())
	}
	// Truncate like sentence-transformers' max_seq_length: no chunk is longer than the largest bucket.
	p.Model.Tokenizer.MaxAllowedTokens = maxTokens
	return &embedder{spec: spec, session: session, pipeline: p}, nil
}

func (e *embedder) close() error { return e.session.Destroy() }

// tokens counts the tokens the model's tokenizer makes of text, special tokens included.
func (e *embedder) tokens(text string) int {
	return len(e.pipeline.Model.Tokenizer.GoTokenizer.Tokenizer.EncodeWithAnnotations(text).IDs)
}

// inputs describes the ONNX graph's inputs and outputs, for the probe.
func (e *embedder) inputs() []string {
	var out []string
	for _, in := range e.pipeline.Model.InputsMeta {
		out = append(out, "in  "+in.Name+" "+in.Dimensions.String())
	}
	for _, o := range e.pipeline.Model.OutputsMeta {
		out = append(out, "out "+o.Name+" "+o.Dimensions.String())
	}
	return out
}

// embed returns one L2-normalised vector per text; query adds the model's query prefix.
func (e *embedder) embed(ctx context.Context, texts []string, query bool) ([][]float32, error) {
	in := texts
	if query && e.spec.queryPrefix != "" {
		in = make([]string, len(texts))
		for i, t := range texts {
			in[i] = e.spec.queryPrefix + t
		}
	}
	raw, err := e.pipeline.RunRaw(ctx, in)
	if err != nil {
		return nil, err
	}
	if raw.HiddenStates == nil {
		return nil, fmt.Errorf("output %s is not a sequence of token states (%s)", raw.OutputName, raw.Dimensions.String())
	}
	out := make([][]float32, len(in))
	for i, states := range raw.HiddenStates {
		var v []float32
		switch e.spec.pool {
		case poolCLS:
			v = states[0]
		case poolLast:
			n := e.tokens(in[i])
			if n > len(states) {
				n = len(states)
			}
			v = states[n-1]
		}
		out[i] = normalize(v)
	}
	return out, nil
}

func normalize(v []float32) []float32 {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	n := float32(math.Sqrt(s))
	out := make([]float32, len(v))
	if n == 0 {
		return out
	}
	for i, x := range v {
		out[i] = x / n
	}
	return out
}

func dot(a, b []float32) float32 {
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
