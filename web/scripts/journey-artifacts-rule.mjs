// R-UI-047: what a job uploads of a failed journey holds no password, no token and no session (e2e/trail.ts, e2e/redact.ts). This rule,
// run by `npm run lint` (check-rules.mjs), holds the configurations and the journeys to what the two rely on:
//  - no configuration records a trace of its own: the runner's begins before the sign-in and holds every request with its headers;
//  - a configuration of journeys that names its reporters names `./redact.ts` first;
//  - a journey calls no `tracing.start`: e2e/trail.ts says when a trace begins and ends;
//  - a journey prints an address only without its query: what a journey prints passes no reporter;
//  - a configuration of journeys leaves the picture of a failure to e2e/trail.ts: the runner's shows a token that stands on the screen;
//  - a journey that shows a token (`#secret-value`) calls `noPictures()`;
//  - a file of journeys sets no option of the worker with `test.use`: the runner gives such a file a worker of its own and runs it after
//    the files without one, and the journeys run in the order of the files (the audit log's reads what the ones before it did).
// The cases are in lint-rules.test.mjs.

/** The configurations whose runs sign in with the accounts of an e2e cluster. */
const OF_JOURNEYS = /^e2e\/playwright\.(?:(?:formats|vuln|bastion|upgrade)\.)?config\.ts$/;

/** Playwright's options of a worker; every other option of `test.use` belongs to a test and moves nothing. */
const OF_THE_WORKER = ['browserName', 'channel', 'connectOptions', 'defaultBrowserType', 'headless', 'launchOptions', 'reuseContext', 'screenshot', 'trace', 'video'];

/** The findings of one file below web/e2e, `file` relative to web/: the line and what is wrong. */
export function journeyArtifactFindings(file, source) {
  // Comments blanked with their line breaks kept; an address's `//` is no comment.
  const code = source.replace(/\/\*[\s\S]*?\*\/|(?<!:)\/\/[^\n]*/g, (c) => c.replace(/[^\n]/g, ' '));
  const found = [];
  const each = (pattern, problem) => {
    for (const m of code.matchAll(pattern)) found.push({ line: code.slice(0, m.index).split('\n').length, problem });
  };
  if (/^e2e\/playwright\.[\w.]*config\.ts$/.test(file)) {
    each(/\btrace:(?!\s*'off')/g, "the runner's own trace holds the sign-in and every request's headers: leave `trace: 'off'`, support.ts traces a journey (trail.ts)");
    if (OF_JOURNEYS.test(file)) each(/\bscreenshot:(?!\s*'off')/g, "the runner's picture of a failure shows a token on the screen: leave `screenshot: 'off'`, support.ts takes it (trail.ts)");
    if (OF_JOURNEYS.test(file)) each(/\breporter:(?!\s*\[\s*\['\.\/redact\.ts'\])/g, "name ['./redact.ts'] as the first reporter: a step's title names what it typed");
    return found;
  }
  if (file !== 'e2e/trail.ts') each(/\btracing\s*\.\s*start(?:Chunk)?\(/g, 'a journey begins no trace by itself: call traceFrom(page) after the session shows (trail.ts)');
  if (!/^e2e\/renders\//.test(file)) each(/\bconsole\.\w+\([^\n]*\.url\(\)/g, 'an address is printed with its query: print `r.url().split(/[?#]/)[0]`');
  if (!/^e2e\/(?:tests|formats|vuln|bastion|upgrade|artifacts)\//.test(file)) return found;
  each(new RegExp(`\\btest\\.use\\(\\{(?:(?!\\}\\))[\\s\\S])*?\\b(?:${OF_THE_WORKER.join('|')})\\b\\s*[:,}]`, 'g'), 'an option of the worker makes this file run after the others, which read what it did: leave it to the configuration');
  if (!/\bnoPictures\(\)/.test(code)) each(/#secret-value/g, 'a token stands on the screen: call noPictures() before it');
  return found;
}
