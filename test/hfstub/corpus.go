package hfstub

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // git's object names are SHA-1; the stub computes them as git does, not as a security function
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The models and datasets of the corpus (formats/huggingface.md R-HF-017, R-HF-051), each generated in code and named by its package
// name: a model by its ID, a dataset by datasets/ and its ID, the path the Hub writes; MoveBranch adds a commit to any of them.
const (
	// ModelTiny is the safetensors model of four files a client downloads whole: config.json, model.safetensors (LFS),
	// tokenizer.json and tokenizer_config.json, which transformers' AutoConfig and AutoTokenizer load; its tag TagTiny names its
	// first commit.
	ModelTiny = "t/tiny"
	// ModelGGUF is the GGUF model of llama.cpp's -hf: README.md and GGUFFile (LFS), a GGUF header of a few dozen bytes.
	ModelGGUF = "t/tiny-gguf"
	// ModelLarge holds LargeFile, whose listing declares LargeSize bytes and whose answer is cut after LargeStream bytes.
	ModelLarge = "t/large"
	// ModelPaged is the tree of three pages: three directories and six files, PageSize entries a page.
	ModelPaged = "t/paged"
	// ModelGated is gated ("manual"): its model info is public, and its tree with masked digests; its files and refs need the account's
	// token (Config.Token).
	ModelGated = "t/gated"
	// ModelPrivate answers only to the account's token, on every route.
	ModelPrivate = "t/private"
	// ModelXet holds XetFile of XetSize bytes and XetSmallFile of XetSmallSize, both in LFS: above and below a Xet read threshold of
	// 1 MiB (formats/huggingface.md R-HF-033, R-HF-034).
	ModelXet = "t/xet"
	// ModelTickets is a model of DatasetTickets' ID: a model and a dataset of one ID are two repositories of the Hub (R-HF-040).
	ModelTickets = "t/tickets"

	// DatasetTickets is the dataset of support tickets (R-HF-043): .gitattributes, README.md (a card with a licence, a task and a size)
	// and TicketsTrain and TicketsTest, Parquet files in LFS; its convert ref ConvertParquet names a commit of the same rows below
	// default/: .gitattributes, ConvertTrain and ConvertTest.
	DatasetTickets = datasetPrefix + "t/tickets"
	// DatasetGated is gated ("auto"): its info and card answer anyone, and its tree with masked digests; its data file TicketsTrain and its
	// refs need the account's token.
	DatasetGated = datasetPrefix + "t/gated-tickets"
	// DatasetLongPaths has an ID of two segments of 96 characters and two files, LongPath and README.md: its first page of PageSize
	// entries ends on LongPath, and the cursor of its second page is LongCursor bytes long.
	DatasetLongPaths = datasetPrefix + longSegment + "/" + longSegment
	longSegment      = "long-paths-long-paths-long-paths-long-paths-long-paths-long-paths-long-paths-long-paths-long-pat"
	// LongCursor is the length of the cursor that names LongPath (formats/huggingface.md R-HF-016).
	LongCursor = 2400

	// MovedModel and MovedDataset are former names, of ModelTiny and of DatasetTickets: names of one segment, as the Hub's oldest models
	// and datasets had, which every route answers with a redirect to the current name but resolve of a model, which serves the file.
	MovedModel   = "tiny-legacy"
	MovedDataset = datasetPrefix + "tickets-legacy"

	// TagTiny is the tag of ModelTiny's first commit; it stays when the branch moves.
	TagTiny = "v1.0"
	// GGUFFile is the GGUF file of ModelGGUF; its name carries the quantisation llama.cpp picks by default.
	GGUFFile = "tiny-Q4_K_M.gguf"
	// LargeFile is the file of ModelLarge.
	LargeFile = "large-F16.gguf"
	// LargeSize is what the listing declares of LargeFile: under the client's limit of 50,000,000,000 and above every spool.
	LargeSize = 49_000_000_000
	// LargeStream is how many bytes of LargeFile the CDN sends before it cuts the connection: twice the 64 KiB a remote withholds
	// from its client until a body is verified (internal/proxy withheldTail), so that the client receives bytes before the cut.
	LargeStream = 128 << 10
	// XetFile and XetSmallFile are the files of ModelXet, of XetSize and XetSmallSize bytes.
	XetFile      = "model-2m.safetensors"
	XetSize      = 2 << 20
	XetSmallFile = "small-512k.safetensors"
	XetSmallSize = 512 << 10
	// DefaultBranch is the branch a request without a revision reads.
	DefaultBranch = "main"
	// ConvertParquet is the revision of a dataset's Parquet conversion, which the Hub's refs name among the converts (R-HF-043).
	ConvertParquet = convertPrefix + "parquet"
	// TicketsTrain and TicketsTest are the data files of DatasetTickets' main, of 825 and 777 bytes; ConvertTrain and ConvertTest hold
	// the same bytes in its convert ref's commit.
	TicketsTrain = "data/train-00000-of-00001.parquet"
	TicketsTest  = "data/test-00000-of-00001.parquet"
	ConvertTrain = "default/train/0000.parquet"
	ConvertTest  = "default/test/0000.parquet"
)

