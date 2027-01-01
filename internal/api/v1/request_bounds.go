package v1

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"regexp/syntax"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// The bounds of the request strings (R-API-017): every string member of a request body carries a bound in the document. A handler's
// validation applies the bound with its own code, together with every other violation of the request (R-REPO-009). The body reader,
// from the table LoadDocument builds, is the backstop for every operation before a handler decodes the body: a string beyond twice
// its bound is refused there, so no member is bounded by the size of the body alone, whatever a handler leaves unchecked.

// stringBounds is the bound of one place of a request body: the longest string it takes, and the places below it.
type stringBounds struct {
	// str is true when the place takes a string; max is its bound in characters, 0 when the document gives it none.
	str bool
	max int
	// props are the members of an object, extra the schema of a member props does not name (additionalProperties).
	props map[string]*stringBounds
	extra *stringBounds
	// items is the schema of an array's elements.
	items *stringBounds
}

// formatBound is the longest spelling of a format whose values have a length of their own, 0 for any other format.
func formatBound(format string) int {
	switch format {
	case "date-time":
		return 64 // RFC 3339 with nanoseconds and an offset is 35 characters
	case "date":
		return 10
	case "time":
		return 32
	case "uuid":
		return 36
	case "ipv4":
		return 15
	case "ipv6":
		return 45
	}
	return 0
}

// boundsBuilder resolves the schemas of one document into stringBounds, each component once.
type boundsBuilder struct {
	components map[string]any
	memo       map[string]*stringBounds
	// unbounded collects the document pointers of string schemas a request reaches that carry no bound.
	unbounded map[string]string
	// reach names the request the walk is in, for the report of an unbounded schema.
	reach string
}

func newBoundsBuilder(tree map[string]any) *boundsBuilder {
	comps, _ := tree["components"].(map[string]any)
	return &boundsBuilder{components: comps, memo: map[string]*stringBounds{}, unbounded: map[string]string{}}
}

// requestBodies returns the bounds of an operation's request body per media type; nil when it takes no body the reader parses.
func (b *boundsBuilder) requestBodies(op map[string]any, pattern string) map[string]*stringBounds {
	method, path, _ := strings.Cut(pattern, " ")
	at := "/paths/" + pointerEscape(path) + "/" + strings.ToLower(method) + "/requestBody"
	rb, _ := op["requestBody"].(map[string]any)
	if ref, ok := rb["$ref"].(string); ok {
		rb, _ = b.component(ref).(map[string]any)
		at = "/components/" + strings.TrimPrefix(ref, "#/components/")
	}
	content, _ := rb["content"].(map[string]any)
	var out map[string]*stringBounds
	for media, v := range content {
		if !parsedMedia(media) {
			continue
		}
		mt, _ := v.(map[string]any)
		schema, _ := mt["schema"].(map[string]any)
		b.reach = pattern + " " + media
		if out == nil {
			out = map[string]*stringBounds{}
		}
		out[media] = b.schema(schema, at+"/content/"+pointerEscape(media)+"/schema")
	}
	return out
}

// parsedMedia reports whether the body reader parses a request of this media type into members: JSON, JSON Merge Patch and a form.
// A body of bytes (an upload, an avatar) has no members.
func parsedMedia(media string) bool {
	switch media {
	case MediaJSON, MediaMergePatch, "application/x-www-form-urlencoded":
		return true
	}
	return false
}

// component returns the schema or body a local reference names.
func (b *boundsBuilder) component(ref string) any {
	parts := strings.Split(strings.TrimPrefix(ref, "#/components/"), "/")
	if len(parts) != 2 {
		return nil
	}
	group, _ := b.components[parts[0]].(map[string]any)
	return group[parts[1]]
}

