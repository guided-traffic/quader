/**
 * A scanner's tool version as a person reads it, one entry per program with its name (Q-VULN-396): the version of the tool `grype` names
 * the Grype that matches and the Syft that makes the analysis, `0.124.0+syft.1.58.0`, which reads `Grype 0.124.0` and `Syft 1.58.0`;
 * every other tool's is one entry.
 */
export function toolVersions(tool: string, version: string): readonly string[] {
  const [own, syft] = version.split('+syft.', 2);
  return syft ? [`${tool} ${own}`, `Syft ${syft}`] : [`${tool} ${version}`];
}