// datasetPrefix begins a dataset's package name and every path of it outside the API; convertPrefix a convert ref.
const (
	datasetPrefix = "datasets/"
	convertPrefix = "refs/convert/"
)

// movedNames are the former names of the corpus with the current one of each, by package name.
var movedNames = map[string]string{MovedModel: ModelTiny, MovedDataset: DatasetTickets}

// modelNames and datasetNames list the corpus in the order /-/stub/models shows it.
var (
	modelNames   = []string{ModelTiny, ModelGGUF, ModelLarge, ModelPaged, ModelGated, ModelPrivate, ModelXet, ModelTickets}
	datasetNames = []string{DatasetTickets, DatasetGated, DatasetLongPaths}
)

// File is a file of a commit as the stub serves it. Body is shorter than Size only for LargeFile, whose answer is cut.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	// OID is the git blob SHA-1: of the content for a file in git, of the LFS pointer for an LFS file.
	OID string `json:"oid"`
	// LFS is set for a file the Hub keeps in LFS (Xet-backed).
	LFS  *LFS   `json:"lfs,omitempty"`
	Body []byte `json:"-"`
}

// LFS is what the listing says of an LFS file besides its git object.
type LFS struct {
	SHA256      string `json:"sha256"`
	PointerSize int    `json:"pointerSize"`
	// XetHash is the stub's stand-in for the file's Xet hash: the CDN's ETag and the name in the CDN's path.
	XetHash string `json:"xetHash"`
}

// ETag is the file's identity as the Hub names it in X-Linked-Etag and a client keys its cache: the SHA-256 of an LFS file, the git
// blob SHA-1 of a file in git.
func (f File) ETag() string {
	if f.LFS != nil {
		return f.LFS.SHA256
	}
	return f.OID
}

// Dir is a directory of a commit with its git tree SHA-1.
type Dir struct {
	Path string `json:"path"`
	OID  string `json:"oid"`
}

// Commit is one commit of a model: its git commit SHA-1, the SHA-1 of its root tree, its files and directories sorted by path.
type Commit struct {
	SHA   string    `json:"sha"`
	Tree  string    `json:"tree"`
	Title string    `json:"title"`
	Date  time.Time `json:"date"`
	Files []File    `json:"files"`
	Dirs  []Dir     `json:"dirs,omitempty"`
}

func (c *Commit) file(path string) *File {
	for i := range c.Files {
		if c.Files[i].Path == path {
			return &c.Files[i]
		}
	}
	return nil
}

func (c *Commit) dir(path string) *Dir {
	for i := range c.Dirs {
		if c.Dirs[i].Path == path {
			return &c.Dirs[i]
		}
	}
	return nil
}

// model is a repository of the corpus with its history, a model or a dataset. commits are oldest first; a branch, a tag or a convert
// ref names an index into them.
type model struct {
	id       string // the Hub's ID, <org>/<name>
	dataset  bool
	objectID string // the Hub's _id: 24 hexadecimal characters
	private  bool
	gated    bool
	library  string
	tags     []string
	// cardData and description are what a dataset's info says of its card, at a commit that holds one.
	cardData    map[string]any
	description string
	created     time.Time
	build       func(gen int) []fileSpec
	commits     []*Commit
	branches    map[string]int
	refTags     map[string]int
	converts    map[string]int // a dataset's convert refs by name: parquet is ConvertParquet
}

