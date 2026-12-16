package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// cardExample is the similarity example of a model's card with the scores the card prints: the check that the ONNX graph, the
// tokenizer, the pooling and the query prefix give the reference's vectors.
type cardExample struct {
	queries, docs []string
	want          [][]float32
}

var cardExamples = map[string]cardExample{
	// granite's card, "Usage with Sentence Transformers"; its queries carry no prefix.
	"granite": {
		queries: []string{
			"What is the tallest mountain in Japan?",
			"Wer hat das Lied Achy Breaky Heart geschrieben?",
			"ドイツの首都はどこですか？",
		},
		docs: []string{
			"富士山は、静岡県と山梨県にまたがる活火山で、標高3776.12 mで日本最高峰の独立峰である。",
			"Achy Breaky Heart is a country song written by Don Von Tress. Originally titled Don't Tell My Heart and performed by The Marcy Brothers in 1991.",
			"Berlin ist die Hauptstadt und ein Land der Bundesrepublik Deutschland. Die Stadt ist mit rund 3,7 Millionen Einwohnern die bevölkerungsreichste Kommune Deutschlands.",
		},
		want: [][]float32{{0.8869, 0.6658, 0.7213}, {0.6792, 0.9577, 0.6420}, {0.7534, 0.6771, 0.9112}},
	},
	// Qwen3-Embedding's card (and onnx-community's), queries with the web search instruction.
	"qwen3": {
		queries: []string{"What is the capital of China?", "Explain gravity"},
		docs: []string{
			"The capital of China is Beijing.",
			"Gravity is a force that attracts two bodies towards each other. It gives weight to physical objects and is responsible for the movement of planets around the sun.",
		},
		want: [][]float32{{0.7646, 0.1414}, {0.1355, 0.6000}},
	},
}

// runProbe loads a model, prints its graph's inputs and outputs and compares the card example's similarities with the card's.
func runProbe(ctx context.Context, root, name string) error {
	start := time.Now()
	e, err := newEmbedder(ctx, root, name)
	if err != nil {
		return err
	}
	defer func() { _ = e.close() }()
	fmt.Printf("loaded %s in %s\n", name, time.Since(start).Round(time.Millisecond))
	for _, l := range e.inputs() {
		fmt.Println(" ", l)
	}
	ex := cardExamples[name]
	start = time.Now()
	q, err := e.embed(ctx, ex.queries, true)
	if err != nil {
		return fmt.Errorf("embed queries: %w", err)
	}
	d, err := e.embed(ctx, ex.docs, false)
	if err != nil {
		return fmt.Errorf("embed documents: %w", err)
	}
	fmt.Printf("embedded %d texts in %s, %d dimensions\n", len(q)+len(d), time.Since(start).Round(time.Millisecond), len(q[0]))
	var worst float32
	for i := range q {
		var got, want []string
		for j := range d {
			s := dot(q[i], d[j])
			got = append(got, fmt.Sprintf("%.4f", s))
			want = append(want, fmt.Sprintf("%.4f", ex.want[i][j]))
			worst = max(worst, abs32(s-ex.want[i][j]))
		}
		fmt.Printf("  query %d: got %s, card %s\n", i, strings.Join(got, " "), strings.Join(want, " "))
	}
	fmt.Printf("largest difference to the card: %.4f\n", worst)
	return nil
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}
