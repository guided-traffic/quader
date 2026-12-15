package report

import (
	"context"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/osv"
)

// EPSSOn says that the source epss is on (R-VULN-030, Q-VULN-21): the findings carry the score of their CVE, and the list takes the filter
// epssFrom and the sort by the score. While it is off no score is read and both are refused (Q-VULN-373).
func (s *Service) EPSSOn() bool {
	return s.cfg.Enabled && s.cfg.EPSSMode != "" && s.cfg.EPSSMode != "off"
}

// EPSSInfo is the attribution of the scores and the file they come from, which every answer that shows a score carries (Q-VULN-373).
type EPSSInfo struct {
	advisory.Source
	// Attribution is the sentence that names the source as EPSS asks products to.
	Attribution string
	// ModelVersion and ScoreDate are the model and the day of the stored file; "" before the first import.
	ModelVersion, ScoreDate string
}

// EPSS returns the attribution and the stored file of the scores; nil while the source is off.
func (s *Service) EPSS(ctx context.Context) (*EPSSInfo, error) {
	if !s.EPSSOn() {
		return nil, nil
	}
	model, day, _, err := s.st.EPSSFile(ctx)
	if err != nil {
		return nil, err
	}
	return &EPSSInfo{Source: osv.EPSSSource(), Attribution: osv.EPSSAttribution, ModelVersion: model, ScoreDate: day}, nil
}
