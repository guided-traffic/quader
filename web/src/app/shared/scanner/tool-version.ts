/**
 * A scanner's tool version as a person reads it, one entry per program with its name (Q-VULN-396): the version of the tool `grype` names
 * the Grype that matches and the Syft that makes the analysis,
 * `0.124.0+syft.1.58.0.stereoscope.0.4.3.rpmdb.0.2.2.readers.1a2b3c4d.settings.1`, which reads `Grype 0.124.0` and `Syft 1.58.0`. What
 * stands behind the Syft, and Trivy's `+settings.1`, is for the comparison of two analyses and is left out (Q-VULN-16600, Q-VULN-64180);
 * every other tool's version is one entry.
 */
export function toolVersions(tool: string, version: string): readonly string[] {
  const [own, libraries] = version.split('+syft.', 2);
  return libraries ? [`${tool} ${own}`, `Syft ${libraries.split('.stereoscope.', 1)[0]}`] : [`${tool} ${version.split('+settings.', 1)[0]}`];
}
