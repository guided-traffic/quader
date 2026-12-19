// The unit tests of fill-checksums.mjs (R-MVN-026's client pins): no network, the publisher's files are given.
//   node --test hack/pins/fill-checksums.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fill } from './fill-checksums.mjs';

const sha512 = 'a'.repeat(128);
const sha256 = 'b'.repeat(64);
const sbt = 'c'.repeat(64);
const env = `# renovate: datasource=maven depName=org.apache.maven:apache-maven
MAVEN_VERSION=3.11.0
MAVEN_SHA512=${'0'.repeat(128)}
# renovate: datasource=gradle-version depName=gradle
GRADLE_VERSION=9.10.0
GRADLE_SHA256=${'0'.repeat(64)}
# renovate: datasource=maven depName=org.scala-sbt:sbt-launch
E2E_MAVENCLIENTS_SBT_VERSION=1.14.0
E2E_MAVENCLIENTS_SBT_SHA256=${'0'.repeat(64)}
OTHER=1
`;
const published = {
  'https://repo.maven.apache.org/maven2/org/apache/maven/apache-maven/3.11.0/apache-maven-3.11.0-bin.tar.gz.sha512': `${sha512.toUpperCase()}  apache-maven-3.11.0-bin.tar.gz\n`,
  'https://services.gradle.org/distributions/gradle-9.10.0-bin.zip.sha256': sha256,
  'https://github.com/sbt/sbt/releases/download/v1.14.0/sbt-1.14.0.tgz.sha256': `${sbt}  sbt-1.14.0.tgz\n`,
};
const read = async (url) => {
  if (!(url in published)) throw new Error(`unexpected read of ${url}`);
  return published[url];
};

test('R-MVN-026 a moved version gets the checksum its publisher lists, and nothing else of the file changes', async () => {
  const want = env.replace(/^MAVEN_SHA512=.*$/m, `MAVEN_SHA512=${sha512}`).replace(/^GRADLE_SHA256=.*$/m, `GRADLE_SHA256=${sha256}`)
    .replace(/^E2E_MAVENCLIENTS_SBT_SHA256=.*$/m, `E2E_MAVENCLIENTS_SBT_SHA256=${sbt}`);
  assert.equal(await fill(env, read), want);
  assert.equal(await fill(want, read), want);
});

test('R-MVN-026 a checksum file without a checksum of the length is refused', async () => {
  await assert.rejects(fill(env, async () => '<html>Not Found</html>'), /holds no 128-digit hex checksum/);
  await assert.rejects(fill(env, async (url) => (url.endsWith('.sha256') ? 'c'.repeat(128) : sha512)), /holds no 64-digit hex checksum/);
});

test('R-MVN-026 a checksum that is not directly below its version, or a missing pin, is refused', async () => {
  await assert.rejects(fill(env.replace(/^(GRADLE_VERSION=.*)$/m, '$1\nX=1'), read), /GRADLE_SHA256 is not the line directly below/);
  await assert.rejects(fill(env.replace(/^MAVEN_VERSION=.*\n/m, ''), read), /MAVEN_VERSION is not in versions.env/);
});

test('R-MVN-026 a failed read fails the run', async () => {
  await assert.rejects(fill(env, async () => { throw new Error('HTTP 404'); }), /HTTP 404/);
});
