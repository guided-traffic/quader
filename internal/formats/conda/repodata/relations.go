package repodata

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// keyRelations is the member of an index's info that names other channels a client reads beside this one, each by a path from this
// channel's address (CEP 42). On the address Quader serves an upstream's index at, such a path leads to another repository, so no index
// of Quader's holds the member (Q-CONDA-83): RewriteIndexBases leaves it out of a shard index, FindRelations and CopyWithout out of a
// classic one.
const keyRelations = "channel_relations"

// Span is a part of a classic index in bytes of the decompressed document, From before To; the zero Span is no part.
type Span struct{ From, To int64 }

// FindRelations reads a classic index up to its info and returns the part that names other channels: the member channel_relations of the
// info, by its exact name as a client reads it, with the comma that joins it to its neighbour, so that the document without the part is
// JSON; the zero Span where the info has no such member, or the document no info. Where the info comes first, as conda's indexers write it,
// it reads the document's head alone. The document is held to l as [Reader] holds it.
func FindRelations(r io.Reader, l untrusted.Limits) (Span, error) {
	in := &countingReader{r: r}
	rd := NewReader(in, l)
	rd.lim.JSONDepth++ // a section is passed over whole, its records one level deeper than where Next bounds them
	if err := rd.expect('{'); err != nil {
		return Span{}, err
	}
	rd.first = true
	for {
		more, err := rd.member()
		if err != nil || !more {
			return Span{}, err
		}
		key, err := rd.key()
		if err != nil {
			return Span{}, err
		}
		if key != keyInfo {
			if err := rd.skip(); err != nil {
				return Span{}, err
			}
			continue
		}
		if _, err := rd.peek(); err != nil {
			return Span{}, err
		}
		at := in.n - int64(rd.br.Buffered())
		raw, err := rd.value(maxInfoBytes)
		if err != nil {
			return Span{}, err
		}
		if err := rd.readInfo(raw); err != nil { // an object that names no member twice
			return Span{}, err
		}
		s, err := relationsIn(raw)
		if s != (Span{}) {
			s.From, s.To = s.From+at, s.To+at
		}
		return s, err
	}
}

// relationsIn is the part of info, a JSON object that names no member twice, that FindRelations returns, in bytes of info.
func relationsIn(info []byte) (Span, error) {
	dec := json.NewDecoder(bytes.NewReader(info))
	if _, err := dec.Token(); err != nil { // the brace
		return Span{}, syntax("the info")
	}
	before := dec.InputOffset() // the end of the brace, then of the member before
	for first := true; dec.More(); first = false {
		key, err := dec.Token()
		if err != nil {
			return Span{}, syntax("a member of the info")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return Span{}, syntax("a member of the info")
		}
		end := dec.InputOffset()
		if key == keyRelations {
			if first && dec.More() { // the comma behind it goes with it, as the one before it does for a later member
				end += int64(bytes.IndexByte(info[end:], ',')) + 1
			}
			return Span{From: before, To: end}, nil
		}
		before = end
	}
	return Span{}, nil
}

// CopyWithout copies the document src to dst, every byte but those of s.
func CopyWithout(dst io.Writer, src io.Reader, s Span) error {
	if _, err := io.CopyN(dst, src, s.From); err != nil {
		return err
	}
	if _, err := io.CopyN(io.Discard, src, s.To-s.From); err != nil {
		return err
	}
	_, err := io.Copy(dst, src)
	return err
}

// countingReader counts the bytes read of r.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
