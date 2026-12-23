package v1

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/avatar"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The operations of the pictures of users, projects and repositories (R-API-055). The image is untrusted input: internal/avatar decides
// the format by the bytes, bounds the size before decoding and stores new PNGs made from the pixels. These handlers find the owner by the
// rules of its own record, read the bounded body, map the refusals to the problems of the API, and set the headers of the image answers.

// AvatarService is the picture store behind the operations (*avatar.Store).
type AvatarService interface {
	Record(ctx context.Context, o avatar.Owner) (avatar.Record, error)
	Put(ctx context.Context, o avatar.Owner, who avatar.Who, declared string, body []byte, cut avatar.Cut) (avatar.Record, error)
	Recut(ctx context.Context, o avatar.Owner, who avatar.Who, from avatar.Record, cut avatar.Cut) (avatar.Record, error)
	Remove(ctx context.Context, o avatar.Owner, who avatar.Who) (bool, error)
	HasIcon(ctx context.Context, o avatar.Owner, hexDigest string) error
	OpenIcon(ctx context.Context, o avatar.Owner, hexDigest string) ([]byte, error)
	OpenSource(ctx context.Context, o avatar.Owner) (data []byte, hexDigest string, release func(), err error)
	RepositoryIcons(ctx context.Context, ids []string) (map[string]string, error)
}

// avatarURL is the avatarUrl of a user record: the path of the image, nil for a user without one.
func avatarURL(sha256 string) *string { return pictureURL(avatar.Owner{Kind: avatar.KindUser}, sha256) }

// projectAvatarURL is the avatarUrl of a project record.
func projectAvatarURL(key, sha256 string) *string {
	return pictureURL(avatar.Owner{Kind: avatar.KindProject, Name: key}, sha256)
}

// repositoryAvatarURL is the avatarUrl of a repository's records.
func repositoryAvatarURL(name qname.Repo, sha256 string) *string {
	return pictureURL(repositoryOwner("", name), sha256)
}

// pictureURL is the path of an owner's icon, nil without one. A user's names the digest alone, a project's and a repository's its owner
// too, whose own access rule decides the read (Q-API-620).
func pictureURL(o avatar.Owner, sha256 string) *string {
	if sha256 == "" {
		return nil
	}
	u := "/api/v1/avatars/" + sha256
	switch o.Kind {
	case avatar.KindProject:
		u = "/api/v1/projects/" + url.PathEscape(o.Name) + "/avatar/" + sha256
	case avatar.KindRepository:
		project, key, _ := strings.Cut(o.Name, "/")
		u = "/api/v1/projects/" + url.PathEscape(project) + "/repositories/" + url.PathEscape(key) + "/avatar/" + sha256
	}
	return &u
}

func repositoryOwner(id string, name qname.Repo) avatar.Owner {
	return avatar.Owner{Kind: avatar.KindRepository, ID: id, Name: name.String(), Project: name.Project}
}

func (s *Server) avatars() (AvatarService, error) {
	if s.o.Avatars == nil {
		return nil, unavailable("The avatar store")
	}
	return s.o.Avatars, nil
}

// ownerFunc finds whose picture an operation is about, or why this caller is not told.
type ownerFunc func(r *http.Request) (avatar.Owner, error)

// ownAvatar is the caller's own picture. A caller that is not a user answers 403: a service account or a CI token has no avatar. A token
// limited to part of its owner's rights never gets here: the operations declare x-quader-owner-rights, and the shared authorization step
// refuses it (Q-API-213, Q-API-214).
func ownAvatar(r *http.Request) (avatar.Owner, error) {
	p := httpcaller.PrincipalFrom(r.Context())
	if p.Kind != httpcaller.KindUser && p.Kind != httpcaller.KindBreakGlass {
		return avatar.Owner{}, errs.E(errs.Forbidden, errs.CodeForbidden, "Service accounts and CI tokens have no avatar.")
	}
	return avatar.Owner{Kind: avatar.KindUser, ID: p.ID, Name: p.Name}, nil
}

// projectPicture is the picture of a project for a caller the authorization step admitted to changing it. write says that the operation
// changes it, which the built-in project refuses.
func (s *Server) projectPicture(key string, write bool) ownerFunc {
	return func(r *http.Request) (avatar.Owner, error) {
		svc, err := s.projects()
		if err == nil && write {
			err = project.RefusePictureOfUpstream(key)
		}
		var p project.Project
		if err == nil {
			p, err = svc.Get(r.Context(), key)
		}
		return projectOwner(p), err
	}
}

