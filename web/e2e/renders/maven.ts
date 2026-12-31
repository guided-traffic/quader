import { APIRequestContext, Page, expect } from '@playwright/test';
import { zipArchive } from './advisories';
import { amend, answer, read } from './answer';
import { expectStatus, patient } from './seed';

/*
 * The Maven artifacts of the renders (formats/maven.md R-MVN-006, R-MVN-008, R-MVN-021). The seed deploys each file with one PUT to the
 * repository's Maven address, as `mvn deploy` does, with the token as the password of Basic: a JAR of one class (its class-file version
 * gives the Java line) and a POM, each a few hundred bytes. A snapshot's builds carry fixed stamps, so a second run sends the same files,
 * which are answered 200 and change nothing.
 *
 *   http-client 4.2.0         a release of five files: its POM with a name, a description, a URL, a licence, its SCM and dependencies
 *                             of four scopes (one of this repository, so its name links), the JAR (Java 17, an annotation processor),
 *                             the sources, the javadoc and Gradle's module file
 *   http-client 4.3-SNAPSHOT  twelve builds of a POM and a JAR each, two days apart: the newest and eleven earlier ones
 *   money 1.1.0               the dependency http-client names in this repository
 */

/**
 * The repositories, in the other project: the local one the seed deploys to, a remote of Maven Central, which fetches nothing in the
 * profile, and the virtual over both, the local one its deploy target (R-MVN-016).
 */
export const mavenRepos = { local: 'maven-local', central: 'maven-central', virtual: 'maven-all' } as const;

const GROUP = 'org.acme.platform';

/** The release and the snapshot version as the screens open them. */
export const mavenArtifact = { format: 'maven', name: `${GROUP}:http-client`, repo: mavenRepos.local, version: '4.2.0', snapshot: '4.3-SNAPSHOT' } as const;

/** The small library http-client names. */
export const mavenMoney = { format: 'maven', name: `${GROUP}:money`, repo: mavenRepos.local, version: '1.1.0' } as const;

/** The builds of the snapshot version: its stamps, oldest first. */
export const mavenBuilds: readonly string[] = Array.from({ length: 12 }, (_, i) => {
  const day = String(i * 2 + 1).padStart(2, '0');
  return `202611${day}.0930${String(i * 4 + 10).padStart(2, '0')}-${i + 1}`;
});

const DEPENDENCIES: readonly (readonly [string, string, string, string?])[] = [
  [GROUP, 'money', '1.1.0'],
  ['com.fasterxml.jackson.core', 'jackson-databind', '2.18.2'],
  ['org.slf4j', 'slf4j-api', '2.0.16'],
  ['jakarta.annotation', 'jakarta.annotation-api', '3.0.0', 'provided'],
  ['ch.qos.logback', 'logback-classic', '1.5.12', 'runtime'],
  ['org.junit.jupiter', 'junit-jupiter', '5.11.3', 'test'],
  ['org.mockito', 'mockito-core', '5.14.2', 'test'],
];

/** A POM of the version; http-client's names every fact the page shows. */
function pom(artifact: string, version: string): string {
  const head = ['<?xml version="1.0" encoding="UTF-8"?>', '<project xmlns="http://maven.apache.org/POM/4.0.0">', '  <modelVersion>4.0.0</modelVersion>'];
  const id = [`  <groupId>${GROUP}</groupId>`, `  <artifactId>${artifact}</artifactId>`, `  <version>${version}</version>`];
  if (artifact !== 'http-client') return [...head, ...id, '  <description>Exact decimal amounts and currencies.</description>', '</project>', ''].join('\n');
  const deps = DEPENDENCIES.flatMap(([g, a, v, scope]) => [
    '    <dependency>',
    `      <groupId>${g}</groupId>`,
    `      <artifactId>${a}</artifactId>`,
    `      <version>${v}</version>`,
    ...(scope ? [`      <scope>${scope}</scope>`] : []),
    '    </dependency>',
  ]);
  return [
    ...head,
    ...id,
    '  <packaging>jar</packaging>',
    '  <name>Acme HTTP client</name>',
    '  <description>The HTTP client of the platform team: retries, timeouts and tracing for every service call.</description>',
    '  <url>https://git.example-company.com/platform/http-client</url>',
    '  <licenses>',
    '    <license>',
    '      <name>Apache-2.0</name>',
    '      <url>https://www.apache.org/licenses/LICENSE-2.0</url>',
    '    </license>',
    '  </licenses>',
    '  <scm>',
    '    <url>https://git.example-company.com/platform/http-client</url>',
    '    <connection>scm:git:https://git.example-company.com/platform/http-client.git</connection>',
    `    <tag>${version.endsWith('-SNAPSHOT') ? 'HEAD' : 'v' + version}</tag>`,
    '  </scm>',
    '  <dependencies>',
    ...deps,
    '  </dependencies>',
    '</project>',
    '',
  ].join('\n');
}

