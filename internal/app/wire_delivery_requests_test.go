package app

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// oneRepo is a repository reader that knows one repository by every id.
type oneRepo struct {
	repository.Reader
	format string
}

func (r oneRepo) ByID(context.Context, int64) (repository.Repository, error) {
	return repository.Repository{ID: "1", Class: repository.Remote, Format: r.format}, nil
}

// TestR_CUR_015_ContentNobodyCanReadIsAnError: where the data port of a format whose files name no version is missing, the question what no
// delivered tag holds answers an error and never that nothing is withheld (Q-CUR-108150); a format whose files name their version has nothing
// to read. Unit, microseconds.
func TestR_CUR_015_ContentNobodyCanReadIsAnError(t *testing.T) {
	for format, fails := range map[string]bool{"oci": true, "ollama": true, "npm": false} {
		got, err := withheldContent(formatPortsArea{}, oneRepo{format: format})(t.Context(), nil, 1, []string{"app"}, nil)
		if (err != nil) != fails || len(got) != 0 {
			t.Errorf("%s without a data port: %v, %v; an error is wanted: %v", format, got, err, fails)
		}
	}
}
