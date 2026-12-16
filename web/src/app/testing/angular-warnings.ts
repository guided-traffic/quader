import { afterAll, afterEach } from 'vitest';

/**
 * The warnings of Angular's development mode, of `$localize`, of the CDK and of jsdom that fail a unit test or a state (R-UI-047): each one is a
 * fault of the code or of the spec that only this console shows, and the next major turns the first into an error. A failing warning
 * is still printed; the test that was running when it came fails at its end, and one that came after a spec file's last test fails
 * the file.
 */
const FAILING: readonly { readonly why: string; readonly pattern: RegExp }[] = [
  { why: 'a class DI builds inherits @Injectable() and needs its own', pattern: /^DEPRECATED: DI is instantiating a token / },
  { why: "a @for's track expression gave two items the same key (NG0955)", pattern: /NG0955/ },
  { why: 'something used an application after its teardown (NG0406)', pattern: /NG0406/ },
  { why: "Angular's sanitizer changed bound HTML or a URL", pattern: /^WARNING: sanitizing / },
  { why: "a dialog's cdkFocusInitial names an element that cannot take the focus", pattern: /^Element matching '\[cdkFocusInitial\]' is not focusable/ },
  { why: 'a text has no German in the translations the test loaded: load germanTranslations() of testing/german.ts', pattern: /^No translation found for / },
  {
    why: "a German text's placeholders are not its source's: the translation file, or a test that read it by itself",
    pattern: /^There is a placeholder name mismatch /,
  },
  { why: 'jsdom met what it does not implement (a page load, a canvas): the test acts on something jsdom cannot do', pattern: /^Not implemented: / },
];

/** The sanitizer's warnings a test expects; see allowSanitizerWarnings. */
const SANITIZER = /^WARNING: sanitizing /;

interface Guard {
  /** The failing warnings since the last check, with the reason each fails. */
  readonly caught: string[];
  /** Whether the running test expects the sanitizer's warnings. */
  sanitizing: boolean;
}

/** On the global object: with `isolate: false` the spec files of a worker share the console and may load this module more than once. */
const GUARD = Symbol.for('quader.angular-warnings');

function guard(): Guard {
  const g = globalThis as typeof globalThis & { [GUARD]?: Guard };
  return (g[GUARD] ??= { caught: [], sanitizing: false });
}

function text(args: readonly unknown[]): string {
  return args.map((a) => (a instanceof Error ? a.message : String(a))).join(' ');
}

/** Records a message if it is a failing warning; false for a sanitizer's warning the running test expects, which is not printed. */
function note(message: string): boolean {
  const g = guard();
  if (g.sanitizing && SANITIZER.test(message)) return false;
  const failing = FAILING.find((f) => f.pattern.test(message));
  if (failing) g.caught.push(`${failing.why}:\n${message}`);
  return true;
}

/** Wraps `console.warn` and `console.error` once per console: the runner may give a spec file a console of its own. */
function watch(level: 'warn' | 'error'): void {
  const original = console[level] as ((...args: unknown[]) => void) & { [GUARD]?: true };
  if (original[GUARD]) return;
  const wrapped = Object.assign(
    (...args: unknown[]): void => {
      if (note(text(args))) original.apply(console, args);
    },
    { [GUARD]: true as const },
  );
  console[level] = wrapped;
}

interface VirtualConsole {
  on(event: 'jsdomError', listener: (error: Error) => void): unknown;
  [GUARD]?: true;
}

/**
 * Listens to jsdom's own reports once per window: jsdom tells what it does not implement to the console the runner had when it built
 * the window (`window.jsdom.virtualConsole`, vitest's jsdom environment), past the console a spec file sees. No jsdom in a state
 * (`make ui-states` runs in a browser), and nothing to listen to.
 */
function watchJsdom(): void {
  const virtual = (globalThis as typeof globalThis & { jsdom?: { virtualConsole?: VirtualConsole } }).jsdom?.virtualConsole;
  if (!virtual || virtual[GUARD]) return;
  virtual[GUARD] = true;
  virtual.on('jsdomError', (error) => note(error.message));
}

/** Fails with the failing warnings since the last check, and ends the running test's allowance; runs after every test. */
export function checkAngularWarnings(when: string): void {
  const g = guard();
  g.sanitizing = false;
  if (g.caught.length === 0) return;
  const caught = g.caught.splice(0);
  throw new Error(`Angular warned ${when} (src/app/testing/angular-warnings.ts):\n\n${caught.join('\n\n')}`);
}

/** Called once by every spec file's setup (src/test-setup.ts). */
export function failOnAngularWarnings(): void {
  watch('warn');
  watch('error');
  watchJsdom();
  afterEach(() => checkAngularWarnings('during this test'));
  afterAll(() => checkAngularWarnings("after this spec file's last test"));
}

/**
 * The running test expects Angular's sanitizer to change bound HTML or a URL, and its warnings do not fail it: a test of hostile
 * content, or a README whose heading anchors the sanitizer strips and package-readme.ts puts back (R-UI-008). Ends with the test.
 */
export function allowSanitizerWarnings(): void {
  guard().sanitizing = true;
}
