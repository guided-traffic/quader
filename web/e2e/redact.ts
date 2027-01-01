import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import type { FullResult, Reporter, TestCase, TestError, TestResult, TestStep } from '@playwright/test/reporter';

/** The passwords and tokens a run of the journeys gets in its environment (playwright.config.ts, tests/13-ci.spec.ts). */
const GIVEN = ['QUADER_E2E_ALICE_PASSWORD', 'QUADER_E2E_BOB_PASSWORD', 'QUADER_E2E_BREAKGLASS_PASSWORD', 'QUADER_E2E_ADMIN_TOKEN', 'QUADER_E2E_CI_TOKEN_PASTE', 'QUADER_E2E_CI_TOKEN_EXCHANGE'];

/**
 * What a credential looks like that no variable names: a token of Quader, in the Hub's spelling too and with the signature a registry token
 * ends in, a signed token, and a request's header that carries one.
 */
const SHAPES: [RegExp, string][] = [
  [/\b(?:qdr_[a-z]+_|hf_qdr[a-z]{3})[\w.-]{8,}/g, '***'],
  [/\beyJ[\w-]{8,}(?:\.[\w-]+)*/g, '***'],
  [/\b((?:proxy-)?authorization|(?:set-)?cookie|x-csrf-token): [^\n]*/gi, '$1: ***'],
];

/** `text` with `***` in the place of every credential: what a report or a list may say of a journey. */
export function redact(text: string, env: NodeJS.ProcessEnv = process.env): string {
  for (const name of GIVEN) {
    const value = env[name];
    if (value) text = text.replaceAll(value, '***').replaceAll(encodeURIComponent(value), '***');
  }
  for (const [shape, by] of SHAPES) text = text.replace(shape, by);
  return text;
}

function redactError(error: TestError | undefined): void {
  if (!error) return;
  for (const key of ['message', 'stack', 'value', 'snippet'] as const) {
    if (error[key]) error[key] = redact(error[key]);
  }
  redactError(error.cause);
}

/**
 * The first reporter of every configuration of the journeys: the title of a step names what it typed, an error quotes the page and a
 * request's headers, and the reporters after this one (the list, the HTML report, the JSON) get them without a credential. The page's
 * outline that Playwright writes beside a failure (error-context.md) is rewritten in place.
 */
export default class Redacted implements Reporter {
  printsToStdio(): boolean {
    return false;
  }

  onStepBegin(_test: TestCase, _result: TestResult, step: TestStep): void {
    const said = step as { title: string; subtitle?: string; params?: unknown };
    said.title = redact(said.title);
    if (said.subtitle) said.subtitle = redact(said.subtitle);
    delete said.params;
  }

  onStepEnd(_test: TestCase, _result: TestResult, step: TestStep): void {
    redactError(step.error);
  }

  onTestEnd(_test: TestCase, result: TestResult): void {
    result.errors.forEach(redactError);
    redactError(result.error);
    for (const chunks of [result.stdout, result.stderr]) chunks.forEach((c, i) => (chunks[i] = redact(c.toString())));
    for (const a of result.attachments) {
      if (!a.contentType.startsWith('text/')) continue;
      if (a.body) a.body = Buffer.from(redact(a.body.toString()));
      if (a.path && existsSync(a.path)) writeFileSync(a.path, redact(readFileSync(a.path, 'utf8')));
    }
  }

  onError(error: TestError): void {
    redactError(error);
  }

  onEnd(_result: FullResult): void {}
}
