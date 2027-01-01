package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
)

const (
	// maxLogDepth is how many levels of objects [splitDetails] opens, and maxLogName the longest name of a member it repeats in a part: a
	// deeper object, or one with a longer name, is named by its size and its digest. Both keep the names of a part far below its room.
	maxLogDepth = 4
	maxLogName  = 256
)

// splitDetails cuts the details of an event into JSON objects that each take at most room bytes of a line. Put together again (objects
// by their names, lists one after the other) they are the details:
//
//   - the members go out in the order of their names, each whole where it fits a part,
//   - an object that fits none goes on under its name in the next part, a list so between two of its items,
//   - any other value that fits none, an item of a list among them, becomes its [digest].
func splitDetails(raw json.RawMessage, room int) []json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		v = string(raw) // never: toRow reads the details as an object
	}
	s := splitter{room: room}
	s.add(nil, 2, v)
	s.flush()
	return s.parts
}

type splitter struct {
	room  int
	parts []json.RawMessage
	// part is the open part and size the most it takes; list is the list its last item went to.
	part any
	size int
	list *[]any
}

// add puts the value at path into the open part, or into a new one, or cut into several. names is the room of the path's names.
func (s *splitter) add(path []string, names int, v any) {
	enc := encoded(v)
	if names+len(enc) <= s.room {
		s.put(path, names+len(enc), enc)
		return
	}
	switch t := v.(type) {
	case map[string]any:
		if len(path) == maxLogDepth || slices.ContainsFunc(slices.Collect(maps.Keys(t)), func(k string) bool { return len(encoded(k)) > maxLogName }) {
			break
		}
		for _, k := range slices.Sorted(maps.Keys(t)) {
			s.add(append(path[:len(path):len(path)], k), names+len(encoded(k))+4, t[k])
		}
		return
	case []any:
		s.list = nil
		for _, item := range t {
			enc := encoded(item)
			if names+2+len(enc) > s.room {
				enc = digest(item, enc)
			}
			s.item(path, names+2, enc)
		}
		s.list = nil
		return
	}
	enc = digest(v, enc)
	s.put(path, names+len(enc), enc)
}

// put adds a whole value to the open part, or to a new one when it does not fit there.
func (s *splitter) put(path []string, size int, v any) {
	if s.size+size > s.room {
		s.flush()
	}
	s.size += size
	if len(path) == 0 {
		s.part = v
		return
	}
	if s.part == nil {
		s.part = map[string]any{}
	}
	m, _ := s.part.(map[string]any)
	for _, k := range path[:len(path)-1] {
		next, ok := m[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[k] = next
		}
		m = next
	}
	m[path[len(path)-1]] = v
}

// item adds an item to the open list, or begins the list in a new part. names is the room of an empty list at path.
func (s *splitter) item(path []string, names int, enc json.RawMessage) {
	if s.list == nil || s.size+len(enc)+1 > s.room {
		if s.size+names+len(enc) > s.room {
			s.flush()
		}
		s.list = &[]any{}
		s.put(path, names, s.list)
	}
	*s.list = append(*s.list, enc)
	s.size += len(enc) + 1
}

func (s *splitter) flush() {
	if s.part != nil {
		s.parts = append(s.parts, encoded(s.part))
	}
	s.part, s.size, s.list = nil, 0, nil
}

// digest stands for a value that no line can hold: its size and its SHA-256, over the bytes of a string and over the compact JSON of
// anything else, with the names in order. Whoever reads the event in the table can work out both.
func digest(v any, enc json.RawMessage) json.RawMessage {
	b := []byte(enc)
	if s, ok := v.(string); ok {
		b = []byte(s)
	}
	sum := sha256.Sum256(b)
	return encoded(map[string]any{"bytes": len(b), "sha256": hex.EncodeToString(sum[:])})
}

// encoded is v as the logger writes it: compact, with the names in order and <, > and & as they are.
func encoded(v any) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return json.RawMessage(`{}`) // never: a decoded JSON value encodes again
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
