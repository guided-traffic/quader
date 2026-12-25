package v1

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/token"
)

// marksDocument is a document of three operations: one answers a schema that reaches a marked property through a reference, an
// array and a oneOf; one answers the same schema's neighbour without the mark; one is a transfer.
const marksDocument = `openapi: 3.1.0
paths:
  /api/v1/a:
    post:
      operationId: createA
      x-quader-permission: {authenticated: true}
      responses:
        "201":
          content:
            application/json:
              schema: {$ref: "#/components/schemas/List"}
  /api/v1/b:
    get:
      operationId: getB
      x-quader-permission: {authenticated: true}
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: "#/components/schemas/Plain"}
  /api/v1/c:
    get:
      operationId: exportC
      x-quader-duration: transfer
      x-quader-permission: {authenticated: true}
      responses:
        "200":
          content:
            text/csv: {}
components:
  schemas:
    List:
      type: object
      properties:
        items: {type: array, items: {$ref: "#/components/schemas/Held"}}
        self: {$ref: "#/components/schemas/List"}
    Held:
      oneOf:
        - type: "null"
        - type: object
          properties:
            value: {type: string, x-quader-secret: true}
    Plain:
      type: object
      properties:
        self: {$ref: "#/components/schemas/Plain"}
        name: {type: string}
`

// TestR_API_017_AnAnswerThatCanCarryAMarkedPropertyAnswersASecret: the document derives an operation's secret answer from the
// properties its success answer can reach, through references, arrays, combinations and a schema that reaches itself; it reads the
// duration of a transfer; it refuses a mark that is not true and a stream without an event stream. Unit, milliseconds, no data.
func TestR_API_017_AnAnswerThatCanCarryAMarkedPropertyAnswersASecret(t *testing.T) {
	doc, err := LoadDocument([]byte(marksDocument))
	if err != nil {
		t.Fatal(err)
	}
	ops := doc.Operations()
	if a, b, c := ops["POST /api/v1/a"], ops["GET /api/v1/b"], ops["GET /api/v1/c"]; !a.SecretAnswer || b.SecretAnswer || c.SecretAnswer ||
		a.Duration != "" || c.Duration != DurationTransfer {
		t.Fatalf("createA %+v, getB %+v, exportC %+v", a, b, c)
	}
	for name, bad := range map[string][2]string{
		"a mark that is no true": {"x-quader-secret: true", "x-quader-secret: yes"},
		"a stream of CSV":        {"x-quader-duration: transfer", "x-quader-duration: stream"},
		"another duration":       {"x-quader-duration: transfer", "x-quader-duration: long"},
	} {
		if _, err := LoadDocument([]byte(strings.Replace(marksDocument, bad[0], bad[1], 1))); err == nil {
			t.Errorf("%s: the document loaded", name)
		}
	}
}