// pkg is the repository's package name: a model's ID, datasets/ and a dataset's ID.
func (m *model) pkg() string {
	if m.dataset {
		return datasetPrefix + m.id
	}
	return m.id
}

// kind is the folder of the repository's type below api/ and api/resolve-cache/: models, datasets.
func (m *model) kind() string {
	if m.dataset {
		return "datasets"
	}
	return "models"
}

// word names the repository's type in the Hub's messages.
func (m *model) word() string {
	if m.dataset {
		return "dataset"
	}
	return "model"
}

// fileSpec is a file before its digests are computed; size is set only where the listing declares more than body.
type fileSpec struct {
	path string
	body []byte
	size int64
}

// corpusEpoch is the date of every model's first commit; each further commit is an hour later, so every digest is the same on every run.
var corpusEpoch = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func defaultCorpus() map[string]*model {
	tickets := strings.TrimPrefix(DatasetTickets, datasetPrefix)
	defs := []*model{
		{id: ModelTiny, library: "transformers", tags: []string{"transformers", "safetensors", "gpt2", "text-generation"}, build: tinyFiles},
		{id: ModelGGUF, library: "gguf", tags: []string{"gguf", "llama", "text-generation"}, build: ggufFiles},
		{id: ModelLarge, library: "gguf", tags: []string{"gguf", "llama"}, build: largeFiles},
		{id: ModelPaged, library: "transformers", tags: []string{"transformers"}, build: pagedFiles},
		{id: ModelGated, gated: true, library: "transformers", tags: []string{"transformers", "safetensors"}, build: weightsFiles(ModelGated)},
		{id: ModelPrivate, private: true, library: "transformers", tags: []string{"transformers", "safetensors"}, build: weightsFiles(ModelPrivate)},
		{id: ModelXet, library: "transformers", tags: []string{"safetensors"}, build: xetFiles},
		{id: ModelTickets, library: "transformers", tags: []string{"transformers", "safetensors"}, build: weightsFiles(ModelTickets)},
		{
			id: tickets, dataset: true, tags: ticketsTags, cardData: ticketsCardData(), description: "Support tickets: three tickets and their labels.",
			build: ticketsFiles,
		},
		{
			id: strings.TrimPrefix(DatasetGated, datasetPrefix), dataset: true, gated: true, tags: ticketsTags,
			cardData: map[string]any{"license": "mit"}, description: "Gated tickets.", build: gatedTicketsFiles,
		},
		{
			id: strings.TrimPrefix(DatasetLongPaths, datasetPrefix), dataset: true, cardData: map[string]any{"license": "mit"},
			description: "A path of 1,024 bytes.", build: longPathFiles,
		},
	}
	out := make(map[string]*model, len(defs))
	for _, m := range defs {
		sum := sha1.Sum([]byte("hfstub model " + m.pkg())) //nolint:gosec // a stable stand-in for the Hub's object id
		m.objectID = hex.EncodeToString(sum[:12])
		m.created = corpusEpoch
		m.branches, m.refTags, m.converts = map[string]int{}, map[string]int{}, map[string]int{}
		m.branches[DefaultBranch] = m.commit("Initial commit")
		out[m.pkg()] = m
	}
	out[ModelTiny].refTags[TagTiny] = 0
	// The Hub's converter writes a dataset's Parquet conversion as a commit of its own on the convert ref (formats/huggingface.md
	// Q-HF-142); its parent here is the commit of main it converted.
	ds := out[DatasetTickets]
	ds.converts[strings.TrimPrefix(ConvertParquet, convertPrefix)] = ds.add(convertFiles(), "Update parquet files")
	return out
}

// commit adds the next generation of the model's files as a commit whose parent is the newest one and returns its index.
func (m *model) commit(title string) int {
	return m.add(m.build(len(m.commits)+1), title)
}

// add adds a commit of the files whose parent is the newest one, an hour after it, and returns its index.
func (m *model) add(specs []fileSpec, title string) int {
	gen := len(m.commits) + 1
	parent := ""
	if gen > 1 {
		parent = m.commits[gen-2].SHA
	}
	c := buildCommit(specs, parent, corpusEpoch.Add(time.Duration(gen-1)*time.Hour), title)
	m.commits = append(m.commits, c)
	return gen - 1
}

