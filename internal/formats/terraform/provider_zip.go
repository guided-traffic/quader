package terraform

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// providerZipLimits bound the zip of one provider platform (R-TF-006, R-ARCH-028). They were fixed from the largest provider of
// registry.terraform.io, measured on 2026-12-10 with a HEAD request of its zip and a range request of the zip's central directory:
// hashicorp/aws 6.75.0, linux_amd64, a zip of 177,758,111 bytes with 2 entries, LICENSE.txt and the executable
// terraform-provider-aws_v6.75.0_x5 of 814,387,360 bytes, deflated 4.6:1. The archive unpacks to at most 2 GiB (2.6 times that
// executable, and the bound of every pass that keeps nothing), holds at most 64 entries, and no entry compresses by more than 100:1
// (the default). The entries are streamed through SHA-256 and never held in memory.
var providerZipLimits = untrusted.Limits{
	Entries:     64,
	StreamBytes: 2 << 30,
	Ratio:       100,
}

// providerZipFacts is what the check of a platform's zip found.
type providerZipFacts struct {
	// H1 is the "h1:" hash of the zip's unpacked files, as Terraform records it in .terraform.lock.hcl.
	H1 string
	// Executable is the name of the provider's executable at the zip's root.
	Executable string
	// Files is the number of regular files.
	Files int
}

// inspectProviderZip checks the zip of a platform of the provider of type typ (lower case) and computes its h1: hash (R-TF-006).
// The zip is untrusted input (untrusted.NewZip, which refuses links, encrypted entries, names two readers read differently and
// crossed bounds); every name is a relative path inside the archive with no empty, "." or ".." segment, no backslash and no control
// character, and no file lies below another file. At the root there is a regular file whose name starts with
// terraform-provider-<type>: the executable Terraform looks for after it unpacks the zip (its cached provider's ExecutableFile).
// A refusal is 422 naming the rule; a crossed bound 413.
func inspectProviderZip(ctx context.Context, ra io.ReaderAt, size int64, typ string) (providerZipFacts, error) {
	z, err := untrusted.NewZip(ctx, ra, size, providerZipLimits)
	if err != nil {
		return providerZipFacts{}, err
	}
	var facts providerZipFacts
	files := make([]h1File, 0, len(z.Entries()))
	dirs := map[string]bool{}
	exe := "terraform-provider-" + typ
	for _, e := range z.Entries() {
		name, err := providerEntryName(e.Name, e.Dir)
		if err != nil {
			return providerZipFacts{}, err
		}
		markParents(dirs, name)
		if e.Dir {
			continue
		}
		h := sha256.New()
		if _, err := z.StreamEntry(e, 0, h); err != nil {
			return providerZipFacts{}, err
		}
		f := h1File{Name: name}
		h.Sum(f.SHA256[:0])
		files = append(files, f)
		if facts.Executable == "" && !strings.Contains(name, "/") && strings.HasPrefix(name, exe) {
			facts.Executable = name
		}
	}
	for _, f := range files {
		if dirs[f.Name] {
			return providerZipFacts{}, untrusted.Refused(fmt.Sprintf("The zip holds entries below the file %q.", shortName(f.Name)))
		}
	}
	if facts.Executable == "" {
		return providerZipFacts{}, untrusted.Refused(fmt.Sprintf("The zip holds no file named %s… at its root: the provider's executable.", exe))
	}
	facts.H1, facts.Files = h1Hash(files), len(files)
	return facts, nil
}

// providerEntryName is the path of an entry inside the unpacked zip: the name without the trailing slash of a directory. An absolute
// name, a backslash, a control character, or an empty, "." or ".." segment is refused: the entry would land outside the directory the
// client unpacks into, or two clients would unpack it differently.
func providerEntryName(name string, dir bool) (string, error) {
	n := name
	if dir {
		n = strings.TrimSuffix(n, "/")
	}
	bad := n == "" || strings.HasPrefix(n, "/") || strings.ContainsRune(n, '\\') || strings.ContainsFunc(n, unicode.IsControl)
	for _, seg := range strings.Split(n, "/") {
		bad = bad || seg == "" || seg == "." || seg == ".."
	}
	if bad {
		return "", untrusted.Refused(fmt.Sprintf("The zip entry %q is not a relative path inside the archive.", shortName(name)))
	}
	return n, nil
}

// markParents records every directory above name.
func markParents(dirs map[string]bool, name string) {
	for i := strings.LastIndexByte(name, '/'); i > 0; i = strings.LastIndexByte(name[:i], '/') {
		dirs[name[:i]] = true
	}
}
