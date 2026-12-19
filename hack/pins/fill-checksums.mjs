// Fills the publisher's checksum of every version pin of tools/versions.env that carries one, so that a pull request of Renovate that
// moves such a version carries its checksum too (renovate.json runs it as a post-upgrade task of the group "Maven clients"):
//   node hack/pins/fill-checksums.mjs [<versions.env>]
// A checksum stands on the line directly below its version (test/e2e/mavenclients/check-pins.mjs holds that), and the image build checks
// the archive against it. The script reads the checksum file the publisher puts beside the archive, the one the comment above the pins
// names, takes its first word and refuses anything but lowercase hex of the checksum's length. It changes nothing else of the file, and a
// checksum that already matches stays as it is. A failed read ends it with exit 1, which fails Renovate's update instead of leaving the
// old checksum beside the new version.
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

// The pins with a checksum: the version, the checksum below it, its hex length and the publisher's checksum file of that version.
export const checksumPins = [
  {
    version: 'MAVEN_VERSION',
    sum: 'MAVEN_SHA512',
    hex: 128,
    url: (v) => `https://repo.maven.apache.org/maven2/org/apache/maven/apache-maven/${v}/apache-maven-${v}-bin.tar.gz.sha512`,
  },
  {
    version: 'GRADLE_VERSION',
    sum: 'GRADLE_SHA256',
    hex: 64,
    url: (v) => `https://services.gradle.org/distributions/gradle-${v}-bin.zip.sha256`,
  },
  {
    version: 'E2E_MAVENCLIENTS_SBT_VERSION',
    sum: 'E2E_MAVENCLIENTS_SBT_SHA256',
    hex: 64,
    url: (v) => `https://github.com/sbt/sbt/releases/download/v${v}/sbt-${v}.tgz.sha256`,
  },
];

// fill returns the text of versions.env with each pin's checksum read through fetchText(url); it throws on a missing pin, a checksum
// that is not directly below its version, and a checksum file that holds no checksum of the length.
export async function fill(text, fetchText, pins = checksumPins) {
  const lines = text.split('\n');
  for (const p of pins) {
    const at = lines.findIndex((l) => l.startsWith(`${p.version}=`));
    if (at < 0) throw new Error(`${p.version} is not in versions.env`);
    if (!lines[at + 1]?.startsWith(`${p.sum}=`)) throw new Error(`${p.sum} is not the line directly below ${p.version}`);
    const version = lines[at].slice(p.version.length + 1);
    const url = p.url(version);
    const sum = ((await fetchText(url)).trim().split(/\s+/)[0] ?? '').toLowerCase();
    if (!new RegExp(`^[0-9a-f]{${p.hex}}$`).test(sum)) throw new Error(`${url} holds no ${p.hex}-digit hex checksum: '${sum.slice(0, 80)}'`);
    lines[at + 1] = `${p.sum}=${sum}`;
  }
  return lines.join('\n');
}

async function fetchText(url) {
  const res = await fetch(url, { redirect: 'follow', signal: AbortSignal.timeout(30_000) });
  if (!res.ok) throw new Error(`${url}: HTTP ${res.status}`);
  return res.text();
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const file = process.argv[2] ?? join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'tools', 'versions.env');
  try {
    const before = readFileSync(file, 'utf8');
    const after = await fill(before, fetchText);
    if (after !== before) writeFileSync(file, after);
  } catch (err) {
    console.error(`fill-checksums: ${err.message}`);
    process.exit(1);
  }
}
