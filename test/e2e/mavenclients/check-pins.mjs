// Checks the pins of the Maven client image (formats/maven.md R-MVN-019, R-MVN-026, R-MVN-031, Q-MVN-23, Q-MVN-62) for `make versions-check`:
//   node test/e2e/mavenclients/check-pins.mjs
// It reads tools/versions.env itself, the file the Makefile includes.
// 1. E2E_MAVENCLIENTS_IMAGE is docker.io/library/eclipse-temurin:21-jdk-<variant>@sha256:<digest>, the JDK the set names.
// 2. MAVEN_VERSION, GRADLE_VERSION, E2E_MAVENCLIENTS_SBT_VERSION and the two plugin pins are releases <n>.<n>[.<n>], each with its
//    `# renovate:` line directly above it, sbt's of major 1 (the client's tested major, R-MVN-030); MAVEN_SHA512, GRADLE_SHA256 and
//    E2E_MAVENCLIENTS_SBT_SHA256 are a SHA-512 and two SHA-256 in lowercase hex directly below their version, so that the pull request
//    that moves a version shows the checksum beside it.
// 3. The Dockerfile takes its base and every pin as build arguments without a default and has no literal pin of its own; build.sh passes
//    every pin.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = dirname(fileURLToPath(import.meta.url));
const env = readFileSync(join(dir, '..', '..', '..', 'tools', 'versions.env'), 'utf8');
const envLines = env.split('\n');
const pins = Object.fromEntries(
  envLines.filter((l) => /^[A-Za-z_][A-Za-z0-9_]*=/.test(l)).map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]),
);
const problems = [];
const image = 'E2E_MAVENCLIENTS_IMAGE';

if (!/^docker\.io\/library\/eclipse-temurin:21-jdk-[a-z0-9-]+@sha256:[0-9a-f]{64}$/.test(pins[image] ?? '')) {
  problems.push(`${image} '${pins[image]}' is not docker.io/library/eclipse-temurin:21-jdk-<variant>@sha256:<digest>`);
}
// pin, its renovate line, the checksum below it and the checksum's hex length; the Dockerfile's argument of each
const versions = [
  ['MAVEN_VERSION', '# renovate: datasource=maven depName=org.apache.maven:apache-maven', 'MAVEN_SHA512', 128],
  ['GRADLE_VERSION', '# renovate: datasource=gradle-version depName=gradle', 'GRADLE_SHA256', 64],
  ['E2E_MAVENCLIENTS_SBT_VERSION', '# renovate: datasource=maven depName=org.scala-sbt:sbt-launch', 'E2E_MAVENCLIENTS_SBT_SHA256', 64],
  ['E2E_MAVENCLIENTS_DEPLOY_PLUGIN_VERSION', '# renovate: datasource=maven depName=org.apache.maven.plugins:maven-deploy-plugin'],
  ['E2E_MAVENCLIENTS_DEPENDENCY_PLUGIN_VERSION', '# renovate: datasource=maven depName=org.apache.maven.plugins:maven-dependency-plugin'],
];
for (const [name, renovate, sum, hex] of versions) {
  if (!/^[0-9]+\.[0-9]+(\.[0-9]+)?$/.test(pins[name] ?? '')) problems.push(`${name} '${pins[name]}' is not a release <n>.<n>[.<n>]`);
  const at = envLines.findIndex((l) => l.startsWith(`${name}=`));
  if (at < 1 || envLines[at - 1] !== renovate) problems.push(`${name} has no '${renovate}' line directly above it`);
  if (sum && !envLines[at + 1]?.startsWith(`${sum}=`)) problems.push(`${sum} is not the line directly below ${name}`);
  if (sum && !new RegExp(`^[0-9a-f]{${hex}}$`).test(pins[sum] ?? '')) problems.push(`${sum} '${pins[sum]}' is not ${hex} lowercase hex digits`);
}

if (!/^1\./.test(pins.E2E_MAVENCLIENTS_SBT_VERSION ?? '')) problems.push(`E2E_MAVENCLIENTS_SBT_VERSION '${pins.E2E_MAVENCLIENTS_SBT_VERSION}' is not of sbt 1`);

const args = {
  BASE_IMAGE: image,
  MAVEN_VERSION: 'MAVEN_VERSION',
  MAVEN_SHA512: 'MAVEN_SHA512',
  GRADLE_VERSION: 'GRADLE_VERSION',
  GRADLE_SHA256: 'GRADLE_SHA256',
  SBT_VERSION: 'E2E_MAVENCLIENTS_SBT_VERSION',
  SBT_SHA256: 'E2E_MAVENCLIENTS_SBT_SHA256',
  DEPLOY_PLUGIN_VERSION: 'E2E_MAVENCLIENTS_DEPLOY_PLUGIN_VERSION',
  DEPENDENCY_PLUGIN_VERSION: 'E2E_MAVENCLIENTS_DEPENDENCY_PLUGIN_VERSION',
};
const dockerfile = readFileSync(join(dir, 'Dockerfile'), 'utf8');
for (const arg of Object.keys(args)) {
  if (!new RegExp(`^ARG ${arg}\\s*$`, 'm').test(dockerfile)) problems.push(`Dockerfile: ARG ${arg} is missing or has a default`);
}
for (const m of dockerfile.matchAll(/^FROM\s+(\S+)/gm)) if (m[1] !== '${BASE_IMAGE}') problems.push(`Dockerfile: FROM ${m[1]} is not the pinned \${BASE_IMAGE}`);
for (const name of Object.values(args)) {
  if (pins[name] && dockerfile.includes(pins[name])) problems.push(`Dockerfile: names ${name}'s value ${pins[name]} literally`);
}

const build = readFileSync(join(dir, 'build.sh'), 'utf8');
for (const [arg, name] of Object.entries(args)) {
  if (!build.includes(`--build-arg ${arg}="$${name}"`)) problems.push(`build.sh does not pass ${name} as ${arg}`);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
