import { Page, Route, expect } from '@playwright/test';
import { TURNS, ask, formFillTurn, textTurn } from './assistant-panel';
import { locale } from './paths';

/*
 * The assistant's fill of the forms beyond a new repository (agent.md R-AGENT-011, R-AGENT-014): a dialog whose fill is a map of its
 * fields, the deprecation of a NuGet version, which the fill opens from the version's page; and a settings page whose fill is written by
 * hand, the settings of a generic repository, whose sections open for the fields set, and with the drawer closed on a narrow window;
 * and AG-9's dialog of a new project, whose marks take the same bar. No model runs: the walk answers each turn in the
 * browser as assistant-panel.ts does, and the fill is the browser's own.
 */

const words = {
  en: {
    deprecateQuestion: 'Deprecate this version: it is legacy, use Acme.Logging from 3.0.0 on.',
    deprecating: 'I fill in the deprecation of this version for you.',
    deprecated: 'The deprecation is filled in. Check the fields with the mark, then click **Save the deprecation**.',
    message: 'The abstractions moved into Acme.Logging 3.0; this package gets no further fixes.',
    settingsQuestion: 'Describe this repository and let it take only releases and tools.',
    setting: 'I fill in the settings of this repository for you.',
    set: 'The settings are filled in. Check the fields with the mark, then save each section.',
    description: 'Installers and build outputs of the customer portal, released by the release pipeline.',
    notes: 'Asked for by the web team in the review of 2026-12-16.',
    projectQuestion: 'Prepare a project for the billing team, visible to everyone signed in.',
    projecting: 'I fill in the dialog of a new project for you.',
    projected: 'The dialog is filled in. Check the fields with the mark, then click **Create project**.',
    projectName: 'Billing',
    projectDescription: 'The invoices service and its client libraries.',
  },
  de: {
    deprecateQuestion: 'Markieren Sie diese Version als veraltet: sie ist überholt, ab 3.0.0 gilt Acme.Logging.',
    deprecating: 'Ich fülle die Abkündigung dieser Version für Sie aus.',
    deprecated: 'Die Abkündigung ist ausgefüllt. Prüfen Sie die markierten Felder und klicken Sie dann auf **Markierung speichern**.',
    message: 'Die Abstraktionen sind in Acme.Logging 3.0 aufgegangen; dieses Paket erhält keine Korrekturen mehr.',
    settingsQuestion: 'Beschreiben Sie dieses Repository und lassen Sie nur Releases und Werkzeuge zu.',
    setting: 'Ich fülle die Einstellungen dieses Repositorys für Sie aus.',
    set: 'Die Einstellungen sind ausgefüllt. Prüfen Sie die markierten Felder und speichern Sie dann jeden Abschnitt.',
    description: 'Installer und Build-Ergebnisse des Kundenportals, veröffentlicht von der Release-Pipeline.',
    notes: 'Vom Web-Team in der Durchsicht vom 16.12.2026 erbeten.',
    projectQuestion: 'Legen Sie ein Projekt für das Abrechnungsteam an, sichtbar für alle Angemeldeten.',
    projecting: 'Ich fülle den Dialog eines neuen Projekts für Sie aus.',
    projected: 'Der Dialog ist ausgefüllt. Prüfen Sie die markierten Felder und klicken Sie dann auf **Projekt anlegen**.',
    projectName: 'Abrechnung',
    projectDescription: 'Der Rechnungsdienst und seine Client-Bibliotheken.',
  },
}[locale];

/** Opens the panel on a fresh conversation, asks for the fill and waits until the form shows `marks` marks. */
async function fillAndWait(page: Page, question: string, turn: (route: Route) => Promise<void>, answer: string, marks: number): Promise<void> {
  // Each width loads the screen again in the same browser, whose storage keeps the conversation of the width before (R-AGENT-008).
  await page.evaluate(() => {
    for (const key of Object.keys(localStorage)) if (key.startsWith('quader.agent.')) localStorage.removeItem(key);
  });
  await page.locator('.assistant-toggle').click();
  await expect(page.locator('quader-agent-panel #agent-field')).toBeFocused();
  let n = 0;
  const turns = (route: Route): Promise<void> => (n++ === 0 ? turn(route) : textTurn(route, answer));
  await page.route(TURNS, turns);
  await ask(page, question);
  await expect(page.locator('quader-agent-panel [data-testid="agent-action"]')).toBeVisible();
  await expect(page.locator('quader-agent-panel [data-testid="agent-answer"]')).toHaveCount(2);
  await expect(page.locator('quader-agent-mark.on')).toHaveCount(marks);
  await page.unroute(TURNS, turns);
}

/** The deprecation dialog of a NuGet version, opened and filled by the assistant: its reasons, message and the package to use instead. */
export async function* assistantFillsDialog(page: Page): AsyncGenerator<string> {
  const call = {
    form: 'setPackageDeprecation',
    values: { reasons: ['Legacy'], message: words.message, alternatePackage: { name: 'Acme.Logging', range: '[3.0.0, )' } },
  };
  await fillAndWait(page, words.deprecateQuestion, (route) => formFillTurn(route, words.deprecating, call), words.deprecated, 4);
  await expect(page.locator('.quader-dialog')).toBeVisible();
  yield 'filled';
  await page.keyboard.press('Escape');
}

/** The settings of a generic repository, filled by the assistant: the description, the include patterns and the notes, their sections open. */
export async function* assistantFillsSettings(page: Page): AsyncGenerator<string> {
  const call = {
    form: 'updateRepository',
    values: { description: words.description, includePatterns: ['releases/**', 'tools/**'], adminNotes: words.notes },
  };
  await fillAndWait(page, words.settingsQuestion, (route) => formFillTurn(route, words.setting, call), words.set, 3);
  yield 'filled';
  // On a narrow window the panel is a drawer over the page: closed, the page shows the fields with their marks and bars.
  await page.locator('quader-agent-panel [data-testid="agent-close"]').click();
  await expect(page.locator('quader-agent-panel #agent-field')).toHaveCount(0);
  await expect(page.locator('main quader-agent-mark.on')).toHaveCount(3);
  yield 'closed';
}

/** The dialog of a new project, opened from the list of projects and filled by the assistant: AG-9's form, with the bar at each field. */
export async function* assistantFillsProject(page: Page): AsyncGenerator<string> {
  const call = {
    form: 'createProject',
    values: { key: 'billing', displayName: words.projectName, description: words.projectDescription, visibility: 'internal' },
  };
  await fillAndWait(page, words.projectQuestion, (route) => formFillTurn(route, words.projecting, call), words.projected, 4);
  await expect(page.locator('.quader-dialog')).toBeVisible();
  yield 'filled';
  await page.keyboard.press('Escape');
}
