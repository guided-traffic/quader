package chartarchive

import (
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// AnnotationImages is the annotation by which a chart names the container images it runs (Artifact Hub's convention, Q-HELM-23): a YAML
// list of entries with `name` and `image`.
const AnnotationImages = "artifacthub.io/images"

// The bounds of the image list (R-HELM-022): the entries read and the bytes of a name or a reference.
const (
	MaxImages     = 64
	MaxImageBytes = 512
)

// Image is one entry of the annotation: the image's name in the chart (may be empty) and its reference as written.
type Image struct {
	Name  string `json:"name,omitempty"`
	Image string `json:"image"`
}

// Images is the image list a chart's annotation names, as the version's page shows it.
type Images struct {
	// List holds at most MaxImages entries, in the annotation's order.
	List []Image
	// Omitted counts the entries not taken: beyond MaxImages, without a reference, with a name or a reference above MaxImageBytes, or
	// not a mapping of text.
	Omitted int
	// Invalid says that the annotation is there and is no YAML list: no image is read of it.
	Invalid bool
}

// ImagesOf reads the image list of a chart's annotations (R-HELM-022, Q-HELM-23). The text is read as a YAML node tree; an alias is
// never followed, so an annotation within the bounds of Chart.yaml stays within its bytes. A chart without the annotation names none.
func ImagesOf(annotations map[string]string) Images {
	text, ok := annotations[AnnotationImages]
	if !ok {
		return Images{}
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(text), &doc) != nil {
		return Images{Invalid: true}
	}
	if doc.Kind == 0 { // an empty text names none
		return Images{}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.SequenceNode {
		return Images{Invalid: true}
	}
	var out Images
	for _, e := range doc.Content[0].Content {
		if len(out.List) == MaxImages {
			out.Omitted++
			continue
		}
		img, ok := imageOf(e)
		if !ok {
			out.Omitted++
			continue
		}
		out.List = append(out.List, img)
	}
	return out
}

// imageOf reads one entry: a mapping whose `name` and `image` are text within MaxImageBytes, `image` not empty; other keys are skipped.
func imageOf(n *yaml.Node) (Image, bool) {
	if n.Kind != yaml.MappingNode {
		return Image{}, false
	}
	var img Image
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		var dst *string
		switch k.Value {
		case "name":
			dst = &img.Name
		case "image":
			dst = &img.Image
		default:
			continue
		}
		if v.Kind != yaml.ScalarNode || len(v.Value) > MaxImageBytes {
			return Image{}, false
		}
		*dst = Sanitize(v.Value)
	}
	return img, img.Image != ""
}

// Sanitize makes white space a space and removes what does not print, as Helm's `sanitizeString`: Helm's validation applies it to the
// text of Chart.yaml, and the image list read out of its annotation keeps that text.
func Sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
}
