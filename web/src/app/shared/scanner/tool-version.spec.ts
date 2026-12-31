import { toolVersions } from './tool-version';

describe('toolVersions', () => {
  // R-VULN-057, Q-VULN-16600, Q-VULN-64180: the screens name the programs; what stands behind them is for the comparison of two analyses.
  it('names the programs and leaves out what only the comparison needs', () => {
    expect(toolVersions('Trivy', '0.70.0+settings.1')).toEqual(['Trivy 0.70.0']);
    expect(toolVersions('Grype', '0.124.0+syft.1.58.0.stereoscope.0.4.3.rpmdb.0.2.2.readers.1a2b3c4d.settings.1')).toEqual(['Grype 0.124.0', 'Syft 1.58.0']);
    expect(toolVersions('ClamAV', '1.5.5')).toEqual(['ClamAV 1.5.5']);
  });
});
