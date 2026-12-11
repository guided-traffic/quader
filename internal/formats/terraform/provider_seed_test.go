package terraform

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// The provider of the publish tests: acme/inventory with the two fixture zips of testdata/provider, a few hundred bytes each.
const (
	providerPkg  = "acme/inventory"
	linuxZip     = "testdata/provider/terraform-provider-inventory_0.3.0_linux_amd64.zip"
	darwinZip    = "testdata/provider/terraform-provider-inventory_0.3.0_darwin_arm64.zip"
	manifestJSON = `{"version":1,"metadata":{"protocol_versions":["6.0"]}}`
)

// providerUpload is one publish of acme/inventory at ver: both zips, the manifest and, with publisher, the publisher's SHA256SUMS and
// its signature by the fixture key.
type providerUpload struct {
	ver       string
	publisher bool
	// zips overrides the zips' bytes by platform ("linux_amd64"); nil keeps the fixtures.
	zips map[string][]byte
	// docs is the archive of the documentation (R-TF-023), sent as its part when not nil.
	docs []byte
}

// docsSample is a sentence of the documentation docsArchive builds, the wiki text of the conformance fixture (R-AUTHZ-034).
const docsSample = "Manages one item of the inventory."

// docsArchive is the documentation of acme/inventory as tfplugindocs lays it out: the overview, a resource with a subcategory and a
// guide, a few hundred bytes. extra adds files by name; a body of "->" makes that name a symbolic link to index.md.
func docsArchive(extra map[string]string) []byte {
	files := map[string]string{
		"docs/index.md": "---\npage_title: \"Provider: Inventory\"\ndescription: |-\n  The inventory provider.\n---\n\n# Inventory Provider\n\n" +
			"-> The provider reads its token from `INVENTORY_TOKEN`.\n",
		"docs/resources/item.md": "---\npage_title: \"inventory_item Resource - inventory\"\nsubcategory: \"Items\"\ndescription: |-\n  " + docsSample +
			"\n---\n\n# inventory_item (Resource)\n\n" + docsSample + "\n",
		"docs/guides/getting-started.md": "---\npage_title: \"Getting started\"\n---\n\n# Getting started\n",
	}
	for name, body := range extra {
		files[name] = body
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range names {
		hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(files[name])), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg}
		if files[name] == "->" {
			hdr = &tar.Header{Name: name, Mode: 0o777, Linkname: "index.md", ModTime: time.Unix(0, 0), Typeflag: tar.TypeSymlink}
		}
		if err := tw.WriteHeader(hdr); err != nil {
			panic(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := io.WriteString(tw, files[name]); err != nil {
				panic(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	if err := gz.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func (u providerUpload) parts() ([]part, error) {
	rel := providerRelease{Type: "inventory", Version: u.ver}
	var out []part
	sums := map[string][]byte{}
	for platform, path := range map[string]string{"linux_amd64": linuxZip, "darwin_arm64": darwinZip} {
		b, ok := u.zips[platform]
		if !ok {
			var err error
			if b, err = os.ReadFile(path); err != nil {
				return nil, err
			}
		}
		name := rel.prefix() + platform + ".zip"
		out = append(out, part{file: name, body: string(b)})
		s := sha256.Sum256(b)
		sums[name] = s[:]
	}
	out = append(out, part{file: rel.ManifestName(), body: manifestJSON})
	if u.publisher {
		text := renderSHA256SUMS(sums)
		sig, err := publisherSignature(text)
		if err != nil {
			return nil, err
		}
		out = append(out, part{file: rel.SumsName(), body: string(text)}, part{file: rel.SumsSigName(), body: string(sig)})
	}
	if u.docs != nil {
		out = append(out, part{file: rel.DocsName(), body: string(u.docs)})
	}
	return out, nil
}

// signed keeps the publisher's signature of each SHA256SUMS: the library salts every signature it makes, so a test that names the
// stored blob of a signature signs a text once.
var signed sync.Map

func publisherSignature(text []byte) ([]byte, error) {
	if sig, ok := signed.Load(string(text)); ok {
		return sig.([]byte), nil
	}
	k, err := memSigningKey()
	if err != nil {
		return nil, err
	}
	sig, err := openpgp.DetachSignBinary(text, []*openpgp.Key{k}, openpgptest.RSACreated.Add(2*time.Hour))
	if err != nil {
		return nil, err
	}
	got, _ := signed.LoadOrStore(string(text), sig)
	return got.([]byte), nil
}

// publisherSigBlob is the SHA-256 of the publisher's signature an upload of 0.3.0 sends.
func publisherSigBlob() [32]byte {
	parts, err := providerUpload{ver: "0.3.0", publisher: true}.parts()
	if err != nil {
		panic(err)
	}
	return sha256.Sum256([]byte(parts[len(parts)-1].body))
}

// encodeParts writes parts as a multipart/form-data body.
func encodeParts(parts []part) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for i, p := range parts {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="f%d"; filename=%q`, i, p.file))
		pw, err := w.CreatePart(h)
		if err != nil {
			return nil, "", err
		}
		if _, err := io.WriteString(pw, p.body); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), w.FormDataContentType(), nil
}

// send publishes the upload through the route.
func (u providerUpload) send(h *formattest.Host) (*formattest.Response, error) {
	parts, err := u.parts()
	if err != nil {
		return nil, err
	}
	body, ct, err := encodeParts(parts)
	if err != nil {
		return nil, err
	}
	return h.Serve(context.Background(), http.MethodPut, "upload/providers/acme/inventory/"+u.ver, bytes.NewReader(body), false,
		func(r *http.Request) {
			r.ContentLength = int64(len(body))
			r.Header.Set("Content-Type", ct)
		})
}

// publishProvider publishes acme/inventory at ver and fails on any answer but 201.
func publishProvider(ver string, publisher bool) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := providerUpload{ver: ver, publisher: publisher}.send(h)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("publish provider %s: status %d: %s", ver, r.Code, r.Body.String())
		}
		return err
	}
}

// publishProviderDocs publishes acme/inventory at ver with the publisher's files and the documentation of docsArchive, and fails on any
// answer but 201.
func publishProviderDocs(ver string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := providerUpload{ver: ver, publisher: true, docs: docsArchive(nil)}.send(h)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("publish provider %s with docs: status %d: %s", ver, r.Code, r.Body.String())
		}
		return err
	}
}