func projectOwner(p project.Project) avatar.Owner {
	return avatar.Owner{Kind: avatar.KindProject, ID: p.ID, Name: p.Key, Project: p.Key}
}

// repositoryPicture is projectPicture for a repository. One that is being deleted has no picture to change any more and is answered as a
// missing one.
func (s *Server) repositoryPicture(projectKey, repoKey string, write bool) ownerFunc {
	return func(r *http.Request) (avatar.Owner, error) {
		name := qname.Repo{Project: projectKey, Key: repoKey}
		svc, err := s.repositoryService()
		if err == nil && write {
			err = project.RefusePictureOfUpstream(projectKey)
		}
		var st repository.Stored
		if err == nil {
			st, err = svc.Get(r.Context(), name)
		}
		if err == nil && st.Repository.Lifecycle != repository.Active {
			err = authz.NotFound()
		}
		return repositoryOwner(st.Repository.ID, name), err
	}
}

// readImage returns the declared media type and the body of an upload. The type is checked before a byte is read, and the body
// is read through a reader that stops one byte above the limit: a larger body, whatever Content-Length says, is refused while
// it is read and never held beyond the limit.
func readImage(w http.ResponseWriter, r *http.Request) (string, []byte, error) {
	declared := r.Header.Get("Content-Type")
	switch mt, _, err := mime.ParseMediaType(declared); {
	case err != nil, mt != "image/png" && mt != "image/jpeg" && mt != "image/webp":
		return "", nil, errs.E(errs.Unsupported, errs.CodeUnsupported, "The request body must be image/png, image/jpeg or image/webp.")
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, avatar.MaxUpload))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return "", nil, avatarTooLarge()
	}
	if err != nil {
		return "", nil, errs.E(errs.Invalid, errs.CodeInvalid, "The request body could not be read.", errs.WithCause(err))
	}
	return declared, data, nil
}

func avatarTooLarge() error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, "The image is larger than "+strconv.Itoa(avatar.MaxUpload)+" bytes.")
}

// avatarErr maps a refusal of internal/avatar to its problem (R-API-055).
func avatarErr(err error) error {
	invalid := func(reason errs.Reason, detail string) error {
		return errs.E(errs.Invalid, errs.CodeValidation, "The image cannot be used.", errs.WithFields(errs.InvalidValue("", reason, detail)))
	}
	switch {
	case errors.Is(err, avatar.ErrNotFound):
		return errs.E(errs.NotFound, errs.CodeNotFound, "There is no such picture.")
	case errors.Is(err, avatar.ErrEmpty):
		return errs.E(errs.Invalid, errs.CodeInvalid, "The request body is empty.")
	case errors.Is(err, avatar.ErrTooLarge):
		return avatarTooLarge()
	case errors.Is(err, avatar.ErrUnsupportedType):
		return errs.E(errs.Unsupported, errs.CodeUnsupported, "The content is not a PNG, JPEG or WebP image.")
	case errors.Is(err, avatar.ErrTypeMismatch):
		return errs.E(errs.Unsupported, errs.CodeUnsupported, "The content is not the image format that Content-Type names.")
	case errors.Is(err, avatar.ErrAnimated):
		return invalid(errs.ReasonAnimatedImage, "only a still image is accepted")
	case errors.Is(err, avatar.ErrDimensions):
		return invalid(errs.ReasonImageDimensions, "the image must be at least "+strconv.Itoa(avatar.MinSide)+" x "+strconv.Itoa(avatar.MinSide)+
			" pixels and at most "+strconv.Itoa(avatar.MaxPixels)+" pixels in all; a progressive JPEG of four components, or a very narrow progressive one, fewer")
	case errors.Is(err, avatar.ErrComplex):
		return invalid(errs.ReasonImageComplex, "the image has too many scans or takes too long to decode")
	case errors.Is(err, avatar.ErrCorrupt):
		return invalid(errs.ReasonImageDamaged, "the image is damaged or truncated")
	case errors.Is(err, avatar.ErrBusy):
		return errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is processing other images; try again.", errs.WithRetryAfter(time.Second))
	case errors.Is(err, blob.ErrCorrupt):
		return errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "The stored image failed its check.", errs.WithRetryAfter(5*time.Second), errs.WithCause(err))
	}
	return errs.Wrap(err, "api.avatar")
}

