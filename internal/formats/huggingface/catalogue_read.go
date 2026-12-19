package huggingface

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286, R-HF-048): a model's ID or a dataset's package name, the command of
// huggingface-cli or hf download (a dataset's with --repo-type dataset) and git clone, the page on the Hub (a dataset's below
// datasets/), a line of Python that loads it (from_pretrained("…"), model="…", load_dataset("…"), a repo_type="dataset" beside a
// repo_id="…"), and an hf:// path of HfFileSystem.

var _ discover.LookupReader = remoteAdapter{}

// downloadValued are the flags of the Hub's download command that take a value; --revision names the version.
func downloadValued() []string {
	return []string{flagRepoType, "--local-dir", "--cache-dir", "--include", "--exclude", "--token", "--max-workers", "--etag-timeout"}
}

// flagRepoType is the download command's flag that names the repository type.
const flagRepoType = "--repo-type"

// hubPage is the start of an address of the Hub's site.
const hubPage = `^(?:www\.)?(?:huggingface\.co|hf\.co)/`

// lookupTexts are the commands and the pages a person copies that the lookup reads. A dataset's page keeps datasets/ in the name.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "huggingface-cli download", Valued: downloadValued(), VersionFlag: "--revision"},
			{Words: "hf download", Valued: downloadValued(), VersionFlag: "--revision"},
			{Words: "git clone", Valued: []string{"-b", "--branch", "--depth", "-o", "--origin", "--filter"}},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(hubPage + `(?P<name>datasets)/(?P<name>[^/]+)/(?P<name>[^/]+?)(?:\.git)?(?:/(?:tree|blob|resolve|commit)/(?P<version>[^/]+).*|/.*)?$`)},
			{Pattern: regexp.MustCompile(hubPage + `(?P<name>[^/]+)/(?P<name>[^/]+?)(?:\.git)?(?:/(?:tree|blob|resolve|commit)/(?P<version>[^/]+).*|/.*)?$`)},
			{Pattern: regexp.MustCompile(hubPage + `(?P<name>[^/]+?)(?:\.git)?$`)},
		},
	}
}

// loadsModel is the model a line of Python names: AutoModel.from_pretrained("Qwen/Qwen2.5-0.5B"), pipeline(..., model="gpt2"),
// snapshot_download(repo_id="…").
var loadsModel = regexp.MustCompile(`(?:from_pretrained\s*\(\s*|\bmodel\s*=\s*|\brepo_id\s*=\s*)["']([^"']+)["']`)

// loadsDataset is the dataset a line of Python names: load_dataset("stanfordnlp/imdb").
var loadsDataset = regexp.MustCompile(`\bload_dataset\s*\(\s*["']([^"']+)["']`)

// namesDataset is a repository type of dataset beside the ID: --repo-type dataset of the download command, repo_type="dataset" of a
// line of Python.
var namesDataset = regexp.MustCompile(`(?:(?:^|\s)--repo-type(?:\s+|=)|\brepo_type\s*=\s*)["']?dataset["']?(?:[\s,)]|$)`)

// notModel reports whether a first segment of the Hub's pages names no model.
func notModel(segment string) bool {
	switch segment {
	case "datasets", "spaces", "docs", "models", "blog", "collections", "papers", "organizations",
		"settings", "join", "login", "pricing", "learn", "tasks", "posts", "api":
		return true
	}
	return false
}

// ReadLookup implements [discover.LookupReader]: the package name a text names, a model's ID or datasets/ and a dataset's ID, and the
// revision it names as the version asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	if p, ok := readHFPath(strings.TrimSpace(text)); ok {
		t = p
	}
	name := strings.TrimSpace(t.Name)
	switch m, d := loadsModel.FindStringSubmatch(name), loadsDataset.FindStringSubmatch(name); {
	case d != nil:
		name = typeDataset.pkg(d[1])
	case m != nil:
		name = m[1]
	}
	if !strings.HasPrefix(name, datasetPrefix) && namesDataset.MatchString(text) {
		name = typeDataset.pkg(name)
	}
	first, _, _ := strings.Cut(nameOf(name).id, "/")
	if notModel(strings.ToLower(first)) || !ValidPackage(name) {
		return discover.Typed{}, formats.NameShapeError("A Hugging Face lookup takes a model's ID or a dataset's, for example " +
			"openai-community/gpt2 or datasets/stanfordnlp/imdb; the page on the Hub, its download or git clone command, a from_pretrained " +
			"or load_dataset line and an hf:// path are read as the model or the dataset they name.")
	}
	return discover.Typed{Name: name, Version: discover.Pinned(t.Version)}, nil
}

// readHFPath reads an hf:// path of HfFileSystem: hf://[datasets/]{org}/{name}[@{rev}][/{path}], the revision encoded as the client
// writes it (refs%2Fconvert%2Fparquet).
func readHFPath(text string) (discover.Typed, bool) {
	rest, ok := strings.CutPrefix(text, "hf://")
	if !ok {
		return discover.Typed{}, false
	}
	t := typeModel
	if r, ok := strings.CutPrefix(rest, datasetPrefix); ok {
		t, rest = typeDataset, r
	}
	seg := strings.SplitN(rest, "/", 3)
	if len(seg) < 2 {
		return discover.Typed{}, false
	}
	name, rev, _ := strings.Cut(seg[1], "@")
	if dec, err := url.PathUnescape(rev); err == nil {
		rev = dec
	}
	return discover.Typed{Name: t.pkg(seg[0] + "/" + name), Version: rev}, true
}