// TestR_API_017_EveryAnswerTheDocumentSaysHoldsASecretIsMarked: an operation whose success answer the document describes as one that
// holds a secret (its Cache-Control) answers a secret by its marks, and no operation of a format's transfer or an event stream does.
// The check reads the document's own words, so an operation that says it answers a secret cannot lose its mark unseen. Unit,
// about 0.2 s (a decode of the shared parse of the embedded document), no data.
func TestR_API_017_EveryAnswerTheDocumentSaysHoldsASecretIsMarked(t *testing.T) {
	var root map[string]any
	decodeEmbedded(t, &root)
	says := regexp.MustCompile(`(?i)holds a secret`)
	doc := testDocument(t)
	ops := doc.Operations()
	n := 0
	paths, _ := root["paths"].(map[string]any)
	for path, item := range paths {
		methods, _ := item.(map[string]any)
		for m, v := range methods {
			op, _ := v.(map[string]any)
			responses, _ := op["responses"].(map[string]any)
			for code, rv := range responses {
				resp, _ := rv.(map[string]any)
				headers, _ := resp["headers"].(map[string]any)
				cc, _ := headers["Cache-Control"].(map[string]any)
				desc, _ := cc["description"].(string)
				if !strings.HasPrefix(code, "2") || !says.MatchString(desc) {
					continue
				}
				n++
				if o := ops[strings.ToUpper(m)+" "+path]; !o.SecretAnswer {
					t.Errorf("%s %s (%s) says its answer holds a secret, but reaches no property marked x-quader-secret", strings.ToUpper(m), path, o.ID)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no answer of the document says it holds a secret; the check reads nothing")
	}
	for p, o := range ops {
		if o.SecretAnswer && o.Duration != "" {
			t.Errorf("%s answers a secret and is a %s", p, o.Duration)
		}
	}
}

// TestR_API_017_TheAnswerStageReadsTheMarks: through the stage, a large JSON answer of an operation that answers a secret leaves
// uncompressed, one of an unmarked operation compressed, one that holds a Quader token although its operation is unmarked
// uncompressed, a JSON file of the content route as it is stored, and a transfer runs past the bound that cuts a synchronous operation. The bound of 20 ms belongs to that last case alone:
// a loaded host answered the others 503 under it. Unit, about 0.25 s (three waits of 80 ms against it), 2 KiB.
func TestR_API_017_TheAnswerStageReadsTheMarks(t *testing.T) {
	doc := testDocument(t)
	secret := token.FromRandom(token.TypePAT, [32]byte{1, 2, 3}) // assembled at run time
	pad := strings.Repeat("x", 2048)
	serve := func(pattern, path, body string, bound, wait time.Duration) *httptest.ResponseRecorder {
		h := AnswerStage(doc, bound)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(wait)
			writeJSON(w, r, http.StatusOK, map[string]string{"value": body})
		}))
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.Header.Set("Accept-Encoding", "gzip")
		r.Pattern = pattern
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for _, c := range []struct {
		name, pattern, path, body, encoding string
	}{
		{"the creation of a token", "POST /api/v1/tokens", "/api/v1/tokens", secret + pad, ""},
		{"a list of repositories", "GET /api/v1/repositories", "/api/v1/repositories", pad, "gzip"},
		{"an unmarked answer that holds a token", "GET /api/v1/repositories", "/api/v1/repositories", secret + pad, ""},
	} {
		t.Run("R-API-017 "+c.name, func(t *testing.T) {
			if rec := serve(c.pattern, c.path, c.body, time.Minute, 0); rec.Header().Get("Content-Encoding") != c.encoding {
				t.Fatalf("Content-Encoding %q, want %q", rec.Header().Get("Content-Encoding"), c.encoding)
			}
		})
	}
	t.Run("R-API-017 a JSON file leaves as it is stored, whatever it holds", func(t *testing.T) {
		const route = "/api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path...}"
		file := `{"pad":"` + pad + `","token":"` + secret + `"}`
		h := AnswerStage(doc, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", strconv.Itoa(len(file)))
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = io.WriteString(w, file[:len(pad)])
				_, _ = io.WriteString(w, file[len(pad):])
			}
		}))
		for method, body := range map[string]string{http.MethodGet: file, http.MethodHead: ""} {
			r := httptest.NewRequest(method, "/api/v1/projects/p/repositories/r/content/a.json", nil)
			r.Header.Set("Accept-Encoding", "gzip")
			r.Pattern = method + " " + route
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			head := rec.Header()
			if rec.Body.String() != body || head.Get("Content-Length") != strconv.Itoa(len(file)) || head.Get("Content-Encoding") != "" || head.Get("Vary") != "" {
				t.Errorf("%s: %d bytes, headers %v", method, rec.Body.Len(), head)
			}
		}
	})
	t.Run("R-API-017 a synchronous operation is cut and a transfer is not", func(t *testing.T) {
		const bound = 20 * time.Millisecond
		if rec := serve("GET /api/v1/repositories", "/api/v1/repositories", "late", bound, 80*time.Millisecond); rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("the list answered %d", rec.Code)
		}
		export := "GET /api/v1/audit/events/export"
		if rec := serve(export, "/api/v1/audit/events/export", "done", bound, 80*time.Millisecond); rec.Code != http.StatusOK {
			t.Fatalf("the export answered %d", rec.Code)
		}
		content := "GET /api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path...}"
		if rec := serve(content, "/api/v1/projects/p/repositories/r/content/a.bin", "done", bound, 80*time.Millisecond); rec.Code != http.StatusOK {
			t.Fatalf("the content route answered %d", rec.Code)
		}
	})
}

// TestR_API_088_OnlyTheAnswersThatRevealALinkStayUncompressed: the list and the read of file links answer `FileLink`, which carries no
// link, so they are compressed like every JSON answer; the creation and the reveal answer `RevealedFileLink` with the link in `url` and
// `address`, and stay plain (R-API-017, storage.md R-STOR-112). Unit, milliseconds (the shared parse of the embedded document), no data.
func TestR_API_088_OnlyTheAnswersThatRevealALinkStayUncompressed(t *testing.T) {
	want := map[string]bool{"listFileLinks": false, "getFileLink": false, "createFileLink": true, "revealFileLink": true}
	for _, o := range testDocument(t).Operations() {
		if secret, ok := want[o.ID]; ok {
			if o.SecretAnswer != secret {
				t.Errorf("%s: answers a secret %v, want %v", o.ID, o.SecretAnswer, secret)
			}
			delete(want, o.ID)
		}
	}
	for id := range want {
		t.Errorf("%s: not in the document", id)
	}
}
