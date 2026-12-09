package ansiblestub

import "github.com/guided-traffic/quader/test/stubkit"

// Inflight returns the requests open now, their maximum since the last reset and their number (stubkit.Inflight).
func (s *Server) Inflight() stubkit.Inflight { return s.fl.Read() }
