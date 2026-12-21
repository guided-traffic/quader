package mirror

import "github.com/guided-traffic/quader/internal/remotecuration"

// failureOf is the failure recorded with a pending package, nil when it has none.
func (s *memStore) failureOf(id int64, name string) *remotecuration.Failure {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.pending[id][name]; p != nil {
		return p.failure
	}
	return nil
}