// schema returns the bounds of a schema at the document pointer ptr.
func (b *boundsBuilder) schema(s map[string]any, ptr string) *stringBounds {
	if s == nil {
		return nil
	}
	if ref, ok := s["$ref"].(string); ok {
		if n, seen := b.memo[ref]; seen {
			return n
		}
		n := &stringBounds{}
		b.memo[ref] = n // a schema that reaches itself again gets this node
		target, _ := b.component(ref).(map[string]any)
		if t := b.schema(target, "/components/"+strings.TrimPrefix(ref, "#/components/")); t != nil {
			*n = *t
		}
		return n
	}
	n := &stringBounds{}
	if takesString(s) && s["format"] != "binary" {
		n.str = true
		if n.max = stringBound(s); n.max == 0 {
			if _, known := b.unbounded[ptr]; !known {
				b.unbounded[ptr] = b.reach
			}
		}
	}
	if props, ok := s["properties"].(map[string]any); ok {
		n.props = make(map[string]*stringBounds, len(props))
		for name, p := range props {
			ps, _ := p.(map[string]any)
			n.props[name] = b.schema(ps, ptr+"/properties/"+pointerEscape(name))
		}
	}
	if extra, ok := s["additionalProperties"].(map[string]any); ok {
		n.extra = b.schema(extra, ptr+"/additionalProperties")
	}
	if items, ok := s["items"].(map[string]any); ok {
		n.items = b.schema(items, ptr+"/items")
	}
	for _, kw := range []string{"allOf", "oneOf", "anyOf"} {
		list, _ := s[kw].([]any)
		for i, v := range list {
			vs, _ := v.(map[string]any)
			n = mergeBounds(n, b.schema(vs, ptr+"/"+kw+"/"+strconv.Itoa(i)), kw == "allOf")
		}
	}
	return n
}

// takesString reports whether a schema's type is string or a list that holds string.
func takesString(s map[string]any) bool {
	switch t := s["type"].(type) {
	case string:
		return t == "string"
	case []any:
		for _, v := range t {
			if v == "string" {
				return true
			}
		}
	}
	return false
}

// backstopFloor is the least length the reader refuses: a value a little longer than the longest valid one is a wrong value, which
// its handler names with its own code (an unknown kind, a key outside its grammar) beside the request's other violations.
const backstopFloor = 256

// backstop is the length beyond which the reader refuses a string of bound n: twice the bound, at least backstopFloor.
func backstop(n int) int { return max(2*n, backstopFloor) }

// stringBound is the longest string a string schema accepts: the least of its maxLength, the longest value of its enum or const, the
// longest match of an anchored pattern and the longest spelling of its format; 0 when none of them bounds it.
func stringBound(s map[string]any) int {
	least := 0
	take := func(n int) {
		if n > 0 && (least == 0 || n < least) {
			least = n
		}
	}
	if v, ok := s["maxLength"].(int); ok {
		take(v)
	}
	if list, ok := s["enum"].([]any); ok {
		take(longestValue(list))
	}
	if c, ok := s["const"].(string); ok {
		take(max(utf8.RuneCountInString(c), 1))
	}
	if p, ok := s["pattern"].(string); ok {
		take(patternBound(p))
	}
	if f, ok := s["format"].(string); ok {
		take(formatBound(f))
	}
	return least
}

func longestValue(list []any) int {
	longest := 0
	for _, v := range list {
		if str, ok := v.(string); ok {
			longest = max(longest, utf8.RuneCountInString(str), 1)
		}
	}
	return longest
}

// patternBound is the longest string a pattern anchored at both ends matches, in characters; 0 when the pattern is not anchored at
// both ends, repeats without an upper bound, or is not one Go's regexp/syntax parses. An unanchored pattern matches a part of a
// string, so it bounds nothing.
func patternBound(p string) int {
	re, err := syntax.Parse(p, syntax.Perl)
	if err != nil {
		return 0
	}
	re = re.Simplify()
	if !anchored(re) {
		return 0
	}
	n := matchLength(re)
	if n < 0 {
		return 0
	}
	return max(n, 1)
}

// anchored reports whether every match of re starts at the beginning and ends at the end of the text.
func anchored(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpCapture:
		return anchored(re.Sub[0])
	case syntax.OpAlternate:
		for _, s := range re.Sub {
			if !anchored(s) {
				return false
			}
		}
		return true
	case syntax.OpConcat:
		first, last := re.Sub[0], re.Sub[len(re.Sub)-1]
		return isBegin(first) && isEnd(last)
	}
	return false
}

func isBegin(re *syntax.Regexp) bool {
	return re.Op == syntax.OpBeginText || re.Op == syntax.OpBeginLine
}

func isEnd(re *syntax.Regexp) bool {
	return re.Op == syntax.OpEndText || re.Op == syntax.OpEndLine
}

