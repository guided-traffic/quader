package docssearch

import (
	"context"
	"math"
	"strconv"
	"strings"
)

// Embedder turns texts into vectors. The release's is granite on hugot (internal/docssearch/granite, R-AGENT-017); the tests use a
// deterministic stub, so no model runs in CI.
type Embedder interface {
	// Model names the model and its pinned revision, and the length of its vectors; the index records both, and the search refuses
	// an index whose model differs.
	Model() Model
	// Embed returns one vector of Model().Dimensions per text, L2-normalised, in the order of texts.
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// Model identifies an embedding model.
type Model struct {
	// Name is the model's repository and its revision, `<repository>@<revision>`.
	Name       string
	Dimensions int
}

func (m Model) String() string { return m.Name + " (" + strconv.Itoa(m.Dimensions) + " dimensions)" }

// Normalize scales v to length 1; the zero vector stays zero.
func Normalize(v []float32) []float32 {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	out := make([]float32, len(v))
	if s == 0 {
		return out
	}
	n := float32(math.Sqrt(s))
	for i, x := range v {
		out[i] = x / n
	}
	return out
}

// vectorLiteral is v as pgvector's text form, `[x,y,…]`, which the statements cast to halfvec.
func vectorLiteral(v []float32) string {
	var b strings.Builder
	b.Grow(len(v) * 10)
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'g', 7, 32))
	}
	b.WriteByte(']')
	return b.String()
}
