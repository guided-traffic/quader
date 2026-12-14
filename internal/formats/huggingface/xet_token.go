package huggingface

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The Xet write token (R-HF-029, Q-HF-64, Q-HF-69): hf_xet asks it before an upload with the client's token and reads the access
// token, its expiry and the casUrl of the upload; every CAS request then carries that access token, never the client's. The casUrl names
// a session of its own (R-HF-030), drawn here for the caller and the model and created by its first CAS request.

// A Xet upload's session ID is a nonce of 128 random bits and a tag of 128 bits that binds it to the caller and the model: 64 hexadecimal
// digits in the casUrl. The tag is no secret, it only lets a CAS request of another caller or for another model answer 404, as an unknown
// session (R-HF-030), before it reads a byte; what keeps the uploads of two callers apart is the upload session's scope.
const (
	sessionNonce = 16
	sessionTag   = 16
)

// xetWriteToken is GET api/models/{org}/{name}/xet-write-token/{rev} (R-HF-029): for a caller who may deploy to the model and a branch
// of it, a Xet token of push on the model and the casUrl of a new upload session.
func (f Format) xetWriteToken(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := refusePullRequest(rq); err != nil {
		return err
	}
	id, rev := rq.Params.Get(paramModel), rq.Params.Get(paramRev)
	if err := authorizeModel(ctx, rq, id, rq.Route.Action); err != nil {
		return err
	}
	st, err := localStore(rq)
	if err != nil {
		return err
	}
	if _, err := localBranch(ctx, st, rq.RepoRef().ID, id, rev, false); err != nil {
		return err
	}
	tok, exp, err := rq.Host.XetTokens().Issue(rq, id, true)
	if err != nil {
		return err
	}
	session, err := newXetSession(rq, id)
	if err != nil {
		return err
	}
	return writeXetToken(rq, w, xetTokenAnswer{AccessToken: tok, Exp: exp.Unix(), CasURL: repoURL(rq) + escapePath(xetWritePath+"/"+id+"/"+session)})
}

// newXetSession draws the ID of a Xet upload's session for the caller and the model.
func newXetSession(rq *formats.Request, id string) (string, error) {
	b := make([]byte, sessionNonce, sessionNonce+sessionTag)
	if _, err := rand.Read(b); err != nil {
		return "", errs.E(errs.Internal, errs.CodeInternal, "huggingface: a Xet session ID", errs.WithCause(err))
	}
	return hex.EncodeToString(append(b, xetSessionTag(rq, id, b)...)), nil
}

// xetSessionOwned reports whether a session ID was drawn for the request's caller and the model.
func xetSessionOwned(rq *formats.Request, id, session string) bool {
	b, err := hex.DecodeString(session)
	if err != nil || len(b) != sessionNonce+sessionTag {
		return false
	}
	return subtle.ConstantTimeCompare(b[sessionNonce:], xetSessionTag(rq, id, b[:sessionNonce])) == 1
}

// xetSessionTag is the tag of a session's nonce: the SHA-256 of the caller as its upload sessions are scoped (Subject.UploaderKey), the
// model and the nonce, cut to sessionTag bytes.
func xetSessionTag(rq *formats.Request, id string, nonce []byte) []byte {
	h := sha256.New()
	for _, part := range [][]byte{[]byte("quader.huggingface.xet-session"), []byte(rq.Subject.UploaderKey()), []byte(id), nonce} {
		_, _ = h.Write(binary.BigEndian.AppendUint32(nil, uint32(len(part)))) //nolint:gosec // G115: a part is far below 4 GiB
		_, _ = h.Write(part)
	}
	return h.Sum(nil)[:sessionTag]
}

// writeXetToken writes the answer of a Xet token route, a read's or an upload's, in both forms (R-HF-029): the JSON body hf_xet reads and
// the headers huggingface_hub reads, never cached.
func writeXetToken(rq *formats.Request, w http.ResponseWriter, ans xetTokenAnswer) error {
	body, err := json.Marshal(ans) //nolint:gosec // G117: the answer of a token route is the token (R-HF-029)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a token answer does not encode", errs.WithCause(err))
	}
	h := w.Header()
	h.Set(headerXetCAS, ans.CasURL)
	h.Set(headerXetToken, ans.AccessToken)
	h.Set(headerXetExp, strconv.FormatInt(ans.Exp, 10))
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return nil
}