// matchLength is the longest text re matches in characters, -1 when it has no bound.
func matchLength(re *syntax.Regexp) int {
	switch re.Op {
	case syntax.OpLiteral:
		return len(re.Rune)
	case syntax.OpCharClass, syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return 1
	case syntax.OpCapture:
		return matchLength(re.Sub[0])
	case syntax.OpQuest:
		return matchLength(re.Sub[0])
	case syntax.OpStar, syntax.OpPlus:
		return -1
	case syntax.OpRepeat:
		n := matchLength(re.Sub[0])
		if re.Max < 0 || n < 0 {
			return -1
		}
		return n * re.Max
	case syntax.OpConcat:
		sum := 0
		for _, s := range re.Sub {
			n := matchLength(s)
			if n < 0 {
				return -1
			}
			sum += n
		}
		return sum
	case syntax.OpAlternate:
		longest := 0
		for _, s := range re.Sub {
			n := matchLength(s)
			if n < 0 {
				return -1
			}
			longest = max(longest, n)
		}
		return longest
	}
	return 0 // anchors, word boundaries and the empty match take no characters
}

// mergeBounds combines a schema with one of its subschemas. Under allOf a string must meet both bounds, so the lesser wins; under
// oneOf and anyOf it meets one of them, so the greater wins, and an alternative without a bound leaves the place unbounded.
func mergeBounds(a, b *stringBounds, all bool) *stringBounds {
	if b == nil {
		return a
	}
	if a == nil {
		return b
	}
	out := &stringBounds{str: a.str || b.str}
	switch {
	case !a.str:
		out.max = b.max
	case !b.str:
		out.max = a.max
	case all && (a.max == 0 || (b.max != 0 && b.max < a.max)):
		out.max = b.max
	case all:
		out.max = a.max
	case a.max == 0 || b.max == 0:
		out.max = 0
	default:
		out.max = max(a.max, b.max)
	}
	if len(a.props)+len(b.props) > 0 {
		out.props = make(map[string]*stringBounds, len(a.props)+len(b.props))
		for k, v := range a.props {
			out.props[k] = v
		}
		for k, v := range b.props {
			out.props[k] = mergeBounds(out.props[k], v, all)
		}
	}
	out.extra = mergeBounds(a.extra, b.extra, all)
	out.items = mergeBounds(a.items, b.items, all)
	return out
}

// maxBoundErrors caps the members one refusal names: the answer stays small whatever the body holds.
const maxBoundErrors = 20

// under returns the bounds of the member key of an object, nil without any.
func (n *stringBounds) under(key string) *stringBounds {
	if n == nil {
		return nil
	}
	if child, named := n.props[key]; named {
		return child
	}
	return n.extra
}

// text appends a field error for a string at path that is longer than the place's bound.
func (n *stringBounds) text(val string, path jsonPath, out *[]errs.FieldError) {
	if n == nil || len(*out) >= maxBoundErrors || !n.str || n.max == 0 || utf8.RuneCountInString(val) <= backstop(n.max) {
		return
	}
	detail := "at most " + strconv.Itoa(n.max) + " characters"
	*out = append(*out, errs.AtMost(path.pointer(), int64(n.max), errs.UnitCharacters).Saying(detail))
}

// check appends a field error for every string below v that is longer than its place's bound.
func (n *stringBounds) check(v any, path *jsonPath, out *[]errs.FieldError) {
	if n == nil || len(*out) >= maxBoundErrors {
		return
	}
	switch val := v.(type) {
	case string:
		n.text(val, *path, out)
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			*path = append(*path, pathToken{key: k})
			n.under(k).check(val[k], path, out)
			*path = (*path)[:len(*path)-1]
		}
	case []any:
		*path = append(*path, pathToken{array: true})
		for i, e := range val {
			(*path)[len(*path)-1].index = i
			n.items.check(e, path, out)
		}
		*path = (*path)[:len(*path)-1]
	}
}

// tooLong is the refusal of the members check found: 422 validation_failed, one error per member at its pointer.
func tooLong(fields []errs.FieldError) error {
	return errs.E(errs.Invalid, errs.CodeValidation, fmt.Sprintf("%s is longer than the API accepts.", fields[0].Pointer),
		errs.WithFields(fields...))
}

type bodyBoundsKey struct{}

// operationBody is what the body reader holds the body of one operation to.
type operationBody struct {
	bounds map[string]*stringBounds // the texts' bounds per media type
	values int                      // the values a JSON body holds at most
}