// toAvatar renders the record of a picture.
func toAvatar(o avatar.Owner, rec avatar.Record) gen.Avatar {
	return gen.Avatar{
		Url: *pictureURL(o, rec.SHA256), Width: rec.Width, Height: rec.Height,
		Cut: gen.AvatarCut{Zoom: rec.Cut.Zoom, X: rec.Cut.X, Y: rec.Cut.Y},
	}
}

// pictureOf is the store and the owner of an operation.
func (s *Server) pictureOf(r *http.Request, find ownerFunc) (AvatarService, avatar.Owner, error) {
	svc, err := s.avatars()
	if err != nil {
		return nil, avatar.Owner{}, err
	}
	o, err := find(r)
	return svc, o, err
}

func (s *Server) who(r *http.Request, o avatar.Owner) avatar.Who {
	c := s.caller(r)
	return avatar.Who{Actor: c.Actor, Source: c.Source, Self: o.Kind == avatar.KindUser}
}

func answerPicture(w http.ResponseWriter, r *http.Request, o avatar.Owner, rec avatar.Record) {
	w.Header().Set("ETag", rec.Tag())
	writeJSON(w, r, http.StatusOK, toAvatar(o, rec))
}

// readPicture answers GET …/avatar: the record.
func (s *Server) readPicture(w http.ResponseWriter, r *http.Request, find ownerFunc) {
	svc, o, err := s.pictureOf(r, find)
	var rec avatar.Record
	if err == nil {
		rec, err = svc.Record(r.Context(), o)
	}
	if err != nil {
		httpserver.Problem(w, r, avatarErr(err))
		return
	}
	if !NotModified(w, r, rec.Tag()) {
		answerPicture(w, r, o, rec)
	}
}

// cutOf is a cut out of optional numbers: what is absent is the centre square's. The first number outside its range is
// 422 and named by the pointer below prefix.
func cutOf(zoom, x, y *float64, refuse func(errs.FieldError) error, prefix string) (avatar.Cut, error) {
	cut := avatar.CentreCut()
	for _, n := range []struct {
		dst *float64
		src *float64
	}{{&cut.Zoom, zoom}, {&cut.X, x}, {&cut.Y, y}} {
		if n.src != nil {
			*n.dst = *n.src
		}
	}
	refused := cut.Refused()
	if len(refused) == 0 {
		return cut, nil
	}
	lo, hi := int64(0), int64(1)
	if refused[0] == "zoom" {
		lo, hi = 1, avatar.MaxZoom
	}
	return cut, refuse(errs.Between(prefix+refused[0], lo, hi, errs.UnitNumber))
}

// setPicture answers PUT …/avatar: the body is the image, the parameters are the cut.
func (s *Server) setPicture(w http.ResponseWriter, r *http.Request, find ownerFunc, zoom, x, y *float64) {
	svc, o, err := s.pictureOf(r, find)
	var cut avatar.Cut
	if err == nil {
		cut, err = cutOf(zoom, x, y, refusedParam, "")
	}
	var declared string
	var body []byte
	if err == nil {
		declared, body, err = readImage(w, r)
	}
	var rec avatar.Record
	if err == nil {
		rec, err = svc.Put(r.Context(), o, s.who(r, o), declared, body, cut)
	}
	if err != nil {
		httpserver.Problem(w, r, avatarErr(err))
		return
	}
	answerPicture(w, r, o, rec)
}

