package iface

import (
	"net/http"
	"strconv"
	"strings"
)

// HeaderSource is the request header of a forwarded GET with which a Bastion asks for the stored file a route's answer is
// computed from, instead of the answer (R-BAS-021, Q-BAS-570): a Xet xorb, which the main installation synthesizes from the
// stored file of a Hugging Face model (formats/huggingface.md R-HF-034). Its one value is a [SourceAsk] in the form
// "max-size=<n>". The main installation answers a file of at most n bytes with the file's 200 or 304 and its content address
// as ETag, marked artifact and never counted as a download; a larger file, or a route that computes nothing from one stored
// file, gets the route's own answer. The Bastion sets it after the caller's headers were copied, so a caller's own value never
// reaches the main installation; the main installation reads it only on a recognized forward, and no stage behind the
// recognition sees it.
const HeaderSource = "Quader-Bastion-Source"

// SourceAsk is the value of [HeaderSource]: the largest file, in bytes, the Bastion takes as the source.
type SourceAsk struct {
	MaxSize int64
}

// sourceAskPrefix is the value up to the size: one spelling, no optional whitespace.
const sourceAskPrefix = "max-size="

// String formats the value for [HeaderSource].
func (s SourceAsk) String() string { return sourceAskPrefix + strconv.FormatInt(s.MaxSize, 10) }

// Set writes the value onto a request's header, or nothing for a MaxSize below 1: a Bastion that can keep nothing asks for no
// source.
func (s SourceAsk) Set(h http.Header) {
	if s.MaxSize >= 1 {
		h.Set(HeaderSource, s.String())
	}
}

// SourceAskFrom reads the value of a request's header: exactly one value, "max-size=" and a decimal number from 1 to 2^63−1
// without a sign or a leading zero. ok is false for no value, more than one, and every other spelling: the main installation then
// answers the route's own answer.
func SourceAskFrom(h http.Header) (SourceAsk, bool) {
	vs := h.Values(HeaderSource)
	if len(vs) != 1 {
		return SourceAsk{}, false
	}
	digits, ok := strings.CutPrefix(vs[0], sourceAskPrefix)
	if !ok || digits == "" || len(digits) > 19 || digits[0] == '0' {
		return SourceAsk{}, false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return SourceAsk{}, false
		}
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return SourceAsk{}, false
	}
	return SourceAsk{MaxSize: n}, true
}