// resolve finds the commit a revision names: a branch, a tag, a convert ref (refs/convert/<name>) or a commit SHA (40 hexadecimal
// characters, any case).
func (m *model) resolve(rev string) *Commit {
	if i, ok := m.branches[rev]; ok {
		return m.commits[i]
	}
	if i, ok := m.refTags[rev]; ok {
		return m.commits[i]
	}
	if name, ok := strings.CutPrefix(rev, convertPrefix); ok {
		if i, ok := m.converts[name]; ok {
			return m.commits[i]
		}
	}
	if len(rev) == 40 {
		for _, c := range m.commits {
			if strings.EqualFold(c.SHA, rev) {
				return c
			}
		}
	}
	return nil
}

// lastCommit is the newest commit up to and including c whose entry at path differs from its parent's: the commit the Hub names
// in an expanded listing.
func (m *model) lastCommit(c *Commit, path, oid string) *Commit {
	i := slices.Index(m.commits, c)
	for ; i > 0; i-- {
		prev := m.commits[i-1]
		if f := prev.file(path); f != nil && f.OID == oid {
			continue
		}
		if d := prev.dir(path); d != nil && d.OID == oid {
			continue
		}
		break
	}
	return m.commits[max(i, 0)]
}

// lfsFile reports whether the Hub keeps a file in LFS: by the patterns of the .gitattributes a Hub repository starts with.
func lfsFile(path string) bool {
	return slices.ContainsFunc([]string{".safetensors", ".gguf", ".bin", ".parquet"}, func(ext string) bool { return strings.HasSuffix(path, ext) })
}

// gitObject is the SHA-1 git names an object by: SHA-1("<kind> <size>\0" ‖ content).
func gitObject(kind string, content []byte) []byte {
	h := sha1.New() //nolint:gosec // git's object name
	fmt.Fprintf(h, "%s %d\x00", kind, len(content))
	h.Write(content)
	return h.Sum(nil)
}

// lfsPointer is the pointer file git keeps for an LFS object.
func lfsPointer(sha256Hex string, size int64) []byte {
	return fmt.Appendf(nil, "version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", sha256Hex, size)
}

func buildCommit(specs []fileSpec, parent string, date time.Time, title string) *Commit {
	c := &Commit{Title: title, Date: date}
	for _, s := range specs {
		f := File{Path: s.path, Size: int64(len(s.body)), Body: s.body}
		if s.size > 0 {
			f.Size = s.size
		}
		if lfsFile(s.path) {
			// The SHA-256 of LargeFile is that of the bytes it streams: no answer of it ever completes, so no digest of 49 GB is needed.
			sum := sha256.Sum256(s.body)
			f.LFS = &LFS{SHA256: hex.EncodeToString(sum[:])}
			xet := sha256.Sum256([]byte("xet " + f.LFS.SHA256))
			f.LFS.XetHash = hex.EncodeToString(xet[:])
			ptr := lfsPointer(f.LFS.SHA256, f.Size)
			f.LFS.PointerSize = len(ptr)
			f.OID = hex.EncodeToString(gitObject("blob", ptr))
		} else {
			f.OID = hex.EncodeToString(gitObject("blob", s.body))
		}
		c.Files = append(c.Files, f)
	}
	slices.SortFunc(c.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	c.Tree = hashTree("", c.Files, &c.Dirs)
	slices.SortFunc(c.Dirs, func(a, b Dir) int { return strings.Compare(a.Path, b.Path) })

	var body bytes.Buffer
	fmt.Fprintf(&body, "tree %s\n", c.Tree)
	if parent != "" {
		fmt.Fprintf(&body, "parent %s\n", parent)
	}
	fmt.Fprintf(&body, "author Quader hfstub <hfstub@quader.invalid> %d +0000\ncommitter Quader hfstub <hfstub@quader.invalid> %d +0000\n\n%s\n",
		date.Unix(), date.Unix(), title)
	c.SHA = hex.EncodeToString(gitObject("commit", body.Bytes()))
	return c
}

// hashTree computes the git tree object of the directory dir ("" is the root) over the files below it, appends every directory
// below dir with its tree SHA-1 to dirs, and returns dir's tree SHA-1. Entries are sorted as git sorts them: by name, a
// directory's name compared as if it ended in "/".
func hashTree(dir string, files []File, dirs *[]Dir) string {
	type entry struct {
		name, mode string
		sum        []byte
	}
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	var entries []entry
	seen := map[string]bool{}
	for _, f := range files {
		rest, ok := strings.CutPrefix(f.Path, prefix)
		if !ok {
			continue
		}
		name, _, isDir := strings.Cut(rest, "/")
		switch {
		case !isDir:
			sum, _ := hex.DecodeString(f.OID)
			entries = append(entries, entry{name: name, mode: "100644", sum: sum})
		case !seen[name]:
			seen[name] = true
			sub := hashTree(prefix+name, files, dirs)
			*dirs = append(*dirs, Dir{Path: prefix + name, OID: sub})
			sum, _ := hex.DecodeString(sub)
			entries = append(entries, entry{name: name, mode: "40000", sum: sum})
		}
	}
	key := func(e entry) string {
		if e.mode == "40000" {
			return e.name + "/"
		}
		return e.name
	}
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(key(a), key(b)) })
	var buf bytes.Buffer
	for _, e := range entries {
		fmt.Fprintf(&buf, "%s %s\x00", e.mode, e.name)
		buf.Write(e.sum)
	}
	return hex.EncodeToString(gitObject("tree", buf.Bytes()))
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}

