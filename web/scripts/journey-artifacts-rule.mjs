// R-UI-047: what a job uploads of a failed journey holds no password, no token and no session (e2e/trail.ts, e2e/redact.ts). This rule,
// run by `npm run lint` (check-rules.mjs), holds the configurations and the journeys to what the two rely on:
//  - no configuration records a trace of its own: the runner's begins before the sign-in and holds every request with its headers;
//  - a configuration of journeys that names its reporters names `./redact.ts` first;
//  - a journey calls no `tracing.start`: e2e/trail.ts says when a trace begins and ends;
//  - a journey prints an address only without its query: what a journey prints passes no reporter;
//  - a journey that shows a token (`#secret-value`) calls `noPictures()` and switches the picture of a failure off.
// The cases are in lint-rules.test.mjs.

/** The configurations whose runs sign in with the accounts of an e2e cluster. */
const OF_JOURNEYS = /^e2e\/playwright\.(?:(?:formats|vuln|bastion|upgrade)\.)?config\.ts$/;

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
    if (OF_JOURNEYS.test(file)) each(/\breporter:(?!\s*\[\s*\['\.\/redact\.ts'\])/g, "name ['./redact.ts'] as the first reporter: a step's title names what it typed");
    return found;
  }
  if (file !== 'e2e/trail.ts') each(/\btracing\s*\.\s*start(?:Chunk)?\(/g, 'a journey begins no trace by itself: call traceFrom(page) after the session shows (trail.ts)');
  if (!/^e2e\/renders\//.test(file)) each(/\bconsole\.\w+\([^\n]*\.url\(\)/g, 'an address is printed with its query: print `r.url().split(/[?#]/)[0]`');
  if (!/^e2e\/(?:tests|formats|vuln|bastion|upgrade)\//.test(file)) return found;
  if (!/\bnoPictures\(\)/.test(code) || !/\btest\.use\(\{[^}]*\bscreenshot: 'off'/.test(code)) {
    each(/#secret-value/g, "a token stands on the screen: call noPictures() before it and set test.use({ screenshot: 'off' })");
  }
  return found;
}
