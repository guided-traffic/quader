package npmstub

import "github.com/guided-traffic/quader/test/stubkit"

// Inflight returns the requests open now, their maximum since the last reset and their number (stubkit.Inflight). The control API and the replication host are not counted: the
// bound of R-REPO-055 is on fetches of the registry host.
func (s *Server) Inflight() stubkit.Inflight { return s.fl.Read() }
