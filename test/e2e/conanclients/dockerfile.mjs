// What check-pins.mjs holds the Dockerfile of the Conan client image to, as a function over its text (dockerfile.test.mjs).

// The pip install's own line, or a line continued from it, has the option: the word in a comment or another command does not count.
const installChecksHashes = /^\s+pip install (?:[^\n;]*\\\n)*[^\n;]*\s--require-hashes\s/m;

/** The problems of the Dockerfile's text, one sentence each. */
export function dockerfileProblems(text) {
  const problems = [];
  for (const arg of ['BASE_IMAGE', 'CONAN_VERSION']) {
    if (!new RegExp(`^ARG ${arg}\\s*$`, 'm').test(text)) problems.push(`Dockerfile: ARG ${arg} is missing or has a default`);
  }
  for (const m of text.matchAll(/^FROM\s+(\S+)/gm)) if (m[1] !== '${BASE_IMAGE}') problems.push(`Dockerfile: FROM ${m[1]} is not the pinned \${BASE_IMAGE}`);
  if (!installChecksHashes.test(text)) problems.push('Dockerfile: the pip install does not check every download (--require-hashes)');
  return problems;
}
