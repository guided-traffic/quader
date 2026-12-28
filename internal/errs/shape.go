package errs

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"mime"
	"strings"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// Shaped is what a client reads of an error answer in one of the error shapes of a Bastion (bastion.md R-BAS-095, Q-BAS-337):
// the answer's code, empty where the shape carries none (the distribution's list as a format renders it), and its detail.
type Shaped struct {
	Code   string
	Detail string
}

// ReadShape reads an error answer as a client of the shape reads it: the media type of contentType and the members of the body
// the shape's clients print (R-BAS-095's table). It returns an error that names what is missing when the answer is not of the
// shape. The Bastion's own renderer and every format's WriteError are held to it (the engine's tests and kit check 19), so that
// the refusals of a Bastion and of the main installation's backstop read alike. The shape pub has two forms, as its client reads two:
// the JSON of the API and the XML document of a refused upload (PubUploadContentType). The shape erlang-term has two as well: the term
// below <repository>/api/, which carries no code, and the text line elsewhere.
func ReadShape[S ~string](declared S, contentType string, body []byte) (Shaped, error) {
	shape := iface.ErrorShape(declared)
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return Shaped{}, fmt.Errorf("the Content-Type %q is no media type", contentType)
	}
	want := "application/json"
	switch shape {
	case iface.ErrorShapeProblem:
		want = ProblemContentType
	case iface.ErrorShapeText:
		want = "text/plain"
	case iface.ErrorShapePub:
		want = PubContentType
	case iface.ErrorShapeErlangTerm:
		if want = ErlangContentType; media == "text/plain" {
			return readText(body)
		}
	case iface.ErrorShapeNPM, iface.ErrorShapeDistribution, iface.ErrorShapeGalaxy:
	default:
		return Shaped{}, fmt.Errorf("%q is none of the seven error shapes", shape)
	}
	if shape == iface.ErrorShapePub && media == PubUploadContentType {
		return readPubUpload(body)
	}
	if media != want {
		return Shaped{}, fmt.Errorf("the Content-Type is %s, the shape %s is %s", media, shape, want)
	}
	switch shape {
	case iface.ErrorShapeText:
		return readText(body)
	case iface.ErrorShapeErlangTerm:
		return readErlangTerm(body)
	case iface.ErrorShapeProblem:
		var p struct {
			Status *int   `json:"status"`
			Code   string `json:"code"`
			Detail string `json:"detail"`
			Title  string `json:"title"`
		}
		if err := json.Unmarshal(body, &p); err != nil || p.Status == nil || p.Code == "" || p.Title == "" {
			return Shaped{}, errors.New("the body is no problem details with the members status, title and code")
		}
		return Shaped{Code: p.Code, Detail: p.Detail}, nil
	case iface.ErrorShapeNPM:
		var n struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		if err := json.Unmarshal(body, &n); err != nil || n.Error == "" {
			return Shaped{}, errors.New(`the body has no member "error", which npm prints`)
		}
		return Shaped{Code: n.Code, Detail: n.Error}, nil
	case iface.ErrorShapePub:
		return readPub(body)
	case iface.ErrorShapeDistribution:
		var d struct {
			Errors []struct {
				Code    string          `json:"code"`
				Message string          `json:"message"`
				Detail  json.RawMessage `json:"detail"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(body, &d); err != nil || len(d.Errors) == 0 || d.Errors[0].Code == "" || d.Errors[0].Message == "" {
			return Shaped{}, errors.New(`the body has no list "errors" whose first entry has a code and a message, which docker and podman print`)
		}
		var own struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(d.Errors[0].Detail, &own)
		return Shaped{Code: own.Code, Detail: d.Errors[0].Message}, nil
	}
	var g struct {
		Errors []struct {
			Status string `json:"status"`
			Code   string `json:"code"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &g); err != nil || len(g.Errors) == 0 || g.Errors[0].Status == "" || g.Errors[0].Code == "" || g.Errors[0].Detail == "" {
		return Shaped{}, errors.New(`the body has no list "errors" whose first entry has a status, a code and a detail, which ansible-galaxy prints`)
	}
	return Shaped{Code: g.Errors[0].Code, Detail: g.Errors[0].Detail}, nil
}

// readText reads the text shape: one line "<code>: <detail>".
func readText(body []byte) (Shaped, error) {
	if bytes.ContainsAny(body, "\r\n") {
		return Shaped{}, errors.New("the body is more than one line")
	}
	code, detail, ok := strings.Cut(string(body), ": ")
	if !ok || code == "" || strings.ContainsAny(code, " \t") || detail == "" {
		return Shaped{}, errors.New(`the body is no line "<code>: <detail>"`)
	}
	return Shaped{Code: code, Detail: detail}, nil
}

// PubContentType is the media type of the error shape pub, the type of version 2 of a pub repository's API.
const PubContentType = "application/vnd.pub.v2+json"

// readPub reads the shape pub: {"error": {"code": "<code>", "message": "<detail>"}}, whose message dart pub prints where it reads
// a body (formats/pub.md R-PUB-005).
func readPub(body []byte) (Shaped, error) {
	var p struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &p); err != nil || p.Error.Message == "" {
		return Shaped{}, errors.New(`the body has no object "error" with a message, which dart pub prints`)
	}
	return Shaped{Code: p.Error.Code, Detail: p.Error.Message}, nil
}

// PubUploadContentType is the media type of the second form of the shape pub: the error document of a storage service, the only body
// dart pub prints of a refusal of the upload's POST (formats/pub.md R-PUB-005). Only the format renders it; a Bastion refuses the upload
// with a 403 whose challenge the client prints before any body.
const PubUploadContentType = "application/xml"

// readPubUpload reads the shape pub's second form: <Error><Code>…</Code><Message>…</Message></Error>, whose Code and Message dart pub
// prints of a refusal of the upload (formats/pub.md R-PUB-005).
func readPubUpload(body []byte) (Shaped, error) {
	var x struct {
		XMLName xml.Name `xml:"Error"`
		Code    string   `xml:"Code"`
		Message string   `xml:"Message"`
	}
	if !bytes.Contains(body, []byte("<?xml")) || xml.Unmarshal(body, &x) != nil || x.Message == "" {
		return Shaped{}, errors.New(`the body is no XML document <Error> with a <Message>, which dart pub prints of a refused upload`)
	}
	return Shaped{Code: x.Code, Detail: x.Message}, nil
}

// PubChallenge is the WWW-Authenticate value of the error shape pub on a 401 and a 403 (formats/pub.md R-PUB-005, R-PUB-023):
// Bearer realm="pub", message="<detail>", the only text dart pub prints of either. The detail is one line of ASCII in a
// quoted-string (RFC 9110 section 5.6.4): a quote and a backslash are escaped, a control character becomes a space and a
// character outside ASCII a question mark, so no detail breaks the header or the client's parser, which refuses a control
// character in a quoted-string and then prints no reason. The Bastion's renderer and the format's WriteError both use it.
func PubChallenge(detail string) string {
	var b strings.Builder
	b.Grow(len(detail) + 32)
	b.WriteString(`Bearer realm="pub", message="`)
	for _, r := range detail {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			b.WriteByte(' ')
		case r > 0x7e:
			b.WriteByte('?')
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
