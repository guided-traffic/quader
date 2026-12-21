package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// RemoteStore is the part of the data port the remote class reads (R-OLL-011, R-OLL-016): the remote's own key, whose private half
// never leaves the data port, the tags a remote holds, and the tags the last lookup read of ollama.com's page (Q-OLL-75, Q-OLL-76).
type RemoteStore interface {
	// SignTokenRequest is the Authorization value of Ollama's token request to tokenURL, signed with the remote's own key
	// (rows.TokenRequestText, rows.TokenAuthorization); the key stays in the port (Q-ARCH-1503). A repository without a key answers an
	// error of the kind NotFound.
	SignTokenRequest(ctx context.Context, repoID int64, tokenURL string) (string, error)
	// HeldTags lists at most limit tags a remote repository holds of a name, the most recently fetched first: a tag document whose
	// manifest has its row, whether or not the upstream still lists it.
	HeldTags(ctx context.Context, repoID int64, name string, limit int) ([]rows.HeldTag, error)
	// IsChild reports whether a recorded list of the name names the target as a child. A remote asks it for every small blob it stores,
	// so it reads the target's references and never a manifest's, of which a large model has thousands.
	IsChild(ctx context.Context, repoID int64, name string, target [32]byte) (bool, error)
	// ListedTags is what KeepListedTags kept of a name, the catalogue's own encoding; found is false where nothing is kept.
	ListedTags(ctx context.Context, repoID int64, name string) (tags []byte, found bool, err error)
	// KeepListedTags keeps the tags a lookup read of the name's page in place of those before; a repository keeps the lists of at
	// most 1,000 names, the most recently read.
	KeepListedTags(ctx context.Context, repoID int64, name string, tags []byte) error
	// ForgetListedTags forgets the list of a name whose page answered that the model is not there.
	ForgetListedTags(ctx context.Context, repoID int64, name string) error
}
