package vsx

import (
	"context"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a local repository serves (R-VSX-030): the answers a remote gives, from its own rows and its stored .vsix files, no upstream asked.
//
//	the gallery's and Open VSX's documents ─▶ the rows, whose versions are those with a live .vsix (render.go, restrender.go)
//	the .vsix                              ─▶ the stored item, through a download's gates
//	its .sha256                            ─▶ the item's digest; no .sigzip and no key, as a local version carries no registry signature
//	manifest, vsixmanifest, readme, …      ─▶ the member of the stored .vsix the manifest names, once the item's checks hold
//
// And what every class asks before it hands out a readme: the wiki level of the repository the version comes from (R-AUTHZ-034, Q-VSX-73,
// wikiReadable), which in a virtual repository is the member's.

// wikiReadable reports whether the caller may read the readme of an extension: the wiki part of the repository, which its own level
// opens (R-AUTHZ-034). It is one question for every version of an extension.
func wikiReadable(ctx context.Context, rq *formats.Request, e extension) bool {
	return rq.Host.WikiReadable(ctx, rq, formats.Target{Package: e.id(), Path: e.document(), Actions: []formats.Action{formats.ActionRead}})
}

// selection is an extension with those of its versions an answer names.
type selection struct {
	listing
	versions []rows.Version
}

// listedKinds are the documents of a version an answer lists where the version has them.
func listedKinds() []fileKind {
	return []fileKind{fileVSIXManifest, fileReadme, fileChangelog, fileLicense, fileIcon}
}

// listedDocuments are the stored paths of the documents of the kinds given that an answer may list: those a remote's URL map holds, those
// the .vsix of a local version holds, each asked of the repository the version comes from; never a readme of an extension whose wiki the
// caller may not read there.
func listedDocuments(ctx context.Context, rq *formats.Request, st Store, sel []selection, kinds []fileKind) (map[string]bool, error) {
	out := map[string]bool{}
	paths := map[int64][]string{}
	sources := map[string]*formats.Request{"": rq}
	for _, s := range sel {
		e := folded(s.Listed)
		wiki := map[string]bool{}
		for _, v := range s.versions {
			from := s.from[platformVersion(v)]
			src, asked := sources[from]
			if !asked {
				var err error
				if src, err = memberRequest(rq, from); err != nil {
					return nil, err
				}
				sources[from] = src
			}
			if src == nil {
				continue // the member left the repository since the merge
			}
			loc := location{ext: e, version: v.Version, platform: platform.Platform(v.Platform)}
			for _, k := range kinds {
				if k == fileReadme {
					if _, asked := wiki[from]; !asked {
						wiki[from] = wikiReadable(ctx, src, e)
					}
					if !wiki[from] {
						continue
					}
				}
				p := loc.as(k).stored()
				if src.RepoRef().Class != formats.Local {
					paths[src.RepoRef().ID] = append(paths[src.RepoRef().ID], p)
				} else if slices.Contains(v.Assets, k.upstreamFile()) {
					out[p] = true
				}
			}
		}
	}
	for repo, ps := range paths {
		mapped, err := st.Mapped(ctx, nil, repo, ps)
		if err != nil {
			return nil, err
		}
		for _, p := range mapped {
			out[p] = true
		}
	}
	return out, nil
}

// heldVSIX is the stored .vsix of a local repository's version and platform.
func heldVSIX(ctx context.Context, rq *formats.Request, l location) (formats.Item, error) {
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: l.as(fileVSIX).stored()})
	if err == nil && (!found || it.Folder) {
		err = notFound("file " + l.fileName())
	}
	return it, err
}

// serveHeld answers a local repository's .vsix: the stored item, once readable has passed.
func serveHeld(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location) error {
	it, err := heldVSIX(ctx, rq, l)
	if err != nil {
		return err
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}

// serveHeldSHA256 answers a local .vsix's .sha256: the hex digest alone, as Open VSX writes it.
func serveHeldSHA256(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location) error {
	it, err := heldVSIX(ctx, rq, l)
	if err != nil {
		return err
	}
	sum := hex.EncodeToString(it.Digests.SHA256)
	return writeFile(rq, w, []byte(sum), `"`+sum+`"`, mediaText)
}

// serveHeldDocument answers a document of a local version out of its stored .vsix, once the checks of a download of it hold: its two
// members, or the member its manifest names for the kind.
func (f *Format) serveHeldDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location) error {
	it, err := heldVSIX(ctx, rq, l)
	if err != nil {
		return err
	}
	if err := rq.Host.Items().Check(ctx, rq, it); err != nil {
		return err
	}
	var body []byte
	switch l.kind {
	case fileManifest:
		body, err = f.readMember(ctx, rq, it, vsix.PackageMember)
	case fileVSIXManifest:
		body, err = f.readMember(ctx, rq, it, vsix.ManifestMember)
	default:
		body, err = f.readAsset(ctx, rq, it, assetOf(l.kind))
	}
	if err != nil {
		return err
	}
	if body == nil {
		return notFound(l.kind.upstreamFile() + " of " + l.ext.id() + " " + l.version)
	}
	// The .vsix never changes and the document is one of its members, so the two name the answer.
	return writeFile(rq, w, body, `"`+hex.EncodeToString(it.Digests.SHA256)+l.kind.suffix()+`"`, documentMedia(l.kind, body))
}

// readAsset reads the member a stored .vsix's manifest names for an asset type, nil for none.
func (f *Format) readAsset(ctx context.Context, rq *formats.Request, it formats.Item, asset string) ([]byte, error) {
	release, err := workmem.Charge(ctx, min(it.Size, maxBlocks*readBlock)+vsix.MaxMember)
	if err != nil {
		return nil, err
	}
	defer release()
	z, err := f.openHeld(ctx, rq, it)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	as, err := vsix.ReadAssets(z, f.limits(), map[string]int64{asset: vsix.MaxMember})
	if err != nil {
		return nil, err
	}
	a, ok := as[asset]
	if !ok {
		return nil, nil
	}
	return append([]byte{}, a.Data...), nil
}

// readmeMember reports a member that is a version's readme: the one the .vsix's manifest names as its details, or a file of the
// extension's folder that is called readme, in any case.
func (f *Format) readmeMember(ctx context.Context, rq *formats.Request, it formats.Item, member string) (bool, error) {
	name, inRoot := strings.CutPrefix(strings.ToLower(member), memberPrefix)
	if inRoot && (name == "readme" || strings.HasPrefix(name, "readme.")) {
		return true, nil
	}
	z, err := f.openHeld(ctx, rq, it)
	var as map[string]vsix.Asset
	if err == nil {
		defer z.Close()
		as, err = vsix.ReadAssets(z, f.limits(), map[string]int64{vsix.AssetDetails: 0})
	}
	switch {
	case err != nil && (untrusted.IsRefused(err) || untrusted.IsTooLarge(err)):
		return true, nil // which member is the readme cannot be told, so none is answered
	case err != nil:
		return false, err
	}
	return as[vsix.AssetDetails].Name == member, nil
}