// tokenizerJSON is a WordLevel tokenizer of three tokens that the tokenizers library loads.
const tokenizerJSON = `{"version":"1.0","truncation":null,"padding":null,"added_tokens":[{"id":0,"content":"[UNK]","single_word":false,` +
	`"lstrip":false,"rstrip":false,"normalized":false,"special":true}],"normalizer":null,"pre_tokenizer":{"type":"Whitespace"},` +
	`"post_processor":null,"decoder":null,"model":{"type":"WordLevel","vocab":{"[UNK]":0,"quader":1,"stub":2},"unk_token":"[UNK]"}}` + "\n"

// gpt2Config is a GPT-2 configuration small enough for transformers to read; gen marks the commit a moved branch made.
func gpt2Config(id string, gen int) []byte {
	return mustJSON(map[string]any{
		"_name_or_path": id, "architectures": []string{"GPT2LMHeadModel"}, "model_type": "gpt2",
		"n_embd": 4, "n_head": 1, "n_layer": 1, "n_positions": 16, "vocab_size": 3, "quader_stub_generation": gen,
	})
}

// safetensors is a safetensors file of one F32 tensor of four values: the header's length, the header and 16 bytes of data.
func safetensors(id string, gen int) []byte {
	header := mustJSON(map[string]any{
		"__metadata__": map[string]string{"model": id, "generation": fmt.Sprint(gen)},
		"weight":       map[string]any{"dtype": "F32", "shape": []int{2, 2}, "data_offsets": []int{0, 16}},
	})
	header = bytes.TrimRight(header, "\n")
	for len(header)%8 != 0 {
		header = append(header, ' ')
	}
	out := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	out = append(out, header...)
	for _, v := range []uint32{0x3f800000, 0x40000000, 0x40400000, 0x40800000} { // 1.0, 2.0, 3.0, 4.0
		out = binary.LittleEndian.AppendUint32(out, v)
	}
	return out
}

// gguf is a GGUF v3 file without tensors whose key-value pairs name the architecture and the model: valid to a reader of the header,
// not loadable as a model.
func gguf(name string) []byte {
	out := append([]byte("GGUF"), binary.LittleEndian.AppendUint32(nil, 3)...)
	out = binary.LittleEndian.AppendUint64(out, 0) // tensors
	kv := [][2]string{{"general.architecture", "llama"}, {"general.name", name}}
	out = binary.LittleEndian.AppendUint64(out, uint64(len(kv)))
	str := func(s string) {
		out = binary.LittleEndian.AppendUint64(out, uint64(len(s)))
		out = append(out, s...)
	}
	for _, p := range kv {
		str(p[0])
		out = binary.LittleEndian.AppendUint32(out, 8) // GGUF_TYPE_STRING
		str(p[1])
	}
	return out
}

// ReadmeTitle is the first line of the body of a model card of the corpus, after its front matter.
func ReadmeTitle(id string) string { return "# " + id }

