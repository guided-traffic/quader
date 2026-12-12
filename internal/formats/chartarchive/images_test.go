package chartarchive

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestR_HELM_022_TheImageAnnotationIsReadWithinItsBounds: the annotation artifacthub.io/images is a YAML list of name and image, read
// in its order; at most 64 entries are taken, an entry with a name or a reference above 512 bytes, without a reference or of another
// shape is left out and counted, an alias is not followed, a text that is no list names none and says so, and a chart without the
// annotation names none (R-HELM-022, Q-HELM-23). Texts of a few bytes to 4 KiB; microseconds.
func TestR_HELM_022_TheImageAnnotationIsReadWithinItsBounds(t *testing.T) {
	two := "- name: gateway\n  image: registry.example.com/gateway:2.4.1\n  whitelisted: true\n- image: registry.example.com/sidecar:1.0\n"
	got := ImagesOf(map[string]string{AnnotationImages: two})
	want := []Image{{Name: "gateway", Image: "registry.example.com/gateway:2.4.1"}, {Image: "registry.example.com/sidecar:1.0"}}
	if !slices.Equal(got.List, want) || got.Omitted != 0 || got.Invalid {
		t.Fatalf("two images: %+v", got)
	}
	var many strings.Builder
	for i := range MaxImages + 1 {
		fmt.Fprintf(&many, "- image: r.example.com/i%d:1\n", i)
	}
	if got := ImagesOf(map[string]string{AnnotationImages: many.String()}); len(got.List) != MaxImages || got.Omitted != 1 {
		t.Fatalf("65 entries: %d taken, %d omitted", len(got.List), got.Omitted)
	}
	long := strings.Repeat("a", MaxImageBytes+1)
	mixed := "- {name: " + long + ", image: r.example.com/a:1}\n- {name: no-image}\n- just text\n- &x {image: r.example.com/b:1}\n- *x\n" +
		"- {image: [r.example.com/c:1]}\n- {image: r.example.com/d:1}\n"
	got = ImagesOf(map[string]string{AnnotationImages: mixed})
	if !slices.Equal(got.List, []Image{{Image: "r.example.com/b:1"}, {Image: "r.example.com/d:1"}}) || got.Omitted != 5 {
		t.Fatalf("mixed entries: %+v", got)
	}
	for name, text := range map[string]string{"a mapping": "image: r.example.com/a:1\n", "not YAML": "- [", "text": "r.example.com/a:1"} {
		if got := ImagesOf(map[string]string{AnnotationImages: text}); !got.Invalid || len(got.List) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for name, a := range map[string]map[string]string{"no annotation": nil, "empty": {AnnotationImages: ""}} {
		if got := ImagesOf(a); got.Invalid || len(got.List) != 0 || got.Omitted != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