// withBodyBounds returns the request carrying the bounds of its operation's body, which the body reader enforces.
func withBodyBounds(r *http.Request, op Operation) *http.Request {
	if op.bodies == nil {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), bodyBoundsKey{}, operationBody{op.bodies, bodyValues(op.Pattern)}))
}

// bodyBoundsFor returns the bounds of the request's body in the media type it declares, nil when its operation has none for it.
func bodyBoundsFor(r *http.Request) *stringBounds {
	b, _ := r.Context().Value(bodyBoundsKey{}).(operationBody)
	if b.bounds == nil {
		return nil
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return nil
	}
	return b.bounds[strings.ToLower(mt)]
}

// maxBodyValues bounds the values of a JSON body, the members of its objects and the elements of its arrays together (R-API-017). A body
// is held to it before anything of it is decoded.
const maxBodyValues = 100_000

// repositoryBatchValues bounds the values of a batch of repositories: as many entries as repositories.batch_limit has by default, each the
// largest repository document.
const repositoryBatchValues = repository.DefaultBatchLimit * 16_000

// bodyValues is the bound of the operation of pattern. These documents may hold more than maxBodyValues: a property set of 200 properties
// with 1,000 choices each, a repository's 1,000 claims with 100 owners each, a batch of repositories, and a Bastion's batch, whose rows
// the interface bounds.
func bodyValues(pattern string) int {
	switch pattern {
	case "POST /api/v1/property-sets", "PUT /api/v1/property-sets/{name}",
		"PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/claims":
		return 250_000
	case "POST /api/v1/projects/{projectKey}/repositories/batch-create", "POST /api/v1/projects/{projectKey}/repositories/batch-update":
		return repositoryBatchValues
	case "POST /api/v1/bastion/downloads":
		return bastionBatchValues
	}
	return maxBodyValues
}

// checkBody walks a JSON body of r once and refuses one that holds more values than its operation takes, 413, as soon as the walk meets
// the first too many, and one with a string longer than its member's bound, 422. A body the strict decoder's own walk refuses passes:
// the decoder answers it with its 400.
func checkBody(r *http.Request, body []byte) error {
	w := bodyWalk{most: maxBodyValues, bounds: bodyBoundsFor(r)}
	if b, ok := r.Context().Value(bodyBoundsKey{}).(operationBody); ok {
		w.most = b.values
	}
	err := scanBody(body, &w)
	if tooMany := w.refusal(); tooMany != nil {
		return tooMany
	}
	if err == nil && len(w.long) > 0 {
		return tooLong(w.long)
	}
	return nil
}

// checkBodyValues refuses a JSON body with more than most values, for a reader with an error shape of its own.
func checkBodyValues(body []byte, most int) *errs.Error {
	w := bodyWalk{most: most}
	_ = scanBody(body, &w) // what else is wrong with the body, its decoder says
	return w.refusal()
}

// errBodyValues ends the walk of a body with too many values.
var errBodyValues = errors.New("the body holds too many values")

// bodyWalk counts the values of a body and collects its texts longer than their places' bounds, while the scan passes them.
type bodyWalk struct {
	most   int           // the values the body may hold
	bounds *stringBounds // the bounds of the document's own place
	values int
	long   []errs.FieldError
}

// refusal is the 413 of a body that holds more values than it may, nil for any other.
func (w *bodyWalk) refusal() *errs.Error {
	if w.values <= w.most {
		return nil
	}
	return errs.E(errs.TooLarge, errs.CodeTooLarge, "The request body holds more than "+grouped(w.most)+" values.")
}

// value takes the value tok begins, at path below frames, and returns the bounds of its place.
func (w *bodyWalk) value(tok json.Token, frames []scanFrame, path jsonPath) (*stringBounds, error) {
	if w == nil {
		return nil, nil
	}
	place := w.bounds
	if n := len(frames); n > 0 {
		if w.values++; w.values > w.most {
			return nil, errBodyValues
		}
		if f := frames[n-1]; f.seen != nil {
			place = f.member
		} else if place = f.bounds; place != nil {
			place = place.items
		}
	}
	if text, ok := tok.(string); ok {
		place.text(text, path, &w.long)
	}
	return place, nil
}

// grouped writes n with a comma between each group of three digits: 100,000.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// violations are the members of a decoded request value whose strings are longer than their bounds, at most maxBoundErrors.
func violations(n *stringBounds, doc any) []errs.FieldError {
	var fields []errs.FieldError
	var path jsonPath
	n.check(doc, &path, &fields)
	return fields
}