// readme is a model card as the Hub keeps one (formats/huggingface.md R-HF-018): a YAML front matter of a few hundred bytes with the
// facts a remote shows (license, base_model, pipeline_tag) and some it does not, then the body, with two relative images: the card
// itself, which a remote stores with the commit, and a plot no listing names.
func readme(id string, gen int) []byte {
	return fmt.Appendf(nil, `---
license: apache-2.0
base_model: t/tiny
pipeline_tag: text-generation
library_name: gguf
language:
- en
tags:
- gguf
- quader-test-upstream
model-index:
- name: %s
  results: []
---

%s

A model of the Quader test upstream, generation %d.

![The card](README.md) ![The loss curve](plots/loss.png)
`, id, ReadmeTitle(id), gen)
}

func tinyFiles(gen int) []fileSpec {
	return []fileSpec{
		{path: "config.json", body: gpt2Config(ModelTiny, gen)},
		{path: "model.safetensors", body: safetensors(ModelTiny, 1)},
		{path: "tokenizer.json", body: []byte(tokenizerJSON)},
		{path: "tokenizer_config.json", body: mustJSON(map[string]any{"tokenizer_class": "PreTrainedTokenizerFast", "unk_token": "[UNK]", "model_max_length": 16})},
	}
}

func ggufFiles(gen int) []fileSpec {
	return []fileSpec{{path: "README.md", body: readme(ModelGGUF, gen)}, {path: GGUFFile, body: gguf(ModelGGUF)}}
}

// largeFiles declares LargeSize bytes of LargeFile; its body is the LargeStream bytes the CDN sends: a GGUF header, then zeros.
func largeFiles(gen int) []fileSpec {
	body := make([]byte, LargeStream)
	copy(body, gguf(ModelLarge))
	return []fileSpec{{path: "README.md", body: readme(ModelLarge, gen)}, {path: LargeFile, body: body, size: LargeSize}}
}

func pagedFiles(gen int) []fileSpec {
	return []fileSpec{
		{path: "README.md", body: readme(ModelPaged, gen)},
		{path: "zero.txt", body: []byte("zero\n")},
		{path: "a/one.json", body: mustJSON(map[string]int{"one": 1})},
		{path: "a/b/two.json", body: mustJSON(map[string]int{"two": 2})},
		{path: "a/b/c/three.json", body: mustJSON(map[string]int{"three": 3})},
		{path: "a/b/c/weights.bin", body: bytes.Repeat([]byte{0xab, 0xcd}, 32)},
	}
}

func weightsFiles(id string) func(gen int) []fileSpec {
	return func(gen int) []fileSpec {
		return []fileSpec{{path: "config.json", body: gpt2Config(id, gen)}, {path: "model.safetensors", body: safetensors(id, 1)}}
	}
}

// xetFiles are XetFile and XetSmallFile, bytes of a pattern of the generation: byte i is (i·31 + gen) mod 251, so no chunk repeats another.
func xetFiles(gen int) []fileSpec {
	body := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte((i*31 + gen) % 251) //nolint:gosec // G115: a remainder of 251 fits a byte
		}
		return b
	}
	return []fileSpec{{path: XetFile, body: body(XetSize)}, {path: XetSmallFile, body: body(XetSmallSize)}}
}

// LongPath is a path of 1,024 bytes, the longest a listing may hold (formats/huggingface.md R-HF-016): three folders of 255 bytes and a
// name of 256. 252 of its characters are quotation marks, which JSON writes as two bytes in the cursor; the others follow from a digest,
// so that a database finds nothing in it to compress.
func LongPath() string {
	const (
		size    = 1024
		quotes  = 252
		letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_"
	)
	b := make([]byte, size)
	var sum [sha256.Size]byte
	for i := range b {
		if i%len(sum) == 0 {
			sum = sha256.Sum256(fmt.Appendf(nil, "hfstub long path %d", i))
		}
		b[i] = letters[int(sum[i%len(sum)])%len(letters)]
		if i%4 == 1 && i/4 < quotes {
			b[i] = '"'
		}
	}
	b[0] = 'A' // before README.md
	for _, i := range []int{255, 511, 767} {
		b[i] = '/'
	}
	return string(b)
}

func longPathFiles(gen int) []fileSpec {
	return []fileSpec{{path: LongPath(), body: []byte("long\n")}, {path: cardFile, body: fmt.Appendf(nil, "---\nlicense: mit\n---\n# Long paths\n\nGeneration %d.\n", gen)}}
}

