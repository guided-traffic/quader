import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { Xliff2TranslationParser } from '@angular/localize/tools';
import { playwright } from '@vitest/browser-playwright';
import { defineConfig, type ViteUserConfig } from 'vitest/config';
import { CHROMIUM_TEXT } from './e2e/renders/paths.ts';
import { DIALOG_STATES, testWorkers } from './scripts/test-workers.mjs';

/** The languages the states are measured in: the source's, and German, whose longer words break lines the English ones fit (Q-UI-1141). */
export type StatesLocale = 'en' | 'de';

const ENTITIES: Readonly<Record<string, string>> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&apos;': "'" };
const plain = (xml: string): string =>
  xml
    .replace(/&(amp|lt|gt|quot|apos);/g, (e) => ENTITIES[e]!)
    .replace(/&#x([0-9a-f]+);/gi, (_, hex: string) => String.fromCodePoint(parseInt(hex, 16)))
    .replace(/\u00AD/g, '')
    .replace(/\s+/g, ' ')
    .trim();

/**
 * The German texts of the web application from `src/locale/messages.de.xlf`: every unit's target as `$localize` loads it at run time
 * (`loadTranslations`, parsed by Angular's own reader of the file, as the German build inlines it), and the German words of every
 * English text without a placeholder, without soft hyphens and with its spaces as a page shows them, by which the helpers of
 * `testing/states.ts` find a button or a field that a state names in English.
 */
function german(): { translations: Record<string, string>; words: Record<string, string[]> } {
  const path = resolve(import.meta.dirname, 'src', 'locale', 'messages.de.xlf');
  const xliff = readFileSync(path, 'utf8');
  const parser = new Xliff2TranslationParser();
  const analysis = parser.analyze(path, xliff);
  if (!analysis.canParse) throw new Error(`${path}: ${analysis.diagnostics.formatDiagnostics('not an XLIFF 2.0 file')}`);
  const bundle = parser.parse(path, xliff, analysis.hint);
  if (bundle.diagnostics.hasErrors) throw new Error(bundle.diagnostics.formatDiagnostics(`${path} could not be read`));
  const translations = Object.fromEntries(Object.entries(bundle.translations).map(([id, t]) => [id, t.text]));
  const words: Record<string, string[]> = {};
  for (const m of xliff.matchAll(/<source>([^<]*)<\/source>\s*<target>([^<]*)<\/target>/g)) {
    const source = plain(m[1]!);
    const target = plain(m[2]!);
    if (!(words[source] ??= []).includes(target)) words[source].push(target);
  }
  return { translations, words };
}

/**
 * The runner's settings of `make ui-states` (the target `states` of angular.json, docs/developer/web-ui.md#dialog-states): the
 * `*.states.spec.ts` in headless Chromium, the one of the locked Playwright version (no second browser), with text set without
 * hinting as the renders set it (CHROMIUM_TEXT, Q-UI-1045), in the light scheme and UTC, in English, or in German with the German
 * texts loaded before the first spec (the configuration `de` of the target, vitest.states.de.config.mts). The builder's own
 * `browsers` option builds its provider without launch arguments, so the browser is configured here. Its pages are as many as the
 * memory the run may use holds, at most 8 (scripts/test-workers.mjs).
 */
export function statesConfig(locale: StatesLocale): ViteUserConfig {
  const texts = locale === 'de' ? german() : { translations: {}, words: {} };
  return defineConfig({
    server: {
      // The pictures go to .out/ui-states at the repository's root, outside the workspace's folder.
      fs: { allow: [resolve(import.meta.dirname, '..', '.out')] },
    },
    test: {
      maxWorkers: testWorkers(DIALOG_STATES),
      browser: {
        enabled: true,
        headless: true,
        provider: playwright({
          launchOptions: { args: [...CHROMIUM_TEXT] },
          contextOptions: { colorScheme: 'light', deviceScaleFactor: 1, locale: locale === 'de' ? 'de-DE' : 'en-US', timezoneId: 'UTC' },
        }),
        instances: [{ browser: 'chromium' }],
        viewport: { width: 1440, height: 900 },
        screenshotFailures: false,
      },
      provide: {
        // UI_STATES_PICTURES=1 writes a picture of every state at every width (never in the pipeline), the German ones into de/.
        picturesDir:
          process.env['UI_STATES_PICTURES'] === '1' ? resolve(import.meta.dirname, '..', '.out', 'ui-states', ...(locale === 'de' ? ['de'] : [])) : '',
        locale,
        ...texts,
      },
    },
  });
}

export default statesConfig('en');
