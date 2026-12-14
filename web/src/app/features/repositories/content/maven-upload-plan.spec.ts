import { describe, expect, it } from 'vitest';
import { coordinatesOf, planUpload, readPom } from './maven-upload-plan';

const project = (body: string): string =>
  `<?xml version="1.0" encoding="UTF-8"?>\n<project xmlns="http://maven.apache.org/POM/4.0.0">\n  <modelVersion>4.0.0</modelVersion>\n${body}\n</project>\n`;
const file = (name: string, text = 'x'): File => new File([text], name);
const reason = (r: { ok: boolean; reason?: string }): string => (r.ok ? '' : (r.reason ?? ''));

describe("The coordinates of Maven's screen upload (R-MVN-006, R-MVN-007)", () => {
  it("R-MVN-007 reads the coordinates as the server does: the parent's group and version applied, properties resolved, text trimmed", () => {
    expect(coordinatesOf(project('<groupId> org.acme.tools </groupId><artifactId>http-client</artifactId><version>2.4.1</version>'))).toEqual({
      ok: true,
      coordinates: { groupId: 'org.acme.tools', artifactId: 'http-client', version: '2.4.1' },
    });
    const inherited = project(
      '<parent><groupId>org.acme</groupId><artifactId>parent</artifactId><version>7</version></parent>' +
        '<artifactId>${project.parent.artifactId}-${kind}</artifactId><version>${revision}</version>' +
        '<properties><kind>money</kind><revision>${pom.parent.version}.${minor}</revision><minor>1</minor></properties>',
    );
    expect(coordinatesOf(inherited)).toEqual({ ok: true, coordinates: { groupId: 'org.acme', artifactId: 'parent-money', version: '7.1' } });
  });

  it('R-MVN-007 refuses a POM it cannot read, saying why', () => {
    const id = '<groupId>org.acme</groupId><artifactId>lib</artifactId>';
    const cases: readonly (readonly [string, string])[] = [
      ['<project><artifactId>', 'The file is not the XML of a Maven project.'],
      ['<settings/>', 'The file is not the XML of a Maven project.'],
      ['<!DOCTYPE project><project/>', 'The POM declares a document type, which Quader does not read.'],
      [project('<groupId>org.acme</groupId><version>1.0</version>'), 'The POM names no artifactId.'],
      [project('<artifactId>lib</artifactId><version>1.0</version>'), 'The POM names no groupId, nor does its parent.'],
      [project(`${id}<version>1.0</version><version>1.1</version>`), 'The POM names its version twice.'],
      [project(`${id}<version>\${revision}</version>`), 'The POM itself does not resolve the property revision of its version.'],
      [project(`${id}<version>\${a}</version><properties><a>\${b}</a><b>\${a}</b></properties>`), 'The POM itself does not resolve the property a of its version.'],
      [project('<groupId>org/acme</groupId><artifactId>lib</artifactId><version>1.0</version>'), "The POM's groupId org/acme is not one a Maven path can hold."],
      [project(`${id}<version>4.3-SNAPSHOT</version>`), '4.3-SNAPSHOT is a snapshot version. Its builds are numbered by mvn deploy or gradle publish; the screen uploads releases.'],
    ];
    for (const [xml, want] of cases) expect(reason(coordinatesOf(xml)), xml).toBe(want);
  });

  it('R-MVN-007 reads a POM declared ISO-8859-1 as such and refuses another encoding', async () => {
    const latin = new Uint8Array([
      ...new TextEncoder().encode('<?xml version="1.0" encoding="ISO-8859-1"?><project><groupId>org.acme</groupId><artifactId>lib</artifactId><version>1.0</version><name>'),
      0xe9,
      ...new TextEncoder().encode('</name></project>'),
    ]);
    expect(await readPom(new Blob([latin]))).toEqual({ ok: true, coordinates: { groupId: 'org.acme', artifactId: 'lib', version: '1.0' } });
    expect(reason(await readPom(new Blob(['<?xml version="1.0" encoding="UTF-16"?><project/>'])))).toBe(
      'The POM is declared UTF-16. Quader reads a POM in UTF-8, ISO-8859-1 or US-ASCII.',
    );
  });
});

describe("The files of Maven's screen upload (R-MVN-006)", () => {
  const pom = project('<groupId>org.acme.tools</groupId><artifactId>http-client</artifactId><version>2.4.1</version>');

  it("R-MVN-006 puts the POM first under its layout name and each of the version's files at its path; it says why any other is not sent", async () => {
    const plan = await planUpload([
      file('http-client-2.4.1.jar'),
      file('pom.xml', pom),
      file('pom.xml.asc'),
      file('http-client-2.4.1-sources.jar'),
      file('http-client-2.4.1.jar.sha1'),
      file('maven-metadata.xml'),
      file('original-http-client-2.4.1.jar'),
      file('http-client-2.4.10.jar'),
    ]);
    if (!plan.ok) throw new Error(plan.reason);
    expect(plan.files.map((f) => [f.file.name, f.path, f.skipped])).toEqual([
      ['pom.xml', 'org/acme/tools/http-client/2.4.1/http-client-2.4.1.pom', ''],
      ['http-client-2.4.1.jar', 'org/acme/tools/http-client/2.4.1/http-client-2.4.1.jar', ''],
      ['pom.xml.asc', 'org/acme/tools/http-client/2.4.1/http-client-2.4.1.pom.asc', ''],
      ['http-client-2.4.1-sources.jar', 'org/acme/tools/http-client/2.4.1/http-client-2.4.1-sources.jar', ''],
      ['http-client-2.4.1.jar.sha1', '', 'Not sent: Quader computes checksums and maven-metadata.xml itself.'],
      ['maven-metadata.xml', '', 'Not sent: Quader computes checksums and maven-metadata.xml itself.'],
      ['original-http-client-2.4.1.jar', '', 'Not sent: the name does not start with http-client-2.4.1, so it is no file of this version.'],
      ['http-client-2.4.10.jar', '', 'Not sent: the name does not start with http-client-2.4.1, so it is no file of this version.'],
    ]);
    expect(plan.files.map((f) => f.pom)).toEqual([true, false, false, false, false, false, false, false]);
  });

  it('R-MVN-006 takes exactly one POM', async () => {
    expect(reason(await planUpload([file('http-client-2.4.1.jar')]))).toBe('Add the POM: Quader reads the coordinates of every file from it.');
    expect(reason(await planUpload([file('pom.xml', pom), file('http-client-2.4.1.pom', pom)]))).toBe(
      'Several POMs are chosen. Upload one version at a time, with its one POM.',
    );
  });
});
