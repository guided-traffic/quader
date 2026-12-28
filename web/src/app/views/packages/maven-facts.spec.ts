import { PackageFile } from '../../api/packages-api';
import { buildOf, mavenDependencies, mavenEarlierBuilds, mavenFacts, mavenFiles, mavenRelocation, pinnedVersion } from './maven-facts';

/** A snapshot version as the format's view sends it (formats/maven.md R-MVN-021, internal/formats/maven/view.go). */
const base = 'org/acme/platform/http-client/4.3-SNAPSHOT/';
const metadata = {
  kind: 'maven-artifact',
  pom: { packaging: 'jar', name: 'Acme HTTP client', parent: { groupId: 'org.acme', artifactId: 'parent', version: '7' } },
  java: '17',
  dependencies: [
    { scope: 'compile', dependencies: [{ groupId: 'org.acme', artifactId: 'money', version: '1.1.0' }] },
    { scope: 'test', dependencies: [{ groupId: 'org.junit', artifactId: 'junit-bom', version: '5.11.0', type: 'pom', optional: true }] },
  ],
  files: [
    { path: base + 'http-client-4.3-20261212.093011-12.pom', extension: 'pom', size: 900, build: '20261212.093011-12' },
    { path: base + 'http-client-4.3-20261212.093011-12-sources.jar', classifier: 'sources', extension: 'jar', size: 400, build: '20261212.093011-12' },
  ],
  earlierBuilds: [{ build: '20261211.093010-11', number: 11, builtAt: '2026-12-11T09:30:10Z', storedAt: '2026-12-11T09:30:12Z', size: 1300 }],
  earlierBuildCount: 11,
};

describe('A Maven version is named by its coordinates and its builds by number and time (R-MVN-021)', () => {
  it('R-MVN-021 names a file by the name Maven resolves it by; the stamped stored name and the build stay details', () => {
    const pom = { path: base + 'http-client-4.3-20261212.093011-12.pom' } as PackageFile;
    const rows = mavenFiles(metadata, 'http-client', '4.3-SNAPSHOT', [pom]);
    expect(rows?.map((r) => [r.name, r.kind, r.storedName, r.build])).toEqual([
      ['http-client-4.3-SNAPSHOT.pom', 'POM', 'http-client-4.3-20261212.093011-12.pom', '20261212.093011-12'],
      ['http-client-4.3-SNAPSHOT-sources.jar', 'Sources', 'http-client-4.3-20261212.093011-12-sources.jar', '20261212.093011-12'],
    ]);
    expect(rows?.[0]?.file).toBe(pom);
    expect(rows?.[1]?.file).toBeNull();
    expect(mavenFiles({ kind: 'go-module' }, 'x', '1', [])).toBeNull();
  });

  it('R-MVN-021 reads a build stamp as its number and time, and the version that pins it', () => {
    expect(buildOf('20261212.093011-12')).toEqual({ number: 12, at: '2026-12-12T09:30:11Z' });
    expect(buildOf('not-a-stamp')).toBeNull();
    expect(pinnedVersion('4.3-SNAPSHOT', '20261212.093011-12')).toBe('4.3-20261212.093011-12');
  });

  it('R-MVN-021 shows the newest build by number in the facts, never its stamp', () => {
    const facts = new Map(mavenFacts(metadata));
    expect(facts.get('Newest build')).toMatch(/^Build 12, built /);
    expect(facts.get('Parent')).toBe('org.acme:parent:7');
    expect(facts.get('Java')).toBe('Java 17 or later');
    expect([...facts.values()].join(' ')).not.toContain('20261212.093011');
  });

  it('R-MVN-021 reads where the artifact moved, a part the POM leaves out as its own', () => {
    const moved = (relocation: object) => mavenRelocation({ kind: 'maven-artifact', pom: { relocation } }, 'org.acme:money', '1.1.0');
    expect(moved({ groupId: 'org.acme.finance', message: 'Moved.' })).toEqual({
      name: 'org.acme.finance:money',
      coordinates: 'org.acme.finance:money:1.1.0',
      message: 'Moved.',
    });
    expect(moved({ artifactId: 'amounts', version: '2.0.0' })).toEqual({ name: 'org.acme:amounts', coordinates: 'org.acme:amounts:2.0.0', message: '' });
    expect(moved({ version: '1.1.1' })).toEqual({ name: null, coordinates: 'org.acme:money:1.1.1', message: '' });
    expect(moved({ message: 'No successor.' })).toEqual({ name: null, coordinates: '', message: 'No successor.' });
    expect(moved({})).toBeNull();
    expect(mavenRelocation(metadata, 'org.acme:http-client', '4.3-SNAPSHOT')).toBeNull();
  });

  it('R-MVN-021 groups the dependencies by scope, with the type where it is not a JAR and an optional one marked', () => {
    expect(mavenDependencies(metadata).map((g) => [g.label, g.entries.map((e) => [e.alternatives[0]?.name, e.alternatives[0]?.qualifiers, e.mark])])).toEqual([
      ['compile', [['org.acme:money', '1.1.0', null]]],
      ['test', [['org.junit:junit-bom', '5.11.0 · pom', 'optional']]],
    ]);
  });

  it('R-MVN-009 lists the earlier builds with the count the server knows; a release has no block', () => {
    expect(mavenEarlierBuilds(metadata)).toEqual({
      builds: [{ build: '20261211.093010-11', number: 11, builtAt: '2026-12-11T09:30:10Z', storedAt: '2026-12-11T09:30:12Z', uploader: '', size: 1300 }],
      count: 11,
    });
    expect(mavenEarlierBuilds({ kind: 'maven-artifact', earlierBuilds: [] })).toBeNull();
  });
});
