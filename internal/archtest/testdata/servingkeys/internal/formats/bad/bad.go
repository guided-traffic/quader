package bad

import "example.test/fix/internal/repository"

type request struct{ Repo *repository.Repository }

type wrapped struct{ repository.Repository }

func key(rq request) int64 { return rq.Repo.Version }

func memberKey(ms []repository.Repository) (n int64) {
	for _, m := range ms {
		n += m.Version
	}
	return n
}

func promoted(w wrapped) int64 { return w.Version }