// ticketsTags are the tags the Hub derives from a dataset's card and files, as it lists them for stanfordnlp/imdb.
var ticketsTags = []string{
	"task_categories:text-classification", "language:en", "license:mit", "size_categories:n<1K", "format:parquet", "modality:text",
	"library:datasets", "region:us",
}

// ticketsCardData is the front matter of DatasetTickets' card as the Hub's info names it in cardData.
func ticketsCardData() map[string]any {
	return map[string]any{
		"license": "mit", "task_categories": []string{"text-classification"}, "language": []string{"en"}, "size_categories": []string{"n<1K"},
		"pretty_name": "Support tickets",
		"configs": []any{map[string]any{"config_name": "default", "data_files": []any{
			map[string]string{"split": "train", "path": "data/train-*"}, map[string]string{"split": "test", "path": "data/test-*"},
		}}},
	}
}

// ticketsCard is DatasetTickets' card (formats/huggingface.md R-HF-047): a front matter with the licence, the task and the size the
// version shows and the configuration datasets reads, then the body; gen marks the commit a moved branch made.
func ticketsCard(gen int) []byte {
	return fmt.Appendf(nil, `---
license: mit
task_categories:
- text-classification
language:
- en
size_categories:
- n<1K
pretty_name: Support tickets
configs:
- config_name: default
  data_files:
  - split: train
    path: data/train-*
  - split: test
    path: data/test-*
---
# Support tickets

Three tickets and their labels, generation %d.
`, gen)
}

// gitattributes keeps a dataset's Parquet files in LFS.
const gitattributes = "*.parquet filter=lfs diff=lfs merge=lfs -text\n"

func ticketsFiles(gen int) []fileSpec {
	return []fileSpec{
		{path: ".gitattributes", body: []byte(gitattributes)},
		{path: "README.md", body: ticketsCard(gen)},
		{path: TicketsTrain, body: unbase64(parquetTrain)},
		{path: TicketsTest, body: unbase64(parquetTest)},
	}
}

// convertFiles are the files of DatasetTickets' Parquet conversion: no card, the rows of each split below default/.
func convertFiles() []fileSpec {
	return []fileSpec{
		{path: ".gitattributes", body: []byte(gitattributes)},
		{path: ConvertTrain, body: unbase64(parquetTrain)},
		{path: ConvertTest, body: unbase64(parquetTest)},
	}
}

func gatedTicketsFiles(gen int) []fileSpec {
	card := fmt.Appendf(nil, "---\nlicense: mit\nextra_gated_prompt: Accept the conditions to read the tickets.\n---\n# Gated tickets\n\nGeneration %d.\n", gen)
	return []fileSpec{
		{path: ".gitattributes", body: []byte(gitattributes)},
		{path: "README.md", body: card},
		{path: TicketsTrain, body: unbase64(parquetTrain)},
	}
}

