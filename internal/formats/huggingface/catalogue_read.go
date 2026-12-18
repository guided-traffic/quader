package huggingface

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a model's ID, the command of huggingface-cli or hf download and git
// clone of the model, the model's page on the Hub, and a line of Python that loads it (from_pretrained("…"), model="…").

var _ discover.LookupReader = remoteAdapter{}

// downloadValued are the flags of the Hub's download command that take a value; --revision names the version.
func downloadValued() []string {
	return []string{"--repo-type", "--local-dir", "--cache-dir", "--include", "--exclude", "--token", "--max-workers", "--etag-timeout"}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "huggingface-cli download", Valued: downloadValued(), VersionFlag: "--revision"},
			{Words: "hf download", Valued: downloadValued(), VersionFlag: "--revision"},
			{Words: "git clone", Valued: []string{"-b", "--branch", "--depth", "-o", "--origin", "--filter"}},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^(?:www\.)?(?:huggingface\.co|hf\.co)/(?P<name>[^/]+)/(?P<name>[^/]+?)(?:\.git)?(?:/(?:tree|blob|resolve|commit)/(?P<version>[^/]+).*|/.*)?$`)},
			{Pattern: regexp.MustCompile(`^(?:www\.)?(?:huggingface\.co|hf\.co)/(?P<name>[^/]+?)(?:\.git)?$`)},
		},
	}
}

// loadsModel is the model a line of Python names: AutoModel.from_pretrained("Qwen/Qwen2.5-0.5B"), pipeline(..., model="gpt2").
var loadsModel = regexp.MustCompile(`(?:from_pretrained\s*\(\s*|\bmodel\s*=\s*|\brepo_id\s*=\s*)["']([^"']+)["']`)

// notModel reports whether a first segment of the Hub's pages names no model.
func notModel(segment string) bool {
	switch segment {
	case "datasets", "spaces", "docs", "models", "blog", "collections", "papers", "organizations",
		"settings", "join", "login", "pricing", "learn", "tasks", "posts", "api":
		return true
	}
	return false
}

// ReadLookup implements [discover.LookupReader]: the model's ID a text names, the revision it names as the version asked.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	id := strings.TrimSpace(t.Name)
	if m := loadsModel.FindStringSubmatch(id); m != nil {
		id = m[1]
	}
	first, _, _ := strings.Cut(id, "/")
	if notModel(strings.ToLower(first)) || !ValidID(id) {
		return discover.Typed{}, formats.NameShapeError("A Hugging Face lookup takes a model's ID, for example openai-community/gpt2; " +
			"the model's page on the Hub, its download or git clone command and a from_pretrained line are read as the model they name.")
	}
	return discover.Typed{Name: id, Version: discover.Pinned(t.Version)}, nil
}
