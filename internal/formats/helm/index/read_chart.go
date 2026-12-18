package index

import (
	"bytes"
	"net/url"
)

// ReadChart reads the versions of one chart of an upstream's index (remote-curation.md Q-CUR-289): where the index is laid out as helm
// repo index writes it (entries: at the root, each chart's key two spaces in), the chart's part alone, so that a lookup reads a few
// kilobytes of an index of megabytes; any other layout whole, as Read does. Entries holds the chart's versions only, none where the index
// does not list it.
func ReadChart(doc []byte, base *url.URL, name string) (*Upstream, error) {
	if len(doc) > MaxUpstreamBytes {
		return nil, refused("it is larger than %d MiB", MaxUpstreamBytes>>20)
	}
	part, laidOut := chartPart(doc, name)
	switch {
	case laidOut && part == nil:
		return &Upstream{}, nil
	case laidOut:
		doc = part
	}
	up, err := Read(doc, base)
	if err != nil {
		return nil, err
	}
	kept := up.Entries[:0]
	for _, e := range up.Entries {
		if e.Chart.Name == name {
			kept = append(kept, e)
		}
	}
	up.Entries = kept
	return up, nil
}

// chartPart is the document of the chart's part of an index laid out as helm repo index writes it: its key's line and the lines up to
// the next chart's key or the next key at the root, under a root of its own. laidOut is false for another layout; part is nil for an
// index so laid out that does not list the chart.
func chartPart(doc []byte, name string) (part []byte, laidOut bool) {
	const root = "\nentries:\n"
	at := bytes.Index(doc, []byte(root))
	if at < 0 {
		return nil, false
	}
	if first := doc[at+len(root):]; len(first) < 3 || first[0] != ' ' || first[1] != ' ' || first[2] == ' ' || first[2] == '-' {
		return nil, false
	}
	body := doc[at+len(root)-1:] // from the line break before the first chart's key
	if end := rootLine(body); end >= 0 {
		body = body[:end]
	}
	start := -1
	for _, key := range []string{"\n  " + name + ":\n", "\n  \"" + name + "\":\n", "\n  '" + name + "':\n"} {
		if i := bytes.Index(body, []byte(key)); i >= 0 {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return nil, true
	}
	block := body[start:]
	if end := nextKey(block); end >= 0 {
		block = block[:end]
	}
	out := make([]byte, 0, len(block)+32)
	out = append(out, "apiVersion: v1\nentries:\n"...)
	return append(out, block...), true
}

// rootLine is the offset of the line break before the first line of b that starts at the root (a key such as generated:), -1 for none.
func rootLine(b []byte) int {
	for i := bytes.IndexByte(b, '\n'); i >= 0 && i+1 < len(b); {
		if c := b[i+1]; c != ' ' && c != '\n' && c != '\r' && c != '-' {
			return i
		}
		j := bytes.IndexByte(b[i+1:], '\n')
		if j < 0 {
			break
		}
		i += 1 + j
	}
	return -1
}

// nextKey is the offset of the line break before the next chart's key after the first line of block, -1 for none.
func nextKey(block []byte) int {
	for i := bytes.IndexByte(block, '\n'); i >= 0 && i+3 < len(block); {
		if block[i+1] == ' ' && block[i+2] == ' ' && block[i+3] != ' ' && block[i+3] != '-' && block[i+3] != '\n' {
			return i
		}
		j := bytes.IndexByte(block[i+1:], '\n')
		if j < 0 {
			break
		}
		i += 1 + j
	}
	return -1
}