// updatePicture answers PATCH …/avatar: another cut of the stored picture. If-Match is compared with the record before a decoding slot is
// taken, and the store compares that record again with the rows it locked for the change.
func (s *Server) updatePicture(w http.ResponseWriter, r *http.Request, find ownerFunc) {
	ctx := r.Context()
	pre, err := ParseIfMatch(r)
	var patch []byte
	if err == nil {
		patch, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var svc AvatarService
	var o avatar.Owner
	if err == nil {
		svc, o, err = s.pictureOf(r, find)
	}
	var rec avatar.Record
	if err == nil {
		rec, err = svc.Record(ctx, o)
	}
	if err == nil && pre.Present && !pre.Any && pre.Tag != rec.Tag() {
		err = pictureChanged(rec)
	}
	var cut avatar.Cut
	if err == nil {
		cut, err = patchedCut(rec.Cut, patch)
	}
	if err == nil {
		rec, err = svc.Recut(ctx, o, s.who(r, o), rec, cut)
		if errors.Is(err, avatar.ErrChanged) {
			// The tag of the answer is a help to the client: without the read the refusal stands without it.
			now, readErr := svc.Record(ctx, o)
			if err = errPictureChanged(); readErr == nil {
				err = pictureChanged(now)
			}
		}
	}
	if err != nil {
		httpserver.Problem(w, r, avatarErr(err))
		return
	}
	answerPicture(w, r, o, rec)
}

const pictureChangedDetail = "The picture or its cut changed since you loaded it; reload it and try again."

func errPictureChanged() error {
	return errs.E(errs.PreconditionFailed, errs.CodePreconditionFailed, pictureChangedDetail)
}

func pictureChanged(now avatar.Record) error {
	return errs.E(errs.PreconditionFailed, errs.CodePreconditionFailed, pictureChangedDetail, errs.WithExtension("currentEtag", now.Tag()))
}

// patchedCut is the cut a merge patch asks for: an absent number stays, null is the centre square's.
func patchedCut(now avatar.Cut, patch []byte) (avatar.Cut, error) {
	var cur gen.AvatarPatch
	raw, err := json.Marshal(gen.Avatar{Cut: gen.AvatarCut{Zoom: now.Zoom, X: now.X, Y: now.Y}})
	if err == nil {
		err = json.Unmarshal(raw, &cur)
	}
	if err != nil {
		return avatar.Cut{}, errs.Wrap(err, "api.avatar.patch")
	}
	next, err := ApplyMergePatch(cur, patch)
	if err != nil {
		return avatar.Cut{}, err
	}
	if next.Cut == nil {
		return avatar.CentreCut(), nil
	}
	return cutOf(next.Cut.Zoom, next.Cut.X, next.Cut.Y, func(f errs.FieldError) error {
		return errs.E(errs.Invalid, errs.CodeValidation, "The cut is outside its range.", errs.WithFields(f))
	}, "/cut/")
}

// removePicture answers DELETE …/avatar: 204 also when there is none.
func (s *Server) removePicture(w http.ResponseWriter, r *http.Request, find ownerFunc) {
	svc, o, err := s.pictureOf(r, find)
	if err == nil {
		_, err = svc.Remove(r.Context(), o, s.who(r, o))
	}
	if err != nil {
		httpserver.Problem(w, r, avatarErr(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readSource answers GET …/avatar/source: the whole stored picture, to whoever may change it, kept by no cache.
func (s *Server) readSource(w http.ResponseWriter, r *http.Request, find ownerFunc) {
	svc, o, err := s.pictureOf(r, find)
	var img []byte
	var digest string
	release := func() {}
	if err == nil {
		img, digest, release, err = svc.OpenSource(r.Context(), o)
	}
	if err != nil {
		httpserver.Problem(w, r, avatarErr(err))
		return
	}
	defer release()
	writeImage(w, r, img, `"`+digest+`"`, "no-store")
}

// avatarCache is how a browser keeps an icon: the URL names the content, so it never changes; private, because who may read it is
// decided for each caller.
const avatarCache = "private, max-age=31536000, immutable"

// readIcon answers GET …/avatar/{digest} and GET /api/v1/avatars/{digest} for the icon of o.
func (s *Server) readIcon(w http.ResponseWriter, r *http.Request, o avatar.Owner, digest string) {
	svc, err := s.avatars()
	if err == nil {
		err = svc.HasIcon(r.Context(), o, digest)
	}
	if err != nil {
		httpserver.Problem(w, r, iconErr(err))
		return
	}
	tag := `"` + strings.ToLower(digest) + `"`
	// The answers of this route keep the cache policy of the image, a 304 included: a 304 that said no-store would replace
	// the stored entry's immutable policy (RFC 9111 section 4.3.4). A 304 does not read the blob.
	if IfNoneMatchHits(r, tag) {
		w.Header().Set("ETag", tag)
		w.Header().Set("Cache-Control", avatarCache)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	img, err := svc.OpenIcon(r.Context(), o, digest)
	if err != nil {
		httpserver.Problem(w, r, iconErr(err))
		return
	}
	writeImage(w, r, img, tag, avatarCache)
}

func iconErr(err error) error {
	if errors.Is(err, avatar.ErrNotFound) {
		return errs.E(errs.NotFound, errs.CodeNotFound, "No avatar has this digest.")
	}
	return avatarErr(err)
}

// writeImage answers a stored PNG. It is no JSON answer: it replaces the headers of R-API-017 with those of a response the browser
// renders as a picture and nothing else.
func writeImage(w http.ResponseWriter, r *http.Request, img []byte, tag, cache string) {
	h := w.Header()
	h.Set("Content-Type", avatar.ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Content-Disposition", `inline; filename="avatar.png"`)
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", cache)
	h.Set("ETag", tag)
	h.Set("Content-Length", strconv.Itoa(len(img)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(img) //nolint:gosec // G705: image/png with nosniff and a sandboxing CSP; the bytes are the PNG this server encoded
	}
}

// The operations of a user's own avatar.

// GetOwnAvatar implements GET /api/v1/users/me/avatar.
func (s *Server) GetOwnAvatar(w http.ResponseWriter, r *http.Request, _ gen.GetOwnAvatarParams) {
	s.readPicture(w, r, ownAvatar)
}

// SetAvatar implements PUT /api/v1/users/me/avatar.
func (s *Server) SetAvatar(w http.ResponseWriter, r *http.Request, p gen.SetAvatarParams) {
	s.setPicture(w, r, ownAvatar, p.Zoom, p.X, p.Y)
}

// UpdateAvatar implements PATCH /api/v1/users/me/avatar.
func (s *Server) UpdateAvatar(w http.ResponseWriter, r *http.Request, _ gen.UpdateAvatarParams) {
	s.updatePicture(w, r, ownAvatar)
}

// RemoveAvatar implements DELETE /api/v1/users/me/avatar.
func (s *Server) RemoveAvatar(w http.ResponseWriter, r *http.Request) {
	s.removePicture(w, r, ownAvatar)
}

// GetOwnAvatarSource implements GET /api/v1/users/me/avatar/source.
func (s *Server) GetOwnAvatarSource(w http.ResponseWriter, r *http.Request) {
	s.readSource(w, r, ownAvatar)
}

// GetUserAvatarImage implements GET /api/v1/avatars/{digest}: the icon of whichever user has it.
func (s *Server) GetUserAvatarImage(w http.ResponseWriter, r *http.Request, digest gen.AvatarDigest, _ gen.GetUserAvatarImageParams) {
	s.readIcon(w, r, avatar.Owner{Kind: avatar.KindUser}, digest)
}

// RemoveUserAvatar implements DELETE /api/v1/users/{username}/avatar: the moderation of an administrator.
func (s *Server) RemoveUserAvatar(w http.ResponseWriter, r *http.Request, username string) {
	if !s.identityReady(w, r) {
		return
	}
	svc, err := s.avatars()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	u, err := s.o.Auth.Manager.GetUser(r.Context(), username)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	c := s.caller(r)
	if _, err := svc.Remove(r.Context(), avatar.Owner{Kind: avatar.KindUser, ID: u.ID, Name: u.Name}, avatar.Who{Actor: c.Actor, Source: c.Source}); err != nil {
		httpserver.Problem(w, r, avatarErr(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// The operations of a project's icon.

// GetProjectAvatar implements GET /api/v1/projects/{projectKey}/avatar.
func (s *Server) GetProjectAvatar(w http.ResponseWriter, r *http.Request, key string, _ gen.GetProjectAvatarParams) {
	s.readPicture(w, r, s.projectPicture(key, false))
}

// SetProjectAvatar implements PUT /api/v1/projects/{projectKey}/avatar.
func (s *Server) SetProjectAvatar(w http.ResponseWriter, r *http.Request, key string, p gen.SetProjectAvatarParams) {
	s.setPicture(w, r, s.projectPicture(key, true), p.Zoom, p.X, p.Y)
}

// UpdateProjectAvatar implements PATCH /api/v1/projects/{projectKey}/avatar.
func (s *Server) UpdateProjectAvatar(w http.ResponseWriter, r *http.Request, key string, _ gen.UpdateProjectAvatarParams) {
	s.updatePicture(w, r, s.projectPicture(key, true))
}

// RemoveProjectAvatar implements DELETE /api/v1/projects/{projectKey}/avatar.
func (s *Server) RemoveProjectAvatar(w http.ResponseWriter, r *http.Request, key string) {
	s.removePicture(w, r, s.projectPicture(key, true))
}

// GetProjectAvatarSource implements GET /api/v1/projects/{projectKey}/avatar/source.
func (s *Server) GetProjectAvatarSource(w http.ResponseWriter, r *http.Request, key string) {
	s.readSource(w, r, s.projectPicture(key, false))
}

// GetProjectAvatarImage implements GET /api/v1/projects/{projectKey}/avatar/{digest}. The project's own read decides who is answered, in
// its order (projectInSight), before the digest is looked at.
func (s *Server) GetProjectAvatarImage(w http.ResponseWriter, r *http.Request, key, digest string, _ gen.GetProjectAvatarImageParams) {
	svc, err := s.projects()
	var p project.Project
	if err == nil {
		p, _, err = s.projectInSight(r, svc, key)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.readIcon(w, r, projectOwner(p), digest)
}

// The operations of a repository's icon.

// GetRepositoryAvatar implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar.
func (s *Server) GetRepositoryAvatar(w http.ResponseWriter, r *http.Request, projectKey, repoKey string, _ gen.GetRepositoryAvatarParams) {
	s.readPicture(w, r, s.repositoryPicture(projectKey, repoKey, false))
}

// SetRepositoryAvatar implements PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar.
func (s *Server) SetRepositoryAvatar(w http.ResponseWriter, r *http.Request, projectKey, repoKey string, p gen.SetRepositoryAvatarParams) {
	s.setPicture(w, r, s.repositoryPicture(projectKey, repoKey, true), p.Zoom, p.X, p.Y)
}

// UpdateRepositoryAvatar implements PATCH /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar.
func (s *Server) UpdateRepositoryAvatar(w http.ResponseWriter, r *http.Request, projectKey, repoKey string, _ gen.UpdateRepositoryAvatarParams) {
	s.updatePicture(w, r, s.repositoryPicture(projectKey, repoKey, true))
}

// RemoveRepositoryAvatar implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar.
func (s *Server) RemoveRepositoryAvatar(w http.ResponseWriter, r *http.Request, projectKey, repoKey string) {
	s.removePicture(w, r, s.repositoryPicture(projectKey, repoKey, true))
}

// GetRepositoryAvatarSource implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar/source.
func (s *Server) GetRepositoryAvatarSource(w http.ResponseWriter, r *http.Request, projectKey, repoKey string) {
	s.readSource(w, r, s.repositoryPicture(projectKey, repoKey, false))
}

// GetRepositoryAvatarImage implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar/{digest}. The repository's own read
// decides who is answered, in its order (repositoryInSight), before the digest is looked at.
func (s *Server) GetRepositoryAvatarImage(w http.ResponseWriter, r *http.Request, projectKey, repoKey, digest string, _ gen.GetRepositoryAvatarImageParams) {
	name := qname.Repo{Project: projectKey, Key: repoKey}
	_, st, _, err := s.repositoryInSight(r, name)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.readIcon(w, r, repositoryOwner(st.Repository.ID, name), digest)
}

// repositoryIcons returns the digests of the icons of repositories by their IDs, in one statement; none on a replica without the store.
func (s *Server) repositoryIcons(ctx context.Context, sts ...repository.Stored) (map[string]string, error) {
	if s.o.Avatars == nil || len(sts) == 0 {
		return nil, nil
	}
	ids := make([]string, len(sts))
	for i, st := range sts {
		ids[i] = st.Repository.ID
	}
	return s.o.Avatars.RepositoryIcons(ctx, ids)
}

// iconsAfterWrite is repositoryIcons for the answer of a write: a failed read cannot undo the write, so it is logged and answered without
// the pictures, and the next read shows them.
func (s *Server) iconsAfterWrite(ctx context.Context, sts ...repository.Stored) map[string]string {
	icons, err := s.repositoryIcons(ctx, sts...)
	if err != nil {
		httpserver.Logger(ctx).Warn("avatarUrl: the icon of the written repository could not be read; the answer goes without it", "error", err)
	}
	return icons
}