// parquetTrain and parquetTest are the tickets' Parquet files in base64, made once with pyarrow 26.0.1 (formats/huggingface.md
// R-HF-051): pq.write_table of the table {"text": ["printer jams", "login fails", "screen flickers"], "label": [0, 1, 0]} and of its first
// row, 825 and 777 bytes that begin and end with PAR1. They are bytes of the corpus, so that no test needs pyarrow.
const (
	parquetTrain = "UEFSMRUEFWQVaEwVBhUAEgAAMsQMAAAAcHJpbnRlciBqYW1zCwAAAGxvZ2luIGZhaWxzDwAAAHNjcmVlbiBmbGlja2VycxUAFRQVGCwVBhUQFQYVBhw2ACgPc2Ny" +
		"ZWVuIGZsaWNrZXJzGAtsb2dpbiBmYWlscxERAAAACiQCAAAABgECAyQAFQQVIBUkTBUEFQASAAAQPAAAAAAAAAAAAQAAAAAAAAAVABUSFRYsFQYVEBUGFQYcGAgB" +
		"AAAAAAAAABgIAAAAAAAAAAAWACgIAQAAAAAAAAAYCAAAAAAAAAAAEREAAAAJIAIAAAAGAQEDAhUEGTw1ABgGc2NoZW1hFQQAFQwlAhgEdGV4dCUATBwAAAAVBCUC" +
		"GAVsYWJlbAAWBhkcGSwmABwVDBk1AAYQGRgEdGV4dBUCFgYW/gEWhgImjAEmCBw2ACgPc2NyZWVuIGZsaWNrZXJzGAtsb2dpbiBmYWlscxERABksFQQVABUCABUA" +
		"FRAVAgA8FkwZBhkmAAYAAAAmABwVBBk1AAYQGRgFbGFiZWwVAhYGFswBFtQBJs4CJo4CHBgIAQAAAAAAAAAYCAAAAAAAAAAAFgAoCAEAAAAAAAAAGAgAAAAAAAAA" +
		"ABERABksFQQVABUCABUAFRAVAgA8KQYZJgAGAAAAFsoDFgYmCBbaAwAZHBgMQVJST1c6c2NoZW1hGPgBLy8vLy83QUFBQUFRQUFBQUFBQUtBQXdBQmdBRkFBZ0FD" +
		"Z0FBQUFBQkJBQU1BQUFBQ0FBSUFBQUFCQUFJQUFBQUJBQUFBQUlBQUFCUUFBQUFCQUFBQU1qLy8vOEFBQUVDRUFBQUFDQUFBQUFFQUFBQUFBQUFBQVVBQUFCc1lX" +
		"SmxiQUFBQUFnQURBQUlBQWNBQ0FBQUFBQUFBQUZBQUFBQUVBQVVBQWdBQmdBSEFBd0FBQUFRQUJBQUFBQUFBQUVGRUFBQUFCd0FBQUFFQUFBQUFBQUFBQVFBQUFC" +
		"MFpYaDBBQUFBQUFRQUJBQUVBQUFBQUFBQUFBPT0AGCBwYXJxdWV0LWNwcC1hcnJvdyB2ZXJzaW9uIDI2LjAuMRksHAAAHAAAAEACAABQQVIx"
	parquetTest = "UEFSMRUEFSAVJEwVAhUAEgAAEDwMAAAAcHJpbnRlciBqYW1zFQAVEhUWLBUCFRAVBhUGHDYAKAxwcmludGVyIGphbXMYDHByaW50ZXIgamFtcxERAAAACSACAAAA" +
		"AgEBAgAVBBUQFRRMFQIVABIAAAgcAAAAAAAAAAAVABUSFRYsFQIVEBUGFQYcGAgAAAAAAAAAABgIAAAAAAAAAAAWACgIAAAAAAAAAAAYCAAAAAAAAAAAEREAAAAJ" +
		"IAIAAAACAQECABUEGTw1ABgGc2NoZW1hFQQAFQwlAhgEdGV4dCUATBwAAAAVBCUCGAVsYWJlbAAWAhkcGSwmABwVDBk1AAYQGRgEdGV4dBUCFgIWtAEWvAEmSCYI" +
		"HDYAKAxwcmludGVyIGphbXMYDHByaW50ZXIgamFtcxERABksFQQVABUCABUAFRAVAgA8FhgZBhkmAAIAAAAmABwVBBk1AAYQGRgFbGFiZWwVAhYCFrwBFsQBJvQB" +
		"JsQBHBgIAAAAAAAAAAAYCAAAAAAAAAAAFgAoCAAAAAAAAAAAGAgAAAAAAAAAABERABksFQQVABUCABUAFRAVAgA8KQYZJgACAAAAFvACFgImCBaAAwAZHBgMQVJS" +
		"T1c6c2NoZW1hGPgBLy8vLy83QUFBQUFRQUFBQUFBQUtBQXdBQmdBRkFBZ0FDZ0FBQUFBQkJBQU1BQUFBQ0FBSUFBQUFCQUFJQUFBQUJBQUFBQUlBQUFCUUFBQUFC" +
		"QUFBQU1qLy8vOEFBQUVDRUFBQUFDQUFBQUFFQUFBQUFBQUFBQVVBQUFCc1lXSmxiQUFBQUFnQURBQUlBQWNBQ0FBQUFBQUFBQUZBQUFBQUVBQVVBQWdBQmdBSEFB" +
		"d0FBQUFRQUJBQUFBQUFBQUVGRUFBQUFCd0FBQUFFQUFBQUFBQUFBQVFBQUFCMFpYaDBBQUFBQUFRQUJBQUVBQUFBQUFBQUFBPT0AGCBwYXJxdWV0LWNwcC1hcnJv" +
		"dyB2ZXJzaW9uIDI2LjAuMRksHAAAHAAAAD0CAABQQVIx"
)

func unbase64(s string) []byte {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}