/** A JAR of one class of class-file version 61 (Java 17), and a manifest, with the entry that names an annotation processor; a few hundred bytes. */
function jar(artifact: string, note: string, processor?: string): Buffer {
  const cls = Buffer.from([0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, 61, 0, 2, 1, 0, 1, 0x41]);
  return zipArchive([
    { name: 'META-INF/MANIFEST.MF', data: Buffer.from(`Manifest-Version: 1.0\nImplementation-Title: ${artifact}\nImplementation-Version: ${note}\n`) },
    { name: `org/acme/platform/${artifact.replace(/-/g, '')}/Client.class`, data: cls },
    ...(processor ? [{ name: 'META-INF/services/javax.annotation.processing.Processor', data: Buffer.from(`${processor}\n`) }] : []),
  ]);
}

/** Gradle's module metadata beside a POM that names it. */
function moduleFile(version: string): string {
  return JSON.stringify({ formatVersion: '1.1', component: { group: GROUP, module: 'http-client', version }, variants: [] }, null, 2) + '\n';
}

/** Deploys the artifacts. A file stored already answers 200 for the same bytes, which is kept. */
export async function seedMaven(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Basic ${Buffer.from(`quader:${token}`).toString('base64')}` };
  const base = `/api/maven/${project}/${mavenRepos.local}/${GROUP.replace(/\./g, '/')}`;
  const put = async (path: string, data: Buffer | string): Promise<void> => {
    const res = await patient(() => ctx.put(`${base}/${path}`, { data: typeof data === 'string' ? Buffer.from(data) : data, headers: auth }));
    await expectStatus(res, [200, 201], `deploy ${path}`);
  };
  await put('money/1.1.0/money-1.1.0.pom', pom('money', '1.1.0'));
  await put('money/1.1.0/money-1.1.0.jar', jar('money', '1.1.0'));
  const release = `http-client/${mavenArtifact.version}/http-client-${mavenArtifact.version}`;
  await put(`${release}.pom`, pom('http-client', mavenArtifact.version));
  await put(`${release}.jar`, jar('http-client', mavenArtifact.version, 'org.acme.platform.httpclient.ClientProcessor'));
  await put(`${release}-sources.jar`, zipArchive([{ name: 'org/acme/platform/httpclient/Client.java', data: Buffer.from('package org.acme.platform.httpclient;\n\npublic final class Client {}\n') }]));
  await put(`${release}-javadoc.jar`, zipArchive([{ name: 'index.html', data: Buffer.from('<!DOCTYPE html><title>Acme HTTP client</title>\n') }]));
  await put(`${release}.module`, moduleFile(mavenArtifact.version));
  const base4 = mavenArtifact.snapshot.replace(/-SNAPSHOT$/, '');
  for (const stamp of mavenBuilds) {
    const file = `http-client/${mavenArtifact.snapshot}/http-client-${base4}-${stamp}`;
    await put(`${file}.pom`, pom('http-client', mavenArtifact.snapshot));
    await put(`${file}.jar`, jar('http-client', stamp));
  }
}

/**
 * An artifact its publisher relocated (formats/maven.md R-MVN-021, Q-MVN-13650): the version's facts name the new coordinates under
 * **Moved to**, a link where the project holds them, with the publisher's message. The seed relocates nothing: the relocation and the
 * lookup of the new name are answered in the browser as the server answers them.
 */
export async function* mavenMoved(page: Page): AsyncGenerator<string> {
  const moved = 'org.acme.finance:money';
  await page.route(`**/api/v1/packages/*/versions/${mavenMoney.version}`, (route) =>
    amend<'PackageVersion'>(route, (body) => {
      const pom = body.metadata['pom'] as Record<string, unknown> | undefined;
      const relocation = { groupId: 'org.acme.finance', version: '2.0.0', message: 'The finance team publishes this library now.' };
      return { ...body, metadata: { ...body.metadata, pom: { ...pom, relocation } } };
    }),
  );
  await page.route(
    (url) => url.pathname === '/api/v1/packages' && url.searchParams.getAll('name').includes(moved),
    async (route) => {
      const url = new URL(route.request().url());
      url.searchParams.set('name', mavenMoney.name);
      const held = await read<'PackageList'>(await route.fetch({ url: url.href }));
      await answer<'PackageList'>(route, { ...held, items: held.items.map((i) => ({ ...i, name: moved, key: moved })) });
    },
  );
  await page.reload();
  await expect(page.locator('main [data-testid="maven-moved"] a')).toHaveText(`${moved}:2.0.0`);
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
